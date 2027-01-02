//go:build !windows

package pose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harne8/pose-mcp/internal/delegation"
)

// R7: a component POSE creates is refused, never followed or tightened, when
// it is a link or another user can write it.
func TestTaskStateDirRefusesALinkedOrWritableComponent(t *testing.T) {
	root := t.TempDir()
	base := t.TempDir()
	t.Setenv("XDG_STATE_HOME", base)
	elsewhere := t.TempDir()
	if err := os.Symlink(elsewhere, filepath.Join(base, "pose")); err != nil {
		t.Fatal(err)
	}
	if _, err := delegation.TaskStateDir(root, true); err == nil || !strings.Contains(err.Error(), "not a private directory") {
		t.Fatalf("a linked component: %v", err)
	}
	if entries, _ := os.ReadDir(elsewhere); len(entries) != 0 {
		t.Fatalf("a linked component was followed: %v", entries)
	}
	if err := os.Remove(filepath.Join(base, "pose")); err != nil {
		t.Fatal(err)
	}
	if _, err := delegation.TaskStateDir(root, true); err != nil {
		t.Fatal(err)
	}
	delegate := filepath.Join(base, "pose", "delegate")
	if err := os.Chmod(delegate, 0o777|os.ModeSticky); err != nil {
		t.Fatal(err)
	}
	if _, err := delegation.TaskStateDir(root, true); err == nil || !strings.Contains(err.Error(), delegate) {
		t.Fatalf("a writable component: %v", err)
	}
	if info, _ := os.Lstat(delegate); info.Mode().Perm() != 0o777 {
		t.Fatalf("a refused component was tightened: %v", info.Mode())
	}
	if err := os.Chmod(delegate, 0o700); err != nil {
		t.Fatal(err)
	}
	dir, err := delegation.TaskStateDir(root, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	store := Store{Root: root}
	if got, err := taskRunsDir(store.Root, false, true); err != nil || got != dir {
		t.Fatalf("a readable project directory: %q %v", got, err)
	}
	if info, _ := os.Lstat(dir); info.Mode().Perm() != 0o700 {
		t.Fatalf("the project directory was not made owner-only: %v", info.Mode())
	}
	if runs, lost := (DelegationTasks{Root: store.Root}).ReadDelegationTaskRuns(); len(runs) != 0 || len(lost) != 0 {
		t.Fatalf("an empty project directory: %v %v", runs, lost)
	}
	if err := os.Chmod(dir, 0o775); err != nil {
		t.Fatal(err)
	}
	if _, lost := (DelegationTasks{Root: store.Root}).ReadDelegationTaskRuns(); len(lost) == 0 {
		t.Fatal("a writable project directory was read without a loss")
	}
}

// F2F3-R4-01: the history is keyed by the resolved root; what an earlier
// engine kept under a link's spelling is still read, never written.
func TestTaskHistoryKeyedByTheResolvedRootReadsTheLegacyKey(t *testing.T) {
	root := t.TempDir()
	link := filepath.Join(t.TempDir(), "project")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	viaLink, err := delegation.TaskStateDir(link, true)
	if err != nil {
		t.Fatal(err)
	}
	if viaRoot, err := delegation.TaskStateDir(root, false); err != nil || viaRoot != viaLink {
		t.Fatalf("two spellings, two histories: %q %q %v", viaLink, viaRoot, err)
	}
	if dirs, errs := delegation.LegacyTaskStateDirs(link); len(dirs) != 1 || errs[0] == nil {
		t.Fatalf("an absent legacy directory: %v %v", dirs, errs)
	}
	if dirs, _ := delegation.LegacyTaskStateDirs(root); len(dirs) != 0 {
		t.Fatal("a resolved root has a legacy spelling")
	}
	// A detached run is pinned to the resolved root; its caller's spelling
	// still names the legacy history.
	delegation.DetachedCallerRoot = link
	defer func() { delegation.DetachedCallerRoot = "" }()
	if dirs, _ := delegation.LegacyTaskStateDirs(root); len(dirs) != 1 {
		t.Fatalf("the caller's spelling was not read: %v", dirs)
	}
	// Another project's root is not a spelling of this one.
	delegation.DetachedCallerRoot = t.TempDir()
	if dirs, _ := delegation.LegacyTaskStateDirs(root); len(dirs) != 0 {
		t.Fatalf("another project's history was read: %v", dirs)
	}
	delegation.DetachedCallerRoot = ""
	abs, _ := filepath.Abs(link)
	legacy, err := delegation.TaskStateDirFor(abs, true)
	if err != nil {
		t.Fatal(err)
	}
	record := `{"run_id": "trn-legacy0000000001", "purpose": "task", "attempt_id": "tat-legacy"}`
	if err := os.WriteFile(filepath.Join(legacy, "trn-legacy0000000001.json"), []byte(record), 0o600); err != nil {
		t.Fatal(err)
	}
	runs, lost := (DelegationTasks{Root: link}).ReadDelegationTaskRuns()
	if len(lost) != 0 || len(runs) != 1 || runs[0].RunID != "trn-legacy0000000001" {
		t.Fatalf("the legacy history: %v %v", runs, lost)
	}
}
