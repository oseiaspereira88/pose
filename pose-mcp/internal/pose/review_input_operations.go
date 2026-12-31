package pose

type bundleInputReader struct{ open func() bundleInputView }
type bundleInputView struct {
	root       string
	files      Files
	project    string
	resolver   *ArtifactResolver
	plans      ReviewPlanner
	evidence   scopeEvidence
	delivery   DeliveryReader
	members    closeoutMembers
	settings   ReviewSettings
	acceptance func() AcceptanceReader
	material   reviewMaterial
	lifecycle  scopeLifecycle
	snapshot   func() *workingTreeSnapshot
	checkout   func() *checkoutObservation
	children   func() bundleChildView
}
type bundleChildView struct {
	lifecycle    scopeLifecycle
	verification bundleVerification
	bundles      BundlePreparation
}

func bundleInputsInWalk(s ProjectRead, walk proofWalk) bundleInputReader {
	return bundleInputReader{
		open: func() bundleInputView { return bundleViewInWalk(pinIndexesIfNeeded(s), walk) },
	}
}

func bundleViewInWalk(s ProjectRead, walk proofWalk) bundleInputView {
	return bundleInputView{
		root:       s.Root,
		files:      FilesOrNative(s.FS),
		project:    s.Federation.ProjectID,
		resolver:   s.Federation.Resolver,
		plans:      reviewPlansInWalk(s, walk),
		evidence:   scopeEvidenceInWalk(s, walk),
		delivery:   DeliveryFor(s),
		members:    closeoutMembersInWalk(s, walk),
		settings:   ReviewSettingsFor(s.Root, s.FS),
		acceptance: func() AcceptanceReader { return acceptanceInWalk(s, walk) },
		material:   reviewMaterialFor(Evidence(s)),
		lifecycle:  scopeLifecycleInWalk(s, walk),
		snapshot:   reviewReaderFor(s.Root, s.FS, s.capture.view, s.Federation).reviewTreeSnapshot,
		checkout: func() *checkoutObservation {
			if v := s.capture.view; v != nil && v.checkout != nil && v.matches(s.Root, FilesOrNative(s.FS), s.Federation) {
				return v.checkout
			}
			return nil
		},
		children: func() bundleChildView {
			op, walk := reviewOperation(s, walk)
			return bundleChildView{
				lifecycle:    scopeLifecycleInWalk(op, walk),
				verification: verificationInWalk(op, walk),
				bundles:      bundlesInWalk(op, walk),
			}
		},
	}
}
