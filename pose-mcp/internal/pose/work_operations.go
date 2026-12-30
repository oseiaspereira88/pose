package pose

import cfg "github.com/harne8/pose-mcp/internal/settings"

type ReadinessReader struct {
	root            string
	files           Files
	spec            func(string) (*Spec, error)
	milestoneReason func(string) string
	closed          func(ArtifactResolver, string, ArtifactResolution) (bool, string)
	obligations     func(ObligationQuery) (ObligationReport, error)
}

func ReadinessFor(s Store) ReadinessReader {
	return ReadinessReader{
		root: s.Root, files: FilesOrNative(s.FS), spec: Specs(s).Get,
		milestoneReason: func(ref string) string { return scopeLifecycleFor(s).milestoneWaitingReason(ref) },
		closed: func(r ArtifactResolver, project string, resolved ArtifactResolution) (bool, string) {
			return AggregateFor(s).AggregateDependencyClosed(r, project, resolved)
		},
		obligations: func(q ObligationQuery) (ObligationReport, error) { return ObligationsFor(s).ProjectObligations(q) },
	}
}

type WorkPlanner struct {
	root        string
	files       Files
	spec        func(string) (*Spec, error)
	visit       func(func(Spec) error) ([]Spec, error)
	preview     func(string) (StartPlan, error)
	start       func(string) (StartRecord, bool, error)
	obligations func(ObligationQuery) (ObligationReport, error)
	closeout    func(string) (CloseoutState, error)
	settings    cfg.Reader
	ready       func(string) (*Readiness, error)
	busy        func(map[string]bool) error
	projectID   func() (string, error)
	claim       func(NextWork, string) (NextWork, error)
	statuses    func() (map[string]string, error)
}

// WorkFor binds the queue to its project. ClaimNextWork recomputes the
// selection under the write guard before recording any reservation.
func WorkFor(s Store) WorkPlanner {
	catalogue := Specs(s)
	starts := Starts(s)
	return WorkPlanner{
		root: s.Root, files: FilesOrNative(s.FS), spec: catalogue.Get, visit: catalogue.Visit,
		preview: starts.PreviewStart, start: starts.GetStartRecord,
		obligations: ObligationsFor(s).ProjectObligations, closeout: Closeouts(s).GetCloseoutState,
		settings: SettingsReader(s), ready: ReadinessFor(s).SpecReadiness,
		busy:      func(b map[string]bool) error { return busyReviewReservations(s, b) },
		projectID: ProjectFor(s.Root, s.FS).WriteProjectID,
		claim:     func(item NextWork, agent string) (NextWork, error) { return ClaimNextWork(s, item, agent) },
		statuses:  specDependencyReaderFor(s).specStatuses,
	}
}
