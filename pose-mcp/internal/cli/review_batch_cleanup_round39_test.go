package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// round39Removed counts result's removals of entry.
func round39Removed(result *posemodel.AutoCleanup, entry string) int {
	n := 0
	for _, e := range result.Removed {
		if filepath.Base(e.Path) == entry {
			n++
		}
	}
	return n
}

// round39Mode writes the auto cleanup setting.
func round39Mode(t *testing.T, root, mode string) {
	t.Helper()
	policy := filepath.Join(root, ".pose", "policy", settingapi.SettingsPolicyFile)
	os.MkdirAll(filepath.Dir(policy), 0o755)
	if err := os.WriteFile(policy, []byte(`{"schema_version":1,"values":{"`+settingapi.SettingHousekeepingAutoCleanup+`":"`+mode+`"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Batch round 39, reclaims Z4: a removal that stood on the retention is
// finished only while the mode still allows the retention.
func TestARetentionRemovalWaitsForARetentionMode(t *testing.T) {
	root := batchInstance(t, "")
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	_, aside := round38Intent(t, root, tmp, "8888000011112222", "pose-index-888", true, true)
	intent, _ := readRemovalIntentFile(t, root, "8888000011112222")
	intent.Basis = posemodel.LeftoverBasisRetention
	if err := writeRemovalIntent(root, intent); err != nil {
		t.Fatal(err)
	}
	round39Mode(t, root, settingapi.AutoCleanupProven)
	collectBatchLeftovers(root, "", io.Discard)
	if _, err := os.Lstat(aside); err != nil {
		t.Fatalf("Z4: proven finished a retention removal: %v", err)
	}
	if !round38Pending(t, root, "8888000011112222") {
		t.Fatal("Z4: the retention removal's intent went under proven")
	}
	round39Mode(t, root, settingapi.AutoCleanupRetention)
	collectBatchLeftovers(root, "", io.Discard)
	if _, err := os.Lstat(aside); !os.IsNotExist(err) {
		t.Fatalf("Z4: retention did not finish its own removal: %v", err)
	}
}

// Batch round 39, reclaims Z5: a deletion is counted once, by the
// collection that made it, however its journal append fares; a completed
// removal's replay is journaled and never counted.
func TestADeletionIsCountedOnceWhateverItsJournal(t *testing.T) {
	root := batchInstance(t, "")
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	round38Intent(t, root, tmp, "9999000011112222", "pose-index-999", true, true)
	journalRemovalOf = func(posemodel.ActivityWriter, removalIntent, io.Writer) bool { return false }
	defer func() { journalRemovalOf = journalRemoval }()
	first := collectBatchLeftovers(root, "", io.Discard)
	if round39Removed(first, "pose-index-999") != 1 {
		t.Fatalf("Z5: a recovered deletion whose append failed was not counted: %+v", first.Removed)
	}
	journalRemovalOf = journalRemoval
	second := collectBatchLeftovers(root, "", io.Discard)
	if round39Removed(second, "pose-index-999") != 0 {
		t.Fatalf("Z5: the replay of a counted deletion was counted again: %+v", second.Removed)
	}
	if got := round38Journaled(t, root); got["9999000011112222"] != 1 {
		t.Fatalf("Z5: the replay did not journal the removal once: %v", got)
	}
	if round38Pending(t, root, "9999000011112222") {
		t.Fatal("Z5: the journaled removal's intent stayed")
	}
}

// readRemovalIntentFile reads the intent id of root.
func readRemovalIntentFile(t *testing.T, root, id string) (removalIntent, bool) {
	t.Helper()
	dir, err := openRemovalIntents(root, false)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	return readRemovalIntent(dir, id+".json")
}

// Batch round 39, reclaims Z17: a recovery that cannot settle says why.
func TestAnUnsettledRecoverySaysWhy(t *testing.T) {
	root := batchInstance(t, "")
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	_, aside := round38Intent(t, root, tmp, "aaaa000011112222", "pose-index-1010", true, true)
	os.Rename(aside, aside+"-moved")
	os.Mkdir(aside, 0o700)
	var stderr strings.Builder
	collectBatchLeftovers(root, "", &stderr)
	if !strings.Contains(stderr.String(), "is not settled") {
		t.Fatalf("Z17: an unsettled recovery said nothing: %q", stderr.String())
	}
}

// Batch round 40, reclaims N2: an aside already gone was counted by the
// pass that deleted it; a replay whose record of it could not be saved
// never counts it again, and the failed save is said.
func TestAFailedSaveNeverCountsADeletionTwice(t *testing.T) {
	root := batchInstance(t, "")
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	round38Intent(t, root, tmp, "7777000011112222", "pose-index-777", true, true)
	writeRemovalIntentOf = func(string, removalIntent) error { return os.ErrPermission }
	defer func() { writeRemovalIntentOf = writeRemovalIntent }()
	var said strings.Builder
	first := collectBatchLeftovers(root, "", &said)
	if round39Removed(first, "pose-index-777") != 1 {
		t.Fatalf("N2: the deletion was not counted: %+v", first.Removed)
	}
	if !strings.Contains(said.String(), "could not be recorded done") {
		t.Fatalf("N2: the failed save was not said: %q", said.String())
	}
	for _, mode := range []string{settingapi.AutoCleanupProven, settingapi.AutoCleanupOff} {
		round39Mode(t, root, mode)
		if again := collectBatchLeftovers(root, "", io.Discard); round39Removed(again, "pose-index-777") != 0 {
			t.Fatalf("N2: a replay under %s counted the deletion again: %+v", mode, again.Removed)
		}
	}
}
