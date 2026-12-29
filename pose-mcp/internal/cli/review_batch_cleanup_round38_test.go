package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// round38Journaled counts the journaled removals by their ID.
func round38Journaled(t *testing.T, root string) map[string]int {
	t.Helper()
	events, _ := posemodel.ReadActivity(root, posemodel.ActivityFilter{})
	byRemoval := map[string]int{}
	for _, e := range events {
		if e.Kind == settingapi.ActivityLeftoverCollected {
			byRemoval[e.Payload["removal"]]++
		}
	}
	return byRemoval
}

// round38Intent writes an intent naming its aside for a directory of tmp,
// and makes the aside when moved.
func round38Intent(t *testing.T, root, tmp, id, entry string, moved, verified bool) (string, string) {
	t.Helper()
	path := filepath.Join(tmp, entry)
	aside := posemodel.CollectingName(entry, id[:12])
	if moved {
		os.Mkdir(filepath.Join(tmp, aside), 0o700)
		os.WriteFile(filepath.Join(tmp, aside, "f"), []byte("0123456789"), 0o600)
	}
	// A verified aside carries its identity and the owner basis (batch
	// round 39, reclaims Z1 and Z4).
	identity := ""
	if info, err := os.Lstat(filepath.Join(tmp, aside)); err == nil && verified {
		identity = posemodel.FileIdentity(info)
	}
	if err := writeRemovalIntent(root, removalIntent{Removal: id, Family: posemodel.LeftoverFamilyOf(entry), Entry: entry, Path: path, Bytes: 10, Aside: aside, Verified: verified, AsideIdentity: identity, Basis: posemodel.LeftoverBasisOwner}); err != nil {
		t.Fatal(err)
	}
	return path, filepath.Join(tmp, aside)
}

func round38Pending(t *testing.T, root, id string) bool {
	t.Helper()
	_, err := os.Lstat(filepath.Join(posemodel.InstancePath(root, ""), "housekeeping", "removals", id+".json"))
	return err == nil
}

// Batch round 38, reclaims W1, W5 and W6: a recovery acts on the exact
// aside its intent names, inside the trusted TMPDIR only. A verified aside
// is deleted and counted with the collection; an unverified one is put
// back; with the setting off nothing is deleted; and a removal whose
// verified aside is gone is journaled whatever now holds its name.
func TestARecoveryActsOnItsOwnAsideOnly(t *testing.T) {
	root := batchInstance(t, "")
	tmp := t.TempDir()
	isolateTempDir(t, tmp)

	_, verified := round38Intent(t, root, tmp, "1111000011112222", "pose-index-111", true, true)
	unverifiedPath, unverified := round38Intent(t, root, tmp, "2222000011112222", "pose-index-222", true, false)
	// W6: the verified aside is gone and the name holds a new directory,
	// as a reused inode would look.
	recreatedPath, _ := round38Intent(t, root, tmp, "3333000011112222", "pose-index-333", false, true)
	os.Mkdir(recreatedPath, 0o700)
	// W6: never verified, never moved: nothing was removed.
	untouchedPath, _ := round38Intent(t, root, tmp, "4444000011112222", "pose-index-444", false, false)
	os.Mkdir(untouchedPath, 0o700)
	// W1: an intent naming a directory outside the trusted TMPDIR.
	elsewhere := t.TempDir()
	_, foreign := round38Intent(t, root, elsewhere, "5555000011112222", "pose-index-555", true, true)
	// W1: a completed record whose aside is there deletes nothing.
	_, completedAside := round38Intent(t, root, tmp, "6666000011112222", "pose-index-666", true, true)
	intent := removalIntent{Removal: "6666000011112222", Family: "index-scratch", Entry: "pose-index-666", Path: filepath.Join(tmp, "pose-index-666"), Bytes: 10, Aside: filepath.Base(completedAside), Verified: true, Completed: true}
	writeRemovalIntent(root, intent)

	result := collectBatchLeftovers(root, "", os.Stderr)
	if _, err := os.Lstat(verified); !os.IsNotExist(err) {
		t.Fatalf("W1: a verified aside was not finished: %v", err)
	}
	if _, err := os.Lstat(unverifiedPath); err != nil {
		t.Fatalf("W1: an unverified aside was not put back: %v", err)
	}
	if _, err := os.Lstat(unverified); !os.IsNotExist(err) {
		t.Fatalf("W1: an unverified aside stayed aside: %v", err)
	}
	if _, err := os.Lstat(foreign); err != nil {
		t.Fatalf("W1: an aside outside the trusted TMPDIR was deleted: %v", err)
	}
	if _, err := os.Lstat(completedAside); err != nil {
		t.Fatalf("W1: a completed record deleted an aside: %v", err)
	}
	got := round38Journaled(t, root)
	want := map[string]int{"1111000011112222": 1, "3333000011112222": 1, "6666000011112222": 1}
	if len(got) != len(want) {
		t.Fatalf("W6: journaled %v, want %v", got, want)
	}
	for id, n := range want {
		if got[id] != n {
			t.Fatalf("W6: journaled %v, want %v", got, want)
		}
	}
	if !round38Pending(t, root, "5555000011112222") {
		t.Fatal("W1: an intent outside the trusted TMPDIR was dropped")
	}
	// W5: the removal this collection finished is its own too; one whose
	// aside was already gone was counted by the pass that deleted it
	// (batch round 40, reclaims N2).
	counted := map[string]bool{}
	for _, e := range result.Removed {
		counted[filepath.Base(e.Path)] = true
	}
	if !counted["pose-index-111"] || counted["pose-index-333"] || result.Freed < 10 {
		t.Fatalf("W5: the finished removals were not counted: %+v %d", result.Removed, result.Freed)
	}
}

// Batch round 38, reclaims W5 and W7: with the setting off a verified
// aside is not deleted, and its intent stays; an aside an unsettled intent
// names is never collected under another removal, by the flow or by pose
// cleanup.
func TestAPendingAsideWaitsForItsOwnRemoval(t *testing.T) {
	root := batchInstance(t, "")
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	policy := filepath.Join(root, ".pose", "policy", settingapi.SettingsPolicyFile)
	original, _ := os.ReadFile(policy)
	os.MkdirAll(filepath.Dir(policy), 0o755)
	os.WriteFile(policy, []byte(`{"schema_version":1,"values":{"`+settingapi.SettingHousekeepingAutoCleanup+`":"off"}}`), 0o644)
	_, aside := round38Intent(t, root, tmp, "7777000011112222", "pose-index-777", true, true)
	collectBatchLeftovers(root, "", os.Stderr)
	if _, err := os.Lstat(aside); err != nil {
		t.Fatalf("W5: the setting off still deleted an aside: %v", err)
	}
	if !round38Pending(t, root, "7777000011112222") || len(round38Journaled(t, root)) != 0 {
		t.Fatal("W5: the setting off settled the removal")
	}
	if original != nil {
		os.WriteFile(policy, original, 0o644)
	} else {
		os.Remove(policy)
	}
	// The aside is old enough for the retention: pose cleanup --apply
	// would take it, and keeps it for its removal.
	old := time.Now().Add(-200 * time.Hour)
	os.Chtimes(filepath.Join(aside, "f"), old, old)
	os.Chtimes(aside, old, old)
	var out, errB bytes.Buffer
	var code int
	inDir(t, root, func() { code = cmdCleanup([]string{"--apply", "--json"}, &out, &errB) })
	if code != 0 {
		t.Fatalf("cleanup: %d %s", code, errB.String())
	}
	if _, err := os.Lstat(aside); err != nil {
		t.Fatalf("W7: pose cleanup took an aside its removal holds: %v %s", err, out.String())
	}
	if !round38Pending(t, root, "7777000011112222") || len(round38Journaled(t, root)) != 0 {
		t.Fatal("W7: the pending removal changed")
	}
}
