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
	if isPartialClone(posemodel.NativeFiles(), origin) {
		t.Fatal("a full repository was taken for a partial clone")
	}
	if !isPartialClone(posemodel.NativeFiles(), clone) {
		t.Fatal("a partial clone was not recognized")
	}
	first := strings.TrimSpace(git(clone, "rev-list", "--max-parents=0", "HEAD"))
	if _, err := gitOutputBoundedIn(posemodel.NativeFiles(), clone, 1<<20, "show", first+":f"); err == nil {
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
	if isPartialClone(posemodel.NativeFiles(), repo) {
		t.Fatal("a disabled promisor named trueish was taken for a partial clone")
	}
	set("remote.trueish.promisor", "yes")
	if !isPartialClone(posemodel.NativeFiles(), repo) {
		t.Fatal("promisor = yes was not taken for a partial clone")
	}
}
