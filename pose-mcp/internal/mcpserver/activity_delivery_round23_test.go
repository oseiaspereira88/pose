package mcpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"sync/atomic"
	"testing"

	"github.com/harne8/pose-mcp/internal/pose"
	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// Batch round 23, MCPDelivery5: activity a tool call recorded is delivered
// to the declared sinks when the call returns, as after a CLI command.
func TestAToolCallDeliversTheActivityItRecorded(t *testing.T) {
	t.Setenv(pose.ActivityDeliveryEnv, "")
	t.Setenv("POSE_ACTIVITY_TOKEN_MCP", "mcp-sink-token")
	root := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.name", "Dev"}, {"config", "user.email", "dev@example.invalid"}, {"commit", "-q", "--allow-empty", "-m", "base"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	var posts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	t.Setenv("POSE_ACTIVITY_TOKEN_MCP_ORIGIN", server.URL)
	def, _ := settingapi.LookupSetting(settingapi.SettingActivitySinks)
	raw, err := settingapi.ParseSettingValue(def, `[{"name":"mcp","url":"`+server.URL+`/activity","token_env":"POSE_ACTIVITY_TOKEN_MCP"}]`)
	if err != nil {
		t.Fatal(err)
	}
	if err := pose.SettingsDisk(root).Replace(settingapi.ProjectSettings{SchemaVersion: 1, Values: map[string]json.RawMessage{settingapi.SettingActivitySinks: raw}}); err != nil {
		t.Fatal(err)
	}
	pose.TakeActivityRecorded()
	if err := pose.Activities(pose.Store{Root: root}).RecordActivity(settingapi.ActivitySpecStarted, "alpha", nil, "alpha"); err != nil {
		t.Fatal(err)
	}
	deliverRecordedActivity()
	if posts.Load() != 1 {
		t.Fatalf("MCPDelivery5: the recorded activity was not delivered: %d post(s)", posts.Load())
	}
}
