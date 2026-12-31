//go:build !windows

package pose

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// Batch round 20, activity-events-journal N1/N2: a FIFO in the journal's
// place is refused at once by the read and the append, never waited on.
func TestAJournalFIFOIsRefusedWithoutBlocking(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, activityJournalName)
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Skip(err)
	}
	done := make(chan error, 2)
	go func() {
		_, err := readActivityContext(context.Background(), dir, ActivityFilter{})
		done <- err
	}()
	go func() { done <- appendActivityLine(path, []byte("{}\n")) }()
	for i := 0; i < 2; i++ {
		select {
		case err := <-done:
			if err == nil {
				t.Fatal("N1/N2: a FIFO was read or written as the journal")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("N1/N2: opening a FIFO in the journal's place blocked")
		}
	}
}

// Batch round 20, N3: an event bound to its operation's head keeps its id
// when the checkout moves on: the seal of one bundle is one event.
func TestAnEventAtItsOwnHeadKeepsItsIDAcrossCommits(t *testing.T) {
	root := activityRepo(t, "dev")
	store := ProjectRead{Root: root}
	if err := Activities(store.Root, store.Federation.ProjectID).recordActivityAt(settingapi.ActivityBundleSealed, "alpha", "0123456789abcdef0123456789abcdef01234567", nil, "rvb-1"); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("git", "-C", root, "commit", "-q", "--allow-empty", "-m", "unrelated")
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if err := Activities(store.Root, store.Federation.ProjectID).recordActivityAt(settingapi.ActivityBundleSealed, "alpha", "0123456789abcdef0123456789abcdef01234567", nil, "rvb-1"); err != nil {
		t.Fatal(err)
	}
	events, err := ReadActivity(root, ActivityFilter{})
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, e := range events {
		ids[e.EventID] = true
	}
	if len(events) == 0 || len(ids) != 1 {
		t.Fatalf("N3: one seal gave %d event id(s) across an unrelated commit: %+v", len(ids), events)
	}
}
