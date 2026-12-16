package cli

import (
	"path"
	"path/filepath"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// instPath is where root's layout keeps a .pose/ path named in the layout-1
// vocabulary: a fresh install is born in layout 2 (spec
// pose-instance-layout-switch R1), and a test that reads or writes what an
// install made finds it there. The remembered layout is read again, since a
// test may ask before and after the install declares it.
func instPath(root string, parts ...string) string {
	posemodel.ForgetInstanceLayoutVersion(root)
	return posemodel.InstancePath(root, path.Join(parts...))
}

// instRef is a fixture path named in the layout-1 vocabulary, joined to root
// where root's layout keeps it; a path outside .pose/ is joined as written.
func instRef(root, rel string) string {
	posemodel.ForgetInstanceLayoutVersion(root)
	return filepath.Join(root, filepath.FromSlash(posemodel.ResolveInstanceRef(root, filepath.ToSlash(rel))))
}
