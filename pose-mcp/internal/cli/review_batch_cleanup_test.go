package cli

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// Spec pose-reclaims-its-own-leftovers R3 (ADR
// 2026-12-12-engine-reclaims-leftovers-within-the-flow): a finish that ends
// the batch, and a prepare that finds the previous batch finished, collect
// under TMPDIR what housekeeping.auto_cleanup allows, say so in the result
// and record each removal in the activity journal. With the default, proven,
// a directory without an owner file is left to pose cleanup.
func TestTheBatchFlowCollectsLeftoversAsTheSettingAllows(t *testing.T) {
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	unowned := filepath.Join(tmp, "pose-index-424242")
	if err := os.Mkdir(unowned, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(unowned, "scratch"), []byte("0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	then := time.Now().Add(-100 * time.Hour)
	for _, p := range []string{filepath.Join(unowned, "scratch"), unowned} {
		if err := os.Chtimes(p, then, then); err != nil {
			t.Fatal(err)
		}
	}

	root := batchInstance(t, "")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	code, doc, out := runBatch(t, root, "finish", "--abandon")
	if code != 0 || doc.Batch.State != "finished" {
		t.Fatalf("finish: %d %s", code, out)
	}
	c := doc.Batch.Cleanup
	if c == nil || c.Mode != settingapi.AutoCleanupProven || len(c.Removed) != 0 || c.Unproven != 1 {
		t.Fatalf("the finish's collection under the default: %+v\n%s", c, out)
	}
	if _, err := os.Stat(unowned); err != nil {
		t.Fatalf("the default collected a directory without an owner file: %v", err)
	}

	writeCloseoutCLIFile(t, root, ".pose/policy/settings.json", `{"schema_version":1,"values":{"`+settingapi.SettingHousekeepingAutoCleanup+`":"retention"}}`+"\n")
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "collect by retention", "-m", "POSE-Spec: batchspec")
	code, doc, out = runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model")
	if code != 0 {
		t.Fatalf("second prepare: %s", out)
	}
	c = doc.Batch.Cleanup
	if c == nil || c.Mode != settingapi.AutoCleanupRetention || len(c.Removed) != 1 || c.Removed[0].Path != unowned || c.Freed < 10 {
		t.Fatalf("the prepare after a finished batch did not collect by retention: %+v\n%s", c, out)
	}
	if _, err := os.Stat(unowned); !os.IsNotExist(err) {
		t.Fatalf("the collected directory is still there: %v", err)
	}
	events, err := posemodel.ReadActivity(root, posemodel.ActivityFilter{})
	if err != nil {
		t.Fatal(err)
	}
	recorded := 0
	for _, e := range events {
		if e.Kind == settingapi.ActivityLeftoverCollected && e.Payload["entry"] == "pose-index-424242" && e.Payload["family"] == "index-scratch" {
			recorded++
		}
	}
	if recorded != 1 {
		t.Fatalf("the journal records the removal %d times, want once: %+v", recorded, events)
	}
}
