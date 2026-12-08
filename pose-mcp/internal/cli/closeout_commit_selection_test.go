package cli

import (
	"reflect"
	"testing"
)

// Batch round 15, close-orders N3: the close commits only instance records it
// wrote or the generated indexes it read; a source file changed while it ran,
// and a validation matrix left dirty before it, are not its own.
func TestACloseCommitsOnlyWhatItOwns(t *testing.T) {
	root := t.TempDir()
	writeCloseoutCLIFile(t, root, ".pose/indexes/validation-matrix.json", "{}\n")
	writeCloseoutCLIFile(t, root, ".pose/indexes/spec-graph.json", "{}\n")
	dirtyBefore := map[string]string{
		".pose/indexes/validation-matrix.json": closeoutFileDigest(root, ".pose/indexes/validation-matrix.json"),
		".pose/indexes/spec-graph.json":        closeoutFileDigest(root, ".pose/indexes/spec-graph.json"),
	}
	changed := []string{".pose/indexes/spec-graph.json", ".pose/indexes/validation-matrix.json", ".pose/specs/2026-12-08-x.md", "pose-mcp/main.go"}
	paths, left := closeoutCommitSelection(root, changed, dirtyBefore)
	if want := []string{".pose/indexes/spec-graph.json", ".pose/specs/2026-12-08-x.md"}; !reflect.DeepEqual(paths, want) {
		t.Fatalf("committed %v, want %v", paths, want)
	}
	if want := []string{".pose/indexes/validation-matrix.json", "pose-mcp/main.go"}; !reflect.DeepEqual(left, want) {
		t.Fatalf("left %v, want %v", left, want)
	}
}
