package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 28, Close9StagedObservation: a staged state that cannot be
// observed stops the commit before anything is added or reset.
func TestAnUnobservableIndexStopsTheCommitUntouched(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "t@example.invalid"}, {"config", "user.name", "t"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(root, ".git", "index")
	if err := os.WriteFile(index, []byte("not an index"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := commitPaths(root, []string{"a.txt"}, "subject", "alpha")
	if err == nil || !strings.Contains(err.Error(), "staged paths cannot be read") {
		t.Fatalf("Close9StagedObservation: the failed observation was not the call's error: %v", err)
	}
	if raw, _ := os.ReadFile(index); string(raw) != "not an index" {
		t.Fatal("Close9StagedObservation: the index was touched after a failed observation")
	}
}

// TestAnIndexCommitTakesOnlyTheIndexSet covers spec
// pose-index-commits-carry-pose-index R1: the batch and close producers
// refuse to put anything but the index set in a POSE-Index commit.
func TestAnIndexCommitTakesOnlyTheIndexSet(t *testing.T) {
	t.Parallel()
	root := commitFixtureRepo(t)
	if _, err := commitIndexPaths(root, []string{"a.txt"}, "chore(pose): index"); err == nil || !strings.Contains(err.Error(), "not a file of the index set") {
		t.Fatalf("R1: a file outside the index set went in an index commit: %v", err)
	}
}
