package pose

import "time"

// DelegationService prepares delegated reviews and opens escalation requests.
type DelegationService struct {
	root        string
	policy      func() (ReviewPolicy, error)
	bundle      func(string) (ReviewBundle, error)
	current     func(string) (*ReviewBundle, error)
	brief       func(string, string, string) (ReviewBrief, string, error)
	needsPerson func(ActionReviewRequest) bool
	authority   func(ActionRequest, string, string) (*ActionResolution, error)
	prepare     func(ActionRequest, time.Time) (ActionRequest, error)
	list        func() ([]ActionRequestView, error)
	writes      ActionWriter
}

func DelegationFor(s Store) DelegationService {
	return DelegationService{
		root: s.Root, policy: ReviewSettingsFor(s).GetReviewPolicy,
		bundle: Evidence(s).LoadReviewBundle, current: Bundles(s).CurrentReviewBundle,
		brief: s.RenderDispatchBrief, needsPerson: s.PersonRequiredByPlan,
		authority: s.RoleSupersessionAuthority, prepare: Actions(s).PrepareActionRequest,
		list: ActionHistoryFor(s).ListActionRequests, writes: ActionWrites(s),
	}
}

type AttemptService struct {
	begin func() attemptRecoveryView
}

type attemptRecoveryView struct {
	root      string
	files     Files
	inventory *reviewInventoryBudget
	orphans   func(time.Time) ([]DelegatedReviewAttempt, []string, error)
	runs      ReviewRunReader
	record    func(ReviewRun, []byte) (ReviewRun, error)
}

// AttemptRecovery opens one inventory for all reads of a release, including
// the orphan scan and any reconciliation with an existing receipt.
func AttemptRecovery(s Store) AttemptService {
	return AttemptService{begin: func() attemptRecoveryView {
		v := s.WithReviewInventory()
		return attemptRecoveryView{
			root: v.Root, files: v.fsys(), inventory: v.inventory,
			orphans: reservationHistoryFor(v).orphanReservations,
			runs:    ReviewRuns(v), record: v.recordReviewRun,
		}
	}}
}
