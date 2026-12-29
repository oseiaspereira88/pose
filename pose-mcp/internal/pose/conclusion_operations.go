package pose

// ConclusionService resolves evidence and signs results in the run's write scope.
type ConclusionService struct {
	root         string
	files        Files
	evidence     EvidenceLedger
	guard        func(string, string, func(ConclusionService) error) error
	load         func(string) (ReviewRun, error)
	required     func(string) (bool, error)
	checks       func() reviewConclusionReader
	current      func(string) (*ReviewBundle, error)
	provenance   func() RunProvenance
	verdicts     func() verdictEvidence
	attestations func() AttestationWriter
}

func Conclusions(s Store) ConclusionService {
	return ConclusionService{
		root: s.Root, files: FilesOrNative(s.FS), evidence: Evidence(s),
		guard: func(op, id string, run func(ConclusionService) error) error {
			return reviewWritesFor(s).withReviewRunWriteGuardRetry(op, id, func(g Store) error { return run(Conclusions(g)) })
		},
		load:         ReviewRuns(s).LoadProvenanceReviewRun,
		required:     func(target string) (bool, error) { return DelegationFor(s).DelegatedReviewExecutionRequired(target) },
		checks:       func() reviewConclusionReader { return reviewConclusionReaderFor(s) },
		current:      Bundles(s).CurrentReviewBundle,
		provenance:   func() RunProvenance { return Provenance(s) },
		verdicts:     func() verdictEvidence { return verdictEvidenceFor(s) },
		attestations: func() AttestationWriter { return Attestations(s) },
	}
}

type AttributionWriter struct {
	root     string
	files    Files
	evidence EvidenceLedger
	guard    func(string, func(AttributionWriter) error) error
}

func Attributions(s Store) AttributionWriter {
	return AttributionWriter{root: s.Root, files: FilesOrNative(s.FS), evidence: Evidence(s),
		guard: func(op string, run func(AttributionWriter) error) error {
			return withGovernanceWriteGuard(s, op, func(g Store) error { return run(Attributions(g)) })
		}}
}
