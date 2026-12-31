package pose

import "time"

type DispatchPlanner struct {
	root       string
	files      Files
	batchHead  *batchHeadSelection
	current    func(string) (*ReviewBundle, error)
	begin      func(*batchHeadSelection) DispatchPlanner
	brief      func(string, string, string) (ReviewBrief, string, error)
	bundle     func(string) (ReviewBundle, error)
	reviewers  func(string) (ReviewersPolicy, bool, error)
	runs       ReviewRunReader
	admit      func(DispatchPlan) ([]DelegatedReviewAttempt, int, error)
	thread     func(*DispatchPlan) error
	pinned     pinnedBriefRenderer
	transcript func(ReviewRun) string
	origin     func(DispatchPlan) error
}

// DispatchPlans preserves the caller's inventory for continuations. A new
// dispatch binds its merged batch context before opening the inventory.
func DispatchPlans[S readInput](input S) DispatchPlanner {
	s := projectRead(input)
	return DispatchPlanner{
		root: s.Root, files: FilesOrNative(s.FS), current: Bundles(s).CurrentReviewBundle,
		begin: func(head *batchHeadSelection) DispatchPlanner {
			planner := DispatchPlans(WithReviewInventory(s))
			planner.batchHead = head
			return planner
		},
		brief: Briefs(s).RenderDispatchBrief, bundle: Evidence(s).LoadReviewBundle,
		reviewers: ReviewSettingsFor(s.Root, s.FS).LoadReviewersPolicyFor, runs: ReviewRuns(s),
		admit: attemptLedgerFor(s).reviewAttemptAdmission, thread: Rounds(s).planReviewThread,
		pinned: Briefs(s).renderReviewBriefPinned, transcript: runTranscriptsFor(s).reviewRunTranscriptIntact,
		origin: dispatchOriginFor(s).checkDispatchOrigin,
	}
}

type DispatchRunner struct {
	begin func() dispatchRunView
}

type dispatchRunView struct {
	root          string
	files         Files
	planner       continuationPlanner
	claim         func(string, string, time.Time) error
	record        func(ReviewRun, []byte) (ReviewRun, error)
	origin        func(DispatchPlan) error
	admit         func(DispatchPlan) ([]DelegatedReviewAttempt, int, error)
	runs          ReviewRunReader
	publish       func(DelegatedReviewAttempt, string, func() time.Time) error
	beforePublish func(DelegatedReviewAttempt)
	activity      func(string, string, string, map[string]string, ...string) error
	reviewers     func(string) (ReviewersPolicy, bool, error)
	checkout      func(string, string) (ReviewBundle, error)
	round         func(ReviewBundle) (ReviewRound, error)
}

// DispatchRuns shares the inventory across revalidation, execution and recording.
// The sealed checkout must resolve its own index generation.
func DispatchRuns[S readInput](input S) DispatchRunner {
	s := projectRead(input)
	return DispatchRunner{begin: func() dispatchRunView {
		v := WithReviewInventory(s)
		planner := DispatchPlans(v)
		return dispatchRunView{
			root: v.Root, files: FilesOrNative(v.FS), planner: planner,
			claim:  func(scope, claim string, now time.Time) error { return CheckReviewClaim(v.Root, scope, claim, now) },
			record: RunWrites(v).recordReviewRun, origin: planner.origin, admit: planner.admit, runs: planner.runs,
			publish: func(a DelegatedReviewAttempt, claim string, now func() time.Time) error {
				return publishQueueAttempt(v, a, claim, now)
			},
			beforePublish: func(a DelegatedReviewAttempt) { beforeAttemptPublished(v.Root, a) },
			activity:      Activities(v.Root, v.Federation.ProjectID).recordActivityAt, reviewers: planner.reviewers, round: Rounds(v).ReviewRoundOf,
			checkout: func(worktree, scope string) (ReviewBundle, error) {
				checkout := v
				checkout.Root, checkout.capture.snapshots.index = worktree, nil
				return Bundles(checkout).PrepareReviewBundle(scope)
			},
		}
	}}
}
