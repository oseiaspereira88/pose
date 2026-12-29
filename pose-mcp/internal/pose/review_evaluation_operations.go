package pose

// Keep generation selection at the start of each call. A reusable planner
// must not retain the first generation it observed across operations.
func pinIndexesIfNeeded(s Store) Store {
	if s.indexPin == nil {
		return s.PinIndexes()
	}
	return s
}

type ScopeDigestReader struct {
	root     string
	files    Files
	spec     func(string) (*Spec, error)
	roadmap  func(string) (*Roadmap, error)
	validate func(Spec) error
	members  closeoutMembers
}

func ScopeDigests(s Store) ScopeDigestReader {
	return ScopeDigestReader{
		root:     s.Root,
		files:    s.fsys(),
		spec:     Specs(s).Get,
		roadmap:  Roadmaps(s).Get,
		validate: Remediations(s).ValidateRemediationLineage,
		members:  closeoutMembersFor(s),
	}
}

type ReviewPlanner struct{ open func() reviewPlanView }
type reviewPlanView struct {
	root      string
	files     Files
	digest    func(string) (string, error)
	members   closeoutMembers
	index     IndexReader
	structure reviewPlanning
	skipGate  bool
	policy    func() CloseoutPolicyReader
}

func ReviewPlans(store Store) ReviewPlanner {
	return ReviewPlanner{
		open: func() reviewPlanView {
			s := pinIndexesIfNeeded(store)
			return reviewPlanView{
				root:      s.Root,
				files:     s.fsys(),
				digest:    ScopeDigests(s).ScopeDigest,
				members:   closeoutMembersFor(s),
				index:     IndexReads(s),
				structure: reviewPlanningFor(s),
				skipGate:  s.planWithoutCloseoutGate,
				policy:    func() CloseoutPolicyReader { return CloseoutPolicyFor(s) },
			}
		},
	}
}

func (r ReviewPlanner) resolveReviewPlanContext(scope ScopeRef) (reviewPlanContext, error) {
	return r.open().resolveReviewPlanContext(scope)
}

type AssuranceReader struct {
	open func() (reviewAssuranceReader, ReviewRecords)
}

func Assurances(store Store) AssuranceReader {
	return AssuranceReader{
		open: func() (reviewAssuranceReader, ReviewRecords) {
			s := store.reviewOperation()
			return reviewAssuranceReaderFor(s), ReviewRecordsFor(s)
		},
	}
}

type ReviewChecker struct {
	audited func(string) (ReviewEvaluation, error)
	open    func() reviewCheckView
}
type reviewCheckView struct {
	root      string
	files     Files
	digest    func(string) (string, error)
	policy    func() CloseoutPolicyReader
	members   closeoutMembers
	lifecycle scopeLifecycle
	verifier  BundleVerifier
	standing  func() reviewStanding
	resolver  *ArtifactResolver
	manifest  func() manifestReader
	archive   ReviewArchive
	plans     ReviewPlanner
	records   ReviewRecords
}

func ReviewChecks(base Store) ReviewChecker {
	return ReviewChecker{
		audited: func(ref string) (ReviewEvaluation, error) {
			return withGovernanceReviewReadView(base, "review", func(store Store) (ReviewEvaluation, error) {
				eval, err := ReviewChecks(store).reviewCheck(ref)
				if err == nil {
					evaluationAssuranceFor(store).attachEvaluationAssurance(&eval)
				}
				return eval, err
			}, applyReviewReadView)
		},
		open: func() reviewCheckView {
			s := pinIndexesIfNeeded(base).reviewOperation()
			return reviewCheckView{
				root:      s.Root,
				files:     s.fsys(),
				digest:    ScopeDigests(s).ScopeDigest,
				policy:    func() CloseoutPolicyReader { return CloseoutPolicyFor(s) },
				members:   closeoutMembersFor(s),
				lifecycle: scopeLifecycleFor(s),
				verifier:  Verification(s),
				standing:  func() reviewStanding { return reviewStandingFor(s) },
				resolver:  s.FederatedResolver,
				manifest:  func() manifestReader { return manifestReaderFor(s) },
				archive:   ReviewArchiveFor(s),
				plans:     ReviewPlans(s),
				records:   ReviewRecordsFor(s),
			}
		},
	}
}

func (r ReviewChecker) ReviewCheck(ref string) (ReviewEvaluation, error) { return r.audited(ref) }
