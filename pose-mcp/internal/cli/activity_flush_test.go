package cli

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// Batch round 19 of pose-activity-sink-delivery, S07: a flush that left a
// sink failed exits non-zero in JSON as in text.
func TestAFailedFlushFailsInBothFormats(t *testing.T) {
	t.Setenv(posemodel.ActivityDeliveryEnv, "")
	t.Setenv("POSE_ACTIVITY_TOKEN_FLUSH", "")
	root := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.name", "Dev"}, {"config", "user.email", "dev@example.invalid"}, {"commit", "-q", "--allow-empty", "-m", "base"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	def, _ := settingapi.LookupSetting(settingapi.SettingActivitySinks)
	raw, err := settingapi.ParseSettingValue(def, `[{"name":"f","url":"https://sink.example/a","token_env":"POSE_ACTIVITY_TOKEN_FLUSH"}]`)
	if err != nil {
		t.Fatal(err)
	}
	if err := posemodel.SettingsDisk(root).Replace(settingapi.ProjectSettings{SchemaVersion: 1, Values: map[string]json.RawMessage{settingapi.SettingActivitySinks: raw}}); err != nil {
		t.Fatal(err)
	}
	if err := posemodel.Activities(posemodel.Store{Root: root}).RecordActivity(settingapi.ActivitySpecStarted, "a", nil, "a"); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"flush"}, {"flush", "--json"}} {
		var out, errOut bytes.Buffer
		if code := cmdActivityDelivery(root, args, &out, &errOut); code == 0 {
			t.Fatalf("S07: %v exited 0 with a failed sink: %s", args, out.String())
		}
	}
}

// Batch round 19 of pose-activity-events-journal, J11: an empty or bare
// spec filter is a usage error, not an unfiltered listing.
func TestAnEmptySpecFilterIsAUsageError(t *testing.T) {
	root := t.TempDir()
	for _, value := range []string{"", "spec:"} {
		var out, errOut bytes.Buffer
		if code := cmdActivity(root, []string{"ls", "--spec", value}, &out, &errOut); code != 2 {
			t.Fatalf("J11: --spec %q exited %d", value, code)
		}
	}
}
