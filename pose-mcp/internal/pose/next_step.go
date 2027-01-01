package pose

import (
	"sort"
	"strings"
	"time"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// nextReasonLimit keeps an answer readable. The command names where the rest is.
const nextReasonLimit = 5

// workProgress says what a spec still owes its implementation. The requirement
// trace decides when there is one: the task list of a spec ends with its review
// and closeout, which are not implementation, and ticked tasks do not settle a
// requirement the trace defers. Without a trace the task list is all there is.
// A deferral to another spec is settled here, that spec answers for it.
type workProgress struct {
	Done bool
	// Open are the requirements with no settled entry. Untraced says every task
	// is ticked and each of them has no entry at all: the trace itself is owed.
	Open     []string
	Untraced bool
	// TasksLeft says the trace is settled and a task is still unticked.
	TasksLeft bool
}

func workProgressOf(body string) workProgress {
	tasks := phaseTasksDone(body)
	trace := ParseRequirementTrace(body)
	if !trace.HasSection || len(trace.Requirements) == 0 {
		// The task list stands for the implementation, and the closeout still
		// asks for the trace.
		p := workProgress{Done: tasks, Untraced: tasks && len(trace.Requirements) > 0}
		for _, r := range trace.Requirements {
			if p.Untraced {
				p.Open = append(p.Open, r.ID)
			}
		}
		return p
	}
	p := workProgress{Untraced: tasks}
	for _, r := range trace.Requirements {
		switch {
		case r.Entry == nil:
			p.Open = append(p.Open, r.ID)
		case r.Entry.Disposition == "deferred-integration" && !strings.HasPrefix(strings.TrimSpace(r.Entry.Reason), "spec:"):
			p.Open = append(p.Open, r.ID)
			p.Untraced = false
		}
	}
	p.Done = len(p.Open) == 0
	p.Untraced = p.Untraced && !p.Done
	p.TasksLeft = p.Done && !tasks && hasOpenTask(body)
	return p
}

func hasOpenTask(body string) bool {
	for _, line := range strings.Split(markdownLevelTwoSections(body)["tasks"], "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "- [ ]") || strings.HasPrefix(line, "* [ ]") {
			return true
		}
	}
	return false
}

// implementationStep is what an unfinished implementation does next.
func (p workProgress) implementationStep(result NextWork, slug string) NextWork {
	result.Open = p.Open
	if p.Untraced {
		result.Action = "write-trace"
		result.Command = "pose lint-spec " + slug
		return result
	}
	result.Action = "implement"
	result.Command = "pose context --task spec:" + slug
	return result
}

// batchHolds reports a spec whose review belongs to its batch: the deferred
// mode in force reviews in batch, so sealing it alone is not the next step.
func batchHolds(gates settingapi.DeferredGatesStatus) bool {
	return gates.Mode == settingapi.GateModeDeferred && gates.Review != nil && gates.Review.Mode == settingapi.ReviewModeBatch
}

// reviewRunFacts are the records of the runs on the sealed bundle.
type reviewRunFacts struct {
	Delegated  bool
	Active     *DelegationActiveRun
	Latest     *ReviewRun
	Conclusion *ReviewConclusion
	Incomplete bool
}

// reviewStep names the next action of a review from the state the closeout
// already judged. It decides nothing: each command it names checks again.
func reviewStep(result NextWork, state CloseoutState, runs func() (reviewRunFacts, error)) (NextWork, error) {
	scope, review := state.Scope, state.Review
	step := func(action, command string, reasons ...string) (NextWork, error) {
		result.Action, result.Command = action, command
		if len(reasons) > nextReasonLimit {
			reasons = reasons[:nextReasonLimit]
		}
		result.Reasons = reasons
		return result, nil
	}
	if state.NextStep != nil {
		switch state.NextStep.Code {
		case "none":
			return step("terminal", "")
		case "answer-action-request":
			if len(state.NextStep.Refs) > 0 {
				return step(state.NextStep.Code, "pose action show "+state.NextStep.Refs[0])
			}
		case "continue-child":
			if len(state.NextStep.Refs) > 0 {
				return step(state.NextStep.Code, "pose next review:"+state.NextStep.Refs[0])
			}
		}
	}
	if nextReviewRemediation(review) || review.BundleState == "changes-requested" || review.BundleState == "rejected" {
		return step("fix-findings", "pose review-check "+scope+" --json")
	}
	if review.Approved || !review.Required {
		return step("close", "pose close "+scope)
	}
	switch review.BundleState {
	case "needs-validation", "superseded", "ready-to-seal":
		var held []string
		for _, b := range review.Blockers {
			switch b {
			case noValidationEvidenceBlocker:
				return step("validate", "pose validate --strict --report", b)
			case supersededInputsBlocker:
			default:
				held = append(held, b)
			}
		}
		if len(held) > 0 {
			return step("resolve-blockers", "pose review bundle "+scope+" --json", held...)
		}
		return step("seal", "pose review bundle "+scope+" --seal")
	case "ready-for-review":
		facts, err := runs()
		if err != nil {
			return result, err
		}
		if facts.Incomplete {
			result.Limits = append(result.Limits, "incomplete-run-history")
		}
		switch {
		case facts.Active != nil && facts.Active.Liveness == LockOwnerDead:
			return step("recover-run", "pose delegate ls --active", facts.Active.Detail)
		case facts.Active != nil:
			return step("wait-run", "pose delegate wait "+facts.Active.AttemptID)
		case facts.Latest == nil && !facts.Delegated:
			return step("review", "pose review brief "+scope)
		case facts.Latest == nil:
			return step("dispatch", "pose delegate review "+scope)
		case facts.Latest.Status == ReviewRunCompleted && facts.Conclusion != nil && facts.Conclusion.State == ReviewConclusionRefused:
			return step("resolve-conclusion", "pose review conclude "+facts.Latest.RunID, facts.Conclusion.Reasons...)
		case facts.Latest.Status == ReviewRunCompleted:
			return step("conclude-run", "pose review conclude "+facts.Latest.RunID+" --apply")
		case facts.Latest.Status == ReviewRunInterrupted && facts.Latest.Interruption != nil && facts.Latest.Interruption.Resumable:
			return step("resume-run", "pose delegate resume "+facts.Latest.RunID, facts.Latest.Interruption.Cause)
		default:
			// The attempt ledger asks why an unchanged bundle is reviewed again.
			return step("dispatch", "pose delegate review "+scope+" --reason <why>", "the latest run "+facts.Latest.RunID+" ended "+facts.Latest.Status)
		}
	default:
		return step("record-review", "pose review-check "+scope+" --json", review.Blockers...)
	}
}

// latestReviewRun is the review run of bundle that ended last and that no
// later run replaced, whatever its outcome.
func latestReviewRun(runs []ReviewRun, bundle string) *ReviewRun {
	var own []ReviewRun
	for _, r := range runs {
		if r.BundleID == bundle && r.Kind == ReviewBriefKindReview && r.SupersededBy == "" {
			own = append(own, r)
		}
	}
	if len(own) == 0 {
		return nil
	}
	ended := func(r ReviewRun) time.Time { at, _ := time.Parse(time.RFC3339Nano, r.EndedAt); return at }
	sort.Slice(own, func(i, j int) bool {
		if a, b := ended(own[i]), ended(own[j]); !a.Equal(b) {
			return a.Before(b)
		}
		return own[i].RunID < own[j].RunID
	})
	return &own[len(own)-1]
}

// reviewRunFactsFor binds the run records to the project.
func reviewRunFactsFor(s ProjectRead) func(scope, bundle string) (reviewRunFacts, error) {
	return func(scope, bundle string) (reviewRunFacts, error) {
		var facts reviewRunFacts
		_, _, found, err := (DelegationSettings{Root: s.Root}).LoadDelegationPolicy()
		if err != nil {
			return facts, err
		}
		facts.Delegated = found
		active, losses, err := (DelegationActivity{Root: s.Root}).ListDelegationActive()
		if err != nil {
			return facts, err
		}
		facts.Incomplete = len(losses) > 0
		for i := range active {
			if active[i].Scope == scope && active[i].Purpose == ReviewBriefKindReview {
				facts.Active = &active[i]
				return facts, nil
			}
		}
		runs, lost, err := ReviewRuns(s).ReadReviewRunsOfScope(scope)
		if err != nil {
			return facts, err
		}
		facts.Incomplete = facts.Incomplete || len(lost) > 0
		if facts.Latest = latestReviewRun(runs, bundle); facts.Latest == nil || facts.Latest.Status != ReviewRunCompleted {
			return facts, nil
		}
		facts.Conclusion, err = Conclusions(s).ReadReviewConclusion(facts.Latest.RunID)
		return facts, err
	}
}
