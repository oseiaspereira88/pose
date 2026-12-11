//go:build unix

package pose

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

// swapOnce replaces the directory named comp by a relative link to target
// the first time its check passes, as a concurrent writer would.
func swapOnce(t *testing.T, parent, comp, target string) {
	t.Helper()
	done := false
	t.Cleanup(InterleaveInstanceDirCheck(func(c string) {
		if c != comp || done {
			return
		}
		done = true
		dir := filepath.Join(parent, comp)
		if err := os.Rename(dir, dir+".moved"); err != nil {
			t.Error(err)
		}
		if err := os.Symlink(target, dir); err != nil {
			t.Error(err)
		}
	}))
}

// Batch round 26, Round7-consumer-coverage: the consumers themselves, not
// only the helper, refuse a directory swapped between its check and its use
// (spec pose-instance-io-is-bound-to-the-checked-object R4).
func TestConsumersRefuseADirectorySwappedAfterItsCheck(t *testing.T) {
	t.Run("governed settings", func(t *testing.T) {
		root := t.TempDir()
		pose := filepath.Join(root, ".pose")
		for dir, body := range map[string]string{"policy": `{"schema_version":1}`, "elsewhere": `{"schema_version":1,"review":{"batch":{"parallelism":7}}}`} {
			os.MkdirAll(filepath.Join(pose, dir), 0o755)
			os.WriteFile(filepath.Join(pose, dir, SettingsPolicyFile), []byte(body), 0o644)
		}
		swapOnce(t, pose, "policy", "elsewhere")
		if _, err := LoadProjectSettingsIn(nil, root); err == nil {
			t.Fatal("R4: settings were loaded from a directory swapped after its check")
		}
	})
	t.Run("transcript verification", func(t *testing.T) {
		root := t.TempDir()
		body := []byte("transcript\n")
		sum := sha256.Sum256(body)
		run := ReviewRun{TranscriptPath: ".pose/reviews/runs/r1/transcript.log", TranscriptDigest: "sha256:" + hex.EncodeToString(sum[:])}
		runs := filepath.Join(root, ".pose", "reviews", "runs")
		os.MkdirAll(filepath.Join(runs, "r1"), 0o755)
		os.WriteFile(filepath.Join(runs, "r1", "transcript.log"), body, 0o644)
		// A copy, so the swap names another object with the same bytes: a
		// link to the checked directory itself is that directory.
		os.MkdirAll(filepath.Join(runs, "copy"), 0o755)
		os.WriteFile(filepath.Join(runs, "copy", "transcript.log"), body, 0o644)
		swapOnce(t, runs, "r1", "copy")
		if problem := (Store{Root: root}).checkReviewRunTranscript(run); problem == "" {
			t.Fatal("R4: a transcript was verified through a directory swapped after its check")
		}
	})
}
