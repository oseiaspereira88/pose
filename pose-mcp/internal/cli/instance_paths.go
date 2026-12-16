package cli

import (
	"path"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// instanceFile is where root's layout keeps a .pose/ path named in the
// layout-1 vocabulary, for a caller that reads or writes the filesystem
// directly rather than through the engine's files, which resolve it
// themselves (spec pose-instance-layout-switch R1).
func instanceFile(root string, v1 ...string) string {
	return posemodel.InstancePath(root, path.Join(v1...))
}

// instanceRel is instanceFile relative to root, with forward slashes, as a
// report names it.
func instanceRel(root string, v1 ...string) string {
	return posemodel.InstanceRel(root, path.Join(v1...))
}
