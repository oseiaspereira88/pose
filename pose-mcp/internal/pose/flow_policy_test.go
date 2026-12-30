package pose

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

func TestFlowPolicyAliases(t *testing.T) {
	opts := settingapi.ProjectSettings{}.WithValue(settingapi.SettingGatesMode, json.RawMessage(`"deferred"`))
	if v, err := opts.Resolve(settingapi.SettingFlowPolicy); err != nil || v.Value != "batched" {
		t.Fatal(v, err)
	}
	opts = opts.WithValue(settingapi.SettingFlowPolicy, json.RawMessage(`"continuous"`))
	if v, err := opts.Resolve(settingapi.SettingGatesMode); err != nil || v.Value != "full" {
		t.Fatal(v, err)
	}
	opts.Values[settingapi.SettingGatesMode] = json.RawMessage(`"deferred"`)
	if _, err := opts.Resolve(settingapi.SettingGatesMode); err == nil {
		t.Fatal("conflict")
	}
}
func TestFlowPolicyBoundary(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".pose", "specs")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte("---\nslug: a\nstatus: in-progress\ncreated_at: 2026-12-01\n---\n# X\n"), 0600); err != nil {
		t.Fatal(err)
	}
	opts := settingapi.ProjectSettings{}.WithValue(settingapi.SettingFlowPolicy, json.RawMessage(`"batched"`))
	for _, day := range []int{8, 9} {
		q, err := FlowFor(Store{Root: root}).FlowQueue(opts, settingapi.DeferredGatesStatus{}, time.Date(2026, 12, day, 0, 0, 0, 0, time.UTC))
		if err != nil || len(q.Reasons) != day-8 || len(q.Waiting) != 1 {
			t.Fatal(q, err)
		}
	}
}
