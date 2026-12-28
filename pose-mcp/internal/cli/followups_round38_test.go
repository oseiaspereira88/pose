package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// Batch round 38, reclaims W13: with the retention unreadable, pose doctor
// counts nothing by age, as pose cleanup collects nothing by age.
func TestDoctorCountsNothingByAgeWithAnUnreadableRetention(t *testing.T) {
	root := newGitRepo(t)
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	for i := 0; i <= doctorLeftoverWarnCount; i++ {
		oldLeftover(t, tmp, fmt.Sprintf("pose-index-%d", 3000+i))
	}
	policy := filepath.Join(root, ".pose", "policy", settingapi.SettingsPolicyFile)
	os.MkdirAll(filepath.Dir(policy), 0o755)
	os.WriteFile(policy, []byte(`{"schema_version":1,"values":{"`+settingapi.SettingHousekeepingUnownedRetentionHours+`":"soon"}}`), 0o644)
	if level, message, _ := doctorLeftovers(root, localeEN); level != "ok" || !strings.Contains(message, "0 collectable") {
		t.Fatalf("W13: doctor counted by age with an unreadable retention: %q %q", level, message)
	}
}

// Batch round 38, reclaims W17: a page of files that are not intents never
// hides the intents after it.
func TestEveryIntentPageIsRead(t *testing.T) {
	root := batchInstance(t, "")
	dir, err := openRemovalIntents(root, true)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	for i := 0; i < 1100; i++ {
		f, _ := dir.Create(fmt.Sprintf("junk-%04d.txt", i))
		f.Close()
	}
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	if err := writeRemovalIntent(root, removalIntent{Removal: "abcd000011112222", Family: "index-scratch", Entry: "pose-index-9191", Path: filepath.Join(tmp, "pose-index-9191"), Aside: posemodel.CollectingName("pose-index-9191", "abcd00001111")}); err != nil {
		t.Fatal(err)
	}
	if names := removalIntentNames(dir); len(names) != 1 {
		t.Fatalf("W17: %d intents listed, want 1", len(names))
	}
}
