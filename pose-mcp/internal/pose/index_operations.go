package pose

type IndexReader struct {
	root     string
	files    Files
	indexPin *IndexGenerationView
}

// IndexReads honors the pinned generation and records consumption in the
// active governance view. Reading the descriptor itself needs no observer.
func IndexReads(s Store) IndexReader {
	return IndexReader{root: s.Root, files: FilesOrNative(s.FS), indexPin: s.capture.snapshots.index}
}

type IndexWriter struct {
	root  string
	guard func(string, func(IndexReader) error) error
}

func IndexWrites(s Store) IndexWriter {
	return IndexWriter{root: s.Root, guard: guardedService(s, IndexReads)}
}

type DeliveryReader struct {
	root      string
	files     Files
	readIndex indexFileReader
}

func DeliveryFor(s Store) DeliveryReader {
	return DeliveryReader{root: s.Root, files: FilesOrNative(s.FS), readIndex: IndexReads(s).ReadIndex}
}
