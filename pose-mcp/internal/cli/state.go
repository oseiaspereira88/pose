package cli

// `pose state` (spec pose-project-state-artifact): the native project-state
// artifact writer. Derived sections are computed here, in the CLI/Harness
// write layer (ADR-003) — never in internal/pose, which only reads and
// validates the persisted artifact. Every derived provider reuses the same
// subsystem APIs the equivalent commands already expose (ListSpecs,
// ListRoadmaps, ListKnowledge, LoadCapabilityAssessment, ListReports,
// collectFollowups) instead of re-parsing artifacts on its own.

import (
	"github.com/harne8/pose-mcp/internal/core"

	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/harne8/pose-mcp/internal/cli/cliout"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/harne8/pose-mcp/internal/pose"
)

// stateSectionOrder is the fixed v1 section list (R2/R3): curated first,
// then derived, in a stable, documented order.
var stateSectionOrder = []struct {
	name    string
	curated bool
}{
	{"Resumo executivo", true},
	{"Direção atual", true},
	{"Specs & Roadmaps", false},
	{"Follow-ups", false},
	{"Capabilities", false},
	{"Decisões & Conhecimento", false},
	{"Validação & Evidência", false},
	{"Arquitetura", false},
	{"Docs", false},
}

const (
	curatedExecSummaryPlaceholder = "<!-- Preencha um resumo executivo de 2-4 frases: o que este projeto é e onde está agora. -->"
	curatedDirectionPlaceholder   = "<!-- Preencha as prioridades vigentes: o que está em foco agora e o que vem a seguir. -->"
)

type stateHistorySection struct {
	Hash string `json:"hash"`
	Body string `json:"body"`
}

type stateHistoryEntry struct {
	GeneratedAt    string                         `json:"generated_at"`
	BaselineCommit string                         `json:"baseline_commit"`
	Sections       map[string]stateHistorySection `json:"sections"`
}

func cmdState(root string, args []string, stdout, stderr io.Writer) int {
	for _, arg := range args {
		if arg == "--governance" {
			return cmdStateGovernance(root, args, stdout, stderr)
		}
		if arg == "--attention" {
			return cmdStateAttention(root, args, stdout, stderr)
		}
	}
	if len(args) == 0 || strings.HasPrefix(args[0], "--") {
		rest, flags, flagErr := splitOutputFlags(args)
		if flagErr != "" || len(rest) > 0 {
			return usageError(stderr, "Usage: pose state [--json] [--quiet] [--color auto|always|never] | pose state --governance [--scope <ref>] [--json] | pose state --attention [--scope <ref>] [--actor <id|role>] [--phase <p>] [--kind <c>] [--json] | pose state [init|refresh [--if-stale]|diff]")
		}
		return cmdStateValidateWith(root, flags, stdout, stderr)
	}
	switch args[0] {
	case "init":
		return cmdStateInit(root, stdout, stderr)
	case "refresh":
		return cmdStateRefresh(root, args[1:], stdout, stderr)
	case "diff":
		return cmdStateDiff(root, stdout, stderr)
	default:
		return usageError(stderr, "Usage: pose state [init|refresh [--if-stale]|diff]")
	}
}

func cmdStateInit(root string, stdout, stderr io.Writer) int {
	store := pose.Store{Root: root}
	if store.HasProjectState() {
		fmt.Fprintf(stderr, "Error: project state already exists: %s\n", pose.StatePath(store.Root))
		return 1
	}
	if _, err := runRefresh(root, refreshOptions{Trigger: "manual"}, false); errors.Is(err, pose.ErrPublishUnsynced) {
		render(stdout, stderr).Field("state.unsynced", err.Error())
	} else if err != nil {
		var partial *stateRefreshPartialError
		if errors.As(err, &partial) {
			render(stdout, stderr).Field("state.published", pose.StatePath(store.Root))
		}
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Project state initialized: %s\n", pose.StatePath(store.Root))
	return 0
}

// cmdStateRefresh is the manual/CI entry point (R7): full refresh of every
// derived section. --if-stale skips the work entirely when the artifact is
// not yet stale — the cheap check a CI job wants to run every build without
// paying refresh cost on every single one.
func cmdStateRefresh(root string, args []string, stdout, stderr io.Writer) int {
	ifStale := false
	for _, a := range args {
		switch a {
		case "--if-stale":
			ifStale = true
		default:
			return usageError(stderr, "Usage: pose state refresh [--if-stale]")
		}
	}
	store := pose.Store{Root: root}
	if !store.HasProjectState() {
		fmt.Fprintf(stderr, "Error: project state not found: %s (run `pose state init` first)\n", pose.StatePath(store.Root))
		return 1
	}
	if ifStale {
		state, err := store.ProjectState(context.Background(), "")
		if err == nil && !state.Staleness.Stale {
			fmt.Fprintln(stdout, "Project state is not stale; --if-stale skipped the refresh. Result: SUCCESS")
			return 0
		}
	}
	if _, err := runRefresh(root, refreshOptions{Trigger: "manual"}, true); errors.Is(err, pose.ErrPublishUnsynced) {
		render(stdout, stderr).Field("state.unsynced", err.Error())
	} else if err != nil {
		var partial *stateRefreshPartialError
		if errors.As(err, &partial) {
			render(stdout, stderr).Field("state.published", pose.StatePath(store.Root))
		}
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Project state refreshed: %s\n", pose.StatePath(store.Root))
	return 0
}

func cmdStateValidate(root string, stdout, stderr io.Writer) int {
	return cmdStateValidateWith(root, outputFlags{Color: cliout.ColorAuto}, stdout, stderr)
}

func cmdStateValidateWith(root string, flags outputFlags, stdout, stderr io.Writer) int {
	gate := newGateOutput("state", flags, stdout, stderr)
	gate.root = root
	defer gate.Close()
	store := pose.Store{Root: root}
	if !store.HasProjectState() {
		fmt.Fprintln(gate.result, "Project state not initialized (run `pose state init`). Additive: this is a valid state.")
		gate.RecordNote("initialized", "false")
		gate.r.RecordVerdict(cliout.Verdict{State: cliout.StatePass, Text: "project state not initialized; additive, valid"})
		return 0
	}
	state, err := store.ProjectState(context.Background(), "")
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		if flags.JSON {
			gate.r.Finding(cliout.Finding{State: cliout.StateError, Code: "unreadable", Message: err.Error()})
		}
		gate.r.RecordVerdict(cliout.Verdict{State: cliout.StateFail, Text: err.Error()})
		return 1
	}
	brokenPointers := store.ValidatePointers(state)

	// The descriptive header is prose; the machine document carries the same
	// facts as fields.
	fmt.Fprintf(gate.result, "Project state: %s\n", state.Path)
	fmt.Fprintf(gate.result, "policy at generation: %s (current policy: %s)\n",
		pose.FormatStalenessPolicy(state.StalenessPolicyAtGeneration), pose.FormatStalenessPolicy(store.LoadStatePolicy()))
	fmt.Fprintf(gate.result, "generated_at=%s baseline_commit=%s\n", state.GeneratedAt, state.BaselineCommit)
	fmt.Fprintf(gate.result, "staleness: stale=%v age_days=%d/%d commits_since=%d/%d reason=%s\n",
		state.Staleness.Stale, state.Staleness.AgeDays, state.Staleness.MaxAgeDays,
		state.Staleness.CommitsSince, state.Staleness.MaxCommits, valueOrDash(state.Staleness.Reason))
	gate.RecordNote("path", state.Path)
	gate.RecordNote("generated_at", state.GeneratedAt)
	gate.RecordNote("baseline_commit", state.BaselineCommit)
	gate.RecordNote("stale", strconv.FormatBool(state.Staleness.Stale))
	gate.r.RecordCount("age_days", state.Staleness.AgeDays)
	gate.r.RecordCount("commits_since", state.Staleness.CommitsSince)

	tampered := 0
	for _, sec := range state.Sections {
		if sec.Tampered {
			tampered++
			gate.r.Finding(cliout.Finding{State: cliout.StateError, Code: "tampered", Path: sec.Name, Message: fmt.Sprintf("section %q was hand-edited since the last refresh", sec.Name)})
		}
	}
	for _, issue := range brokenPointers {
		gate.r.Finding(cliout.Finding{State: cliout.StateError, Code: "broken-pointer", Message: issue})
	}
	if last, ok := lastStateRefresh(root); ok && last.Result == "partial" {
		gate.r.Finding(cliout.Finding{State: cliout.StateWarning, Code: "history-not-appended", Message: "the last refresh published the state but not its history entry: " + last.Error, Remediation: "run `pose state refresh`"})
	}
	if open, ok := unresolvedDurability(root); ok {
		gate.r.Finding(cliout.Finding{State: cliout.StateWarning, Code: "durability-unconfirmed", Message: "the last publication of the state left its durability unconfirmed: " + open.Error})
	}
	if kind, unfinished, detail := refreshPendingMeaning(state.RefreshPending); unfinished {
		gate.r.Finding(cliout.Finding{State: cliout.StateWarning, Code: "refresh-effect-unfinished", Message: fmt.Sprintf("the %s refresh published the state; %s", kind, detail)})
	} else if state.RefreshPending != "" {
		gate.r.Finding(cliout.Finding{State: cliout.StateWarning, Code: "refresh-pending", Message: fmt.Sprintf("a %q-triggered refresh failed and has not been retried yet", state.RefreshPending), Remediation: "run `pose state refresh`"})
	}

	if tampered > 0 || len(brokenPointers) > 0 {
		gate.Verdict(cliout.StateFail, "Result: FAILURE", fmt.Sprintf("%d tampered section(s), %d broken pointer(s)", tampered, len(brokenPointers)))
		return 1
	}
	if state.Staleness.Stale {
		gate.VerdictWord(cliout.StateWarning, "STALE", "Result: STALE (not a failure — run `pose state refresh`)", "stale; run `pose state refresh`")
		return 0
	}
	gate.Verdict(cliout.StatePass, "Result: SUCCESS", "")
	return 0
}

func cmdStateDiff(root string, stdout, stderr io.Writer) int {
	store := pose.Store{Root: root}
	entries, err := readStateHistory(pose.StateHistoryPath(store.Root))
	if err != nil {
		fmt.Fprintf(stderr, "Error: reading state history: %v\n", err)
		return 1
	}
	if len(entries) < 2 {
		fmt.Fprintln(stdout, "Not enough history yet (need at least 2 `pose state refresh` runs). Result: SUCCESS")
		return 0
	}
	from, to := entries[len(entries)-2], entries[len(entries)-1]
	fmt.Fprintf(stdout, "Project state diff: %s -> %s\n", from.GeneratedAt, to.GeneratedAt)
	names := make([]string, 0, len(to.Sections))
	for name := range to.Sections {
		names = append(names, name)
	}
	sort.Strings(names)
	changed := 0
	for _, name := range names {
		before, after := from.Sections[name], to.Sections[name]
		if before.Hash == after.Hash {
			continue
		}
		changed++
		fmt.Fprintf(stdout, "\n## %s\n", name)
		for _, line := range lineDiff(before.Body, after.Body) {
			fmt.Fprintln(stdout, line)
		}
	}
	if changed == 0 {
		fmt.Fprintln(stdout, "No section changed between the last two refreshes.")
	}
	fmt.Fprintln(stdout, "Result: SUCCESS")
	return 0
}

// lineDiff is a deliberately simple set-based line diff — the spec asks for
// "diff de contagens e apontadores por seção", not a general-purpose LCS
// diff algorithm.
func lineDiff(before, after string) []string {
	beforeLines := splitNonEmptyLines(before)
	afterLines := splitNonEmptyLines(after)
	beforeSet := map[string]bool{}
	for _, l := range beforeLines {
		beforeSet[l] = true
	}
	afterSet := map[string]bool{}
	for _, l := range afterLines {
		afterSet[l] = true
	}
	var out []string
	for _, l := range beforeLines {
		if !afterSet[l] {
			out = append(out, "- "+l)
		}
	}
	for _, l := range afterLines {
		if !beforeSet[l] {
			out = append(out, "+ "+l)
		}
	}
	return out
}

func splitNonEmptyLines(text string) []string {
	var out []string
	for _, l := range strings.Split(text, "\n") {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}

func appendStateHistory(path string, entry stateHistoryEntry) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	line, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	// An append that was cut short leaves a last line with no terminator.
	// The new entry starts on its own line, so it is never glued to those
	// bytes; the torn bytes stay as they were, an unreadable line the reader
	// skips, and no entry is made up for them (spec
	// pose-writer-coordination-and-atomic-publication R7).
	if info, err := f.Stat(); err == nil && info.Size() > 0 {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, info.Size()-1); err != nil {
			return err
		}
		if last[0] != '\n' {
			line = append([]byte{'\n'}, line...)
		}
	}
	_, err = f.Write(append(line, '\n'))
	return err
}

func readStateHistory(path string) ([]stateHistoryEntry, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []stateHistoryEntry
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var entry stateHistoryEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue // one unparseable line must not break the whole history
		}
		out = append(out, entry)
	}
	return out, nil
}

// gitHeadCommit resolves HEAD; "0000000" when git is unavailable, matching
// assessBaselineCommit's convention (internal/cli/assess.go) — a
// syntactically valid placeholder so the artifact still parses, never a
// real ref, so staleness-by-commit degrades to "unknown" at read time.
func gitHeadCommit(root string) string {
	out, err := core.SystemProcesses().Output(pose.RawHistoryGit(root, "rev-parse", "HEAD"))
	if err != nil {
		return "0000000"
	}
	commit := strings.TrimSpace(string(out))
	if commit == "" {
		return "0000000"
	}
	return commit
}

func valueOrDash(v string) string {
	if v == "" {
		return "-"
	}
	return v
}

// lastStateRefresh is the last refresh-log entry of the state-refresh
// consumer.
// unresolvedDurability finds the unsynced refresh no publication has answered: a replay that
// skipped published nothing, so it neither confirms it nor hides it.
func unresolvedDurability(root string) (refreshLogEntry, bool) {
	entries, err := readRefreshLog(stateRefreshLogPath(root))
	if err != nil {
		return refreshLogEntry{}, false
	}
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if e.Consumer != "state-refresh" {
			continue
		}
		switch e.Result {
		case "unsynced":
			return e, true
		case "ok":
			return e, false
		case "partial":
			// Older partial records predate the structured durability field.
			return e, e.DurabilityUnconfirmed || strings.Contains(e.Error, pose.ErrPublishUnsynced.Error())
		}
	}
	return refreshLogEntry{}, false
}

// refreshPendingMeaning reads a refresh_pending marker. A plain marker is the kind of a refresh
// that failed; one that says published is the kind of a refresh that took effect and left
// something to finish (see stateRefreshConsumer).
func refreshPendingMeaning(marker string) (kind string, unfinished bool, detail string) {
	kind, detail, unfinished = strings.Cut(marker, " published, ")
	return kind, unfinished, detail
}

func lastStateRefresh(root string) (refreshLogEntry, bool) {
	entries, err := readRefreshLog(stateRefreshLogPath(root))
	if err != nil {
		return refreshLogEntry{}, false
	}
	for i := len(entries) - 1; i >= 0; i-- {
		if entries[i].Consumer == "state-refresh" {
			return entries[i], true
		}
	}
	return refreshLogEntry{}, false
}
