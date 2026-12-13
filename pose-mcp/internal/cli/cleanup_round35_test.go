package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 35, reclaims J16: a registration the prune would refuse, an
// index lock in it, is not listed as prunable by the dry run: it is said
// kept.
func TestTheListingSharesThePrunesEligibility(t *testing.T) {
	root := committedRepo(t)
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	worktree := filepath.Join(tmp, "pose-review-run-82", "worktree")
	registeredGone(t, root, worktree)
	dir, err := worktreeAdminDir(root, worktree)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.lock"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	got := cleanupPrunableRegistrations(root, false)
	if len(got.Prunable) != 0 || len(got.Kept) != 1 || !strings.Contains(got.Kept[0], "index.lock") {
		t.Fatalf("J16: the dry run lists what the prune refuses: %+v", got)
	}
}

// Batch round 35, reclaims J7: a retention setting that cannot be read
// collects nothing by age; the default never stands in for it.
func TestAnUnreadableRetentionCollectsNothingByAge(t *testing.T) {
	root := newGitRepo(t)
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	old := oldLeftover(t, tmp, "pose-index-12")
	settings := filepath.Join(posemodel.InstancePath(root, "policy"), posemodel.SettingsPolicyFile)
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	var report cleanupReport
	inDir(t, root, func() {
		var out, errB bytes.Buffer
		cmdCleanup([]string{"--apply", "--json"}, &out, &errB)
		if err := json.Unmarshal(out.Bytes(), &report); err != nil {
			t.Fatalf("%v: %s %s", err, out.String(), errB.String())
		}
	})
	if _, err := os.Lstat(old); err != nil || report.Removed != 0 {
		t.Fatalf("J7: an unreadable retention collected by age: removed=%d note=%q %v", report.Removed, report.Note, err)
	}
}
