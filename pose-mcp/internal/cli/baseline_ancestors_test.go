package cli

import (
	"errors"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// TestTheBaselineAncestorsAreListedOnce covers spec
// pose-delivery-graph-asks-git-once R1: a baseline named by its full id is
// listed once per process and answers every commit; one named otherwise, a
// listing that fails or one that omits the baseline itself leaves the caller
// asking per commit.
func TestTheBaselineAncestorsAreListedOnce(t *testing.T) {
	base := strings.Repeat("a", 40)
	older := strings.Repeat("b", 40)
	calls := 0
	git := func(_ int, args ...string) ([]byte, error) {
		calls++
		if args[0] != "rev-list" || args[1] != base {
			t.Fatalf("R1: unexpected git %v", args)
		}
		return []byte(base + "\n" + older + "\n"), nil
	}
	root := t.TempDir()
	for i := 0; i < 3; i++ {
		set := baselineAncestorsOf(root, base, git)
		if !set[base] || !set[older] || set[strings.Repeat("c", 40)] {
			t.Fatalf("R1: the ancestors: %v", set)
		}
	}
	if calls != 1 {
		t.Fatalf("R1: the baseline was listed %d times", calls)
	}
	if baselineAncestorsOf(root, "main", git) != nil || calls != 1 {
		t.Fatal("R1: a baseline that is not a full id was listed")
	}
	failing := func(int, ...string) ([]byte, error) { return nil, errors.New("boom") }
	if baselineAncestorsOf(t.TempDir(), base, failing) != nil {
		t.Fatal("R1: a failed listing answered")
	}
	missing := func(int, ...string) ([]byte, error) { return []byte(older + "\n"), nil }
	if baselineAncestorsOf(t.TempDir(), base, missing) != nil {
		t.Fatal("R1: a listing without the baseline answered")
	}
}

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
	got := preBaselinePathsOf(nil, root, git, []string{"eeeeeee"}, [][]posemodel.ObservedPath{paths}, paths)
	if asked != 1 || len(got) != 1 || got[0] != "internal/a.go" {
		t.Fatalf("R1: a short commit name: asked %d, pre-baseline %v", asked, got)
	}
}
