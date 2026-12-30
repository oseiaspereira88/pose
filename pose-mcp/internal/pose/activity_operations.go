package pose

type ActivityWriter struct {
	root      string
	projectID string
}

func Activities(root, project string) ActivityWriter {
	return ActivityWriter{root: root, projectID: project}
}

type RunWriter struct {
	root     string
	files    Files
	evidence EvidenceLedger
	activity func(string, string, string, map[string]string, ...string) error
}

func RunWrites[S readInput](input S) RunWriter {
	s := projectRead(input)
	return RunWriter{root: s.Root, files: FilesOrNative(s.FS), evidence: Evidence(s), activity: Activities(s.Root, s.Federation.ProjectID).recordActivityAt}
}
