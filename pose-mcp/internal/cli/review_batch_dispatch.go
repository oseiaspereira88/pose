package cli

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/harne8/pose-mcp/internal/core"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// What `pose review batch dispatch` does next.
const (
	// dispatchWait leaves everything as it is: nothing is due.
	dispatchWait = "wait"
	// dispatchPrepare opens a batch at the current base and reviews it.
	dispatchPrepare = "prepare"
	// dispatchRevalidate replaces a batch no reviewer has seen, whose base
	// moved or whose preparation stopped.
	dispatchRevalidate = "revalidate"
	// dispatchRun continues the open batch.
	dispatchRun = "run"
	// dispatchSettle ends the reviews a batch already began on a base that
	// moved, and starts no other.
	dispatchSettle = "settle"
	// dispatchHandoff leaves the open batch, or an interrupted run, to a
	// person.
	dispatchHandoff = "handoff"
)

type dispatchOptions struct {
	trailer, lead string
	run           batchRunOptions
	apply         bool
}

// dispatchReport is what one call found and did.
type dispatchReport struct {
	Schema  string `json:"schema"`
	Action  string `json:"action"`
	Reason  string `json:"reason"`
	Applied bool   `json:"applied"`
	// BatchBase and CurrentBase are the commits a moved base differs by.
	BatchBase   string                     `json:"batch_base,omitempty"`
	CurrentBase string                     `json:"current_base,omitempty"`
	Trigger     *posemodel.DispatchTrigger `json:"trigger,omitempty"`
	Batch       *reviewBatch               `json:"batch,omitempty"`
	NextAction  string                     `json:"next_action"`
	Error       string                     `json:"error,omitempty"`
}

// planDispatch reads what there is to do and changes nothing.
func planDispatch(root, trailer string) (dispatchReport, error) {
	r := dispatchReport{Schema: "pose.review.batch-dispatch/v1", Action: dispatchWait}
	b, err := loadOpenBatch(root)
	if err != nil {
		return r, err
	}
	if b != nil {
		r.Batch = b
		return r, planOpenBatch(root, b, &r)
	}
	trigger, resumable, err := readDispatchTrigger(root, trailer)
	if err != nil {
		return r, err
	}
	r.Trigger = &trigger
	switch {
	case trigger.Policy == "sequential":
		r.Reason = "flow.policy is sequential: each spec is reviewed by its own closeout"
	case !trigger.Due:
		r.Reason = fmt.Sprintf("no trigger of the %s policy fired over %d finished spec(s)", trigger.Policy, len(trigger.Ready))
	case resumable != "":
		r.Action = dispatchHandoff
		r.Reason = "an interrupted run can still resume, and a new validation would supersede its bundle"
		r.NextAction = "`pose delegate resume " + resumable + "` continues it"
	default:
		r.Action = dispatchPrepare
		r.Reason = "due by " + strings.Join(trigger.Triggers, ", ")
	}
	return r, nil
}

// readDispatchTrigger reads the flow policy, and a run that can still resume,
// if any.
func readDispatchTrigger(root, trailer string) (trigger posemodel.DispatchTrigger, resumable string, err error) {
	store := cliGovernedStore(root)
	settings, err := posemodel.SettingsReader(store).Load()
	if err != nil {
		return trigger, "", err
	}
	trigger, err = posemodel.FlowFor(store).DispatchTrigger(settings, core.SystemClock().Now(), func(slugs []string, runs posemodel.RunLedger) (held map[string]string, err error) {
		held, resumable, err = dispatchHolds(root, trailer, slugs, runs)
		return held, err
	})
	return trigger, resumable, err
}

// planOpenBatch decides what the open batch b needs. The base it was validated
// on is compared with its origin branch: evidence of another base is not
// dispatched (R2).
func planOpenBatch(root string, b *reviewBatch, r *dispatchReport) error {
	if b.State == batchPreparing {
		r.Action, r.Reason = dispatchRevalidate, "the preparation of batch "+b.ID+" did not finish"
		return nil
	}
	base, err := batchGit(root, "rev-parse", "--verify", "refs/heads/"+b.Origin)
	if err != nil {
		return err
	}
	pending := batchPending(b)
	if base == b.BaseCommit {
		if !pending {
			r.Action, r.Reason, r.NextAction = dispatchHandoff, "batch "+b.ID+" has no review left to dispatch", batchNextAction(b)
			return nil
		}
		r.Action, r.Reason = dispatchRun, "batch "+b.ID+" has reviews left"
		return nil
	}
	r.BatchBase, r.CurrentBase = b.BaseCommit, base
	untouched, err := batchUntouched(b)
	switch {
	case err != nil:
		return err
	case untouched:
		r.Action, r.Reason = dispatchRevalidate, b.Origin+" moved since batch "+b.ID+" was validated, and no reviewer has seen it"
	case pending:
		r.Action, r.Reason = dispatchSettle, b.Origin+" moved since batch "+b.ID+" was validated: what began is settled and nothing else is dispatched"
	default:
		r.Action, r.Reason, r.NextAction = dispatchHandoff, "batch "+b.ID+" has no review left to dispatch", batchNextAction(b)
	}
	return nil
}

// batchPending says whether a run of the batch still has work.
func batchPending(b *reviewBatch) bool {
	if len(b.Running) > 0 {
		return true
	}
	for i := range b.Scopes {
		switch s := &b.Scopes[i]; s.State {
		case batchSealed, batchNotStarted, batchInterrupted:
			return true
		case batchApproved:
			if len(s.undecided()) == 0 && (batchCloseHeld == nil || batchCloseHeld(s.Slug) == "") {
				return true
			}
		}
	}
	return false
}

// batchUntouched says whether b holds only what its preparation left, so a new
// preparation loses nothing: no run, decision, commit or edit since.
func batchUntouched(b *reviewBatch) (bool, error) {
	if len(b.Running) > 0 {
		return false, nil
	}
	members := map[string]bool{}
	for i := range b.Scopes {
		s := &b.Scopes[i]
		members["spec:"+s.Slug] = true
		if s.Run != "" || len(s.Triage) > 0 || len(s.FollowUps) > 0 {
			return false, nil
		}
	}
	if _, err := os.Lstat(b.Worktree); err != nil {
		return false, err
	}
	head, err := batchGit(b.Worktree, "rev-parse", "HEAD")
	if err != nil || head != b.Head {
		return false, err
	}
	if changed, err := worktreeChanges(b.Worktree); err != nil || len(changed) > 0 {
		return false, err
	}
	// A run the batch did not save is in the ledger (R3).
	runs, err := batchLedger(b.Worktree)
	if err != nil {
		return false, err
	}
	for _, run := range runs {
		if members[run.Scope] && !instantAfter(b.CreatedAt, run.StartedAt) {
			return false, nil
		}
	}
	return true, nil
}

// dispatchHolds names the finished specs no new review is due for, and a run
// that can still resume, if any.
func dispatchHolds(root, trailer string, slugs []string, ledger posemodel.RunLedger) (map[string]string, string, error) {
	held := map[string]string{}
	if len(slugs) == 0 {
		return held, "", nil
	}
	runs, lost, err := ledger()
	if err != nil {
		return nil, "", err
	}
	if len(lost) > 0 {
		return nil, "", fmt.Errorf("the review ledger was not read completely (%s), so nothing is dispatched", strings.Join(lost, "; "))
	}
	active, losses, err := (posemodel.DelegationActivity{Root: root}).ListDelegationActive()
	if err != nil {
		return nil, "", err
	}
	if len(losses) > 0 {
		return nil, "", errors.New("the running reviews were not read completely, so nothing is dispatched")
	}
	running := map[string]bool{}
	for _, marker := range active {
		running[marker.Scope] = true
	}
	resumable := ""
	for _, slug := range slugs {
		ref := "spec:" + slug
		if slug == trailer {
			held[slug] = "carries the batch's own trailer"
			continue
		}
		if running[ref] {
			held[slug] = "a review is running"
			continue
		}
		if run := resumableRun(runs, ref); run != nil && resumable == "" && canResume(posemodel.DispatchPlans(cliGovernedStore(root)), run.RunID) {
			resumable = run.RunID
		}
		var reviewed *posemodel.ReviewRun
		for i := range runs {
			if run := &runs[i]; run.Scope == ref && run.Kind == posemodel.ReviewBriefKindReview && run.Status == posemodel.ReviewRunCompleted && (reviewed == nil || instantAfter(run.EndedAt, reviewed.EndedAt)) {
				reviewed = run
			}
		}
		if reviewed != nil && !changedSince(root, slug, reviewed.SealedCommit) {
			held[slug] = "run " + reviewed.RunID + " reviewed it and nothing of it changed since"
		}
	}
	return held, resumable, nil
}

// changedSince says whether a commit of slug after the one given touches more
// than review records and generated indexes. A commit Git no longer has cannot
// show the spec unchanged.
func changedSince(root, slug, commit string) bool {
	if commit == "" {
		return true
	}
	out, err := batchGit(root, "log", "--no-merges", "--no-renames", "--name-only", "--format=%x00%(trailers:key=POSE-Spec,valueonly,separator=%x2C)", commit+"..HEAD")
	if err != nil {
		return true
	}
	for _, entry := range strings.Split(out, "\x00") {
		trailers, paths, _ := strings.Cut(entry, "\n")
		own := false
		for _, name := range strings.Split(trailers, ",") {
			own = own || strings.TrimSpace(name) == slug
		}
		if !own {
			continue
		}
		for _, path := range strings.Split(strings.TrimSpace(paths), "\n") {
			if path != "" && !isReviewRecordPath(root, path) && !posemodel.IndexGeneratedPath(root, path) {
				return true
			}
		}
	}
	return false
}

// dispatchReviewBatch is one call of the command. With apply it holds the lock
// of the repository's batches throughout, so two calls never dispatch twice.
func dispatchReviewBatch(root string, o dispatchOptions, stderr io.Writer) (dispatchReport, error) {
	if o.apply {
		release, err := lockBatches(root)
		if err != nil {
			return dispatchReport{Action: dispatchWait}, err
		}
		defer release()
	}
	if open, err := loadOpenBatch(root); err == nil && open != nil {
		// A batch prepared again keeps who it was prepared for.
		if o.trailer == "" {
			o.trailer = open.Trailer
		}
		if o.lead == "" {
			o.lead = open.Lead
		}
	}
	r, err := planDispatch(root, o.trailer)
	if err != nil || !o.apply || r.Action == dispatchWait || r.Action == dispatchHandoff {
		return r, err
	}
	if r.Action == dispatchRevalidate || r.Action == dispatchPrepare {
		if o.trailer == "" || o.lead == "" {
			return r, errors.New("--trailer and --lead are required to open a batch: its commits carry the trailer, and every seal names the implementing lead")
		}
		if r.Trigger == nil {
			trigger, _, err := readDispatchTrigger(root, o.trailer)
			if err != nil {
				return r, err
			}
			r.Trigger = &trigger
		}
		r.Applied = true
		if r.Action == dispatchRevalidate {
			if err := discardUnreviewedBatch(root, r.Batch); err != nil {
				return r, err
			}
		}
		collect := previousBatchFinished(root)
		if r.Batch, err = prepareReviewBatch(root, o.trailer, o.lead, false, r.Trigger.Held, stderr); err != nil {
			return r, err
		}
		recordBatchActivity(root, "prepare", r.Batch, stderr)
		if collect {
			r.Batch.Cleanup = collectBatchLeftovers(root, "", stderr)
		}
		// The validation can outlast a commit to the origin.
		if base, err := batchGit(root, "rev-parse", "--verify", "refs/heads/"+r.Batch.Origin); err != nil {
			return r, err
		} else if base != r.Batch.BaseCommit {
			r.BatchBase, r.CurrentBase = r.Batch.BaseCommit, base
			r.NextAction = r.Batch.Origin + " moved during the validation: dispatch again to validate the new base"
			return r, nil
		}
	}
	r.Applied = true
	o.run.holdGroups = r.Action == dispatchSettle
	b, err := runReviewBatch(root, o.run, stderr)
	if b != nil {
		r.Batch = b
	}
	if err != nil {
		return r, err
	}
	recordBatchActivity(root, "run", b, stderr)
	if r.NextAction = batchNextAction(b); r.Action == dispatchSettle {
		r.NextAction = "decide the follow-ups, if any, then `pose review batch finish --abandon` keeps what was reviewed, and the next dispatch validates the rest on the new base"
		if hint := triageNextAction(b); hint != "" {
			r.NextAction = hint + "; " + r.NextAction
		}
	}
	return r, nil
}

// discardUnreviewedBatch removes a batch that holds nothing but its own
// preparation, without bringing it into the origin: its evidence is of a base
// that is no longer current.
func discardUnreviewedBatch(root string, b *reviewBatch) error {
	b.State = batchPreparing
	if err := saveBatch(root, b); err != nil {
		return err
	}
	_, err := finishReviewBatch(root, true)
	return err
}

func reportDispatch(stdout, stderr io.Writer, r dispatchReport, err error, asJSON bool) int {
	code := 0
	if err != nil {
		r.Error, code = err.Error(), 1
	}
	if r.Schema == "" {
		r.Schema = "pose.review.batch-dispatch/v1"
	}
	if r.NextAction == "" && !r.Applied && err == nil {
		switch r.Action {
		case dispatchWait, dispatchHandoff:
			r.NextAction = "nothing to dispatch"
		default:
			r.NextAction = "the same command with --apply does it"
		}
	}
	out := render(stdout, stderr)
	if asJSON {
		if writeJSON(stdout, r) != 0 {
			return 1
		}
		return code
	}
	out.Field("review_batch.dispatch", r.Action)
	out.Field("review_batch.dispatch_applied", fmt.Sprint(r.Applied))
	if r.Reason != "" {
		out.Field("review_batch.dispatch_reason", r.Reason)
	}
	if r.CurrentBase != "" {
		out.Field("review_batch.dispatch_base", r.BatchBase+" -> "+r.CurrentBase)
	}
	if t := r.Trigger; t != nil {
		out.Field("review_batch.dispatch_policy", t.Policy)
		out.Field("review_batch.dispatch_triggers", strings.Join(t.Triggers, ","))
		out.Field("review_batch.dispatch_ready", strings.Join(t.Ready, ","))
		for _, slug := range slices.Sorted(maps.Keys(t.Held)) {
			out.Field("review_batch.dispatch_held."+slug, t.Held[slug])
		}
	}
	if r.Applied && r.Batch != nil {
		renderBatch(out, r.Batch)
	}
	if r.NextAction != "" {
		out.Field("review_batch.next_action", r.NextAction)
	}
	if err != nil {
		out.Failure("pose review batch dispatch: " + err.Error())
	}
	return code
}
