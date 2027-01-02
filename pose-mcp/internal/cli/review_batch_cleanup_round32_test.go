package cli

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// Batch round 32, N13: only a record that reads as a finished batch lets a
// prepare collect; a schema-matching record without a state does not.
func TestOnlyAFinishedRecordLetsThePrepareCollect(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	dir, err := batchGitDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(dir, "rb-x.json")
	if err := os.WriteFile(record, []byte(`{"schema":"`+reviewBatchSchema+`","id":"rb-x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if previousBatchFinished(root) {
		t.Fatal("N13: a record without a state counted as a finished batch")
	}
	if err := os.WriteFile(record, []byte(`{"schema":"`+reviewBatchSchema+`","id":"rb-x","state":"finished"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if !previousBatchFinished(root) {
		t.Fatal("a finished record does not count")
	}
}

// Batch round 32, N12: the same leftover name removed twice at one HEAD is
// recorded twice.
func TestEachRemovalIsItsOwnRecord(t *testing.T) {
	root := batchInstance(t, "")
	writeCloseoutCLIFile(t, root, ".pose/policy/settings.json", `{"schema_version":1,"values":{"`+settingapi.SettingHousekeepingAutoCleanup+`":"retention"}}`+"\n")
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	leftover := filepath.Join(tmp, "pose-index-424242")
	for round := 0; round < 2; round++ {
		if err := os.Mkdir(leftover, 0o700); err != nil {
			t.Fatal(err)
		}
		then := time.Now().Add(-100 * time.Hour)
		if err := os.Chtimes(leftover, then, then); err != nil {
			t.Fatal(err)
		}
		if c := collectBatchLeftovers(root, "", os.Stderr); c == nil || len(c.Removed) != 1 {
			t.Fatalf("round %d collected %+v", round, c)
		}
	}
	events, err := posemodel.ReadActivity(root, posemodel.ActivityFilter{})
	if err != nil {
		t.Fatal(err)
	}
	recorded := 0
	for _, e := range events {
		if e.Kind == settingapi.ActivityLeftoverCollected && e.Payload["entry"] == "pose-index-424242" {
			recorded++
		}
	}
	if recorded != 2 {
		t.Fatalf("N12: two removals are recorded %d times", recorded)
	}
}

// Batch round 32, N10: a prepare its preflight refuses collects nothing.
func TestARefusedPrepareCollectsNothing(t *testing.T) {
	root := batchInstance(t, "")
	writeCloseoutCLIFile(t, root, ".pose/policy/settings.json", `{"schema_version":1,"values":{"`+settingapi.SettingHousekeepingAutoCleanup+`":"retention"}}`+"\n")
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "collect by retention", "-m", "POSE-Spec: batchspec")
	dir, err := batchGitDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rb-x.json"), []byte(`{"schema":"`+reviewBatchSchema+`","id":"rb-x","state":"finished"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	leftover := filepath.Join(tmp, "pose-index-424242")
	if err := os.Mkdir(leftover, 0o700); err != nil {
		t.Fatal(err)
	}
	then := time.Now().Add(-100 * time.Hour)
	if err := os.Chtimes(leftover, then, then); err != nil {
		t.Fatal(err)
	}
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "not-a-lead"); code == 0 {
		t.Fatalf("fixture: the prepare was not refused: %s", out)
	}
	if _, err := os.Stat(leftover); err != nil {
		t.Fatalf("N10: a refused prepare collected: %v", err)
	}
	if code, doc, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 || doc.Batch.Cleanup == nil || len(doc.Batch.Cleanup.Removed) != 1 {
		t.Fatalf("the prepare that succeeds collects and reports it: %d %s", code, out)
	}
}
