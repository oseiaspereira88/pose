package pose

import "time"

// CloseoutPlanner reads the plan in a governed view. Blocking changes can also
// be inspected directly against the caller's current view.
type CloseoutPlanner struct {
	root             string
	files            Files
	read             func(string) (CloseoutPlan, error)
	spec             func(string) (*Spec, error)
	state            func(string) (CloseoutState, error)
	openDependencies func(Spec) []string
	amendments       func(Spec) ([]Amendment, []string, error)
	verify           func(string) (ReviewBundleVerification, error)
	prepare          func(string, string, time.Time) (ReviewAttestationPreparation, error)
	inspect          func(string) CloseoutCheckpointRead
	mechanical       func(string, string) bool
	bundle           func(string) (ReviewBundle, error)
	index            func() IndexGenerationView
}

func CloseoutPlans(s Store) CloseoutPlanner {
	return CloseoutPlanner{
		root: s.Root, files: FilesOrNative(s.FS),
		read: func(ref string) (CloseoutPlan, error) {
			return withGovernanceReviewReadView(s, "closeout-plan", func(v Store) (CloseoutPlan, error) {
				return CloseoutPlans(v).planCloseout(ref)
			}, func(plan *CloseoutPlan, metadata *ReadViewMetadata, audit governanceReadViewAudit) {
				applyCloseoutPlanReadView(plan, metadata, ref, audit)
			})
		},
		spec: Specs(s).Get, state: Closeouts(s).GetCloseoutState,
		openDependencies: specDependencyReaderFor(s).openSpecDependencies,
		amendments:       Amendments(s).InspectAmendmentHistory,
		verify:           Verification(s).VerifyReviewBundle, prepare: Attestations(s).PrepareReviewAttestation,
		inspect:    func(ref string) CloseoutCheckpointRead { return inspectCloseoutCheckpoint(s.Root, ref, false) },
		mechanical: reviewPreparationFor(s).isMechanicalAttestationOf,
		bundle:     Evidence(s).LoadReviewBundle, index: IndexReads(s).ReadIndexGeneration,
	}
}

// CheckpointService binds ownership checks and mutations to the locked view.
type CheckpointService struct {
	spec  func(string) (*Spec, error)
	root  string
	files Files
	plan  func(string) (CloseoutPlan, error)
	guard func(string, func(CheckpointService) error) error
}

func Checkpoints(s Store) CheckpointService {
	return CheckpointService{spec: Specs(s).Get, root: s.Root, files: FilesOrNative(s.FS),
		plan: func(ref string) (CloseoutPlan, error) { return CloseoutPlans(s).PlanCloseout(ref) },
		guard: func(op string, run func(CheckpointService) error) error {
			return withGovernanceWriteGuard(s, op, func(g Store) error { return run(Checkpoints(g)) })
		}}
}
