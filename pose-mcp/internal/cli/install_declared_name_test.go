package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 26, N9WinningName: an instance's declared name is the one its
// docs carry when the install is not given another, as its id already was.
func TestInstallTakesTheDeclaredProjectName(t *testing.T) {
	repo := newGitRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".pose"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".pose", "project.json"), []byte(`{"schema_version":1,"project_id":"proj.declared","name":"Declared Name"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errB bytes.Buffer
	cmdInstall([]string{repo, "--skip-mcp"}, &out, &errB)
	agents, err := os.ReadFile(filepath.Join(repo, "AGENTS.md"))
	if err != nil {
		t.Fatalf("install wrote no AGENTS.md: %v %s", err, errB.String())
	}
	if !strings.Contains(string(agents), "# AGENTS.md — Declared Name") {
		t.Fatalf("the docs do not carry the declared name:\n%s", strings.SplitN(string(agents), "\n", 2)[0])
	}
}
