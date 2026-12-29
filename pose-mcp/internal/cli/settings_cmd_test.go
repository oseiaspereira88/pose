package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

func runSettings(t *testing.T, root string, args ...string) (int, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := cmdSettings(root, args, &out, &errOut)
	return code, out.String() + errOut.String()
}

func TestSettingsCommandPreviewsAppliesAndUnsets(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if code, out := runSettings(t, root); code != 0 || !strings.Contains(out, "gates.mode = full (default") {
		t.Fatalf("list %d: %s", code, out)
	}
	if code, out := runSettings(t, root, "set", "gates.mode", "deferred"); code != 0 || !strings.Contains(out, "preview only") {
		t.Fatalf("preview %d: %s", code, out)
	}
	if _, err := os.Stat(posemodel.SettingsPath(root)); !os.IsNotExist(err) {
		t.Fatalf("a preview wrote the file: %v", err)
	}
	if code, out := runSettings(t, root, "set", "gates.mode", "deferred", "--apply"); code != 0 {
		t.Fatalf("apply %d: %s", code, out)
	}
	if code, out := runSettings(t, root, "get", "gates.mode"); code != 0 || strings.TrimSpace(out) != "deferred" {
		t.Fatalf("get %d: %s", code, out)
	}
	if code, out := runSettings(t, root); code != 0 || !strings.Contains(out, "deferred gates: 0 in-progress spec(s)") {
		t.Fatalf("status %d: %s", code, out)
	}
	if code, out := runSettings(t, root, "unset", "gates.mode", "--apply"); code != 0 {
		t.Fatalf("unset %d: %s", code, out)
	}
	if _, out := runSettings(t, root, "get", "gates.mode"); strings.TrimSpace(out) != "full" {
		t.Fatalf("after unset: %s", out)
	}
}

func TestSettingsCommandRefusesUnknownKeysAndBadValues(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, args := range [][]string{
		{"set", "no.such", "1", "--apply"},
		{"set", "gates.batch_ceiling", "0", "--apply"},
		{"set", "gates.mode", "fast", "--apply"},
		{"get", "no.such"},
	} {
		if code, out := runSettings(t, root, args...); code != 1 {
			t.Fatalf("%v: %d %s", args, code, out)
		}
	}
	if _, err := os.Stat(posemodel.SettingsPath(root)); !os.IsNotExist(err) {
		t.Fatalf("a refused change wrote the file: %v", err)
	}
	if code, _ := runSettings(t, root, "frobnicate"); code != 2 {
		t.Fatalf("an unknown subcommand: %d", code)
	}
}

func TestCheckReportsSettingsAndTheDeferredBatch(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.MkdirAll(root+"/.pose/policy", 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(posemodel.SettingsPath(root), []byte(`{"schema_version":1,"values":{"gates.mode":"deferred","gates.batch_ceiling":1,"later.key":1}}`), 0o644)
	var out bytes.Buffer
	checker := &nativeChecker{root: root, stdout: &out}
	checker.checkSettings()
	text := out.String()
	if checker.errors != 0 || checker.warnings != 2 || !strings.Contains(text, "later.key is not a setting") || !strings.Contains(text, "deferred gates: 0 in-progress spec(s)") {
		t.Fatalf("errors %d warnings %d:\n%s", checker.errors, checker.warnings, text)
	}
	os.WriteFile(posemodel.SettingsPath(root), []byte(`{"schema_version":1,"values":{"gates.mode":"fast"}}`), 0o644)
	out.Reset()
	checker = &nativeChecker{root: root, stdout: &out}
	checker.checkSettings()
	if checker.errors != 1 {
		t.Fatalf("an invalid value is not an error: %d\n%s", checker.errors, out.String())
	}
}

func TestSettingsInventoryFollowsRegistry(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../../docs-site/docs/settings-inventory.md")
	if err != nil {
		t.Fatal(err)
	}
	page := string(raw)
	for _, def := range settingapi.SettingDefinitions() {
		if strings.Count(page, "| `"+def.Key+"` | Setting | ") != 1 {
			t.Errorf("missing or repeated inventory row for %s", def.Key)
		}
	}
	for _, slug := range []string{"pose-delivery-ci-observation-is-a-setting", "pose-flow-policy-settings", "pose-runtime-resource-limits-per-command", "pose-review-batch-groups-fit-the-workers", "pose-machine-use-settings", "pose-review-batch-runs-groups-in-parallel"} {
		if !strings.Contains(page, "`"+slug+"` R") {
			t.Errorf("missing requirement for %s", slug)
		}
	}
}

func TestSettingsListPolicyFloor(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, tc := range []struct{ policy, want string }{
		{"", "none"},
		{`{"schema_version":1,"enabled":false,"reviewer_independence":{"spec":"different-actor"}}`, "model"},
		{"{", "unknown"},
	} {
		if tc.policy != "" {
			mustWrite(t, posemodel.InstancePath(root, "policy/review.json"), tc.policy)
		}
		code, out := runSettings(t, root, "--json")
		var doc struct {
			Settings []map[string]any `json:"settings"`
		}
		if code != 0 || json.Unmarshal([]byte(out), &doc) != nil || len(doc.Settings) != len(settingapi.SettingDefinitions()) {
			t.Fatalf("list: %s", out)
		}
		for _, row := range doc.Settings {
			want := "none"
			if row["key"] == settingapi.SettingReviewIndependence {
				want = tc.want
			}
			if row["policy_floor"] != want || row["default"] == nil || row["source"] != "default" || row["value"] != row["default"] {
				t.Fatalf("%s floor=%v want %s", row["key"], row["policy_floor"], want)
			}
		}
	}
}

func TestSettingsCIObservation(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	key := settingapi.SettingCIObservation
	if code, out := runSettings(t, root, "get", key); code != 0 || strings.TrimSpace(out) != "watch" {
		t.Fatal(code, out)
	}
	for _, v := range []string{"skip", "watch", "invalid"} {
		code, out := runSettings(t, root, "set", key, v, "--apply")
		if (code == 0) != (v != "invalid") {
			t.Fatal(code, out)
		}
		want := v
		if v == "invalid" {
			want = "watch"
		}
		if code, out := runSettings(t, root, "get", key); code != 0 || strings.TrimSpace(out) != want {
			t.Fatal(code, out)
		}
	}
}
