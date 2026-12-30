package pose

// VerdictReader checks delegated verdicts against the signed run and its bundle.
type VerdictReader struct {
	root          string
	files         Files
	spec          func(string) (*Spec, error)
	verify        func(string, string) (ReviewRunAssurance, error)
	run           func(string) (ReviewRun, error)
	evidence      EvidenceLedger
	bundles       BundlePreparation
	scope         func() scopeEvidence
	viewIntegrity func(func(DeliveryIntegrityGraph)) error
}

func Verdicts[S readInput](input S) VerdictReader {
	return verdictsInWalk(projectRead(input), proofWalk{})
}

func verdictsInWalk(s ProjectRead, walk proofWalk) VerdictReader {
	return VerdictReader{
		root: s.Root, files: FilesOrNative(s.FS), spec: Specs(s).Get,
		verify: func(run, proof string) (ReviewRunAssurance, error) {
			return provenanceInWalk(s, walk).VerifyReviewRunProof(run, proof)
		},
		run: ReviewRuns(s).LoadProvenanceReviewRun, evidence: Evidence(s), bundles: bundlesInWalk(s, walk),
		scope:         func() scopeEvidence { return scopeEvidenceInWalk(s, walk) },
		viewIntegrity: DeliveryFor(s).ViewDeliveryIntegrity,
	}
}

// BriefRenderer resolves rounds and scope evidence only when a template
// requires them. Provenance verification can render an earlier round.
type BriefRenderer struct {
	evidence  EvidenceLedger
	bundles   BundlePreparation
	policy    func() (ReviewPolicy, error)
	scope     func() scopeEvidence
	round     func(ReviewBundle) (ReviewRound, error)
	questions func(ReviewBundleScope) ([]AdjudicationQuestion, error)
}

func Briefs[S readInput](input S) BriefRenderer {
	return briefsInWalk(projectRead(input), proofWalk{})
}

func briefsInWalk(s ProjectRead, walk proofWalk) BriefRenderer {
	return BriefRenderer{
		evidence: Evidence(s), bundles: bundlesInWalk(s, walk), policy: ReviewSettingsFor(s.Root, s.FS).GetReviewPolicy,
		scope:     func() scopeEvidence { return scopeEvidenceInWalk(s, walk) },
		round:     func(b ReviewBundle) (ReviewRound, error) { return Rounds(s).ReviewRoundOf(b) },
		questions: verdictsInWalk(s, walk).AdjudicationQuestions,
	}
}
