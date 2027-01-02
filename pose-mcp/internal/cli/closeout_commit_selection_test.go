package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// Batch round 15, close-orders N3: the close commits only instance records it
// wrote; a source file changed while it ran,
// and a validation matrix left dirty before it, are not its own.
func TestACloseCommitsOnlyWhatItOwns(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeCloseoutCLIFile(t, root, ".pose/indexes/validation-matrix.json", "{}\n")
	writeCloseoutCLIFile(t, root, ".pose/indexes/spec-graph.json", "{}\n")
	dirtyBefore := map[string]string{
		".pose/indexes/validation-matrix.json": closeoutFileDigest(root, ".pose/indexes/validation-matrix.json"),
		".pose/indexes/spec-graph.json":        closeoutFileDigest(root, ".pose/indexes/spec-graph.json"),
	}
	changed := []string{".pose/indexes/spec-graph.json", ".pose/indexes/validation-matrix.json", ".pose/specs/2026-12-08-x.md", "pose-mcp/main.go"}
	paths, left := closeoutCommitSelection(root, changed, dirtyBefore)
	// Batch round 24, N506: an index dirty before the close and outside
	// the generation the descriptor names (here there is none) is not the
	// close's: directory membership is not enough.
	if want := []string{".pose/specs/2026-12-08-x.md"}; !reflect.DeepEqual(paths, want) {
		t.Fatalf("committed %v, want %v", paths, want)
	}
	if want := []string{".pose/indexes/spec-graph.json", ".pose/indexes/validation-matrix.json", "pose-mcp/main.go"}; !reflect.DeepEqual(left, want) {
		t.Fatalf("left %v, want %v", left, want)
	}
}

// Batch round 28, Close9FileObservation: a close output whose content
// cannot be read is left, never committed as the close's, and a baseline
// that cannot observe a dirty file's content fails closed.
func TestUnobservableContentIsNeverTheClosesOwn(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root reads unreadable files")
	}
	root := t.TempDir()
	rel := ".pose/specs/2026-12-08-x.md"
	writeCloseoutCLIFile(t, root, rel, "x\n")
	if err := os.Chmod(filepath.Join(root, rel), 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(filepath.Join(root, rel), 0o644)
	paths, left := closeoutCommitSelection(root, []string{rel}, nil)
	if len(paths) != 0 || !reflect.DeepEqual(left, []string{rel}) {
		t.Fatalf("Close9FileObservation: unreadable content was selected: %v %v", paths, left)
	}
}
