package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Batch round 24 of pose-patch-rendering-full-index, N1: the guard's state
// is bound across the operation: an attribute file created and removed
// between two reads leaves both reads safe, and still changes the state.
func TestTheReuseGuardStateSeesATransientAttributeFile(t *testing.T) {
	if _, set := renderingGitEnv(); set {
		t.Skip("the test environment sets a Git variable")
	}
	root, _ := batchedFixture(t)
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
