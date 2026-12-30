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

func bundleInputsFor(s Store) bundleInputReader {
	return bundleInputReader{
		open: func() bundleInputView { return bundleViewFor(pinIndexesIfNeeded(s)) },
	}
}

func bundleViewFor(s Store) bundleInputView {
	return bundleInputView{
		root:       s.Root,
		files:      FilesOrNative(s.FS),
		project:    s.Federation.ProjectID,
		resolver:   s.Federation.Resolver,
		plans:      ReviewPlans(s),
		evidence:   scopeEvidenceFor(s),
		delivery:   DeliveryFor(s),
		members:    closeoutMembersFor(s),
		settings:   ReviewSettingsFor(s.Root, s.FS),
		acceptance: func() AcceptanceReader { return AcceptanceFor(s) },
		material:   reviewMaterialFor(s),
		lifecycle:  scopeLifecycleFor(s),
		snapshot:   reviewReaderFor(s.Root, s.FS, s.capture.view, s.Federation).reviewTreeSnapshot,
		checkout: func() *checkoutObservation {
			if v := s.capture.view; v != nil && v.checkout != nil && v.matches(s.Root, FilesOrNative(s.FS), s.Federation) {
				return v.checkout
			}
			return nil
		},
		children: func() bundleChildView {
			op := reviewOperation(s)
			return bundleChildView{
				lifecycle:    scopeLifecycleFor(op),
				verification: verificationFor(op),
				bundles:      Bundles(op),
			}
		},
	}
}
