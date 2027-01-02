package delivery_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harne8/pose-mcp/internal/delivery"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// A project's first commit carries its first spec (LR-R4-03).
func TestChangeSetResolvesFromTheFirstCommit(t *testing.T) {
	repo := newRemovalRepo(t)
	repo.write("a.txt", "one\n")
	first := repo.commit("first\n\nPOSE-Spec: alpha")
	repo.write("a.txt", "two\n")
	second := repo.commit("second\n\nPOSE-Spec: alpha")
	set, err := resolveGitChangeSet(repo.root, "alpha", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if set.ResolvedBase != delivery.GitEmptyTree(first) || set.ResolvedHead != second || len(set.Commits) != 2 {
		t.Fatalf("%+v", set)
	}
	if len(set.Paths) != 1 || set.Paths[0].Path != "a.txt" || set.Paths[0].Action != "created" {
		t.Fatalf("paths: %+v", set.Paths)
	}
	if set.DiffDigest == "" {
		t.Fatal("no diff")
	}
}

// A commit with a parent resolves as it always did.
func TestChangeSetFromACommitWithAParentKeepsItsBase(t *testing.T) {
	repo := newRemovalRepo(t)
	repo.write("a.txt", "one\n")
	base := repo.commit("first")
	repo.write("a.txt", "two\n")
	repo.commit("second\n\nPOSE-Spec: alpha")
	set, err := resolveGitChangeSet(repo.root, "alpha", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if set.ResolvedBase != base {
		t.Fatalf("%+v", set)
	}
}

// A shallow boundary has a parent the clone lacks: it is no root, and the
// change set stays unresolved rather than claiming the whole tree as created
// (RAW-R1-B1).
func TestShallowBoundaryIsNotARoot(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			origin := t.TempDir()
			artifactGit(t, origin, "init", "-q", "-b", "main", "--object-format="+format)
			artifactGit(t, origin, "config", "user.email", "pose@example.invalid")
			artifactGit(t, origin, "config", "user.name", "POSE Tests")
			writeArtifactTestFile(t, origin, "a.txt", "first\n")
			artifactGit(t, origin, "add", "-A")
			artifactGit(t, origin, "commit", "-qm", "first")
			writeArtifactTestFile(t, origin, "a.txt", "second\n")
			artifactGit(t, origin, "add", "-A")
			artifactGit(t, origin, "commit", "-qm", "second\n\nPOSE-Spec: alpha")
			shallow := filepath.Join(t.TempDir(), "shallow")
			artifactGit(t, origin, "clone", "-q", "--depth=1", "file://"+origin, shallow)
			if set, err := resolveGitChangeSet(shallow, "alpha", "", ""); err == nil {
				t.Fatalf("a shallow boundary resolved: %+v", set)
			}
			if set, err := resolveGitChangeSet(origin, "alpha", "", ""); err != nil || delivery.IsGitEmptyTree(set.ResolvedBase) || set.Paths[0].Action != "modified" {
				t.Fatalf("the full history: %+v %v", set, err)
			}
		})
	}
}

func TestRootCommitIsReadFromItsObject(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		repo := t.TempDir()
		artifactGit(t, repo, "init", "-q", "-b", "main", "--object-format="+format)
		artifactGit(t, repo, "config", "user.email", "pose@example.invalid")
		artifactGit(t, repo, "config", "user.name", "POSE Tests")
		writeArtifactTestFile(t, repo, "a.txt", "first\n")
		artifactGit(t, repo, "add", "-A")
		artifactGit(t, repo, "commit", "-qm", "first\n\nparent of nothing\n\nPOSE-Spec: alpha")
		first := artifactGit(t, repo, "rev-parse", "HEAD")
		set, err := resolveGitChangeSet(repo, "alpha", "", "")
		if err != nil || set.ResolvedBase != delivery.GitEmptyTree(first) {
			t.Fatalf("%s: %+v %v", format, set, err)
		}
	}
}

// A persisted root base is a valid explicit base (RAW-R2-B1).
func TestExplicitEmptyTreeBaseResolves(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		repo := t.TempDir()
		artifactGit(t, repo, "init", "-q", "-b", "main", "--object-format="+format)
		artifactGit(t, repo, "config", "user.email", "pose@example.invalid")
		artifactGit(t, repo, "config", "user.name", "POSE Tests")
		writeArtifactTestFile(t, repo, "a.txt", "first\n")
		artifactGit(t, repo, "add", "-A")
		artifactGit(t, repo, "commit", "-qm", "first")
		head := artifactGit(t, repo, "rev-parse", "HEAD")
		set, err := resolveGitChangeSet(repo, "alpha", delivery.GitEmptyTree(head), head)
		if err != nil || set.ResolvedBase != delivery.GitEmptyTree(head) || set.ResolvedHead != head || len(set.Commits) != 1 || len(set.Paths) != 1 {
			t.Fatalf("%s: %+v %v", format, set, err)
		}
	}
}

// A message's size says nothing about the header (RAW-R2-B2).
func TestRootWithALargeMessageResolves(t *testing.T) {
	repo := t.TempDir()
	artifactGit(t, repo, "init", "-q", "-b", "main")
	artifactGit(t, repo, "config", "user.email", "pose@example.invalid")
	artifactGit(t, repo, "config", "user.name", "POSE Tests")
	writeArtifactTestFile(t, repo, "a.txt", "first\n")
	artifactGit(t, repo, "add", "-A")
	message := filepath.Join(t.TempDir(), "message")
	if err := os.WriteFile(message, []byte("first\n\n"+strings.Repeat("x", 5*1024*1024)+"\n\nPOSE-Spec: alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	artifactGit(t, repo, "commit", "-q", "-F", message)
	first := artifactGit(t, repo, "rev-parse", "HEAD")
	isRoot, err := delivery.CommitHasNoParent(repository(nil, repo), first)
	if err != nil || !isRoot {
		t.Fatalf("%v %v", isRoot, err)
	}
	set, err := resolveGitChangeSet(repo, "alpha", "", "")
	if err != nil || set.ResolvedBase != delivery.GitEmptyTree(first) {
		t.Fatalf("%+v %v", set, err)
	}
}

// A header that cannot be read says so, and refuses.
func TestUnreadableHeaderRefuses(t *testing.T) {
	repo := t.TempDir()
	artifactGit(t, repo, "init", "-q", "-b", "main")
	if isRoot, err := delivery.CommitHasNoParent(repository(nil, repo), strings.Repeat("a", 40)); isRoot || err == nil {
		t.Fatalf("%v %v", isRoot, err)
	}
}

// An administrative-only commit moves the head but not the material digest; a
// source commit moves both (spec pose-validation-evidence-material-binding).
func TestChangeSetMaterialDigestIgnoresAdministrativeCommits(t *testing.T) {
	repo := newRemovalRepo(t)
	repo.write("a.go", "package a\n")
	repo.commit("code\n\nPOSE-Spec: alpha")
	before, err := resolveGitChangeSet(repo.root, "alpha", "", "")
	if err != nil || before.MaterialDigest == "" {
		t.Fatalf("%v %+v", err, before)
	}
	repo.write(".pose/indexes/spec-graph.json", "{}\n")
	repo.write(".pose/results/delivery-validation.json", "{}\n")
	repo.commit("index\n\nPOSE-Spec: alpha")
	admin, err := resolveGitChangeSet(repo.root, "alpha", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if admin.ResolvedHead == before.ResolvedHead || admin.DiffDigest == before.DiffDigest {
		t.Fatalf("head did not move: %+v", admin)
	}
	if admin.MaterialDigest != before.MaterialDigest {
		t.Fatalf("administrative commit changed the material digest")
	}
	repo.write("a.go", "package a\n\nvar x = 1\n")
	repo.commit("more code\n\nPOSE-Spec: alpha")
	material, err := resolveGitChangeSet(repo.root, "alpha", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if material.MaterialDigest == before.MaterialDigest {
		t.Fatal("material commit kept the digest")
	}
}

// A symlink replacing an administrative record is material, and an explicit
// range carries a digest too.
func TestChangeSetMaterialDigestSeesSymlinksAndRanges(t *testing.T) {
	repo := newRemovalRepo(t)
	repo.write("a.go", "package a\n")
	base := repo.commit("code\n\nPOSE-Spec: alpha")
	repo.write(".pose/indexes/x.json", "{}\n")
	repo.commit("index\n\nPOSE-Spec: alpha")
	before, err := resolveGitChangeSet(repo.root, "alpha", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(repo.root, ".pose/indexes/x.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../a.go", filepath.Join(repo.root, ".pose/indexes/x.json")); err != nil {
		t.Fatal(err)
	}
	repo.commit("link\n\nPOSE-Spec: alpha")
	after, err := resolveGitChangeSet(repo.root, "alpha", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if before.MaterialDigest == "" || after.MaterialDigest == before.MaterialDigest {
		t.Fatalf("symlink in an administrative class kept the digest: %q %q", before.MaterialDigest, after.MaterialDigest)
	}
	ranged, err := resolveGitChangeSet(repo.root, "alpha", base, "HEAD")
	if err != nil || ranged.MaterialDigest == "" {
		t.Fatalf("range set has no material digest: %v %+v", err, ranged)
	}
}

// A later commit without the trailer that changes an observed path moves the
// digest: the tree read is the checkout's, not the set's last commit.
func TestChangeSetMaterialDigestReadsTheCheckoutTree(t *testing.T) {
	repo := newRemovalRepo(t)
	repo.write("a.go", "package a\n")
	repo.commit("code\n\nPOSE-Spec: alpha")
	before, err := resolveGitChangeSet(repo.root, "alpha", "", "")
	if err != nil {
		t.Fatal(err)
	}
	repo.write("a.go", "package a\n\nvar sneaky = 1\n")
	repo.commit("someone else touches an observed path")
	after, err := resolveGitChangeSet(repo.root, "alpha", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if after.MaterialDigest == before.MaterialDigest {
		t.Fatal("an untrailered commit on an observed path kept the digest")
	}
	repo.write(".pose/indexes/validation-matrix.json", "{}\n")
	repo.commit("matrix changes without the trailer")
	matrix, err := resolveGitChangeSet(repo.root, "alpha", "", "")
	if err != nil || matrix.MaterialDigest == after.MaterialDigest {
		t.Fatalf("a matrix change kept the digest: %v", err)
	}
}

// A shallow checkout never binds evidence.
func TestChangeSetMaterialDigestIsUnreadableInAShallowCheckout(t *testing.T) {
	origin := t.TempDir()
	artifactGit(t, origin, "init", "-q", "-b", "main")
	artifactGit(t, origin, "config", "user.email", "pose@example.invalid")
	artifactGit(t, origin, "config", "user.name", "POSE Tests")
	writeArtifactTestFile(t, origin, "a.txt", "first\n")
	artifactGit(t, origin, "add", "-A")
	artifactGit(t, origin, "commit", "-qm", "first")
	writeArtifactTestFile(t, origin, "a.txt", "second\n")
	artifactGit(t, origin, "add", "-A")
	artifactGit(t, origin, "commit", "-qm", "second\n\nPOSE-Spec: alpha")
	shallow := filepath.Join(t.TempDir(), "shallow")
	artifactGit(t, origin, "clone", "-q", "--depth=1", "file://"+origin, shallow)
	git := func(limit int, args ...string) ([]byte, error) { return delivery.DirectOutput(shallow, limit, args...) }
	paths := []posemodel.ObservedPath{{Action: "modified", Path: "a.txt"}}
	if got := delivery.MaterialSetDigestAt(repository(nil, shallow), git, "HEAD", delivery.MaterialInputsOf(paths)); got != posemodel.MaterialDigestUnreadable {
		t.Fatalf("shallow checkout: %q", got)
	}
	whole := func(limit int, args ...string) ([]byte, error) { return delivery.DirectOutput(origin, limit, args...) }
	if got := delivery.MaterialSetDigestAt(repository(nil, origin), whole, "HEAD", delivery.MaterialInputsOf(paths)); got == "" || got == posemodel.MaterialDigestUnreadable {
		t.Fatalf("complete checkout: %q", got)
	}
}

// The shallow answer follows the checkout: unshallowing it drops the cache.
func TestShallowAnswerFollowsTheCheckout(t *testing.T) {
	origin := t.TempDir()
	artifactGit(t, origin, "init", "-q", "-b", "main")
	artifactGit(t, origin, "config", "user.email", "pose@example.invalid")
	artifactGit(t, origin, "config", "user.name", "POSE Tests")
	writeArtifactTestFile(t, origin, "a.txt", "first\n")
	artifactGit(t, origin, "add", "-A")
	artifactGit(t, origin, "commit", "-qm", "first")
	writeArtifactTestFile(t, origin, "a.txt", "second\n")
	artifactGit(t, origin, "add", "-A")
	artifactGit(t, origin, "commit", "-qm", "second")
	clone := filepath.Join(t.TempDir(), "clone")
	artifactGit(t, origin, "clone", "-q", "--depth=1", "file://"+origin, clone)
	git := func(limit int, args ...string) ([]byte, error) { return delivery.DirectOutput(clone, limit, args...) }
	if shallow, err := delivery.RepositoryIsShallow(git, clone); err != nil || !shallow {
		t.Fatalf("shallow clone: %v %v", shallow, err)
	}
	artifactGit(t, clone, "fetch", "-q", "--unshallow")
	if shallow, err := delivery.RepositoryIsShallow(git, clone); err != nil || shallow {
		t.Fatalf("after unshallow: %v %v", shallow, err)
	}
}

// Create, then move into an administrative class: the destination stays
// material through the merge of the commits' observations, so a later edit of it
// moves the digest.
func TestChangeSetMaterialDigestKeepsAMovedFileMaterial(t *testing.T) {
	repo := newRemovalRepo(t)
	repo.write("a.go", "package a\n")
	repo.commit("create\n\nPOSE-Spec: alpha")
	if err := os.MkdirAll(filepath.Join(repo.root, ".pose", "results"), 0o755); err != nil {
		t.Fatal(err)
	}
	artifactGit(t, repo.root, "mv", "a.go", ".pose/results/a.go")
	repo.commit("move into a class\n\nPOSE-Spec: alpha")
	moved, err := resolveGitChangeSet(repo.root, "alpha", "", "")
	if err != nil {
		t.Fatal(err)
	}
	repo.write(".pose/results/a.go", "package a\n\nvar edited = 1\n")
	repo.commit("edit the destination\n\nPOSE-Spec: alpha")
	edited, err := resolveGitChangeSet(repo.root, "alpha", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if moved.MaterialDigest == "" || moved.MaterialDigest == edited.MaterialDigest {
		t.Fatalf("editing a file moved into an administrative class kept the digest: %q %q", moved.MaterialDigest, edited.MaterialDigest)
	}
}

// A copy of a tracked file the change set never touched stays material, so a
// later edit of the copy moves the digest.
func TestChangeSetMaterialDigestSeesACopyOfAnUntouchedSource(t *testing.T) {
	repo := newRemovalRepo(t)
	repo.write("src/helper.go", "package src\n")
	repo.commit("untouched source")
	if err := os.MkdirAll(filepath.Join(repo.root, ".pose", "results"), 0o755); err != nil {
		t.Fatal(err)
	}
	repo.write(".pose/results/helper.go", "package src\n")
	repo.commit("copy into a class\n\nPOSE-Spec: alpha")
	copied, err := resolveGitChangeSet(repo.root, "alpha", "", "")
	if err != nil {
		t.Fatal(err)
	}
	repo.write(".pose/results/helper.go", "package src\n\nvar edited = 1\n")
	repo.commit("edit the copy\n\nPOSE-Spec: alpha")
	edited, err := resolveGitChangeSet(repo.root, "alpha", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if copied.MaterialDigest == "" || copied.MaterialDigest == edited.MaterialDigest {
		t.Fatalf("editing a copy of an untouched source kept the digest: %q %q", copied.MaterialDigest, edited.MaterialDigest)
	}
}

// An explicit range carries the intermediate renames too: a data file created
// and then moved into an administrative class stays material.
func TestChangeSetMaterialDigestKeepsAMovedFileMaterialInARange(t *testing.T) {
	repo := newRemovalRepo(t)
	repo.write("base.txt", "base\n")
	base := repo.commit("base")
	repo.write("data.txt", "data\n")
	repo.commit("create")
	if err := os.MkdirAll(filepath.Join(repo.root, ".pose", "results"), 0o755); err != nil {
		t.Fatal(err)
	}
	artifactGit(t, repo.root, "mv", "data.txt", ".pose/results/data.txt")
	repo.commit("move into a class")
	moved, err := resolveGitChangeSet(repo.root, "alpha", base, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	repo.write(".pose/results/data.txt", "edited\n")
	repo.commit("edit the destination")
	edited, err := resolveGitChangeSet(repo.root, "alpha", base, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if moved.MaterialDigest == "" || moved.MaterialDigest == edited.MaterialDigest {
		t.Fatalf("a range lost the rename into a class: %q %q", moved.MaterialDigest, edited.MaterialDigest)
	}
}

func TestAttentionMaterialGraphMatchesIndividualTrees(t *testing.T) {
	repo := newRemovalRepo(t)
	repo.write("dir/a [1].go", "one\n")
	repo.write("dir/other", "two\n")
	head := repo.commit("fixture")
	repo.write("dir/other", "later\n")
	repo.commit("moved")
	sets := []posemodel.ChangeSet{
		{MaterialDigest: "indexed", MaterialInputs: &posemodel.MaterialInputs{Names: []string{"dir/a [1].go", "missing"}}},
		{MaterialDigest: "indexed", MaterialInputs: &posemodel.MaterialInputs{Names: []string{"dir/other", "missing"}}},
	}
	calls := 0
	fail := false
	git := func(limit int, args ...string) ([]byte, error) {
		if args[0] == "ls-tree" {
			if limit != 8<<20 || args[2] != head {
				t.Fatal(limit, args)
			}
			calls++
			if fail && calls == 1 {
				return nil, os.ErrPermission
			}
		}
		return delivery.DirectOutput(repo.root, limit, args...)
	}
	want := func(in posemodel.MaterialInputs) string {
		return delivery.MaterialSetDigestAt(repository(nil, repo.root), func(limit int, args ...string) ([]byte, error) {
			return delivery.DirectOutput(repo.root, limit, args...)
		}, head, in)
	}
	for _, fallback := range []bool{false, true} {
		calls, fail = 0, fallback
		read := delivery.MaterialGraphReader(repository(nil, repo.root), git, head, sets)
		if calls != 0 {
			t.Fatal("eager lookup")
		}
		for _, set := range sets {
			in := *set.MaterialInputs
			if got := read(in); got == posemodel.MaterialDigestUnreadable || got != want(in) {
				t.Fatal(got, want(in))
			}
		}
		expected := 1
		if fallback {
			expected = 3
		}
		if calls != expected {
			t.Fatalf("fallback=%t, calls=%d", fallback, calls)
		}
	}
	for _, name := range []string{"dir", "dir/../other", "bad\nname", ".", strings.Repeat("a", 129<<10)} {
		sets[1].MaterialInputs.Names = []string{name}
		calls = 0
		if delivery.MaterialGraphTree(git, head, sets) != nil || calls != 0 {
			t.Fatalf("batched %q", name[:min(32, len(name))])
		}
	}
}
