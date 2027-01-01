package delivery

import (
	"errors"
	"strings"
	"testing"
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
		set := at(root).baselineAncestorsOf(base, git)
		if !set[base] || !set[older] || set[strings.Repeat("c", 40)] {
			t.Fatalf("R1: the ancestors: %v", set)
		}
	}
	if calls != 1 {
		t.Fatalf("R1: the baseline was listed %d times", calls)
	}
	if at(root).baselineAncestorsOf("main", git) != nil || calls != 1 {
		t.Fatal("R1: a baseline that is not a full id was listed")
	}
	failing := func(int, ...string) ([]byte, error) { return nil, errors.New("boom") }
	if at(t.TempDir()).baselineAncestorsOf(base, failing) != nil {
		t.Fatal("R1: a failed listing answered")
	}
	missing := func(int, ...string) ([]byte, error) { return []byte(older + "\n"), nil }
	if at(t.TempDir()).baselineAncestorsOf(base, missing) != nil {
		t.Fatal("R1: a listing without the baseline answered")
	}
}
