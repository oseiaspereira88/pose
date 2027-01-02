package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Spec pose-instance-path-resolver R3 (batch review P1): an explicit install
// target whose layout this engine does not know is refused before anything
// is written in it.
func TestInstallRefusesAnUnknownLayout(t *testing.T) {
	t.Parallel()
	root := newGitRepo(t)
	project := filepath.Join(root, ".pose", "project.json")
	if err := os.MkdirAll(filepath.Dir(project), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(project, []byte(`{"schema_version":1,"project_id":"proj.x","layout_version":99}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := Main([]string{"install", root, "--skip-mcp"}, &out, &errOut); code == 0 || !strings.Contains(errOut.String(), "pose update") {
		t.Fatalf("an unknown layout was installed over: %d %s %s", code, out.String(), errOut.String())
	}
	if _, err := os.Stat(filepath.Join(root, "AGENTS.md")); !os.IsNotExist(err) {
		t.Fatal("install wrote into an instance of an unknown layout")
	}
}

// Batch round 14 of pose-instance-path-resolver: `pose version` refuses an
// unknown layout before it reads the instance's files, and `pose update`
// reaches its binary update before the layout guard, which then refuses the
// instance work (version-bypasses-layout-guard, update-remediation-loops).
func TestVersionAndUpdateHonourTheLayoutGuard(t *testing.T) {
	t.Parallel()
	root := newGitRepo(t)
	for rel, body := range map[string]string{
		".pose/project.json":   `{"schema_version":1,"project_id":"proj.x","layout_version":99}`,
		".pose/schema-version": "7\n",
	} {
		full := filepath.Join(root, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(full), 0o755)
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out, errOut bytes.Buffer
	if code := Main([]string{"version", root}, &out, &errOut); code == 0 || strings.Contains(out.String(), "schema:") || !strings.Contains(out.String(), "pose update") {
		t.Fatalf("version read an instance of an unknown layout: %d %s", code, out.String())
	}
	code, stdout, stderr := runPoseSplit(t, root, "update", "--no-self")
	if code == 0 || !strings.Contains(stderr, "pose update: pose: the instance's layout is newer than this engine: this instance uses layout version 99") {
		t.Fatalf("update did not reach the layout guard after its binary step: %d %s %s", code, stdout, stderr)
	}
}
