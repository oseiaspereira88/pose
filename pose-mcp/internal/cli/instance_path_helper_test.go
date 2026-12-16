package cli

import (
	"path"
	"path/filepath"
	"strconv"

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

// instRel is instPath relative to root, with forward slashes, as a report
// names it.
func instRel(root string, parts ...string) string {
	posemodel.ForgetInstanceLayoutVersion(root)
	return posemodel.InstanceRel(root, path.Join(parts...))
}

// layoutSchema is the schema version root's layout carries: 1 in layout 1,
// 2 in layout 2 (spec pose-instance-layout-switch R7).
func layoutSchema(root string) string {
	posemodel.ForgetInstanceLayoutVersion(root)
	return strconv.Itoa(posemodel.SchemaVersionOfLayout(posemodel.InstanceLayoutVersion(root)))
}

// repoInstanceFile is a file of this repository's own instance, where its
// layout keeps it (spec pose-instance-layout-switch R2).
func repoInstanceFile(v1 string) string {
	return posemodel.InstancePath(filepath.Join("..", "..", ".."), v1)
}
