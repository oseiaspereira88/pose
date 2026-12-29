package pose

type ActivityWriter struct {
	root      string
	projectID func(string) string
}

func Activities(s Store) ActivityWriter {
	return ActivityWriter{root: s.Root, projectID: func(dir string) string { return activityProjectID(s, dir) }}
}

type RunWriter struct {
	root     string
	files    Files
	evidence EvidenceLedger
	activity func(string, string, string, map[string]string, ...string) error
}

func RunWrites(s Store) RunWriter {
	return RunWriter{root: s.Root, files: FilesOrNative(s.FS), evidence: Evidence(s), activity: Activities(s).recordActivityAt}
}
