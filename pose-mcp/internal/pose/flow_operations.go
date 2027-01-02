package pose

import cfg "github.com/harne8/pose-mcp/internal/settings"

type FlowReader struct {
	root      string
	files     Files
	prepare   func() (FlowReader, error)
	list      func(string, string) ([]Spec, error)
	spec      func(string) (*Spec, error)
	projectID func() (string, error)
	estimate  func(string, map[string]Spec) (workGraph, error)
	// estimateIn selects the work of a scope in another catalogue.
	estimateIn func(func(string) (*Roadmap, error), string, map[string]Spec) ([]string, error)
	phases     func(string) (PhaseReport, error)
	ledger     func() reviewAttemptLedger
	settings   func() (cfg.ProjectSettings, error)
	runs       RunLedger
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
		estimate: closeoutMembersFor(s).estimateGraph, settings: SettingsReader(s).Load, runs: func() ([]ReviewRun, []string, error) { return ReviewRuns(s).ReadReviewRuns("") }, phases: Phases(s).SpecPhases,
		estimateIn: func(roadmap func(string) (*Roadmap, error), scope string, all map[string]Spec) ([]string, error) {
			members := closeoutMembersFor(s)
			members.roadmap = roadmap
			return members.estimateWork(scope, all)
		},
		ledger: func() reviewAttemptLedger { return attemptLedgerFor(WithReviewInventory(s)) },
	}
}
