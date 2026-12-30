//go:build unix

package pose

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
)

// Spec pose-instance-io-is-bound-to-the-checked-object R4: a directory or file
// replaced between the check and the use is refused, or the operation acts on
// the object that was checked.
func TestInstanceIOActsOnTheCheckedObject(t *testing.T) {
	t.Run("a directory replaced by a link after its check is refused", func(t *testing.T) {
		// A relative link that stays inside the project is followed by
		// os.Root itself: only the identity check refuses it.
		root := t.TempDir()
		outside := filepath.Join(root, ".pose", "elsewhere")
		os.MkdirAll(outside, 0o755)
		os.MkdirAll(filepath.Join(root, ".pose", "policy"), 0o755)
		defer func() { betweenInstanceDirCheckAndOpen = nil }()
		betweenInstanceDirCheckAndOpen = func(comp string) {
			if comp == "policy" {
				dir := filepath.Join(root, ".pose", "policy")
				os.Rename(dir, dir+".moved")
				os.Symlink("elsewhere", dir)
			}
		}
		dir, err := OpenInstanceDir(root, ".pose/policy", false)
		if err == nil {
			dir.Close()
			t.Fatal("R1: a directory replaced after its check was opened")
		}
	})
	t.Run("a link component is refused, inside or outside the project", func(t *testing.T) {
		root, outside := t.TempDir(), t.TempDir()
		os.MkdirAll(filepath.Join(root, ".pose"), 0o755)
		os.Symlink(outside, filepath.Join(root, ".pose", "policy"))
		if _, _, err := readSettingsRaw(nil, root); err == nil || !strings.Contains(err.Error(), "not inside the project") {
			t.Fatalf("R3: settings were read through a link: %v", err)
		}
	})
	t.Run("a file replaced by a FIFO is not read and does not block", func(t *testing.T) {
		root := t.TempDir()
		dirPath := filepath.Join(root, ".pose", "policy")
		os.MkdirAll(dirPath, 0o755)
		if err := syscall.Mkfifo(filepath.Join(dirPath, "settings.json"), 0o600); err != nil {
			t.Skip(err)
		}
		if _, _, err := readSettingsRaw(nil, root); err == nil {
			t.Fatal("R2: a FIFO was read as the settings")
		}
	})
	t.Run("publication lands in the checked directory, not where a link points", func(t *testing.T) {
		root, outside := t.TempDir(), t.TempDir()
		cache := filepath.Join(root, ".pose", "cache")
		os.MkdirAll(cache, 0o755)
		dir, err := OpenInstanceDir(root, ".pose/cache", false)
		if err != nil {
			t.Fatal(err)
		}
		defer dir.Close()
		// The path is swapped after the check; the handle still names the
		// checked directory.
		os.Rename(cache, cache+".moved")
		os.Symlink(outside, cache)
		if err := PublishIn(dir, "record.json", []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(outside, "record.json")); err == nil {
			t.Fatal("R1: the publication followed the replaced path")
		}
		if _, err := os.Stat(filepath.Join(cache+".moved", "record.json")); err != nil {
			t.Fatalf("R1: the checked directory did not receive the record: %v", err)
		}
	})
}

// R3: the transcript check opens the transcript's directory without following
// a link; a run whose transcript directory became a link is not verified
// through it.
func TestATranscriptBehindALinkIsNotVerified(t *testing.T) {
	root := t.TempDir()
	body := []byte("transcript\n")
	sum := sha256.Sum256(body)
	run := ReviewRun{TranscriptPath: ".pose/reviews/runs/r1/transcript.log", TranscriptDigest: "sha256:" + hex.EncodeToString(sum[:])}
	real := filepath.Join(root, ".pose", "reviews", "runs", "r1")
	os.MkdirAll(real, 0o755)
	os.WriteFile(filepath.Join(real, "transcript.log"), body, 0o644)
	store := ProjectRead{Root: root}
	if problem := runTranscriptsFor(store).checkReviewRunTranscript(run); problem != "" {
		t.Fatalf("control: %s", problem)
	}
	os.Rename(real, real+".moved")
	os.Symlink("r1.moved", real)
	if problem := runTranscriptsFor(store).checkReviewRunTranscript(run); problem == "" {
		t.Fatal("R3: a transcript was verified through a link")
	}
}

// Batch round 23, IO4Windows: a path-checked open discloses the weaker
// guarantee once per process, whatever the number of opens.
func TestAPathCheckedOpenSaysSoOnce(t *testing.T) {
	saved := InstanceIONotice
	defer func() { InstanceIONotice, instanceIONoticeOnce = saved, sync.Once{} }()
	instanceIONoticeOnce = sync.Once{}
	var said []string
	InstanceIONotice = func(text string) { said = append(said, text) }
	noteInstanceIOPathCheck()
	noteInstanceIOPathCheck()
	if len(said) != 1 || !strings.Contains(said[0], "checked by name") {
		t.Fatalf("IO4Windows: the notice was given %d time(s): %q", len(said), said)
	}
}
