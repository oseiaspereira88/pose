//go:build unix

package pose

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// swapOnce replaces the directory named comp by a relative link to target
// the first time its check passes, as a concurrent writer would.
func swapOnce(t *testing.T, parent, comp, target string) *bool {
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
	return &done
}

// Batch round 26, Round7-consumer-coverage: the consumers themselves, not
// only the helper, refuse a directory swapped between its check and its use
// (spec pose-instance-io-is-bound-to-the-checked-object R4).
func TestConsumersRefuseADirectorySwappedAfterItsCheck(t *testing.T) {
	// The replacement is a valid settings body, so only the swap can fail
	// the read; the swap runs through the native and the governed read-view
	// routes (batch round 28, IO9GovernedFixture).
	replacement := `{"schema_version":1,"values":{"machine.jobs":"all"}}`
	settingsRoot := func(t *testing.T) (string, string) {
		root := t.TempDir()
		pose := filepath.Join(root, ".pose")
		for dir, body := range map[string]string{"policy": `{"schema_version":1}`, "elsewhere": replacement} {
			os.MkdirAll(filepath.Join(pose, dir), 0o755)
			os.WriteFile(filepath.Join(pose, dir, settingapi.SettingsPolicyFile), []byte(body), 0o644)
		}
		return root, pose
	}
	t.Run("the replacement is valid", func(t *testing.T) {
		root, pose := settingsRoot(t)
		os.WriteFile(filepath.Join(pose, "policy", settingapi.SettingsPolicyFile), []byte(replacement), 0o644)
		if _, err := SettingsReader(ProjectRead{Root: root, FS: nil}).Load(); err != nil {
			t.Fatalf("the replacement body does not load: %v", err)
		}
	})
	t.Run("native settings", func(t *testing.T) {
		root, pose := settingsRoot(t)
		swapped := swapOnce(t, pose, "policy", "elsewhere")
		if _, err := SettingsReader(ProjectRead{Root: root, FS: nil}).Load(); err == nil || !*swapped {
			t.Fatal("R4: settings were loaded from a directory swapped after its check")
		}
	})
	t.Run("governed settings", func(t *testing.T) {
		root, pose := settingsRoot(t)
		base, view := beginGovernanceReadView(ProjectRead{Root: root})
		files := FilesOrNative(view.bindProducer(base, "io9-settings").FS)
		swapped := swapOnce(t, pose, "policy", "elsewhere")
		if _, err := SettingsReader(ProjectRead{Root: root, FS: files}).Load(); err == nil || !*swapped {
			t.Fatalf("R4: governed settings were loaded from a directory swapped after its check (swapped %v)", *swapped)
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
		if problem := runTranscriptsFor((ProjectRead{Root: root})).checkReviewRunTranscript(run); problem == "" {
			t.Fatal("R4: a transcript was verified through a directory swapped after its check")
		}
	})
	t.Run("governed transcript verification", func(t *testing.T) {
		root := t.TempDir()
		body := []byte("transcript\n")
		sum := sha256.Sum256(body)
		run := ReviewRun{TranscriptPath: ".pose/reviews/runs/r1/transcript.log", TranscriptDigest: "sha256:" + hex.EncodeToString(sum[:])}
		runs := filepath.Join(root, ".pose", "reviews", "runs")
		for _, d := range []string{"r1", "copy"} {
			os.MkdirAll(filepath.Join(runs, d), 0o755)
			os.WriteFile(filepath.Join(runs, d, "transcript.log"), body, 0o644)
		}
		base, view := beginGovernanceReadView(ProjectRead{Root: root})
		governed := view.bindProducer(base, "io9-transcript")
		swapped := swapOnce(t, runs, "r1", "copy")
		if problem := runTranscriptsFor(governed).checkReviewRunTranscript(run); problem == "" || !*swapped {
			t.Fatal("R4: a governed transcript was verified through a directory swapped after its check")
		}
	})
}
