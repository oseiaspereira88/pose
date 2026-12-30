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

func DelegationFor[S readInput](input S) DelegationService {
	return delegationInWalk(projectRead(input), proofWalk{})
}

func delegationInWalk(s ProjectRead, walk proofWalk) DelegationService {
	return DelegationService{
		root: s.Root, policy: ReviewSettingsFor(s.Root, s.FS).GetReviewPolicy,
		bundle: Evidence(s).LoadReviewBundle, current: bundlesInWalk(s, walk).CurrentReviewBundle,
		brief: briefsInWalk(s, walk).RenderDispatchBrief, needsPerson: fulfillmentsInWalk(s, walk).PersonRequiredByPlan,
		authority: fulfillmentsInWalk(s, walk).RoleSupersessionAuthority, prepare: actionsInWalk(s, walk).PrepareActionRequest,
		list: actionHistoryInWalk(s, walk).ListActionRequests, writes: actionWritesInWalk(s, walk),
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
func AttemptRecovery[S readInput](input S) AttemptService {
	s := projectRead(input)
	return AttemptService{begin: func() attemptRecoveryView {
		v := WithReviewInventory(s)
		return attemptRecoveryView{
			root: v.Root, files: FilesOrNative(v.FS), inventory: v.capture.inventory,
			orphans: reservationHistoryFor(v).orphanReservations,
			runs:    ReviewRuns(v), record: RunWrites(v).recordReviewRun,
		}
	}}
}

// FulfillmentService checks the run against its conclusion and recorded proof.
// Dispatch and escalation open their action histories only when required.
type FulfillmentService struct {
	runs             ReviewRunReader
	evidence         EvidenceLedger
	dispatch         func() actionDispatch
	delegation       func() DelegationService
	loadAction       func(string) (ActionRequestView, error)
	readConclusion   func(string) (*ReviewConclusion, error)
	readAttestations func(string) (ReviewAttestationsRead, error)
	authority        func() attestationAuthority
	verdicts         func() verdictEvidence
	provenance       func() RunProvenance
}

func Fulfillments[S readInput](input S) FulfillmentService {
	return fulfillmentsInWalk(projectRead(input), proofWalk{})
}

func fulfillmentsInWalk(s ProjectRead, walk proofWalk) FulfillmentService {
	return FulfillmentService{
		runs: ReviewRuns(s), evidence: Evidence(s),
		dispatch:   func() actionDispatch { return actionDispatchInWalk(s, walk) },
		delegation: func() DelegationService { return delegationInWalk(s, walk) },
		loadAction: func(id string) (ActionRequestView, error) {
			return actionHistoryInWalk(s, walk).LoadActionRequest(id)
		},
		readConclusion:   conclusionsInWalk(s, walk).ReadReviewConclusion,
		readAttestations: ReviewArchiveFor(s).ReadReviewAttestations,
		authority:        func() attestationAuthority { return attestationAuthorityInWalk(s, walk) },
		verdicts:         func() verdictEvidence { return verdictEvidenceFor(s, walk) },
		provenance:       func() RunProvenance { return provenanceInWalk(s, walk) },
	}
}
