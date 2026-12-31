package pose

type FlowReader struct {
	root      string
	files     Files
	prepare   func() (FlowReader, error)
	list      func(string, string) ([]Spec, error)
	spec      func(string) (*Spec, error)
	projectID func() (string, error)
	estimate  func(string, map[string]Spec) ([]string, error)
	phases    func(string) (PhaseReport, error)
	ledger    func() reviewAttemptLedger
}

// FlowFor opens the review inventory per insights report. Queue reads
// refresh their catalogue binding before evaluating implementation tasks.
func FlowFor[S readInput](input S) FlowReader {
	s := projectRead(input)
	catalogue := Specs(s)
	return FlowReader{
		root: s.Root, files: FilesOrNative(s.FS),
		prepare: func() (FlowReader, error) {
			v, err := prepareReviewOperationRead(s)
			if err != nil {
				return FlowReader{}, err
			}
			return FlowFor(v), nil
		},
		list: catalogue.List, spec: catalogue.Get, projectID: ProjectFor(s.Root, s.FS).WriteProjectID,
		estimate: closeoutMembersFor(s).estimateWork, phases: Phases(s).SpecPhases,
		ledger: func() reviewAttemptLedger { return attemptLedgerFor(WithReviewInventory(s)) },
	}
}
