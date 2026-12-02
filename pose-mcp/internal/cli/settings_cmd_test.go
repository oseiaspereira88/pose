package cli

import (
	"bytes"
	"os"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

func runSettings(t *testing.T, root string, args ...string) (int, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := cmdSettings(root, args, &out, &errOut)
	return code, out.String() + errOut.String()
}

func TestSettingsCommandPreviewsAppliesAndUnsets(t *testing.T) {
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
