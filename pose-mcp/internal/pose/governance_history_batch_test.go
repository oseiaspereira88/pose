package pose

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestGovernanceHistoryMergeEquivalence(t *testing.T) {
	a, b, c := ".pose/specs/a.md", ".pose/specs/b.md", ".pose/specs/c.md"
	root := snapshotRepo(t, map[string]string{a: "a", b: "b", c: "c"})
	git := func(args ...string) string { return snapshotTestGit(t, root, args...) }
	edit := func(path, value string) {
		if err := os.WriteFile(filepath.Join(root, path), []byte(value), 0644); err != nil {
			t.Fatal(err)
		}
		git("add", path)
		git("commit", "-qm", value)
	}
	git("branch", "side")
	git("checkout", "-qb", "first")
	edit(a, "first")
	edit(b, "touch")
	edit(b, "b")
	git("checkout", "side")
	edit(c, "side")
	git("checkout", "first")
	git("merge", "--no-commit", "side")
	git("checkout", "side", "--", a)
	git("commit", "-qm", "merge")
	s := &governanceReadViewGitState{}
	for i, path := range []string{a, b, c, b, a, c, ".pose/specs/*.md"} {
		args := []string{"log", "-1", "--format=%H", "--", path}
		_, got := s.lastChange(context.Background(), FilesOrNative(nil), root, args)
		if (got != "") != (i == 3) {
			t.Fatalf("%s: unexpected batch result %q", path, got)
		}
		if got == "" {
			got = git(args...)
		}
		if want := git(args...); got != want {
			t.Fatalf("%s got %s want %s", path, got, want)
		}
	}
}
