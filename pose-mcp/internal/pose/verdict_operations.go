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

func Verdicts(s Store) VerdictReader {
	return VerdictReader{
		root: s.Root, files: FilesOrNative(s.FS), spec: Specs(s).Get,
		verify: func(run, proof string) (ReviewRunAssurance, error) {
			return Provenance(s).VerifyReviewRunProof(run, proof)
		},
		run: ReviewRuns(s).LoadProvenanceReviewRun, evidence: Evidence(s), bundles: Bundles(s),
		scope:         func() scopeEvidence { return scopeEvidenceFor(s) },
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

func Briefs(s Store) BriefRenderer {
	return BriefRenderer{
		evidence: Evidence(s), bundles: Bundles(s), policy: ReviewSettingsFor(s.Root, s.FS).GetReviewPolicy,
		scope:     func() scopeEvidence { return scopeEvidenceFor(s) },
		round:     func(b ReviewBundle) (ReviewRound, error) { return Rounds(s).ReviewRoundOf(b) },
		questions: Verdicts(s).AdjudicationQuestions,
	}
}
