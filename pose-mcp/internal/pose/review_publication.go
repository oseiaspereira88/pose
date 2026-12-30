package pose

import "time"

// BundlePreparation resolves current inputs and matches existing seals.
type BundlePreparation struct {
	inputs      reviewInputsReader
	resolver    *ArtifactResolver
	listBundles func(string) ([]ReviewBundle, error)
}

// Bundles selects the operation's inputs and archive without a write guard.
func Bundles(s Store) BundlePreparation {
	return BundlePreparation{inputs: bundleInputsFor(s).currentReviewInputs, resolver: s.Federation.Resolver, listBundles: ReviewArchiveFor(s).ListReviewBundles}
}

// BundleSealer publishes immutable review subjects and records their identity.
type BundleSealer struct {
	evidence       EvidenceLedger
	prepare        func(string) (ReviewBundle, error)
	listBundles    func(string) ([]ReviewBundle, error)
	scopeSpecs     func(ScopeRef) ([]Spec, error)
	integrity      deliveryIntegrityReader
	recordActivity activityRecorder
	guard          func(string, string, func(BundleSealer) error) error
}

// Sealer rebinds every read and publication to the guarded project.
func Sealer(s Store) BundleSealer {
	bundles := Bundles(s)
	return BundleSealer{
		evidence:       Evidence(s),
		prepare:        bundles.PrepareReviewBundle,
		listBundles:    bundles.listBundles,
		scopeSpecs:     closeoutMembersFor(s).reviewScopeSpecs,
		integrity:      DeliveryFor(s).GetDeliveryIntegrity,
		recordActivity: Activities(s.Root, s.Federation.ProjectID).recordActivityAt,
		guard: func(operation, ref string, publish func(BundleSealer) error) error {
			return reviewWritesFor(s).withReviewBundleWriteGuard(operation, ref, func(guarded Store, _ ReviewBundle) error {
				return publish(Sealer(guarded))
			})
		},
	}
}

// AttestationWriter prepares and verifies decisions before publication.
type AttestationWriter struct {
	evidence       EvidenceLedger
	preparation    reviewPreparation
	reviewTime     *time.Time
	loadRun        func(string) (ReviewRun, error)
	verifyProof    func(string, string) (ReviewRunAssurance, error)
	recordActivity activityRecorder
	projects       func(ReviewAttestation) (map[string]bool, error)
	guard          func(string, ReviewAttestation, func(AttestationWriter) error) error
	guardImport    func(string, []string, func(AttestationWriter) error) error
}

// Attestations keeps the preview separate from the writer that rereads the
// envelope and checks its project set while holding the governance locks.
func Attestations(s Store) AttestationWriter {
	writes := reviewWritesFor(s)
	return AttestationWriter{
		evidence:       Evidence(s),
		preparation:    reviewPreparationFor(s),
		reviewTime:     s.review.at,
		loadRun:        ReviewRuns(s).LoadProvenanceReviewRun,
		verifyProof:    Provenance(s).VerifyReviewRunProofForReading,
		recordActivity: Activities(s.Root, s.Federation.ProjectID).recordActivityAt,
		projects:       writes.reviewAttestationProjectSet,
		guard: func(operation string, att ReviewAttestation, publish func(AttestationWriter) error) error {
			return writes.withReviewAttestationWriteGuard(operation, att, func(guarded Store) error { return publish(Attestations(guarded)) })
		},
		guardImport: func(operation string, projects []string, publish func(AttestationWriter) error) error {
			return WithGovernanceWriteGuardForProjects(s, operation, projects, func(guarded Store) error { return publish(Attestations(guarded)) })
		},
	}
}
