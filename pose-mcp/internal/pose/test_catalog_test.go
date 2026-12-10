package pose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A test: ref resolves to what each ecosystem names a test, to a tracked test
// file, or to a go test -run pattern that selects a test; an invented name
// resolves to nothing (spec pose-trace-test-refs-resolve).
func TestTraceTestRefsResolveAgainstTheTrackedTests(t *testing.T) {
	root := t.TempDir()
	designDeltaGit(t, root, "init", "-q")
	designDeltaGit(t, root, "config", "user.email", "pose@example.test")
	designDeltaGit(t, root, "config", "user.name", "POSE Test")
	writeReviewFixture(t, root, "api/digest_test.go", "package api\n\nfunc TestDigestStable(t *testing.T) {\n\tt.Run(\"empty input\", func(t *testing.T) {})\n}\n")
	writeReviewFixture(t, root, "web/src/Panel.test.tsx", "it('shows the open obligations', () => {});\n")
	writeReviewFixture(t, root, "tools/test_render.py", "def test_render_plain():\n    pass\n")
	writeReviewFixture(t, root, "core/src/lib.rs", "#[test]\nfn parses_header() {}\n")
	writeReviewFixture(t, root, "api/digest.go", "package api\n\nfunc TestLooksLikeATestButIsNot() {}\n")
	designDeltaGit(t, root, "add", "--", ".")
	designDeltaGit(t, root, "commit", "-q", "-m", "fixture")
	catalog := LoadTestCatalog(root)
	if catalog == nil {
		t.Fatal("no catalog for a Git tree")
	}
	for _, ref := range []string{
		"TestDigestStable", "TestDigestStable/empty_input", "Digest", "shows the open obligations",
		"shows-the-open-obligations", "test_render_plain", "parses_header", "api/digest_test.go",
	} {
		if !catalog.Resolves(ref) {
			t.Errorf("%q did not resolve", ref)
		}
	}
	for _, ref := range []string{"TestDigestStableForever", "TestLooksLikeATestButIsNot", "missing/file_test.go", ""} {
		if catalog.Resolves(ref) {
			t.Errorf("%q resolved but names no test", ref)
		}
	}
	trace := ParseRequirementTrace("## 2. Requirements\n- R1: a\n- R2: b\n\n## 6. Validation\n\n### Requirement trace\n- R1 [satisfied] test:TestDigestStable\n- R2 [satisfied] test:TestABMDesignBasisDigestStable\n")
	if got := strings.Join(UnresolvedTestRefs(trace, catalog), ","); got != "R2 test:TestABMDesignBasisDigestStable" {
		t.Fatalf("unresolved = %q", got)
	}
	if UnresolvedTestRefs(trace, nil) != nil {
		t.Fatal("without Git nothing can be resolved, so nothing is reported")
	}
}

// A nested repository the validation matrix registers as a module, neither
// tracked nor a submodule, still contributes its tests.
func TestTraceTestRefsResolveInNestedModuleRepositories(t *testing.T) {
	root := t.TempDir()
	writeReviewFixture(t, root, "web/src/Roadmap.test.tsx", "it('shows the backlog', () => {});\n")
	for _, dir := range []string{root, root + "/web"} {
		designDeltaGit(t, dir, "init", "-q")
		designDeltaGit(t, dir, "config", "user.email", "pose@example.test")
		designDeltaGit(t, dir, "config", "user.name", "POSE Test")
	}
	designDeltaGit(t, root+"/web", "add", "--", ".")
	designDeltaGit(t, root+"/web", "commit", "-q", "-m", "web")
	writeReviewFixture(t, root, ".gitignore", "web/\n")
	writeReviewFixture(t, root, ".pose/indexes/validation-matrix.json", `{"moduleOverrides":{"web":{"checks":[]}}}`)
	designDeltaGit(t, root, "add", "--", ".")
	designDeltaGit(t, root, "commit", "-q", "-m", "outer")
	if catalog := buildTestCatalog(root, false); catalog == nil || !catalog.Resolves("shows the backlog") || !catalog.Resolves("web/src/Roadmap.test.tsx") {
		t.Fatalf("a registered nested module repository's tests did not resolve: nested=%v", nestedModuleRepositories(root))
	}
	writeReviewFixture(t, root, ".pose/indexes/validation-matrix.json", `{"moduleOverrides":{}}`)
	if catalog := buildTestCatalog(root, false); catalog == nil || catalog.Resolves("shows the backlog") {
		t.Fatal("an unregistered nested repository was read")
	}
}

// A test file written but not yet added to Git names its tests in the
// worktree catalog lint reads, and not in the tracked catalog pose close
// reads; an ignored file names none in either.
func TestTheWorktreeCatalogReadsUntrackedTests(t *testing.T) {
	root := t.TempDir()
	designDeltaGit(t, root, "init", "-q")
	designDeltaGit(t, root, "config", "user.email", "pose@example.test")
	designDeltaGit(t, root, "config", "user.name", "POSE Test")
	writeReviewFixture(t, root, ".gitignore", "scratch/\n")
	designDeltaGit(t, root, "add", "--", ".")
	designDeltaGit(t, root, "commit", "-q", "-m", "root")
	writeReviewFixture(t, root, "pkg/new_test.go", "package pkg\n\nfunc TestWrittenNotAdded(t *testing.T) {}\n")
	writeReviewFixture(t, root, "scratch/ignored_test.go", "package scratch\n\nfunc TestIgnoredScratch(t *testing.T) {}\n")
	if catalog := buildTestCatalog(root, true); catalog == nil || !catalog.Resolves("TestWrittenNotAdded") || catalog.Resolves("TestIgnoredScratch") {
		t.Fatal("the worktree catalog did not read the untracked test, or read the ignored one")
	}
	if catalog := buildTestCatalog(root, false); catalog == nil || catalog.Resolves("TestWrittenNotAdded") {
		t.Fatal("the tracked catalog read an untracked test")
	}
}

// Batch round 20, lint-reads F1/F3: a test written untracked inside a
// registered nested repository is read by the next worktree load in the same
// process; a directory Git cannot list untracked files of is not an empty
// listing.
func TestTheWorktreeCatalogSeesNestedUntrackedTests(t *testing.T) {
	root := t.TempDir()
	writeReviewFixture(t, root, "web/src/a.test.ts", "it('first', () => {});\n")
	for _, dir := range []string{root, root + "/web"} {
		designDeltaGit(t, dir, "init", "-q")
		designDeltaGit(t, dir, "config", "user.email", "pose@example.test")
		designDeltaGit(t, dir, "config", "user.name", "POSE Test")
	}
	designDeltaGit(t, root+"/web", "add", "--", ".")
	designDeltaGit(t, root+"/web", "commit", "-q", "-m", "web")
	writeReviewFixture(t, root, ".gitignore", "web/\n")
	writeReviewFixture(t, root, ".pose/indexes/validation-matrix.json", `{"moduleOverrides":{"web":{"checks":[]}}}`)
	designDeltaGit(t, root, "add", "--", ".")
	designDeltaGit(t, root, "commit", "-q", "-m", "outer")
	if catalog, err := LoadWorktreeTestCatalogChecked(root); err != nil || catalog == nil || !catalog.Resolves("first") {
		t.Fatalf("first load: %v", err)
	}
	writeReviewFixture(t, root, "web/src/b.test.ts", "it('written later', () => {});\n")
	if catalog, err := LoadWorktreeTestCatalogChecked(root); err != nil || catalog == nil || !catalog.Resolves("written later") {
		t.Fatalf("F1: the cached catalog hid a nested untracked test: %v", err)
	}
	if _, ok := gitUntrackedFiles(t.TempDir()); ok {
		t.Fatal("F3: a failed untracked listing read as an empty one")
	}
}

// Batch round 22, LR3-Unavailable: in a Git project a worktree listing that
// fails is an error, not a catalog to skip; outside Git there is none.
func TestAnUnlistableWorktreeIsAnError(t *testing.T) {
	root := t.TempDir()
	designDeltaGit(t, root, "init", "-q")
	writeReviewFixture(t, root, "a_test.go", "package a\n")
	if err := os.WriteFile(filepath.Join(root, ".git", "index"), []byte("not an index"), 0o644); err != nil {
		t.Fatal(err)
	}
	if catalog, err := LoadWorktreeTestCatalogChecked(root); err == nil {
		t.Fatalf("LR3-Unavailable: an unlistable Git worktree gave %v and no error", catalog)
	}
	if catalog, err := LoadWorktreeTestCatalogChecked(t.TempDir()); err != nil || catalog != nil {
		t.Fatalf("outside Git there is no catalog and no error: %v %v", catalog, err)
	}
}

// Batch round 23, N41: a test staged after a first worktree read is read by
// the next one, though the untracked inventory is what it was.
func TestTheWorktreeCatalogSeesAStagedTest(t *testing.T) {
	root := t.TempDir()
	designDeltaGit(t, root, "init", "-q")
	designDeltaGit(t, root, "config", "user.email", "pose@example.test")
	designDeltaGit(t, root, "config", "user.name", "POSE Test")
	writeReviewFixture(t, root, "README.md", "root\n")
	designDeltaGit(t, root, "add", "--", ".")
	designDeltaGit(t, root, "commit", "-q", "-m", "root")
	if _, err := LoadWorktreeTestCatalogChecked(root); err != nil {
		t.Fatal(err)
	}
	writeReviewFixture(t, root, "pkg/staged_test.go", "package pkg\n\nfunc TestStagedAfterTheFirstRead(t *testing.T) {}\n")
	designDeltaGit(t, root, "add", "--", "pkg/staged_test.go")
	catalog, err := LoadWorktreeTestCatalogChecked(root)
	if err != nil || catalog == nil || !catalog.Resolves("TestStagedAfterTheFirstRead") {
		t.Fatalf("N41: the staged test was not read: %v", err)
	}
}

// Batch round 24, N501: a test added to a tracked test file after a first
// worktree read is read by the next one.
func TestTheWorktreeCatalogSeesATestAddedToATrackedFile(t *testing.T) {
	root := t.TempDir()
	designDeltaGit(t, root, "init", "-q")
	designDeltaGit(t, root, "config", "user.email", "pose@example.test")
	designDeltaGit(t, root, "config", "user.name", "POSE Test")
	writeReviewFixture(t, root, "pkg/a_test.go", "package pkg\n\nfunc TestFirst(t *testing.T) {}\n")
	designDeltaGit(t, root, "add", "--", ".")
	designDeltaGit(t, root, "commit", "-q", "-m", "root")
	if _, err := LoadWorktreeTestCatalogChecked(root); err != nil {
		t.Fatal(err)
	}
	writeReviewFixture(t, root, "pkg/a_test.go", "package pkg\n\nfunc TestFirst(t *testing.T) {}\n\nfunc TestAddedLater(t *testing.T) {}\n")
	catalog, err := LoadWorktreeTestCatalogChecked(root)
	if err != nil || catalog == nil || !catalog.Resolves("TestAddedLater") {
		t.Fatalf("N501: the test added to a tracked file was not read: %v", err)
	}
}
