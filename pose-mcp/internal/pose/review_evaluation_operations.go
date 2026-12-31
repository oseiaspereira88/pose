package pose

// Keep generation selection at the start of each call. A reusable planner
// must not retain the first generation it observed across operations.
func pinIndexesIfNeeded(s ProjectRead) ProjectRead {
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

func ScopeDigests[S readInput](input S) ScopeDigestReader {
	return scopeDigestsInWalk(projectRead(input), proofWalk{})
}

func scopeDigestsInWalk(s ProjectRead, walk proofWalk) ScopeDigestReader {
	return ScopeDigestReader{
		root:     s.Root,
		files:    FilesOrNative(s.FS),
		spec:     Specs(s).Get,
		roadmap:  Roadmaps(s.Root, s.FS).Get,
		validate: Remediations(s).ValidateRemediationLineage,
		members:  closeoutMembersInWalk(s, walk),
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

func ReviewPlans[S readInput](input S) ReviewPlanner {
	return reviewPlansInWalk(projectRead(input), proofWalk{})
}

func reviewPlansInWalk(store ProjectRead, walk proofWalk) ReviewPlanner {
	return ReviewPlanner{
		open: func() reviewPlanView {
			s := pinIndexesIfNeeded(store)
			return reviewPlanView{
				root:      s.Root,
				files:     FilesOrNative(s.FS),
				digest:    scopeDigestsInWalk(s, walk).ScopeDigest,
				members:   closeoutMembersInWalk(s, walk),
				index:     IndexReads(s),
				structure: reviewPlanningFor(s, walk),

				policy: func() CloseoutPolicyReader { return closeoutPolicyInWalk(s, walk) },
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

func Assurances[S readInput](input S) AssuranceReader {
	return assurancesInWalk(projectRead(input), proofWalk{})
}

func assurancesInWalk(store ProjectRead, walk proofWalk) AssuranceReader {
	return AssuranceReader{
		open: func() (reviewAssuranceReader, ReviewRecords) {
			s, walk := reviewOperation(store, walk)
			return reviewAssuranceReaderInWalk(s, walk), ReviewRecordsFor(s.Root, s.FS)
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

func auditedReviewFor(s ProjectRead, walk proofWalk) auditedReview {
	return auditedReview{check: reviewChecksInWalk(s, walk).reviewCheck, attach: evaluationAssuranceFor(s, walk).attachEvaluationAssurance}
}

func ReviewChecks[S readInput](input S) ReviewChecker {
	return reviewChecksInWalk(projectRead(input), proofWalk{})
}

func reviewChecksInWalk(base ProjectRead, walk proofWalk) ReviewChecker {
	return ReviewChecker{
		audited: func(ref string) (ReviewEvaluation, error) {
			return auditedProof(base, walk, "review", auditedReviewFor, func(reader auditedReview) (ReviewEvaluation, error) {
				eval, err := reader.check(ref)
				if err == nil {
					reader.attach(&eval)
				}
				return eval, err
			}, applyReviewReadView)
		},
		open: func() reviewCheckView {
			s, walk := reviewOperation(pinIndexesIfNeeded(base), walk)
			return reviewCheckView{
				root:      s.Root,
				files:     FilesOrNative(s.FS),
				digest:    scopeDigestsInWalk(s, walk).ScopeDigest,
				policy:    func() CloseoutPolicyReader { return closeoutPolicyInWalk(s, walk) },
				members:   closeoutMembersInWalk(s, walk),
				lifecycle: scopeLifecycleInWalk(s, walk),
				verifier:  verifierInWalk(s, walk),
				standing:  func() reviewStanding { return reviewStandingInWalk(s, walk) },
				resolver:  s.Federation.Resolver,
				manifest:  func() manifestReader { return manifestReaderInWalk(s, walk) },
				archive:   ReviewArchiveFor(s),
				plans:     reviewPlansInWalk(s, walk),
				records:   ReviewRecordsFor(s.Root, s.FS),
			}
		},
	}
}

func (r ReviewChecker) ReviewCheck(ref string) (ReviewEvaluation, error) { return r.audited(ref) }
