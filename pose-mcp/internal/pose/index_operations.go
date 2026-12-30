package pose

type IndexReader struct {
	root     string
	files    Files
	indexPin *IndexGenerationView
	observed func(IndexGenerationStatus, error, *IndexGenerationView)
}

// IndexReads honors the pinned generation and records consumption in the
// active governance view. Reading the descriptor itself needs no observer.
func IndexReads(s Store) IndexReader {
	return IndexReader{root: s.Root, files: FilesOrNative(s.FS), indexPin: s.capture.snapshots.index,
		observed: func(status IndexGenerationStatus, err error, pin *IndexGenerationView) {
			indexObservationFor(s).governanceIndexConsumed(status, err, pin)
		}}
}

type IndexWriter struct {
	root  string
	guard func(string, func(IndexReader) error) error
}

func IndexWrites(s Store) IndexWriter {
	return IndexWriter{root: s.Root, guard: func(op string, run func(IndexReader) error) error {
		return withGovernanceWriteGuard(s, op, func(g Store) error { return run(IndexReads(g)) })
	}}
}

type DeliveryReader struct {
	root      string
	files     Files
	readIndex indexFileReader
}

func DeliveryFor(s Store) DeliveryReader {
	return DeliveryReader{root: s.Root, files: FilesOrNative(s.FS), readIndex: IndexReads(s).ReadIndex}
}
