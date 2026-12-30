package pose

// Keep generation selection at the start of each call. A reusable planner
// must not retain the first generation it observed across operations.
func pinIndexesIfNeeded(s Store) Store {
	if s.capture.snapshots.index == nil {
		return PinIndexes(s)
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
		files:    FilesOrNative(s.FS),
		spec:     Specs(s).Get,
		roadmap:  Roadmaps(s.Root, s.FS).Get,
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

	policy func() CloseoutPolicyReader
}

func ReviewPlans(store Store) ReviewPlanner {
	return ReviewPlanner{
		open: func() reviewPlanView {
			s := pinIndexesIfNeeded(store)
			return reviewPlanView{
				root:      s.Root,
				files:     FilesOrNative(s.FS),
				digest:    ScopeDigests(s).ScopeDigest,
				members:   closeoutMembersFor(s),
				index:     IndexReads(s),
				structure: reviewPlanningFor(s),

				policy: func() CloseoutPolicyReader { return CloseoutPolicyFor(s) },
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
			s := reviewOperation(store)
			return reviewAssuranceReaderFor(s), ReviewRecordsFor(s.Root, s.FS)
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

type auditedReview struct {
	check  func(string) (ReviewEvaluation, error)
	attach func(*ReviewEvaluation)
}

func auditedReviewFor(s Store) auditedReview {
	return auditedReview{check: ReviewChecks(s).reviewCheck, attach: evaluationAssuranceFor(s).attachEvaluationAssurance}
}

func ReviewChecks(base Store) ReviewChecker {
	return ReviewChecker{
		audited: func(ref string) (ReviewEvaluation, error) {
			return withGovernanceReviewReadView(base, "review", auditedReviewFor, func(reader auditedReview) (ReviewEvaluation, error) {
				eval, err := reader.check(ref)
				if err == nil {
					reader.attach(&eval)
				}
				return eval, err
			}, applyReviewReadView)
		},
		open: func() reviewCheckView {
			s := reviewOperation(pinIndexesIfNeeded(base))
			return reviewCheckView{
				root:      s.Root,
				files:     FilesOrNative(s.FS),
				digest:    ScopeDigests(s).ScopeDigest,
				policy:    func() CloseoutPolicyReader { return CloseoutPolicyFor(s) },
				members:   closeoutMembersFor(s),
				lifecycle: scopeLifecycleFor(s),
				verifier:  Verification(s),
				standing:  func() reviewStanding { return reviewStandingFor(s) },
				resolver:  s.Federation.Resolver,
				manifest:  func() manifestReader { return manifestReaderFor(s) },
				archive:   ReviewArchiveFor(s),
				plans:     ReviewPlans(s),
				records:   ReviewRecordsFor(s.Root, s.FS),
			}
		},
	}
}

func (r ReviewChecker) ReviewCheck(ref string) (ReviewEvaluation, error) { return r.audited(ref) }
