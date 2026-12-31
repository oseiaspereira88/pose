package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/harne8/pose-mcp/internal/core"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// cmdAction is `pose action` (specs pose-action-requests and
// pose-action-request-resolution): open, read and resolve material requests
// to an actor. Writes are preview by default and need --apply.
func cmdAction(root string, args []string, stdout, stderr io.Writer) int {
	const usage = "Usage: pose action <triage|open|list|show|statement|resolve|cancel|waive|invalidate|fulfil> ..."
	if len(args) == 0 {
		return usageError(stderr, usage)
	}
	switch args[0] {
	case "triage":
		if len(args) < 4 {
			return usageError(stderr, usage)
		}
		apply := false
		for _, flag := range args[4:] {
			switch flag {
			case "--apply":
				apply = true
			case "--json":
			default:
				return usageError(stderr, usage)
			}
		}
		result, err := posemodel.TriageFor(posemodel.Store{Root: root}).TriageAction(args[1], args[2], args[3], apply, core.SystemClock().Now())
		if err != nil {
			writeContractLine(stderr, err.Error())
			return 1
		}
		returnCode := json.NewEncoder(stdout).Encode(result)
		if returnCode != nil {
			return 1
		}
		return 0
	case "open":
		return cmdActionOpen(root, args[1:], stdout, stderr)
	case "list":
		return cmdActionList(root, args[1:], stdout, stderr)
	case "show":
		return cmdActionShow(root, args[1:], stdout, stderr)
	case "statement":
		return cmdActionStatement(root, args[1:], stdout, stderr)
	case "resolve", "cancel", "waive", "invalidate":
		return cmdActionResolve(root, args[0], args[1:], stdout, stderr)
	case "fulfil":
		return cmdActionFulfil(root, args[1:], stdout, stderr)
	default:
		return usageError(stderr, usage)
	}
}

func cmdActionOpen(root string, args []string, stdout, stderr io.Writer) int {
	const usage = "Usage: pose action open --origin <spec:slug|milestone:r/id|roadmap:slug> --kind <decision|approval|input|external-operation|acceptance> --question <text> " +
		"--requested-by <principal> [--execution <id>] [--recipient <principal> | --recipient-role <role>] [--option <id>=<consequence>]... [--recommend <id>] " +
		"--target <kind:ID|self|xref:...>... --effect <phase>:<block|advisory>... [--effect-json <object>]... [--context <text>] [--subject <kind:ID|path:file>] [--supersedes <act-id>] [--authority <project-relative json>] [--requested-at <RFC3339 from preview>] [--apply] [--json]"
	var r posemodel.ActionRequest
	var authority *posemodel.ActionResolution
	apply, jsonOutput := false, false
	for i := 0; i < len(args); i++ {
		flag := args[i]
		switch flag {
		case "--apply":
			apply = true
			continue
		case "--json":
			jsonOutput = true
			continue
		}
		if i+1 >= len(args) {
			return usageError(stderr, usage)
		}
		i++
		value := args[i]
		switch flag {
		case "--authority":
			if err := posemodel.ValidateArtifactPath(root, value, false); err != nil {
				return usageError(stderr, err.Error())
			}
			raw, err := os.ReadFile(filepath.Join(root, value))
			if err != nil {
				return usageError(stderr, err.Error())
			}
			authority = &posemodel.ActionResolution{}
			if err := json.Unmarshal(raw, authority); err != nil {
				return usageError(stderr, err.Error())
			}
			authority.Channel = "cli"
		case "--origin":
			r.Origin = value
		case "--kind":
			r.Kind = value
		case "--question":
			r.Question = value
		case "--context":
			r.Context = value
		case "--requested-by":
			r.RequestedBy.Principal = value
		case "--execution":
			r.RequestedBy.Execution = value
		case "--recipient":
			r.Recipient.Principal = value
		case "--recipient-role":
			r.Recipient.Role = value
		case "--option":
			id, consequence, ok := strings.Cut(value, "=")
			if !ok {
				return usageError(stderr, "--option takes <id>=<consequence>")
			}
			r.Options = append(r.Options, posemodel.ActionOption{ID: strings.TrimSpace(id), Consequence: strings.TrimSpace(consequence)})
		case "--recommend":
			r.Recommend = value
		case "--target":
			target, err := posemodel.ParseActionTarget(value)
			if err != nil {
				return usageError(stderr, "invalid --target "+value)
			}
			r.Targets = append(r.Targets, target)
		case "--effect", "--effect-json":
			raw := json.RawMessage(value)
			if flag == "--effect" {
				raw, _ = json.Marshal(value)
			}
			effect, err := posemodel.ParseActionEffect(raw)
			if err != nil {
				return usageError(stderr, "invalid effect: "+err.Error())
			}
			r.Effects = append(r.Effects, effect)
		case "--subject":
			if path, ok := strings.CutPrefix(value, "path:"); ok {
				r.Subject = &posemodel.ActionSubject{Path: path}
			} else {
				node, err := posemodel.ParseActionTarget(value)
				if err != nil {
					return usageError(stderr, "invalid --subject "+value)
				}
				r.Subject = &posemodel.ActionSubject{Node: node}
			}
		case "--requested-at":
			r.RequestedAt = value
		case "--supersedes":
			r.Supersedes = value
		default:
			return usageError(stderr, usage)
		}
	}
	store := posemodel.Store{Root: root}
	out := render(stdout, stderr)
	if !apply {
		preflight, err := posemodel.Actions(store).PreflightActionOpen(r, authority, core.SystemClock().Now())
		prepared := preflight.Request
		if err != nil {
			out.Failure("pose action open: " + err.Error())
			return 1
		}
		if jsonOutput {
			return writeJSON(stdout, struct {
				posemodel.ActionRequest
				Preflight posemodel.ActionOpenPreflight `json:"preflight"`
			}{prepared, preflight})
		}
		out.Field("action.preview", "true")
		out.Field("action.id", prepared.ID)
		out.Field("action.request_digest", prepared.RequestDigest)
		out.Field("action.apply", "false (rerun with --apply to record it)")
		return 0
	}
	view, err := posemodel.ActionWrites(store).OpenActionRequestAuthorized(r, authority, core.SystemClock().Now())
	if err != nil {
		out.Failure("pose action open: " + err.Error())
		return 1
	}
	identityWarning := actionIdentityFallback(posemodel.ObligationsFor(store))
	if jsonOutput {
		if identityWarning != "" {
			// stderr keeps the JSON on stdout parseable.
			render(stderr, stderr).Field("action.limitation", identityWarning)
		}
		return writeJSON(stdout, view)
	}
	renderActionView(out, view)
	if identityWarning != "" {
		out.Field("action.limitation", identityWarning)
	}
	return 0
}

// actionIdentityFallback says when the request was qualified with a project
// id derived from the directory name: the journal keeps that xref, so a clone
// in another directory would record a different project (found by the
// agency-readiness pilot rehearsal).
func actionIdentityFallback(obligations posemodel.ObligationReader) string {
	snapshot := obligations.CurrentObligationSnapshot()
	for _, limitation := range snapshot.Limitations {
		if strings.Contains(limitation, "fell back to the directory name") {
			return "the request is qualified as " + snapshot.Project + ", derived from the directory name; declare it in .pose/project.json so every checkout records the same project"
		}
	}
	return ""
}

func cmdActionList(root string, args []string, stdout, stderr io.Writer) int {
	state, jsonOutput, present, actor := "", false, false, ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--json":
			jsonOutput = true
		case "--present":
			present = true
		case "--actor":
			if i+1 >= len(args) {
				return usageError(stderr, "Usage: pose action list [--state <state>] [--present [--actor <id|role>]] [--json]")
			}
			i++
			actor = args[i]
		case "--state":
			if i+1 >= len(args) {
				return usageError(stderr, "Usage: pose action list [--state <state>] [--json]")
			}
			i++
			state = args[i]
		default:
			return usageError(stderr, "Usage: pose action list [--state <state>] [--json]")
		}
	}
	views, err := posemodel.ActionHistoryFor(posemodel.Store{Root: root}).ListActionRequests()
	if err != nil {
		return actionReadFailure(stdout, stderr, "action.list", "pose action list", jsonOutput, err)
	}
	if present {
		// Grouped for one conversation (spec pose-action-request-presentation):
		// requests that restrict start or execution first; release-only ones
		// can wait. Each keeps its own id, digest and answer.
		presentation := posemodel.PresentActionRequests(views, actor)
		if jsonOutput {
			return writeJSON(stdout, presentation)
		}
		out := render(stdout, stderr)
		out.Field("actions.present", fmt.Sprintf("%d condition(s) needing treatment now, %d that can wait for their phase", presentation.InterruptNow, presentation.CanWait))
		for _, group := range presentation.Groups {
			when := "can wait until " + group.EarliestPhase
			if group.EarliestPhase == posemodel.EffectAdvisory {
				when = "advisory, no phase restricted"
			}
			if group.Interrupt {
				when = "needed before " + group.EarliestPhase
			}
			out.Field("actions.group", group.Origin+" — "+when)
			for _, item := range group.Requests {
				out.Field("  "+item.ID, fmt.Sprintf("%s: %s (restricts %s; state %s, %s)", item.Kind, item.Question, strings.Join(item.Restricts, ","), item.State, item.Satisfaction))
				if item.NextStep != nil {
					out.Field("    next_step", item.NextStep.Kind+": "+item.NextStep.Reason)
				}
				for _, option := range item.Options {
					marker := ""
					if option.ID == item.Recommend {
						marker = " (recommended)"
					}
					out.Field("    option."+option.ID, option.Consequence+marker)
				}
			}
		}
		return 0
	}
	filtered := []posemodel.ActionRequestView{}
	for _, v := range views {
		if state == "" || v.State == state {
			filtered = append(filtered, v)
		}
	}
	if jsonOutput {
		return writeJSON(stdout, filtered)
	}
	out := render(stdout, stderr)
	out.Field("actions.count", strconv.Itoa(len(filtered)))
	for _, v := range filtered {
		out.Field("  "+v.Request.ID, fmt.Sprintf("%s %s satisfaction=%s origin=%s — %s", v.Request.Kind, v.State, v.Satisfaction, v.Request.Origin, v.Request.Question))
	}
	return 0
}

func cmdActionShow(root string, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return usageError(stderr, "Usage: pose action show <act-id> [--json]")
	}
	view, err := posemodel.ActionHistoryFor(posemodel.Store{Root: root}).LoadActionRequest(args[0])
	if err != nil {
		return actionReadFailure(stdout, stderr, "action.show", "pose action show", len(args) > 1 && args[1] == "--json", err)
	}
	if len(args) > 1 && args[1] == "--json" {
		return writeJSON(stdout, view)
	}
	renderActionView(render(stdout, stderr), view)
	return 0
}

// renderActionView shows exactly the content an answer is bound to: the
// question, the options with their consequences, what the request restricts,
// and the digest a resolution must name.
func renderActionView(out interface{ Field(string, string) }, v posemodel.ActionRequestView) {
	r := v.Request
	out.Field("action.id", r.ID)
	out.Field("action.state", fmt.Sprintf("%s satisfaction=%s revision=%d", v.State, v.Satisfaction, v.Revision))
	out.Field("action.kind", r.Kind)
	out.Field("action.origin", r.Origin)
	out.Field("action.question", r.Question)
	if r.Context != "" {
		out.Field("action.context", r.Context)
	}
	for _, option := range r.Options {
		marker := ""
		if option.ID == r.Recommend {
			marker = " (recommended)"
		}
		out.Field("action.option."+option.ID, option.Consequence+marker)
	}
	who := "unassigned"
	switch {
	case r.Recipient.Principal != "":
		who = r.Recipient.Principal
	case r.Recipient.Role != "":
		who = "role:" + r.Recipient.Role
	}
	out.Field("action.recipient", who)
	for _, target := range r.Targets {
		out.Field("action.target", target.String())
	}
	for _, effect := range r.Effects {
		out.Field("action.effect", effect.Phase+"/"+effect.Mode)
		for _, scope := range effect.Scope {
			out.Field("action.effect.scope", scope.String())
		}
	}
	out.Field("action.request_digest", r.RequestDigest)
	if v.NextStep != nil {
		out.Field("action.next_step.kind", v.NextStep.Kind)
		out.Field("action.next_step.reason", v.NextStep.Reason)
	}
	if v.Recovery != nil {
		out.Field("action.recovery.phase", v.Recovery.Phase)
		out.Field("action.recovery.predecessor", v.Recovery.Predecessor)
		out.Field("action.recovery.successor", v.Recovery.Successor)
	}
	if v.State == posemodel.ActionStateAnswered {
		out.Field("action.answer", fmt.Sprintf("%s by %s (%s)", v.Answer, v.AnsweredBy, v.Assurance))
		if v.Presence != nil {
			out.Field("action.presence", v.Presence.State)
			out.Field("action.presence.mechanism", v.Presence.Mechanism)
			out.Field("action.presence.historical_requirement", v.Presence.HistoricalRequirement)
			for _, limitation := range v.Presence.Limitations {
				out.Field("action.presence.limitation", limitation)
			}
		}
		// A signed answer is verified again from the journal alone, so the
		// reader does not have to trust the recorded assurance label.
		for i := len(v.Events) - 1; i >= 0; i-- {
			event := v.Events[i]
			if event.Type != posemodel.ActionEventAnswered || event.SSHSignature == nil {
				continue
			}
			presence := "no presence asserted"
			if event.SSHSignature.UserPresent {
				presence = "presence asserted"
			}
			if err := posemodel.VerifyRecordedActionSignature(r, event); err != nil {
				out.Field("action.signature", event.SSHSignature.Fingerprint+" — does NOT re-verify: "+err.Error())
			} else {
				out.Field("action.signature", event.SSHSignature.Fingerprint+" ("+presence+"), re-verified from the journal")
			}
			break
		}
	}
	if len(v.Events) > 1 {
		e := v.Events[len(v.Events)-1]
		if e.Type == posemodel.ActionEventCancelled || e.Type == posemodel.ActionEventWaived || e.Type == posemodel.ActionEventSuperseded {
			out.Field("action.operation", e.Type)
			out.Field("action.authority", e.Actor+" ("+v.Assurance+")")
			out.Field("action.reason", e.Reason)
			if e.SupersededBy != "" {
				out.Field("action.superseded_by", e.SupersededBy)
				out.Field("action.successor_digest", e.SuccessorDigest)
			}
			if v.Presence != nil {
				out.Field("action.presence", v.Presence.State)
				out.Field("action.presence.mechanism", v.Presence.Mechanism)
			}
		}
	}
	for _, limitation := range v.Limitations {
		out.Field("action.limitation", limitation)
	}
}

// actionReadFailure reports a request that could not be read. A journal that
// does not read is located — line, byte offset, length and hash — with its
// supported next step, in both renderers (spec
// pose-journal-checkpoint-and-lock-recovery R2/R9).
func actionReadFailure(stdout, stderr io.Writer, operation, command string, jsonOutput bool, err error) int {
	var journal *posemodel.ActionJournalError
	if !errors.As(err, &journal) {
		if jsonOutput {
			return writeOperationFailure(stdout, stderr, operation, "", "read-failed", command+": "+err.Error())
		}
		render(stdout, stderr).Failure(command + ": " + err.Error())
		return 1
	}
	next := posemodel.ActionJournalNextAction(journal)
	if jsonOutput {
		result := posemodel.NewOperationResult(operation, journal.Request)
		result.Fail(posemodel.OutcomeFailed, "read", "action-journal-invalid", err.Error())
		result.Data, result.NextAction = journal, next
		render(io.Discard, stderr).Failure(command + ": " + err.Error())
		_ = writeJSON(stdout, result)
		return 1
	}
	out := render(stdout, stderr)
	out.Field("action.journal", journal.Kind+" "+journal.Path)
	out.Field("action.journal.at", fmt.Sprintf("line %d, bytes %d+%d, sha256 %s, after %d complete event(s)", journal.Line, journal.Offset, journal.Length, journal.SHA256, journal.ValidEvents))
	out.Field("action.journal.next_action", next)
	out.Failure(command + ": " + err.Error())
	return 1
}
