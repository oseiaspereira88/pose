package cli

import (
	"path"
	"path/filepath"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// repoInstancePath is the path, from this package, of an artifact of the
// pose-dist instance named by its layout-1 path under .pose/, in the layout
// the instance declares.
func repoInstancePath(parts ...string) string {
	return posemodel.InstancePath(filepath.Join("..", "..", ".."), path.Join(parts...))
}

// repoRefPath is the path, from this package, of a project-relative path
// read from data (".pose/adr/x.md"), resolved for the instance's layout.
func repoRefPath(rel string) string {
	root := filepath.Join("..", "..", "..")
	return filepath.Join(root, filepath.FromSlash(posemodel.ResolveInstanceRef(root, rel)))
}
