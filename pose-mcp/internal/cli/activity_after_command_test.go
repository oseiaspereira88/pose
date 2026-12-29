package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// Batch round 26, Round8CLIBoundaryCoverage: after a command that recorded
// activity, the CLI boundary attempts the delivery, and a sink that fails
// leaves the command's own result as it was, with a hint.
func TestTheCommandBoundaryDeliversAndKeepsTheResult(t *testing.T) {
	t.Setenv(posemodel.ActivityDeliveryEnv, "")
	t.Setenv("POSE_ACTIVITY_TOKEN_BOUNDARY", "token")
	var hits atomic.Int32
	sink := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer sink.Close()
	root := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.name", "Dev"}, {"config", "user.email", "dev@example.invalid"}, {"commit", "-q", "--allow-empty", "-m", "base"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	def, _ := settingapi.LookupSetting(settingapi.SettingActivitySinks)
	raw, err := settingapi.ParseSettingValue(def, `[{"name":"boundary","url":"`+sink.URL+`/a","token_env":"POSE_ACTIVITY_TOKEN_BOUNDARY"}]`)
	if err != nil {
		t.Fatal(err)
	}
	if err := posemodel.SettingsDisk(root).Replace(settingapi.ProjectSettings{SchemaVersion: 1, Values: map[string]json.RawMessage{settingapi.SettingActivitySinks: raw}}); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	posemodel.TakeActivityRecorded()
	if err := posemodel.Activities(posemodel.Store{Root: root}).RecordActivity(settingapi.ActivitySpecStarted, "a", nil, "a"); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := mainWithUsage([]string{"version"}, &out, &errOut); code != 0 {
		t.Fatalf("a failed sink changed the command's exit: %d %s", code, errOut.String())
	}
	if !strings.Contains(errOut.String(), "activity sink boundary") {
		t.Fatalf("the boundary did not attempt the delivery or hide its failure: %s", errOut.String())
	}
}
