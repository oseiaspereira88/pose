package cli

import (
	"path/filepath"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// instanceRefPath is the absolute path of a project-relative path written in
// the layout-1 vocabulary (the delivery policy, say), resolved for the
// layout root declares, for callers that use the os package directly instead
// of the operation's files (spec pose-instance-layout-docs-and-scaffold).
func instanceRefPath(root, rel string) string {
	return filepath.Join(root, filepath.FromSlash(posemodel.ResolveInstanceRef(root, filepath.ToSlash(rel))))
}
