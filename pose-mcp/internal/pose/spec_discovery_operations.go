package pose

// SpecDiscoveryReader binds a catalogue to one read operation. Prepare on
// entry so retaining the reader never extends a retired view's lifetime.
type SpecDiscoveryReader struct {
	specFileSource
	reviewView *reviewOperationView
	specs      *specSnapshot
	prepare    func() (SpecDiscoveryReader, error)
	snapshot   func() SpecDiscoveryReader
	list       func(string, string) ([]Spec, error)
	spec       func(string) (*Spec, error)
}

func SpecDiscoveryFor[S readInput](input S) SpecDiscoveryReader {
	s := projectRead(input)
	catalogue := Specs(s)
	return SpecDiscoveryReader{
		specFileSource: specFileSource{s.Root, FilesOrNative(s.FS)}, reviewView: s.capture.view, specs: s.capture.snapshots.specs,
		prepare: func() (SpecDiscoveryReader, error) {
			v, err := prepareReviewOperationRead(s)
			if err != nil {
				return SpecDiscoveryReader{}, err
			}
			return SpecDiscoveryFor(v), nil
		},
		snapshot: func() SpecDiscoveryReader { return SpecDiscoveryFor(withSpecSnapshot(s)) },
		list:     catalogue.List, spec: catalogue.Get,
	}
}

// Catalogue scans need only the bound filesystem. In particular, their
// method values must not retain the discovery callbacks that reopen a Store.
type specFileSource struct {
	root  string
	files Files
}
