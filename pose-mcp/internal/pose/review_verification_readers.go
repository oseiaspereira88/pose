package pose

import "time"

type verificationReader func(string) (ReviewBundleVerification, error)

// BundleVerifier starts a fresh operation for each top-level request.
// Nested checks share its inventory, fixed clock and cycle detection.
type BundleVerifier struct {
	begin func(*time.Time) verificationReport
}

type verificationReport struct {
	root      string
	check     verificationReader
	assurance func(ReviewBundle, *ReviewAttestation) ReviewAssurance
	attempts  reviewAttemptLedger
	round     func(ReviewBundle) (ReviewRound, error)
}

func Verification(s Store) BundleVerifier {
	return BundleVerifier{begin: func(at *time.Time) verificationReport {
		current := s
		if at != nil {
			current = atReviewTime(current, *at)
		}
		current = reviewOperation(WithReviewInventory(current))
		return verificationReport{
			root: current.Root, check: verificationFor(current).verifyReviewBundle,
			assurance: Assurances(current).DescribeReviewAssurance, attempts: attemptLedgerFor(current),
			round: Rounds(current).ReviewRoundOf,
		}
	}}
}

type bundleVerification struct {
	root           string
	federated      bool
	onReviewVerify func(string)
	begin          func() verificationTraversal
}

type verificationTraversal struct {
	state  *reviewReuseTraversal
	verify verificationReader
}

func verificationFor(s Store) bundleVerification {
	return bundleVerification{
		root: s.Root, federated: s.Federation.Resolver != nil, onReviewVerify: s.review.onVerify,
		begin: func() verificationTraversal {
			op := reviewOperation(s)
			return verificationTraversal{state: op.review.reuse, verify: receiptReaderFor(op).proportionalReviewVerification}
		},
	}
}

// Proportional review can inherit a child's approval only after the
// coordinator's own evidence and the applicable closeout gate are checked.
type proportionalVerification struct {
	compute, child verificationReader
	settings       ReviewSettings
	archive        ReviewArchive
	records        ReviewRecords
	policy         CloseoutPolicyReader
	resolver       *ArtifactResolver
	project        string
	milestone      func(string, string, string, ArtifactResolver) (FederatedRoadmapAcceptanceReport, error)
	roadmap        func(string, string, ArtifactResolver) (FederatedRoadmapAcceptanceReport, error)
	members        closeoutMembers
	receiptStands  func(string) bool
	lifecycle      scopeLifecycle
}

func proportionalFor(s Store) proportionalVerification {
	return proportionalVerification{
		compute:  bundleChecksFor(s).computeReviewVerification,
		child:    verificationFor(s).verifyReviewBundle,
		settings: ReviewSettingsFor(s.Root, s.FS), archive: ReviewArchiveFor(s), records: ReviewRecordsFor(s.Root, s.FS),
		policy: CloseoutPolicyFor(s), resolver: s.Federation.Resolver, project: s.Federation.ProjectID,
		milestone: AcceptanceFor(s).FederatedMilestoneAcceptance, roadmap: AcceptanceFor(s).FederatedRoadmapAcceptance,
		members: closeoutMembersFor(s), receiptStands: receiptReaderFor(s).receiptStandsFor,
		lifecycle: scopeLifecycleFor(s),
	}
}

type bundleChecks struct {
	settings  ReviewSettings
	archive   ReviewArchive
	check     func(string) (ReviewEvaluation, error)
	lifecycle scopeLifecycle
	inputs    reviewInputsReader
	resolver  *ArtifactResolver
	standing  reviewStanding
	manifest  manifestReader
	approval  approvalEvidence
	runs      ReviewRunReader
	validate  attestationValidator
}

func bundleChecksFor(s Store) bundleChecks {
	return bundleChecks{
		settings: ReviewSettingsFor(s.Root, s.FS), archive: ReviewArchiveFor(s), check: ReviewChecks(s).ReviewCheck,
		lifecycle: scopeLifecycleFor(s), inputs: bundleInputsFor(s).currentReviewInputs, resolver: s.Federation.Resolver,
		standing: reviewStandingFor(s), manifest: manifestReaderFor(s), approval: approvalEvidenceFor(s),
		runs: ReviewRuns(s), validate: attestationChecksFor(s).validateBundleAttestationWith,
	}
}

type attestationChecks struct {
	root      string
	files     Files
	begin     func() attestationChecks
	authority attestationAuthority
	members   closeoutMembers
	integrity deliveryIntegrityReader
	reuse     func() reviewReuseEvaluator
}

func attestationChecksFor(s Store) attestationChecks {
	return attestationChecks{
		root: s.Root, files: FilesOrNative(s.FS), begin: func() attestationChecks { return attestationChecksFor(reviewOperation(s)) },
		authority: attestationAuthorityFor(s), members: closeoutMembersFor(s), integrity: DeliveryFor(s).GetDeliveryIntegrity,
		// Reused criteria recursively validate the evidence that supports them.
		reuse: func() reviewReuseEvaluator { return reuseFor(s) },
	}
}
