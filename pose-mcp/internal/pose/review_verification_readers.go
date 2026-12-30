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

func Verification[S readInput](input S) BundleVerifier {
	return verifierInWalk(projectRead(input), proofWalk{})
}

func verifierInWalk(s ProjectRead, walk proofWalk) BundleVerifier {
	return BundleVerifier{begin: func(at *time.Time) verificationReport {
		current := s
		walk := walk
		if at != nil {
			current = atReviewTime(current, *at)
			walk.reuse = nil
		}
		current, walk = reviewOperation(WithReviewInventory(current), walk)
		return verificationReport{
			root: current.Root, check: verificationInWalk(current, walk).verifyReviewBundle,
			assurance: assurancesInWalk(current, walk).DescribeReviewAssurance, attempts: attemptLedgerFor(current),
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

func verificationInWalk(s ProjectRead, walk proofWalk) bundleVerification {
	return bundleVerification{
		root: s.Root, federated: s.Federation.Resolver != nil, onReviewVerify: s.capture.policy.onVerify,
		begin: func() verificationTraversal {
			op, walk := reviewOperation(s, walk)
			return verificationTraversal{state: walk.reuse, verify: receiptReaderFor(op, walk).proportionalReviewVerification}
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

func proportionalFor(s ProjectRead, walk proofWalk) proportionalVerification {
	return proportionalVerification{
		compute:  bundleChecksFor(s, walk).computeReviewVerification,
		child:    verificationInWalk(s, walk).verifyReviewBundle,
		settings: ReviewSettingsFor(s.Root, s.FS), archive: ReviewArchiveFor(s), records: ReviewRecordsFor(s.Root, s.FS),
		policy: closeoutPolicyInWalk(s, walk), resolver: s.Federation.Resolver, project: s.Federation.ProjectID,
		milestone: acceptanceInWalk(s, walk).FederatedMilestoneAcceptance, roadmap: acceptanceInWalk(s, walk).FederatedRoadmapAcceptance,
		members: closeoutMembersInWalk(s, walk), receiptStands: receiptReaderFor(s, walk).receiptStandsFor,
		lifecycle: scopeLifecycleInWalk(s, walk),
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

func bundleChecksFor(s ProjectRead, walk proofWalk) bundleChecks {
	return bundleChecks{
		settings: ReviewSettingsFor(s.Root, s.FS), archive: ReviewArchiveFor(s), check: reviewChecksInWalk(s, walk).ReviewCheck,
		lifecycle: scopeLifecycleInWalk(s, walk), inputs: bundleInputsInWalk(s, walk).currentReviewInputs, resolver: s.Federation.Resolver,
		standing: reviewStandingInWalk(s, walk), manifest: manifestReaderInWalk(s, walk), approval: approvalEvidenceFor(s),
		runs: ReviewRuns(s), validate: attestationChecksInWalk(s, walk).validateBundleAttestationWith,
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

func attestationChecksFor(s ProjectRead) attestationChecks {
	return attestationChecksInWalk(s, proofWalk{})
}

func attestationChecksInWalk(s ProjectRead, walk proofWalk) attestationChecks {
	return attestationChecks{
		root: s.Root, files: FilesOrNative(s.FS), begin: func() attestationChecks {
			op, child := reviewOperation(s, walk)
			return attestationChecksInWalk(op, child)
		},
		authority: attestationAuthorityInWalk(s, walk), members: closeoutMembersInWalk(s, walk), integrity: DeliveryFor(s).GetDeliveryIntegrity,
		// Reused criteria recursively validate the evidence that supports them.
		reuse: func() reviewReuseEvaluator { return reuseInWalk(s, walk) },
	}
}
