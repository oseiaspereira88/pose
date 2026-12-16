// Package distsource maps the pose-dist checkout onto the embedded scaffold.
// The checkout is an instance in its own layout; the scaffold keeps every
// .pose/ path in the layout-1 vocabulary the installer translates for the
// target's layout (spec pose-instance-layout-switch R2). The generator and
// the drift test share this mapping so they cannot drift from each other.
//
// It is its own package because it reads the instance layout: the scaffold
// package itself must not import internal/pose, whose tests import it.
package distsource

import (
	"path/filepath"
	"strings"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	"github.com/harne8/pose-mcp/internal/scaffold/distpolicy"
)

// Rel returns the scaffold path of a file of the checkout (slash-separated,
// relative to root) and whether the scaffold embeds it. A barrier file is
// never embedded: it marks where this checkout's layout-1 directory was.
func Rel(root, rel string) (string, bool) {
	rel = filepath.ToSlash(rel)
	if strings.HasPrefix(rel, ".pose/") {
		if posemodel.IsLayoutMarker(filepath.Join(root, filepath.FromSlash(rel))) {
			return "", false
		}
		rel = posemodel.LayoutV1Path(rel)
	}
	return rel, distpolicy.IsIncluded(rel)
}

// Descend reports whether a directory of the checkout can hold an embedded
// file. Under .pose/ every directory is walked: a layout-2 directory name is
// not the layout-1 name the allowlist is written in.
func Descend(rel string) bool {
	rel = filepath.ToSlash(rel)
	if rel == ".pose" || strings.HasPrefix(rel, ".pose/") {
		return true
	}
	return distpolicy.IsIncluded(rel)
}
