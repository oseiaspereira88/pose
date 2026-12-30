package pose

// Normalized delegation events (spec pose-delegation-surface R9).
//
// An agent's `events` field selects the parser that turns its stream into one
// versioned event schema, the same for every vendor, kept beside the raw
// transcript and bound to the run record by digest. The parsers read the raw
// stream, where a JSON escape no longer hides a value once decoded; every
// decoded value is redacted whole before a parser trims, unquotes or joins it,
// and every field again before it is cut to its bound, so an event never holds
// what the transcript withheld, nor a part of it.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// DelegationEventSchemaVersion versions the normalized event.
const DelegationEventSchemaVersion = 1

// Normalized event kinds.
const (
	DelegationEventTurn       = "turn"
	DelegationEventMessage    = "message"
	DelegationEventToolCall   = "tool_call"
	DelegationEventToolOutput = "tool_output"
	DelegationEventUsageLimit = "usage_limit"
	DelegationEventFinal      = "final"
	DelegationEventError      = "error"
)

const (
	delegationEventTextBytes = 4096
	delegationEventsMaxBytes = 8 << 20
)

// DelegationEvent is one normalized event.
type DelegationEvent struct {
	Version  int    `json:"v"`
	Seq      int    `json:"seq"`
	Kind     string `json:"kind"`
	Tool     string `json:"tool,omitempty"`
	Text     string `json:"text,omitempty"`
	ExitCode *int   `json:"exit_code,omitempty"`
	ResetAt  string `json:"reset_at,omitempty"`
	// Call pairs a tool call with its output: an ordinal the normalizer
	// assigns to each distinct identifier the agent's stream gives a call
	// (call-1, call-2, …), so the identifier itself, which may carry any
	// value, is never written.
	Call string `json:"call,omitempty"`
	// tail bounds Text by its end, for a tool's output.
	tail bool
	// structured marks a usage limit the vendor reported as a limit event,
	// not one read from the wording of a failure (batch round 23,
	// Claude8Dispute).
	structured bool
}

// NormalizeDelegationEvents parses transcript with the parser format selects
// and appends the final message. An unknown or empty format reads as plain:
// only the final message is an event.
func NormalizeDelegationEvents(format string, transcript []byte, final string) []DelegationEvent {
	events, _ := normalizeDelegationEvents(format, transcript, final, func(v string) (string, error) { return v, nil })
	return events
}

// normalizeDelegationEvents passes every decoded value through clean before a
// parser transforms it, and every field again before it is bounded: a trim, an
// unquote or a join can split a value the transcript redacts whole, or join one
// it never held.
func normalizeDelegationEvents(format string, transcript []byte, final string, clean func(string) (string, error)) ([]DelegationEvent, error) {
	events, err := decodeDelegationEvents(format, transcript, final, clean)
	if err != nil {
		return nil, err
	}
	return finishDelegationEvents(events, 1, clean, map[string]string{})
}

// unboundedVendorEvents decodes the vendor's events without bounding their
// text: a limit is classified from the whole diagnostic, whose marker or
// retry clock can lie past the display bound (batch round 23, Reset7).
func unboundedVendorEvents(format string, transcript []byte) []DelegationEvent {
	events, _ := decodeDelegationEvents(format, transcript, "", func(v string) (string, error) { return v, nil })
	return events
}

func decodeDelegationEvents(format string, transcript []byte, final string, clean func(string) (string, error)) ([]DelegationEvent, error) {
	var cleanErr error
	field := func(v any) string {
		if cleanErr != nil {
			return ""
		}
		cleaned, err := clean(str(v))
		if err != nil {
			cleanErr = err
		}
		return cleaned
	}
	var events []DelegationEvent
	switch format {
	case DelegationEventsCodexJSONL:
		events = codexEvents(transcript, field)
	case DelegationEventsClaudeStreamJSON:
		events = claudeEvents(transcript, field)
	}
	if cleanErr != nil {
		return nil, cleanErr
	}
	if strings.TrimSpace(final) != "" {
		events = append(events, DelegationEvent{Kind: DelegationEventFinal, Text: final})
	}
	return events, nil
}

// finishDelegationEvents passes every field through clean again, bounds it,
// replaces each call identifier by its ordinal in calls and numbers the
// events from first.
func finishDelegationEvents(events []DelegationEvent, first int, clean func(string) (string, error), calls map[string]string) ([]DelegationEvent, error) {
	for i := range events {
		e := &events[i]
		if e.Call != "" {
			ordinal, ok := calls[e.Call]
			if !ok {
				ordinal = fmt.Sprintf("call-%d", len(calls)+1)
				calls[e.Call] = ordinal
			}
			e.Call = ordinal
		}
		for _, field := range []*string{&e.Tool, &e.Text, &e.ResetAt} {
			cleaned, err := clean(*field)
			if err != nil {
				return nil, err
			}
			*field = cleaned
		}
		if e.tail {
			e.Text = boundEventTail(e.Text)
		} else {
			e.Text = boundEventText(e.Text)
		}
		e.Version, e.Seq = DelegationEventSchemaVersion, first+i
	}
	return events, nil
}

// EncodeDelegationEvents renders events as NDJSON.
func EncodeDelegationEvents(events []DelegationEvent) []byte {
	var buf bytes.Buffer
	for _, e := range events {
		raw, _ := json.Marshal(e)
		buf.Write(raw)
		buf.WriteByte('\n')
	}
	return buf.Bytes()
}

// delegationStreamDecodes reports whether every JSON-looking line of
// transcript decodes: an absence read from a stream with an unreadable event
// is no evidence (batch round 24 of pose-review-resumes-an-unengaged-session,
// Nudge-R1-Events).
func delegationStreamDecodes(transcript []byte) bool {
	for _, line := range bytes.Split(transcript, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var obj map[string]any
		if json.Unmarshal(line, &obj) != nil {
			return false
		}
		// A known event whose payload has an unreadable shape is dropped
		// by the normalizer: it is as incomplete as one that does not
		// decode (batch round 28, N605).
		if !delegationEventShapeReadable(obj) {
			return false
		}
	}
	return true
}

// delegationStreamHasEvent reports whether the transcript holds at least one
// JSON object line, an event the structured normalizer decoded.
func delegationStreamHasEvent(transcript []byte) bool {
	for _, line := range bytes.Split(transcript, []byte("\n")) {
		line = bytes.TrimSpace(line)
		var obj map[string]any
		if len(line) > 0 && line[0] == '{' && json.Unmarshal(line, &obj) == nil {
			return true
		}
	}
	return false
}

// delegationStreamHasEventOf reports whether the transcript holds at least
// one event the configured format's normalizer decodes: a Claude answer
// carried by its result event alone is one, and so is a Codex agent
// message the normalizer reads and drops for its empty text (batch round
// 27, N44), as is a Claude result event with an empty string result
// (round 36, File14). A line whose type only resembles the format, as a Codex
// thread.started before Claude events or a Claude stream_event the
// normalizer ignores, is none (batch round 34, Format12; round 35, Mix13
// and Block13).
func delegationStreamHasEventOf(format string, transcript []byte) bool {
	if !delegationStreamHasEvent(transcript) {
		return false
	}
	if len(unboundedVendorEvents(format, transcript)) > 0 || strings.TrimSpace(DelegationStreamFinal(format, transcript)) != "" {
		return true
	}
	if format != DelegationEventsCodexJSONL && format != DelegationEventsClaudeStreamJSON {
		return false
	}
	emptyResult := false
	for _, line := range bytes.Split(transcript, []byte("\n")) {
		line = bytes.TrimSpace(line)
		var obj map[string]any
		if len(line) == 0 || line[0] != '{' || json.Unmarshal(line, &obj) != nil {
			continue
		}
		if format == DelegationEventsCodexJSONL {
			if item, ok := obj["item"].(map[string]any); ok && str(obj["type"]) == "item.completed" && str(item["type"]) == "agent_message" {
				return true
			}
			continue
		}
		// A Claude result event whose result is a string, empty included,
		// is decoded as the answer, as an empty Codex message is (batch
		// round 36, retries File14).
		if _, ok := obj["result"].(string); ok && str(obj["type"]) == "result" {
			emptyResult = true
			continue
		}
		// But a line the normalizer does not decode, such as a nested
		// stream_event fragment that may carry tool work, leaves the
		// stream incomplete: an empty result does not vouch for it (batch
		// round 37, retries Empty15).
		if !claudeDecodedEventTypes[str(obj["type"])] {
			return false
		}
	}
	return emptyResult
}

// claudeDecodedEventTypes are the Claude stream's top-level events the
// normalizer decodes.
var claudeDecodedEventTypes = map[string]bool{"system": true, "assistant": true, "user": true, "result": true, "rate_limit_event": true}

// delegationEventShapeReadable reports whether a known event of either
// structured stream carries its payload in the shape the normalizer reads.
// Unknown events are not judged.
func delegationEventShapeReadable(e map[string]any) bool {
	isObject := func(v any) bool { _, ok := v.(map[string]any); return ok }
	optionalString := func(v any) bool {
		if v == nil {
			return true
		}
		_, ok := v.(string)
		return ok
	}
	// The discriminator is a non-empty string: a number or an absent type
	// would read as "" and hide the item it carries from the normalizer
	// (batch round 30, N805).
	// A padded discriminator would miss every case below and hide the
	// item it carries (batch round 33, Type11).
	discriminator, ok := e["type"].(string)
	if !ok || discriminator == "" || strings.TrimSpace(discriminator) != discriminator {
		return false
	}
	switch discriminator {
	case "item.started", "item.completed", "item.updated":
		item, ok := e["item"].(map[string]any)
		if !ok {
			return false
		}
		// A nested discriminator is a non-empty string too: an empty item
		// type would hide a command from the normalizer (batch round 31,
		// N904).
		kind, ok := item["type"].(string)
		if !ok || kind == "" || strings.TrimSpace(kind) != kind {
			return false
		}
		// An item type the normalizer does not classify is unreadable
		// evidence, never a tool call by default (batch round 31, N83).
		if !codexToolItems[kind] && !codexQuietItems[kind] {
			return false
		}
		switch kind {
		case "agent_message":
			// A completed message whose text is null or absent would vanish
			// as empty and hide the answer it was (batch round 32, N91).
			if discriminator == "item.completed" {
				_, isString := item["text"].(string)
				return isString
			}
			return optionalString(item["text"])
		case "mcp_tool_call":
			return optionalString(item["server"]) && optionalString(item["tool"])
		case "file_change":
			if item["changes"] == nil {
				return true
			}
			changes, ok := item["changes"].([]any)
			if !ok {
				return false
			}
			for _, c := range changes {
				if !isObject(c) {
					return false
				}
			}
		}
	case "turn.failed":
		return e["error"] == nil || isObject(e["error"])
	case "assistant", "user":
		message, ok := e["message"].(map[string]any)
		if !ok {
			return false
		}
		switch content := message["content"].(type) {
		case string, nil:
		case []any:
			for _, c := range content {
				part, ok := c.(map[string]any)
				if !ok {
					return false
				}
				kind, ok := part["type"].(string)
				if !ok || kind == "" || strings.TrimSpace(kind) != kind {
					return false
				}
				// A block shaped as a tool call (a name and an input) is
				// read only under a tool call's type: under any other it
				// would disappear and the run would read as having called
				// no tool (batch round 32, Shape10).
				if _, hasInput := part["input"]; hasInput && part["name"] != nil && kind != "tool_use" && kind != "server_tool_use" && kind != "mcp_tool_use" {
					return false
				}
				// A text block whose text is not a string, null or absent
				// included, would be dropped as empty: the stream is
				// incomplete (batch round 30, N73; batch round 31, N84).
				if _, isString := part["text"].(string); kind == "text" && !isString {
					return false
				}
			}
		default:
			return false
		}
	case "result":
		// A result whose answer is not a string, or whose error flag is not
		// a boolean, would lose the final or misread a failure (batch round
		// 32, N92).
		if e["result"] != nil {
			if _, ok := e["result"].(string); !ok {
				return false
			}
		}
		if e["is_error"] != nil {
			if _, ok := e["is_error"].(bool); !ok {
				return false
			}
		}
	case "rate_limit_event":
		return e["rate_limit_info"] == nil || isObject(e["rate_limit_info"])
	}
	return true
}

func jsonLines(transcript []byte, each func(map[string]any)) {
	// The transcript is already bounded by the containment's stream budget, so
	// a line is read whole whatever its length.
	for _, line := range bytes.Split(transcript, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 || line[0] != '{' {
			continue // a vendor's log line on the same channel
		}
		var obj map[string]any
		if json.Unmarshal(line, &obj) == nil {
			each(obj)
		}
	}
}

// codexToolItems are the Codex item types that are work the reviewer did;
// codexQuietItems are the ones that are not. Any other item type is
// evidence the normalizer cannot classify, so the stream is unreadable
// rather than read as a tool call or as nothing (batch round 31, N83).
var (
	codexToolItems  = map[string]bool{"command_execution": true, "mcp_tool_call": true, "file_change": true, "web_search": true}
	codexQuietItems = map[string]bool{"agent_message": true, "reasoning": true, "todo_list": true, "error": true}
)

// field yields a decoded value an event may carry; str reads one that only
// classifies.
func codexEvents(transcript []byte, field func(any) string) []DelegationEvent {
	return codexEventsWith(transcript, field, map[string]bool{})
}

// codexEventsWith keeps the calls already emitted (item id -> true) across
// calls, so a stream read line by line emits each call once, as the whole
// stream does (batch round 31, N85).
func codexEventsWith(transcript []byte, field func(any) string, startedCalls map[string]bool) []DelegationEvent {
	var out []DelegationEvent
	// call emits a tool item's call once per id: on its start, on an update
	// whose start was not seen, or on its completion alone. Only an emitted
	// call is remembered, so a reasoning start never hides a later tool
	// item with its id (batch round 30, N806; batch round 31, N905, N908).
	call := func(item map[string]any, itemType string) {
		id := callID(item["id"])
		if id != "" && startedCalls[id] {
			return
		}
		ev := DelegationEvent{Kind: DelegationEventToolCall, Tool: itemType, Call: id}
		switch itemType {
		case "command_execution":
			ev.Tool, ev.Text = "shell", unwrapShell(field(item["command"]))
		case "mcp_tool_call":
			// An MCP tool is a tool call like a shell command: a turn that
			// used one is engaged (batch round 27, N43).
			ev.Tool = "mcp:" + str(item["server"]) + "/" + str(item["tool"])
		case "file_change":
			paths := []string{}
			changes, _ := item["changes"].([]any)
			for _, c := range changes {
				if m, ok := c.(map[string]any); ok {
					paths = append(paths, strings.TrimSpace(field(m["kind"])+" "+field(m["path"])))
				}
			}
			ev.Text = strings.Join(paths, ", ")
		}
		if id != "" {
			startedCalls[id] = true
		}
		out = append(out, ev)
	}
	jsonLines(transcript, func(e map[string]any) {
		item, _ := e["item"].(map[string]any)
		itemType, _ := item["type"].(string)
		switch str(e["type"]) {
		case "turn.started":
			out = append(out, DelegationEvent{Kind: DelegationEventTurn})
		case "item.started", "item.updated":
			if codexToolItems[itemType] {
				call(item, itemType)
			}
		case "item.completed":
			switch {
			case itemType == "agent_message":
				// An empty message is no answer (batch round 27, N44).
				if strings.TrimSpace(str(item["text"])) != "" {
					out = append(out, DelegationEvent{Kind: DelegationEventMessage, Text: field(item["text"])})
				}
			case codexToolItems[itemType]:
				// A tool item seen only completed, its start not in the
				// stream, is still work the reviewer did (batch round 30,
				// N806); one also seen started is counted once by its call.
				call(item, itemType)
				switch itemType {
				case "mcp_tool_call":
					out = append(out, DelegationEvent{Kind: DelegationEventToolOutput, Tool: "mcp:" + str(item["server"]) + "/" + str(item["tool"]), Call: callID(item["id"]), tail: true})
				case "command_execution":
					out = append(out, DelegationEvent{Kind: DelegationEventToolOutput, Tool: "shell", ExitCode: exitCodeOf(item["exit_code"]), Text: field(item["aggregated_output"]), tail: true, Call: callID(item["id"])})
				}
			}
		case "turn.failed":
			errObj, _ := e["error"].(map[string]any)
			out = append(out, limitOrError(field(errObj["message"]), ""))
		case "error":
			out = append(out, limitOrError(field(e["message"]), ""))
		}
	})
	return out
}

func claudeEvents(transcript []byte, field func(any) string) []DelegationEvent {
	return claudeEventsWith(transcript, field, map[string]string{})
}

// claudeEventsWith keeps tools (tool_use id -> normalized tool name) across
// calls, so a stream read line by line names a tool's output as the whole
// stream does.
func claudeEventsWith(transcript []byte, field func(any) string, tools map[string]string) []DelegationEvent {
	var out []DelegationEvent
	jsonLines(transcript, func(e map[string]any) {
		switch str(e["type"]) {
		case "system":
			if str(e["subtype"]) == "init" {
				out = append(out, DelegationEvent{Kind: DelegationEventTurn})
			}
		case "assistant", "user":
			message, _ := e["message"].(map[string]any)
			content, _ := message["content"].([]any)
			for _, c := range content {
				part, _ := c.(map[string]any)
				switch str(part["type"]) {
				case "text":
					// Only the reviewer's text is an answer: a user block is
					// the prompt replayed (batch round 30, N72).
					if str(e["type"]) != "assistant" {
						continue
					}
					if text := strings.TrimSpace(field(part["text"])); text != "" {
						out = append(out, DelegationEvent{Kind: DelegationEventMessage, Text: text})
					}
				case "tool_use", "server_tool_use", "mcp_tool_use":
					// Server and MCP tool calls are calls too: a run that used
					// only them engaged (batch round 33, Tools11 and N103).
					input, _ := part["input"].(map[string]any)
					tool, text := field(part["name"]), field(input["command"])
					if tool == "Bash" {
						tool = "shell"
					}
					if text == "" {
						text = field(input["file_path"])
					}
					if text == "" {
						text = field(part["name"])
					}
					tools[str(part["id"])] = tool
					out = append(out, DelegationEvent{Kind: DelegationEventToolCall, Tool: tool, Text: text, Call: callID(part["id"])})
				case "tool_result":
					code := 0
					if b, _ := part["is_error"].(bool); b {
						code = 1
					}
					out = append(out, DelegationEvent{Kind: DelegationEventToolOutput, Tool: tools[str(part["tool_use_id"])], ExitCode: &code, Text: toolResultText(part["content"], field), tail: true, Call: callID(part["tool_use_id"])})
				}
			}
		case "rate_limit_event":
			info, _ := e["rate_limit_info"].(map[string]any)
			if str(info["status"]) == "rejected" {
				out = append(out, DelegationEvent{Kind: DelegationEventUsageLimit, Text: "usage limit reached", ResetAt: unixInstant(info["resetsAt"]), structured: true})
			}
		case "result":
			if b, _ := e["is_error"].(bool); b {
				out = append(out, limitOrError(field(e["result"]), ""))
			}
		}
	})
	return out
}

// limitOrError classifies a vendor's failure text: both vendors word a usage
// limit with these phrases (recorded streams, 2026-10).
func limitOrError(text, reset string) DelegationEvent {
	lower := strings.ToLower(text)
	for _, phrase := range []string{"usage limit", "hit your limit", "session limit", "weekly limit", "rate limit"} {
		if strings.Contains(lower, phrase) {
			// Codex says when, in the machine's local time ("try again at
			// 12:06 PM"): that instant becomes the reset, so a wait can be
			// scheduled for it.
			if reset == "" {
				if at, ok := retryAtFromText(text, engineEffects().Now()); ok {
					reset = at.UTC().Format(time.RFC3339Nano)
				}
			}
			return DelegationEvent{Kind: DelegationEventUsageLimit, Text: text, ResetAt: reset}
		}
	}
	return DelegationEvent{Kind: DelegationEventError, Text: text}
}

func toolResultText(content any, field func(any) string) string {
	switch v := content.(type) {
	case string:
		return field(v)
	case []any:
		parts := []string{}
		for _, c := range v {
			if m, ok := c.(map[string]any); ok {
				parts = append(parts, field(m["text"]))
			}
		}
		return strings.Join(parts, "\n")
	}
	return ""
}

func unwrapShell(command string) string {
	for _, prefix := range []string{"/usr/bin/bash -lc ", "/usr/bin/zsh -lc ", "/usr/bin/sh -lc ", "/bin/bash -lc ", "bash -lc "} {
		if strings.HasPrefix(command, prefix) {
			rest := strings.TrimPrefix(command, prefix)
			if unquoted, err := strconv.Unquote(rest); err == nil {
				return unquoted
			}
			if len(rest) > 1 && rest[0] == '\'' && rest[len(rest)-1] == '\'' {
				return rest[1 : len(rest)-1]
			}
			return rest
		}
	}
	return command
}

// unixInstant reads a Unix time in seconds as an RFC 3339 instant. A value
// outside the years RFC 3339 spells (0001 to 9999), or not a finite positive
// number, is dropped: it must not break the interruption it came with (batch
// round 24 of pose-claude-usage-limit-interrupts-the-run, N9-Range).
func unixInstant(v any) string {
	f, ok := v.(float64)
	// 253402300799 is 9999-12-31T23:59:59Z.
	if !ok || !(f > 0) || f > 253402300799 {
		return ""
	}
	return time.Unix(int64(f), 0).UTC().Format(time.RFC3339Nano)
}

// callID keeps a call identifier only when it looks like one, a short token;
// finishDelegationEvents replaces it before anything is written.
func callID(v any) string {
	id := str(v)
	if len(id) == 0 || len(id) > 128 || strings.ContainsAny(id, " \t\r\n") {
		return ""
	}
	return id
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

// exitCodeOf is the exit status a stream recorded, or nil when it recorded
// none: an absent status is not a success.
func exitCodeOf(v any) *int {
	f, ok := v.(float64)
	if !ok {
		return nil
	}
	code := int(f)
	return &code
}

func boundEventText(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= delegationEventTextBytes {
		return s
	}
	cut := delegationEventTextBytes
	for cut > 0 && !utf8RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + " …"
}

func boundEventTail(s string) string {
	s = strings.TrimRight(s, "\n")
	if len(s) <= delegationEventTextBytes {
		return s
	}
	start := len(s) - delegationEventTextBytes
	for start < len(s) && !utf8RuneStart(s[start]) {
		start++
	}
	return "… " + s[start:]
}

func utf8RuneStart(b byte) bool { return b&0xC0 != 0x80 }

func delegationEventsPath(runID string) string {
	return filepath.ToSlash(filepath.Join(reviewRunsDir, runID+".events.ndjson"))
}

// ReadDelegationEvents reads the normalized events of run, verified against
// the digest its record binds.
func (s DelegationActivity) ReadDelegationEvents(run ReviewRun) ([]DelegationEvent, error) {
	if run.EventsDigest == "" {
		return nil, nil
	}
	path := InstancePath(s.Root, reviewRunPlaceOf(run).Events)
	if run.eventsDir != "" {
		path = filepath.Join(run.eventsDir, run.RunID+".events.ndjson")
	}
	raw, err := readBoundedRegular(path, delegationEventsMaxBytes)
	if err != nil {
		return nil, err
	}
	if digestBytes(raw) != run.EventsDigest {
		return nil, fmt.Errorf("pose: the events of run %s are not the ones its record binds", run.RunID)
	}
	events := []DelegationEvent{}
	for _, line := range bytes.Split(bytes.TrimRight(raw, "\n"), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var e DelegationEvent
		if err := json.Unmarshal(line, &e); err != nil || e.Version != DelegationEventSchemaVersion {
			return nil, fmt.Errorf("pose: run %s has an event this engine does not read", run.RunID)
		}
		events = append(events, e)
	}
	return events, nil
}

func publishDelegationEvents(dir, runID string, events []byte) error {
	return publishDelegationEventsAt(filepath.Join(dir, runID+".events.ndjson"), events)
}

// publishDelegationEventsAt publishes the normalized events at file.
func publishDelegationEventsAt(file string, events []byte) error {
	if len(events) > delegationEventsMaxBytes {
		return fmt.Errorf("normalized events exceed %d-byte bound; nothing published", delegationEventsMaxBytes)
	}
	return PublishFile(file, events, 0600, PublishAuthoritative, PublishExpectation{Mode: ExpectAbsent})
}

// DelegationStreamFinal is the final message an agent's stream carries, for
// an agent that writes no output file: Claude's successful result, or Codex's
// last agent message. A plain stream carries none.
func DelegationStreamFinal(format string, transcript []byte) string {
	final := ""
	switch format {
	case DelegationEventsClaudeStreamJSON:
		jsonLines(transcript, func(e map[string]any) {
			if str(e["type"]) == "result" {
				if failed, _ := e["is_error"].(bool); !failed {
					final = str(e["result"])
				}
			}
		})
	case DelegationEventsCodexJSONL:
		jsonLines(transcript, func(e map[string]any) {
			item, _ := e["item"].(map[string]any)
			kind := str(item["type"])
			switch {
			case str(e["type"]) == "item.completed" && kind == "agent_message":
				final = str(item["text"])
			// An update carrying tool work counts too: the normalizer reads
			// item.updated as a tool call (batch round 32, N93). Only tool
			// work does: a todo_list or an error item is quiet, as the
			// normalizer classifies it, and leaves the answer standing
			// (batch round 33, N101).
			case codexToolItems[kind] && (str(e["type"]) == "item.started" || str(e["type"]) == "item.completed" || str(e["type"]) == "item.updated"):
				// A message the session went on working after is progress,
				// not its final answer (batch round 25, resumes N3).
				final = ""
			}
		})
	}
	return final
}

// redactedDelegationEvents normalizes the raw stream and redacts every field
// with the run's credentials and session after JSON decoding.
func redactedDelegationEvents(format string, raw []byte, final string, secrets []string, session string) ([]byte, error) {
	events, err := normalizeDelegationEvents(format, raw, final, func(v string) (string, error) {
		// A replacement is at most 17 bytes for a value of one or more, so this
		// budget never refuses a field the stream budget already admitted.
		red, err := redactReviewCapture([]byte(v), secrets, session, 17*int64(len(v))+1)
		return string(red), err
	})
	if err != nil {
		return nil, err
	}
	// A structured stream with an event that does not decode is recorded
	// as incomplete: the published events then never read as a run that
	// called no tool (batch round 27, N501).
	// One that holds no structured event at all, as an adapter that
	// printed plain text, is incomplete too: its final is the transcript's
	// tail, no proof of a run without tools (batch round 33, Claude11).
	// The event must be one the configured format decodes: a Claude event
	// in a Codex stream is valid JSON the Codex normalizer drops (batch
	// round 34, retries Format12).
	if format != "" && format != DelegationEventsPlain && (!delegationStreamDecodes(raw) || !delegationStreamHasEventOf(format, raw)) {
		seq := 1
		if n := len(events); n > 0 {
			seq = events[n-1].Seq + 1
		}
		events = append(events, DelegationEvent{Version: DelegationEventSchemaVersion, Seq: seq, Kind: DelegationEventError, Text: DelegationEventsIncomplete})
	}
	return EncodeDelegationEvents(events), nil
}

// DelegationEventsIncomplete is the text of the error event recorded when a
// structured stream held an event that could not be read.
const DelegationEventsIncomplete = "an event of the stream could not be read; the events are incomplete"

// A vendor can repeat a typed init for the same session. Canonicalize only
// those records for identity recognition; raw provenance and redaction still
// use the original bytes. Generic regex captures remain strict, including the
// legacy broad session_id pattern that also matches result events.
func canonicalDelegationSessionChannel(format, pattern, channel string) (string, error) {
	if format != DelegationEventsClaudeStreamJSON || pattern == "" {
		return channel, nil
	}
	_, originalErr := captureReviewValue(pattern, channel)
	if originalErr != nil && originalErr.Error() != "ambiguous adapter capture" {
		return "", originalErr
	}
	var out strings.Builder
	identity := ""
	matched := false
	for _, chunk := range strings.SplitAfter(channel, "\n") {
		line := strings.TrimSuffix(chunk, "\n")
		var event struct {
			Type    string `json:"type"`
			Subtype string `json:"subtype"`
			Session string `json:"session_id"`
		}
		if json.Unmarshal([]byte(line), &event) == nil && event.Type == "system" && event.Subtype == "init" && event.Session != "" {
			if len(event.Session) > 2048 || strings.ContainsAny(event.Session, "\x00\r\n") {
				return "", fmt.Errorf("adapter capture is not a bounded reference")
			}
			if identity != "" && identity != event.Session {
				return "", fmt.Errorf("conflicting adapter capture channels")
			}
			identity = event.Session
			value, err := captureReviewValue(pattern, line)
			if err != nil {
				return "", err
			}
			if originalErr != nil && value == event.Session {
				if matched {
					continue
				}
				matched = true
			}
		}
		out.WriteString(chunk)
	}
	return out.String(), nil
}

var retryAtPattern = regexp.MustCompile(`(?i)try again at ((?:[A-Z][a-z]{2,8} \d{1,2}(?:st|nd|rd|th)?, \d{4},? )?\d{1,2}:\d{2}\s*[AP]M)(?:[^A-Za-z0-9]|$)`)

var retryAtZoneSuffix = regexp.MustCompile(`^\s*(?:[+-]\d{1,2}(?::?\d{2})?|Z\b|(?i:UTC|GMT)|[A-Z]{2,4}T\b)`)

// retryAtFromText reads a vendor's "try again at <time>" in local time: a
// bare clock time is its next occurrence after now; a dated one is that
// instant. False when the text gives none, or an instant already past.
//
// The whole token is a time: "12:06 PMish" is none, hour 0 and minutes
// past 59 are refused, and the meridiem is read in any case. A local time
// that does not exist (spring forward) is never moved to another hour: a
// dated one is refused, a bare one is next taken the following day; a local
// time that occurs twice (fall back) is the first occurrence after now
// (batch round 14, N3, N4).
func retryAtFromText(text string, now time.Time) (time.Time, bool) {
	idx := retryAtPattern.FindStringSubmatchIndex(text)
	if idx == nil {
		return time.Time{}, false
	}
	m := []string{text[idx[0]:idx[1]], text[idx[2]:idx[3]]}
	// A clock followed by an offset or a zone is not a local time: it is
	// refused rather than read in the host's zone (batch round 15,
	// codex-limit-reset N8).
	if retryAtZoneSuffix.MatchString(text[idx[3]:]) {
		return time.Time{}, false
	}
	value := strings.ToUpper(strings.Join(strings.Fields(m[1]), " "))
	value = strings.Replace(value, "AM", " AM", 1)
	value = strings.Replace(value, "PM", " PM", 1)
	value = strings.Join(strings.Fields(value), " ")
	for _, suffix := range []string{"ST,", "ND,", "RD,", "TH,"} {
		value = strings.Replace(value, suffix, ",", 1)
	}
	value = strings.Replace(value, ", ", " ", -1)
	loc := now.Location()
	for _, layout := range []string{"Jan 2 2006 3:04 PM", "January 2 2006 3:04 PM"} {
		wall, err := time.Parse(layout, retryAtMonthCase(value))
		if err != nil {
			continue
		}
		if !retryAtClockValid(value) {
			return time.Time{}, false
		}
		for _, at := range localOccurrences(wall.Year(), wall.Month(), wall.Day(), wall.Hour(), wall.Minute(), loc) {
			if at.After(now) {
				return at, true
			}
		}
		return time.Time{}, false
	}
	clock, err := time.Parse("3:04 PM", value)
	if err != nil || !retryAtClockValid(value) {
		return time.Time{}, false
	}
	for day := 0; day < 3; day++ {
		d := now.AddDate(0, 0, day)
		for _, at := range localOccurrences(d.Year(), d.Month(), d.Day(), clock.Hour(), clock.Minute(), loc) {
			if at.After(now) {
				return at, true
			}
		}
	}
	return time.Time{}, false
}

// retryAtMonthCase writes a month name as the layouts spell it ("Jan",
// "January") after the value was upper-cased for its meridiem.
func retryAtMonthCase(value string) string {
	fields := strings.Fields(value)
	if len(fields) > 0 && len(fields[0]) > 1 && fields[0][0] >= 'A' && fields[0][0] <= 'Z' && !strings.ContainsAny(fields[0], "0123456789:") {
		fields[0] = fields[0][:1] + strings.ToLower(fields[0][1:])
	}
	return strings.Join(fields, " ")
}

// retryAtClockValid refuses hour 0, which Go's 12-hour parser accepts.
func retryAtClockValid(value string) bool {
	fields := strings.Fields(value)
	for _, f := range fields {
		if i := strings.IndexByte(f, ':'); i > 0 {
			hour := strings.TrimLeft(f[:i], "0")
			return hour != ""
		}
	}
	return false
}

// localOccurrences is every instant whose wall clock in loc is the given
// date, hour and minute, earliest first: none where the clock skips it,
// two where it repeats.
func localOccurrences(year int, month time.Month, day, hour, minute int, loc *time.Location) []time.Time {
	at := time.Date(year, month, day, hour, minute, 0, 0, loc)
	same := func(t time.Time) bool {
		y, mo, d := t.Date()
		return y == year && mo == month && d == day && t.Hour() == hour && t.Minute() == minute
	}
	if !same(at) {
		return nil
	}
	out := []time.Time{}
	for _, shift := range []time.Duration{-3 * time.Hour, -2 * time.Hour, -time.Hour, -30 * time.Minute, 0, 30 * time.Minute, time.Hour, 2 * time.Hour, 3 * time.Hour} {
		if c := at.Add(shift); same(c) {
			dup := false
			for _, o := range out {
				dup = dup || o.Equal(c)
			}
			if !dup {
				out = append(out, c)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out
}
