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
	if err := writeRemovalIntent(root, removalIntent{Removal: "abcdef0123456789", Family: "index-scratch", Entry: filepath.Base(gone), Path: gone, Bytes: 10}); err != nil {
		t.Fatal(err)
	}
	present := filepath.Join(tmp, "pose-index-616161")
	if err := os.Mkdir(present, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeRemovalIntent(root, removalIntent{Removal: "0123456789abcdef", Family: "index-scratch", Entry: filepath.Base(present), Path: present}); err != nil {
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
	if left, _ := os.ReadDir(posemodel.InstancePath(root, "housekeeping/removals")); len(left) != 0 {
		t.Fatalf("J9: settled intents remain: %v", left)
	}
}

// Batch round 36, reclaims K4 and K5: a removal recorded done is journaled
// though a resume recreated its name, and one already journaled is not
// journaled again.
func TestADoneRemovalIsJournaledOnce(t *testing.T) {
	root := batchInstance(t, "")
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	back := filepath.Join(tmp, "pose-index-717171")
	if err := os.Mkdir(back, 0o700); err != nil {
		t.Fatal(err)
	}
	done := removalIntent{Removal: "1111222233334444", Family: "index-scratch", Entry: filepath.Base(back), Path: back, Completed: true}
	if err := writeRemovalIntent(root, done); err != nil {
		t.Fatal(err)
	}
	collectBatchLeftovers(root, "", os.Stderr)
	again := done
	again.Removal = "5555666677778888"
	if err := writeRemovalIntent(root, again); err != nil {
		t.Fatal(err)
	}
	// The same removal written again, as after a stop between its record
	// and the intent's removal.
	if err := writeRemovalIntent(root, done); err != nil {
		t.Fatal(err)
	}
	collectBatchLeftovers(root, "", os.Stderr)
	events, err := posemodel.ReadActivity(root, posemodel.ActivityFilter{})
	if err != nil {
		t.Fatal(err)
	}
	byRemoval := map[string]int{}
	for _, e := range events {
		if e.Kind == posemodel.ActivityLeftoverCollected {
			byRemoval[e.Payload["removal"]]++
		}
	}
	if byRemoval["1111222233334444"] != 1 || byRemoval["5555666677778888"] != 1 {
		t.Fatalf("K4/K5: the removals were journaled %v", byRemoval)
	}
}

// Batch round 36, reclaims K6: an intent that is not one the engine writes
// is neither journaled nor followed.
func TestAForeignIntentIsIgnored(t *testing.T) {
	root := batchInstance(t, "")
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	dir := posemodel.InstancePath(root, "housekeeping/removals")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	forged := `{"removal":"9999aaaabbbbcccc","family":"index-scratch","entry":"../../etc","path":"/etc","bytes":1,"completed":true}`
	if err := os.WriteFile(filepath.Join(dir, "9999aaaabbbbcccc.json"), []byte(forged), 0o600); err != nil {
		t.Fatal(err)
	}
	collectBatchLeftovers(root, "", os.Stderr)
	events, _ := posemodel.ReadActivity(root, posemodel.ActivityFilter{})
	for _, e := range events {
		if e.Kind == posemodel.ActivityLeftoverCollected {
			t.Fatalf("K6: a forged intent was journaled: %+v", e.Payload)
		}
	}
}

// Batch round 37, reclaims S7: an intent for a name of no engine family,
// with the family omitted, is not one this engine writes.
func TestAnIntentWithNoFamilyIsInvalid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes")
	if (removalIntent{Removal: "abcdef0123456789", Entry: "notes", Path: path, Completed: true}).valid() {
		t.Fatal("S7: an intent with no family for an unknown name was valid")
	}
}

// Batch round 37, reclaims S5 and S6: an unfinished intent whose directory
// was removed and its name recreated is journaled; one stopped with its
// directory moved aside is finished and journaled once.
func TestAnInterruptedRemovalIsJournaledOnce(t *testing.T) {
	root := batchInstance(t, "")
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	identityOf := func(path string) string {
		info, err := os.Lstat(path)
		if err != nil {
			t.Fatal(err)
		}
		return posemodel.FileIdentity(info)
	}
	recreated := filepath.Join(tmp, "pose-index-818181")
	os.Mkdir(recreated, 0o700)
	removed := identityOf(recreated)
	os.Rename(recreated, filepath.Join(t.TempDir(), "removed"))
	os.Mkdir(recreated, 0o700)
	if err := writeRemovalIntent(root, removalIntent{Removal: "aaaa000011112222", Family: "index-scratch", Entry: filepath.Base(recreated), Path: recreated, Identity: removed}); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(tmp, "pose-index-828282")
	os.Mkdir(moved, 0o700)
	asideIdentity := identityOf(moved)
	aside := moved + ".pose-collecting-0123456789ab"
	os.Rename(moved, aside)
	if err := writeRemovalIntent(root, removalIntent{Removal: "bbbb000011112222", Family: "index-scratch", Entry: filepath.Base(moved), Path: moved, Identity: asideIdentity}); err != nil {
		t.Fatal(err)
	}
	collectBatchLeftovers(root, "", os.Stderr)
	collectBatchLeftovers(root, "", os.Stderr)
	if _, err := os.Lstat(aside); !os.IsNotExist(err) {
		t.Fatalf("S6: the interrupted collection's aside was left: %v", err)
	}
	events, _ := posemodel.ReadActivity(root, posemodel.ActivityFilter{})
	byRemoval := map[string]int{}
	for _, e := range events {
		if e.Kind == posemodel.ActivityLeftoverCollected {
			byRemoval[e.Payload["removal"]]++
		}
	}
	if byRemoval["aaaa000011112222"] != 1 {
		t.Fatalf("S5: a removal whose name was recreated was not journaled once: %v", byRemoval)
	}
	if byRemoval["bbbb000011112222"] != 1 || len(byRemoval) != 2 {
		t.Fatalf("S6: an interrupted collection was not journaled once: %v", byRemoval)
	}
}
