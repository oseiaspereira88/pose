package delivery_test

import (
	"strings"
	"testing"

	"github.com/harne8/pose-mcp/internal/delivery"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// TestACommitNotNamedInFullIsAskedForItself covers R1: the listing answers
// only a commit named by its full id; another name is asked of git as
// before.
func TestACommitNotNamedInFullIsAskedForItself(t *testing.T) {
	root := t.TempDir()
	base := strings.Repeat("d", 40)
	setHistoryBaseline(t, root, base, "")
	asked := 0
	git := func(_ int, args ...string) ([]byte, error) {
		switch args[0] {
		case "rev-list":
			return []byte(base + "\n" + strings.Repeat("e", 40) + "\n"), nil
		case "merge-base":
			asked++
			return nil, nil
		}
		t.Fatalf("unexpected git %v", args)
		return nil, nil
	}
	paths := []posemodel.ObservedPath{{Action: "modified", Path: "internal/a.go"}}
	got := delivery.PreBaselinePaths(repository(nil, root), git, []string{"eeeeeee"}, [][]posemodel.ObservedPath{paths}, paths)
	if asked != 1 || len(got) != 1 || got[0] != "internal/a.go" {
		t.Fatalf("R1: a short commit name: asked %d, pre-baseline %v", asked, got)
	}
}
