package pose

import "time"

// ReviewRunReader reads records, transcripts and lineage from one project.
type ReviewRunReader struct {
	root          string
	files         Files
	evidence      EvidenceLedger
	transcripts   runTranscripts
	withInventory func() ReviewRunReader
	historyScan   func() ReviewRunReader
	checkLineage  func(ReviewRun, []ReviewRun) error
}

// ReviewRuns binds the allowance when a read starts. A lookup by ID shares
// that allowance across record discovery, scope selection and lineage checks.
func ReviewRuns(s Store) ReviewRunReader {
	return reviewRunsForScan(s, nil)
}

// A history scan shares path and relocation lookups with transcript reads.
// Ordinary lookups and subsequent scans must not reuse this cache.
func reviewRunsForScan(s Store, scan *keyedScanCache) ReviewRunReader {
	ledger := Evidence(s)
	ledger.keyedScan = scan
	return ReviewRunReader{
		root:        s.Root,
		files:       FilesOrNative(s.FS),
		evidence:    ledger,
		transcripts: transcriptsForScan(s, ledger),
		historyScan: func() ReviewRunReader {
			return reviewRunsForScan(WithReviewInventory(s), &keyedScanCache{values: map[string]any{}})
		},
		withInventory: func() ReviewRunReader { return reviewRunsForScan(WithReviewInventory(s), scan) },
		checkLineage: func(run ReviewRun, runs []ReviewRun) error {
			return attemptLedgerFor(s).provenanceAttemptLineage(run, runs)
		},
	}
}

// RunProvenance signs and verifies captured review statements.
type RunProvenance struct {
	runs          ReviewRunReader
	origin        dispatchOrigin
	reviewTime    *time.Time
	operation     func() RunProvenance
	render        pinnedBriefRenderer
	lifecycleDone func(ScopeRef) (bool, error)
	attestations  func(string) (ReviewAttestationsRead, error)
	carries       func(ReviewBundle, ReviewBundle, string) (bool, string)
	retained      func(*ReviewBundle, *FederatedRoadmapManifest) bool
	reviewRoundOf func(ReviewBundle) (ReviewRound, error)
}

// Provenance defers clock selection to verification. Nested checks then
// inherit the same observation time and approval traversal.
func Provenance(s Store) RunProvenance {
	return RunProvenance{
		runs:          ReviewRuns(s),
		origin:        dispatchOriginFor(s),
		reviewTime:    s.review.at,
		operation:     func() RunProvenance { return Provenance(reviewOperation(s)) },
		render:        Briefs(s).renderReviewBriefPinned,
		lifecycleDone: scopeLifecycleFor(s).scopeLifecycleDone,
		attestations:  ReviewArchiveFor(s).ReadReviewAttestations,
		carries:       approvalEvidenceFor(s).approvalCarriesHereWhy,
		retained:      manifestReaderFor(s).retainedApprovalStands,
		reviewRoundOf: Rounds(s).ReviewRoundOf,
	}
}

// DraftReviewer checks draft output against a bundle and its review round.
type DraftReviewer struct {
	roundOf    func(ReviewBundle) (ReviewRound, error)
	loadRun    func(string) (ReviewRun, error)
	loadBundle func(string) (ReviewBundle, error)
	blockers   func(ReviewBundle, ReviewAttestation, bool) []string
}

// Drafts uses the same content checks as attestation preflight.
func Drafts(s Store) DraftReviewer {
	return DraftReviewer{
		roundOf:    Rounds(s).ReviewRoundOf,
		loadRun:    ReviewRuns(s).LoadProvenanceReviewRun,
		loadBundle: Evidence(s).LoadReviewBundle,
		blockers:   attestationChecksFor(s).attestationContentBlockers,
	}
}
