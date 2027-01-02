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
	t.Parallel()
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

// Batch round 28, Scaffold11NameFallback: a name the install accepted and
// stored, which is no plain display name for the declaration, survives a
// forced reinstall without --project-name: the id stem never replaces the
// name recovered from the instance's docs.
func TestAReinstallKeepsTheRecoveredName(t *testing.T) {
	t.Parallel()
	repo := newGitRepo(t)
	var out, errB bytes.Buffer
	if code := cmdInstall([]string{repo, "--skip-mcp", "--project-name", "Data_Platform"}, &out, &errB); code != 0 {
		t.Fatalf("install: %d %s", code, errB.String())
	}
	out.Reset()
	errB.Reset()
	if code := cmdInstall([]string{repo, "--skip-mcp", "--force"}, &out, &errB); code != 0 {
		t.Fatalf("reinstall: %d %s", code, errB.String())
	}
	agents, err := os.ReadFile(filepath.Join(repo, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if first := strings.SplitN(string(agents), "\n", 2)[0]; !strings.Contains(first, "Data_Platform") {
		t.Fatalf("Scaffold11NameFallback: the reinstall replaced the recovered name: %s", first)
	}
}
