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
func ReviewRuns[S readInput](input S) ReviewRunReader {
	return reviewRunsForScan(historySource(projectRead(input)), nil)
}

// History scans need neither a federation resolver nor the proof clock.
// Keep the observation only to select the budget and detect retirement.
type runHistorySource struct {
	ledger    EvidenceLedger
	inventory *reviewInventoryBudget
	view      *reviewOperationView
}

func historySource(s ProjectRead) runHistorySource {
	return runHistorySource{ledger: Evidence(s), inventory: s.capture.inventory, view: s.capture.view}
}

func (s runHistorySource) withInventory() runHistorySource {
	s.inventory = inventoryForRead(s.ledger.files, s.view, s.inventory)
	return s
}

// A history scan shares path and relocation lookups with transcript reads.
// Ordinary lookups and subsequent scans must not reuse this cache.
func reviewRunsForScan(s runHistorySource, scan *keyedScanCache) ReviewRunReader {
	ledger := s.ledger
	ledger.keyedScan = scan
	return ReviewRunReader{
		root:        ledger.root,
		files:       ledger.files,
		evidence:    ledger,
		transcripts: transcriptsForScan(s, ledger),
		historyScan: func() ReviewRunReader {
			return reviewRunsForScan(s.withInventory(), &keyedScanCache{values: map[string]any{}})
		},
		withInventory: func() ReviewRunReader { return reviewRunsForScan(s.withInventory(), scan) },
		checkLineage: func(run ReviewRun, runs []ReviewRun) error {
			return s.attempts().provenanceAttemptLineage(run, runs)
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
func Provenance[S readInput](input S) RunProvenance {
	return provenanceInWalk(projectRead(input), proofWalk{})
}

func provenanceInWalk(s ProjectRead, walk proofWalk) RunProvenance {
	return RunProvenance{
		runs:          ReviewRuns(s),
		origin:        dispatchOriginInWalk(s, walk),
		reviewTime:    s.capture.policy.at,
		operation:     func() RunProvenance { op, child := reviewOperation(s, walk); return provenanceInWalk(op, child) },
		render:        briefsInWalk(s, walk).renderReviewBriefPinned,
		lifecycleDone: scopeLifecycleInWalk(s, walk).scopeLifecycleDone,
		attestations:  ReviewArchiveFor(s).ReadReviewAttestations,
		carries:       approvalEvidenceFor(s).approvalCarriesHereWhy,
		retained:      manifestReaderInWalk(s, walk).retainedApprovalStands,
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
func Drafts[S readInput](input S) DraftReviewer {
	s := projectRead(input)
	return DraftReviewer{
		roundOf:    Rounds(s).ReviewRoundOf,
		loadRun:    ReviewRuns(s).LoadProvenanceReviewRun,
		loadBundle: Evidence(s).LoadReviewBundle,
		blockers:   attestationChecksFor(s).attestationContentBlockers,
	}
}
