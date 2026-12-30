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

func Conclusions[S readInput](input S) ConclusionService {
	return conclusionsInWalk(projectRead(input), proofWalk{})
}

func conclusionsInWalk(s ProjectRead, walk proofWalk) ConclusionService {
	return ConclusionService{
		root: s.Root, files: FilesOrNative(s.FS), evidence: Evidence(s),
		guard: func(op, id string, run func(ConclusionService) error) error {
			return reviewWritesInWalk(s, walk).withReviewRunWriteGuardRetry(op, id, run)
		},
		load: ReviewRuns(s).LoadProvenanceReviewRun,
		required: func(target string) (bool, error) {
			return delegationInWalk(s, walk).DelegatedReviewExecutionRequired(target)
		},
		checks:       func() reviewConclusionReader { return reviewConclusionReaderInWalk(s, walk) },
		current:      bundlesInWalk(s, walk).CurrentReviewBundle,
		provenance:   func() RunProvenance { return provenanceInWalk(s, walk) },
		verdicts:     func() verdictEvidence { return verdictEvidenceFor(s, walk) },
		attestations: func() AttestationWriter { return attestationsInWalk(s, walk) },
	}
}

type AttributionWriter struct {
	root     string
	files    Files
	evidence EvidenceLedger
	guard    func(string, func(AttributionWriter) error) error
}

func Attributions[S readInput](input S) AttributionWriter {
	s := projectRead(input)
	return AttributionWriter{root: s.Root, files: FilesOrNative(s.FS), evidence: Evidence(s),
		guard: guardedService(s, Attributions)}
}
