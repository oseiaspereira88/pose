package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch review round 3 of pose-review-dispatch-materializes-sealed-gitlinks,
// F2: a partial clone is recognized, and its missing history is not fetched
// by the engine, which is what makes indexing there stop with its remedy.
func TestAPartialCloneIsRecognizedAndNotFetched(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	origin := filepath.Join(dir, "origin")
	git := func(repo string, args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return string(out)
	}
	os.MkdirAll(origin, 0o755)
	git(origin, "init", "-q")
	for _, v := range []string{"v1", "v2", "v3"} {
		os.WriteFile(filepath.Join(origin, "f"), []byte(v+"\n"), 0o644)
		git(origin, "add", "f")
		git(origin, "commit", "-qm", v)
	}
	git(origin, "config", "uploadpack.allowFilter", "true")
	clone := filepath.Join(dir, "clone")
	if out, err := exec.Command("git", "clone", "-q", "--no-local", "--filter=blob:none", "file://"+origin, clone).CombinedOutput(); err != nil {
		t.Skipf("this Git cannot make a partial clone: %v %s", err, out)
	}
	if posemodel.RepositoryIsPartialClone(origin) {
		t.Fatal("a full repository was taken for a partial clone")
	}
	if !posemodel.RepositoryIsPartialClone(clone) {
		t.Fatal("a partial clone was not recognized")
	}
	first := strings.TrimSpace(git(clone, "rev-list", "--max-parents=0", "HEAD"))
	if _, err := posemodel.DeliveryGit(posemodel.NativeFiles(), clone, 1<<20, "show", first+":f"); err == nil {
		t.Fatal("the engine fetched a blob the partial clone left out")
	}
	if missing := git(clone, "rev-list", "--objects", "--all", "--missing=print"); !strings.Contains(missing, "\n?") && !strings.HasPrefix(missing, "?") {
		t.Fatalf("the engine's read imported the missing blob:\n%s", missing)
	}
}

// Batch review round 4, F3: the promisor setting is read as Git reads
// booleans: "yes" counts, and a remote whose name holds "true" with a false
// setting does not.
func TestPromisorSettingsAreReadAsBooleans(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	set := func(key, value string) {
		t.Helper()
		if out, err := exec.Command("git", "-C", repo, "config", key, value).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	set("remote.trueish.url", "file:///nowhere")
	set("remote.trueish.promisor", "false")
	if posemodel.RepositoryIsPartialClone(repo) {
		t.Fatal("a disabled promisor named trueish was taken for a partial clone")
	}
	set("remote.trueish.promisor", "yes")
	if !posemodel.RepositoryIsPartialClone(repo) {
		t.Fatal("promisor = yes was not taken for a partial clone")
	}
}

// Batch round 27 of pose-review-dispatch-materializes-sealed-gitlinks,
// GL15-IndexFixture: pose index in a partial clone whose history it cannot
// read stops with the remedy and leaves the published generation as it was.
func TestIndexInAPartialCloneStopsWithItsRemedy(t *testing.T) {
	t.Parallel()
	origin, _, _ := artifactGitFixture(t)
	// A second change whose old blob no current file shares: a blob:none
	// clone leaves it out.
	writeArtifactTestFile(t, origin, "internal/core.go", "package internal\n// changed twice\n")
	artifactGit(t, origin, "add", "--", "internal/core.go")
	artifactGit(t, origin, "commit", "-q", "-m", "alpha again", "-m", "POSE-Spec: alpha")
	if code, _, errOut := runIndex(t, origin); code != 0 {
		t.Fatalf("index in the full repository: %d %s", code, errOut)
	}
	artifactGit(t, origin, "add", "-A")
	artifactGit(t, origin, "commit", "-q", "-m", "index", "-m", "POSE-Spec: alpha")
	artifactGit(t, origin, "config", "uploadpack.allowFilter", "true")
	clone := filepath.Join(t.TempDir(), "clone")
	if out, err := exec.Command("git", "clone", "-q", "--no-local", "--filter=blob:none", "file://"+origin, clone).CombinedOutput(); err != nil {
		t.Skipf("this Git cannot make a partial clone: %v %s", err, out)
	}
	before, err := os.ReadFile(filepath.Join(clone, ".pose", "indexes", "generation.json"))
	if err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runIndex(t, clone, "--no-reuse")
	if code == 0 {
		t.Fatalf("GL15-IndexFixture: pose index passed in a partial clone it cannot read:\n%s\n%s", out, errOut)
	}
	if !strings.Contains(out+errOut, "partialclonefilter= fetch --refetch") {
		t.Fatalf("GL15-IndexFixture: the refusal does not name the remedy:\n%s\n%s", out, errOut)
	}
	after, err := os.ReadFile(filepath.Join(clone, ".pose", "indexes", "generation.json"))
	if err != nil || string(after) != string(before) {
		t.Fatalf("GL15-IndexFixture: a refused index changed the published generation: %v", err)
	}
}
