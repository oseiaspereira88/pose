package cli

import (
	"os"
	"path/filepath"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 35, reclaims J9: a removal whose record was lost after it ran
// is journaled by the next collection from its intent, once.
func TestALostRemovalRecordIsJournaledFromItsIntent(t *testing.T) {
	root := batchInstance(t, "")
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	gone := filepath.Join(tmp, "pose-index-515151")
	if _, err := writeRemovalIntent(root, removalIntent{Removal: "abcdef0123456789", Family: "index-scratch", Entry: filepath.Base(gone), Path: gone, Bytes: 10}); err != nil {
		t.Fatal(err)
	}
	present := filepath.Join(tmp, "pose-index-616161")
	if err := os.Mkdir(present, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := writeRemovalIntent(root, removalIntent{Removal: "0123456789abcdef", Family: "index-scratch", Entry: filepath.Base(present), Path: present}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		collectBatchLeftovers(root, "", os.Stderr)
	}
	events, err := posemodel.ReadActivity(root, posemodel.ActivityFilter{})
	if err != nil {
		t.Fatal(err)
	}
	recorded := map[string]int{}
	for _, e := range events {
		if e.Kind == posemodel.ActivityLeftoverCollected {
			recorded[e.Payload["entry"]]++
		}
	}
	if recorded["pose-index-515151"] != 1 || recorded["pose-index-616161"] != 0 {
		t.Fatalf("J9: the intents were journaled %v", recorded)
	}
	if left, _ := os.ReadDir(removalIntentDir(root)); len(left) != 0 {
		t.Fatalf("J9: settled intents remain: %v", left)
	}
}
