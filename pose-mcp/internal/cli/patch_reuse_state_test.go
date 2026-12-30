package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 24 of pose-patch-rendering-full-index, N1: the guard's state
// is bound across the operation: an attribute file created and removed
// between two reads leaves both reads safe, and still changes the state.
func TestTheReuseGuardStateSeesATransientAttributeFile(t *testing.T) {
	if _, set := renderingGitEnv(); set {
		t.Skip("the test environment sets a Git variable")
	}
	root, _ := batchedFixture(t)
	localPatchAttributes(t, root)
	before, safe := patchReuseState(nil, root)
	if !safe {
		t.Skip("reuse is not safe in this environment")
	}
	info, err := gitOutputBounded(root, 4096, "rev-parse", "--path-format=absolute", "--git-path", "info/attributes")
	if err != nil {
		t.Fatal(err)
	}
	attributes := strings.TrimSpace(string(info))
	os.MkdirAll(filepath.Dir(attributes), 0o755)
	time.Sleep(10 * time.Millisecond)
	if err := os.WriteFile(attributes, []byte("* -diff\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, safe := patchReuseState(nil, root); safe {
		t.Fatal("an attribute file did not make reuse unsafe")
	}
	os.Remove(attributes)
	after, safe := patchReuseState(nil, root)
	if !safe {
		t.Fatal("reuse stayed unsafe once the file was gone")
	}
	if after == before {
		t.Fatal("N1: a transient attribute file left the guard's state unchanged")
	}
	if again, _ := patchReuseState(nil, root); again != after {
		t.Fatal("the state is not stable when nothing changes")
	}
}

// A standalone repository with every attribute source inside the root.
func localPatchAttributes(t *testing.T, root string) {
	t.Helper()
	t.Setenv("GIT_ATTR_NOSYSTEM", "1")
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, ".git", "pose-test-config"))
}

func TestPatchExternalBinding(t *testing.T) {
	root, _ := batchedFixture(t)
	linked := filepath.Join(t.TempDir(), "linked")
	groupGit(t, root, "worktree", "add", "--detach", linked, "HEAD")
	// An absent common attribute source is still outside this worktree.
	if patchReuseIsSafe(nil, linked) {
		t.Error("linked worktree trusted its external common directory")
	}
	outside := filepath.Join(t.TempDir(), "absent")
	t.Setenv("XDG_CONFIG_HOME", outside)
	if patchReuseIsSafe(nil, root) {
		t.Error("trusted a missing external attribute directory")
	}
	localPatchAttributes(t, root)
	if !patchReuseIsSafe(nil, root) {
		t.Fatal("could not exercise the safe in-root case")
	}
	t.Setenv("XDG_CONFIG_HOME", outside)
	if patchReuseIsSafe(nil, root) {
		t.Error("external user source allowed")
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(linked, "config"))
	if patchReuseIsSafe(nil, linked) {
		t.Error("external common source allowed")
	}
	err := posemodel.WithGovernanceReadView(posemodel.ProjectRead{Root: linked}, "index.delivery-integrity", func(s posemodel.ProjectRead) error {
		if patchReuseIsSafe(s.FS, linked) {
			t.Error("governed hit with a common directory outside the root")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "redirect")
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", link)
	if patchReuseIsSafe(nil, root) {
		t.Error("followed an attribute source symlink outside the root")
	}
	localPatchAttributes(t, root)
	t.Setenv("GIT_ATTR_NOSYSTEM", "0")
	if patchReuseIsSafe(nil, root) {
		t.Error("external system source allowed")
	}
}
