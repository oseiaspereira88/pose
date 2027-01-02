package delivery_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/harne8/pose-mcp/internal/delivery"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 24 of pose-patch-rendering-full-index, N1: the guard's state
// is bound across the operation: an attribute file created and removed
// between two reads leaves both reads safe, and still changes the state.
func TestTheReuseGuardStateSeesATransientAttributeFile(t *testing.T) {
	if _, set := delivery.RenderingGitEnv(); set {
		t.Skip("the test environment sets a Git variable")
	}
	root, _ := batchedFixture(t)
	localPatchAttributes(t, root)
	before, safe := delivery.PatchReuseState(repository(nil, root))
	if !safe {
		t.Skip("reuse is not safe in this environment")
	}
	info, err := delivery.DirectOutput(root, 4096, "rev-parse", "--path-format=absolute", "--git-path", "info/attributes")
	if err != nil {
		t.Fatal(err)
	}
	attributes := strings.TrimSpace(string(info))
	os.MkdirAll(filepath.Dir(attributes), 0o755)
	time.Sleep(10 * time.Millisecond)
	if err := os.WriteFile(attributes, []byte("* -diff\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, safe := delivery.PatchReuseState(repository(nil, root)); safe {
		t.Fatal("an attribute file did not make reuse unsafe")
	}
	os.Remove(attributes)
	after, safe := delivery.PatchReuseState(repository(nil, root))
	if !safe {
		t.Fatal("reuse stayed unsafe once the file was gone")
	}
	if after == before {
		t.Fatal("N1: a transient attribute file left the guard's state unchanged")
	}
	if again, _ := delivery.PatchReuseState(repository(nil, root)); again != after {
		t.Fatal("the state is not stable when nothing changes")
	}
}

func TestPatchExternalBinding(t *testing.T) {
	root, _ := batchedFixture(t)
	linked := filepath.Join(t.TempDir(), "linked")
	groupGit(t, root, "worktree", "add", "--detach", linked, "HEAD")
	// An absent common attribute source is still outside this worktree.
	if delivery.PatchReuseIsSafe(repository(nil, linked)) {
		t.Error("linked worktree trusted its external common directory")
	}
	outside := filepath.Join(t.TempDir(), "absent")
	t.Setenv("XDG_CONFIG_HOME", outside)
	if delivery.PatchReuseIsSafe(repository(nil, root)) {
		t.Error("trusted a missing external attribute directory")
	}
	localPatchAttributes(t, root)
	if !delivery.PatchReuseIsSafe(repository(nil, root)) {
		t.Fatal("could not exercise the safe in-root case")
	}
	t.Setenv("XDG_CONFIG_HOME", outside)
	if delivery.PatchReuseIsSafe(repository(nil, root)) {
		t.Error("external user source allowed")
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(linked, "config"))
	if delivery.PatchReuseIsSafe(repository(nil, linked)) {
		t.Error("external common source allowed")
	}
	err := posemodel.WithGovernanceReadView(posemodel.ProjectRead{Root: linked}, "index.delivery-integrity", func(s posemodel.ProjectRead) error {
		if delivery.PatchReuseIsSafe(repository(s.FS, linked)) {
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
	if delivery.PatchReuseIsSafe(repository(nil, root)) {
		t.Error("followed an attribute source symlink outside the root")
	}
	localPatchAttributes(t, root)
	t.Setenv("GIT_ATTR_NOSYSTEM", "0")
	if delivery.PatchReuseIsSafe(repository(nil, root)) {
		t.Error("external system source allowed")
	}
}
