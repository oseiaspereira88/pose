package pose

import "testing"

// Batch round 26, N7-CatalogCoverage: through the checked, cached loaders,
// the worktree catalog and the tracked one stay apart in one process in
// either order, and an ignored test resolves in neither.
func TestTheCachedCatalogsKeepTheirModesApart(t *testing.T) {
	for _, worktreeFirst := range []bool{true, false} {
		root := t.TempDir()
		designDeltaGit(t, root, "init", "-q")
		designDeltaGit(t, root, "config", "user.email", "pose@example.test")
		designDeltaGit(t, root, "config", "user.name", "POSE Test")
		writeReviewFixture(t, root, ".gitignore", "scratch/\n")
		writeReviewFixture(t, root, "pkg/old_test.go", "package pkg\n\nfunc TestCommitted(t *testing.T) {}\n")
		designDeltaGit(t, root, "add", "--", ".")
		designDeltaGit(t, root, "commit", "-q", "-m", "root")
		writeReviewFixture(t, root, "pkg/new_test.go", "package pkg\n\nfunc TestWrittenNotAdded(t *testing.T) {}\n")
		writeReviewFixture(t, root, "scratch/ignored_test.go", "package scratch\n\nfunc TestIgnoredScratch(t *testing.T) {}\n")
		load := []func(string) (*TestCatalog, error){LoadTestCatalogChecked, LoadWorktreeTestCatalogChecked}
		if worktreeFirst {
			load[0], load[1] = load[1], load[0]
		}
		for i, f := range load {
			catalog, err := f(root)
			if err != nil || catalog == nil || !catalog.Resolves("TestCommitted") {
				t.Fatalf("load %d (worktree first: %t): %v", i, worktreeFirst, err)
			}
			worktree := (i == 0) == worktreeFirst
			if catalog.Resolves("TestWrittenNotAdded") != worktree {
				t.Fatalf("worktree first %t, load %d: the untracked test resolves %t, want %t", worktreeFirst, i, !worktree, worktree)
			}
			if catalog.Resolves("TestIgnoredScratch") {
				t.Fatalf("worktree first %t, load %d: an ignored test resolved", worktreeFirst, i)
			}
		}
	}
}
