package pose

// SpecDiscoveryReader binds a catalogue to one read operation. Prepare on
// entry so retaining the reader never extends a retired view's lifetime.
type SpecDiscoveryReader struct {
	root       string
	files      Files
	reviewView *reviewOperationView
	specs      *specSnapshot
	prepare    func() (SpecDiscoveryReader, error)
	snapshot   func() SpecDiscoveryReader
	list       func(string, string) ([]Spec, error)
	spec       func(string) (*Spec, error)
}

func SpecDiscoveryFor(s Store) SpecDiscoveryReader {
	catalogue := Specs(s)
	return SpecDiscoveryReader{
		root: s.Root, files: s.fsys(), reviewView: s.reviewView, specs: s.specs,
		prepare: func() (SpecDiscoveryReader, error) {
			v, err := s.prepareReviewOperationRead()
			if err != nil {
				return SpecDiscoveryReader{}, err
			}
			return SpecDiscoveryFor(v), nil
		},
		snapshot: func() SpecDiscoveryReader { return SpecDiscoveryFor(s.withSpecSnapshot()) },
		list:     catalogue.List, spec: catalogue.Get,
	}
}
