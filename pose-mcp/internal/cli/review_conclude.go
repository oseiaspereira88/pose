package cli

// pose review conclude <run>: record the conclusion of a delegated review run
// (spec pose-delegated-review-conclusions R1, R3, R4).

import (
	"github.com/harne8/pose-mcp/internal/core"

	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

const reviewConcludeUsage = "pose review conclude <run> [--issuer <name>] [--apply] [--json]"

func cmdReviewConclude(root string, args []string, stdout, stderr io.Writer) int {
	var run, issuer string
	apply, jsonOut := false, false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--apply":
			apply = true
		case "--json":
			jsonOut = true
		case "--issuer":
			if i+1 >= len(args) {
				return usageError(stderr, "pose review conclude: --issuer needs a name\nUsage: "+reviewConcludeUsage)
			}
			i++
			issuer = args[i]
		default:
			if strings.HasPrefix(args[i], "-") || run != "" {
				return usageError(stderr, "pose review conclude: unexpected argument "+args[i]+"\nUsage: "+reviewConcludeUsage)
			}
			run = args[i]
		}
	}
	if run == "" {
		return usageError(stderr, "pose review conclude: name the run\nUsage: "+reviewConcludeUsage)
	}
	store := cliGovernedStore(root)
	if issuer == "" {
		policy, _, _, err := (posemodel.DelegationSettings{Root: store.Root}).LoadDelegationPolicy()
		if err != nil {
			render(stdout, stderr).Failure("pose review conclude: " + strings.TrimPrefix(err.Error(), "pose: "))
			return 1
		}
		issuer = policy.ConclusionsIssuer()
	}
	if issuer == "" {
		return usageError(stderr, "pose review conclude: name the issuer that signs it with --issuer, or set conclusions.issuer in .pose/policy/delegation.json")
	}
	conclusion, err := posemodel.Conclusions(store).ConcludeReviewRun(run, issuer, apply, core.SystemClock().Now())
	if err != nil {
		render(stdout, stderr).Failure("pose review conclude: " + strings.TrimPrefix(err.Error(), "pose: "))
		return 1
	}
	// Follow-ups that cannot be read are said, never shown as none: a batch
	// would otherwise settle the member with nothing to decide (batch round
	// 20, BT204).
	followUps, readErr := reviewRunFollowUpsChecked(posemodel.ReviewRuns(store), conclusion.BundleID, conclusion.RunID)
	unread := ""
	if readErr != nil {
		unread = strings.TrimPrefix(readErr.Error(), "pose: ")
	}
	return printReviewConclusion(stdout, stderr, jsonOut, conclusion, apply, followUps, unread)
}

// reviewFollowUpGuidance is what the engine tells whoever reads a conclusion
// with follow-ups, whatever agent or session reads it: blocking is the
// review's call, fixing now is the implementer's (spec
// pose-follow-ups-judged-on-merit R1).
func reviewFollowUpGuidance() string {
	return tr("these follow-ups do not block; judge each on its merit and fix now those clearly worth it (correct, small, within the scope), whatever their severity or whether they cite a requirement; record only the rest under ### Follow-ups, with why each waits",
		"estes follow-ups não bloqueiam; julgue cada um pelo mérito e corrija agora os que claramente valem a pena (corretos, pequenos, dentro do escopo), seja qual for a severidade ou se citam requisito; registre só o resto em ### Follow-ups, com o motivo da espera")
}

// reviewFollowUp is one non-blocking finding a concluded run reported.
type reviewFollowUp struct {
	ID       string `json:"id"`
	Severity string `json:"severity"`
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	Summary  string `json:"summary"`
}

// reviewRunFollowUps reads the follow-ups of a run's draft: every finding
// disposed follow-up, one that cites an accepted limit listed with the limit
// it cites (whether that limit applies is the conclusion's check). Nil when
// the run or its draft cannot be read.
func reviewRunFollowUps(reader posemodel.ReviewRunReader, bundleID, runID string) []reviewFollowUp {
	followUps, _ := reviewRunFollowUpsChecked(reader, bundleID, runID)
	return followUps
}

// reviewRunFollowUpsChecked is reviewRunFollowUps that says why the
// follow-ups could not be read.
func reviewRunFollowUpsChecked(reader posemodel.ReviewRunReader, bundleID, runID string) ([]reviewFollowUp, error) {
	// A conclusion that names no run, or a run whose draft cannot be
	// parsed, has follow-ups nobody can read: that is said, never shown as
	// none (batch round 21, N305).
	if bundleID == "" || runID == "" {
		return nil, fmt.Errorf("the conclusion names no bundle or run")
	}
	runs, _, err := reader.ReadReviewRuns(bundleID)
	if err != nil {
		return nil, fmt.Errorf("the runs of %s could not be read: %w", bundleID, err)
	}
	for _, run := range runs {
		if run.RunID == runID {
			draft, err := posemodel.ParseReviewDraft(run.Output)
			if err != nil || draft == nil {
				if err == nil {
					err = errors.New("the run carries no draft")
				}
				return nil, fmt.Errorf("the draft of run %s could not be read: %w", runID, err)
			}
			return draftFollowUps(run.Output), nil
		}
	}
	return nil, fmt.Errorf("run %s is not among the runs of %s", runID, bundleID)
}

// draftBlockers lists what a run's draft asks to change, one line per
// finding: its id, severity and summary (batch round 15, triage F01).
func draftBlockers(output string) []string {
	draft, err := posemodel.ParseReviewDraft(output)
	if err != nil || draft == nil {
		return nil
	}
	var out []string
	for _, f := range draft.Findings {
		if f.Disposition != "blocker" {
			continue
		}
		out = append(out, strings.TrimSpace(escapeFindingText(f.ID)+" "+escapeFindingText(f.Severity)+" — "+escapeFindingText(f.Summary)))
	}
	return out
}

func draftFollowUps(output string) []reviewFollowUp {
	draft, err := posemodel.ParseReviewDraft(output)
	if err != nil || draft == nil {
		return nil
	}
	var out []reviewFollowUp
	// Every follow-up is listed, one that cites a limit with the limit it
	// cites: whether that limit is declared is the conclusion's check, not
	// this list's (batch review round 12, N2).
	for _, f := range draft.Findings {
		if f.Disposition != "follow-up" {
			continue
		}
		summary := f.Summary
		// The draft cites the limit; whether it applies is the conclusion's
		// check, so the list says "cites", never "within" (batch round 14,
		// limit-citation-label).
		if f.Limit != "" {
			summary = "(cites limit " + f.Limit + ") " + summary
		}
		out = append(out, reviewFollowUp{ID: escapeFindingText(f.ID), Severity: escapeFindingText(f.Severity), File: escapeFindingText(f.File), Line: f.Line, Summary: escapeFindingText(summary)})
	}
	return out
}

// printFollowUps writes each follow-up and the guidance, in text.
func printFollowUps(out interface {
	Field(string, string)
	Hint(string)
}, prefix string, followUps []reviewFollowUp) {
	for _, f := range followUps {
		where := f.File
		if where != "" && f.Line > 0 {
			where += fmt.Sprintf(":%d", f.Line)
		}
		value := f.ID + " " + f.Severity
		if where != "" {
			value += " " + where
		}
		out.Field(prefix+".follow_up", value+" — "+f.Summary)
	}
	if len(followUps) > 0 {
		out.Hint(reviewFollowUpGuidance())
	}
}

func printReviewConclusion(stdout, stderr io.Writer, jsonOut bool, c posemodel.ReviewConclusion, apply bool, followUps []reviewFollowUp, unread ...string) int {
	code := 0
	followUpsUnread := strings.Join(unread, "; ")
	if c.State != posemodel.ReviewConclusionRecorded {
		code = 1
	}
	if jsonOut {
		// The follow-ups and the guidance are added beside the record's own
		// fields, which keep their names and meaning.
		doc := struct {
			posemodel.ReviewConclusion
			FollowUps        []reviewFollowUp `json:"follow_ups,omitempty"`
			FollowUpGuidance string           `json:"follow_up_guidance,omitempty"`
			FollowUpsUnread  string           `json:"follow_ups_unread,omitempty"`
		}{ReviewConclusion: c, FollowUps: followUps, FollowUpsUnread: followUpsUnread}
		if len(followUps) > 0 {
			doc.FollowUpGuidance = reviewFollowUpGuidance()
		}
		writeJSON(stdout, doc)
		return code
	}
	out := render(stdout, stderr)
	out.Field("review_conclusion.run", c.RunID)
	out.Field("review_conclusion.state", c.State)
	if c.Decision != "" {
		out.Field("review_conclusion.decision", c.Decision)
	}
	if c.Attestation != "" {
		out.Field("review_conclusion.attestation", c.Attestation)
	}
	if c.ProofID != "" {
		out.Field("review_conclusion.proof", c.ProofID)
	}
	for _, reason := range c.Reasons {
		out.Field("review_conclusion.reason", reason)
	}
	if c.Replayed {
		out.Field("review_conclusion.replayed", "true (recorded before; nothing new)")
	}
	out.Field("review_conclusion.apply", fmt.Sprint(apply))
	if followUpsUnread != "" {
		out.Field("review_conclusion.follow_ups_unread", followUpsUnread)
	}
	printFollowUps(out, "review_conclusion", followUps)
	return code
}

// delegateAutoConclude records the conclusion of a review run that just
// completed, when the instance turned the capability on, and says what it did.
// It returns the conclusion's state, "" when none was recorded or tried: the
// delegate's document gives the merit guidance only for a recorded one
// (batch round 15, merit N1).
func delegateAutoConclude(root string, service posemodel.ConclusionService, run posemodel.ReviewRun, err error, stdout, stderr io.Writer) string {
	if err != nil {
		return ""
	}
	conclusion, cerr := service.AutoConcludeReviewRun(run, core.SystemClock().Now())
	if cerr != nil {
		render(stdout, stderr).Hint("pose delegate: the conclusion was not recorded: " + strings.TrimPrefix(cerr.Error(), "pose: "))
		return ""
	}
	if conclusion == nil {
		// R6 of spec pose-review-readiness-before-seal: a completed run that
		// is not concluded automatically names the step that concludes it.
		if next := delegateConcludeNextStep(root, run); next != "" {
			render(stdout, stderr).Hint(next)
		}
		return ""
	}
	printDelegateConclusion(stdout, stderr, *conclusion, run)
	return conclusion.State
}

// printDelegateConclusion says, as hints, what the automatic conclusion of a
// run recorded and lists the follow-ups of its draft.
func printDelegateConclusion(stdout, stderr io.Writer, conclusion posemodel.ReviewConclusion, run posemodel.ReviewRun) {
	line := "pose delegate: conclusion " + conclusion.State
	if conclusion.Attestation != "" {
		line += ": attestation " + conclusion.Attestation
	}
	if len(conclusion.Reasons) > 0 {
		line += ": " + strings.Join(conclusion.Reasons, "; ")
	}
	out := render(stdout, stderr)
	out.Hint(line)
	// As hints, on stderr: stdout carries the delegate command's own
	// document, one JSON value under --json (batch review round 12, N1).
	followUps := draftFollowUps(run.Output)
	// A conclusion that was not recorded leaves the draft unverified: its
	// follow-ups are listed as such, and the merit guidance, which assumes a
	// verified review, is not given (batch round 14, refusal-merit-guidance).
	verified := conclusion.State == posemodel.ReviewConclusionRecorded
	label := "pose delegate: follow-up "
	if !verified {
		label = "pose delegate: unverified draft follow-up "
	}
	for _, f := range followUps {
		where := f.File
		if where != "" && f.Line > 0 {
			where += fmt.Sprintf(":%d", f.Line)
		}
		out.Hint(strings.TrimSpace(label + f.ID + " " + f.Severity + " " + where + " — " + f.Summary))
	}
	if len(followUps) > 0 && verified {
		out.Hint(reviewFollowUpGuidance())
	}
}

// delegateConcludeNextStep is the command that records the conclusion of a
// completed run nothing concluded, or "" when there is none to record.
func delegateConcludeNextStep(root string, run posemodel.ReviewRun) string {
	if run.Status != posemodel.ReviewRunCompleted || run.RunID == "" {
		return ""
	}
	switch run.Kind {
	case posemodel.ReviewBriefKindReview, posemodel.ReviewBriefKindAdjudication, posemodel.ReviewBriefKindSmoke:
	default:
		return ""
	}
	command := "pose review conclude " + run.RunID
	if policy, _, found, err := (posemodel.DelegationSettings{Root: root}).LoadDelegationPolicy(); err != nil || !found || policy.ConclusionsIssuer() == "" {
		command += " --issuer <name>"
	}
	return "pose delegate: nothing concluded this run automatically; preview its conclusion with `" + command + "`, then record it with `" + command + " --apply`"
}

// escapeFindingText quotes every control character of a reviewer-written
// value, so a finding printed on one line cannot add lines, move the cursor
// or recolour the terminal (batch round 14, finding-text-controls).
func escapeFindingText(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			b.WriteString(strconv.QuoteRuneToASCII(r)[1 : len(strconv.QuoteRuneToASCII(r))-1])
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
