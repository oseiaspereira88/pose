//go:build unix

package pose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 33, N9: a spec folder that cannot be searched hides whatever
// it holds: the measure says so instead of taking it for no owner.
func TestAnUnsearchableSpecFolderIsSaid(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root searches every folder")
	}
	root, _ := specNeedRepo(t)
	dir := filepath.Join(root, ".pose", "specs", "2026-01-01-hidden")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "spec.md"), []byte("---\nslug: hidden\nstatus: in-progress\n---\n"), 0o644)
	if err := os.Chmod(dir, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	need, err := Needs(Store{Root: root}).SpecNeedFor("tree", []string{"lib/x.go"})
	if err != nil {
		t.Fatal(err)
	}
	for _, why := range need.Incomplete {
		if strings.Contains(why, "2026-01-01-hidden") {
			return
		}
	}
	t.Fatalf("N9: an unsearchable spec folder was taken for no owner: %+v", need.Incomplete)
}
