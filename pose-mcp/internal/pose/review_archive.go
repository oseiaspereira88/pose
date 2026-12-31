package pose

// ReviewArchive reads bundles and attestations across both evidence layouts.
type ReviewArchive struct {
	evidence EvidenceLedger
	headers  reviewReader
	prepare  func() (ReviewArchive, error)
}

// ReviewArchiveFor checks the operation binding at read time. A reader
// retained beyond a closed operation can obtain a fresh bundle view.
func ReviewArchiveFor[S readInput](input S) ReviewArchive {
	s := projectRead(input)
	return ReviewArchive{
		evidence: Evidence(s),
		headers:  reviewReaderFor(s.Root, s.FS, s.capture.view, s.Federation),
		prepare: func() (ReviewArchive, error) {
			current, err := prepareReviewOperationRead(s)
			if err != nil {
				return ReviewArchive{}, err
			}
			return ReviewArchiveFor(current), nil
		},
	}
}
