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
