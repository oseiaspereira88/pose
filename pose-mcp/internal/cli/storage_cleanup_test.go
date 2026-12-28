package cli

import (
	"bytes"
	"encoding/json"
	pose "github.com/harne8/pose-mcp/internal/pose"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestStorageCleanupSafety(t *testing.T) {
	root, file := archiveFixture(t)
	writeArtifactTestFile(t, root, ".pose/specs/example.md", "---\nslug: example\nstatus: draft\n---\n")
	dir := filepath.Join(filepath.Dir(file), "archive")
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	sel := ".pose/knowledge/" + filepath.Base(file)
	args := []string{"cleanup", "--select", sel, "--json"}
	run := func(extra ...string) (int, string) {
		var out, diag bytes.Buffer
		code := cmdStorage(root, append(args, extra...), &out, &diag)
		return code, out.String() + diag.String()
	}
	code, raw := run()
	var p pose.CleanupPlan
	if code != 0 || json.Unmarshal([]byte(raw), &p) != nil || p.Action != "archive" || p.Recovered != 0 {
		t.Fatal(code, raw)
	}
	if code, other := run("--dry-run"); code != 0 || other != raw {
		t.Fatal(code, other)
	}
	if code, _ := run("--apply"); code == 0 {
		t.Fatal("no digest")
	}
	if code, _ := run("--apply", "--expect-plan", "stale"); code == 0 {
		t.Fatal("bad digest")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("preview created archive")
	}
	if code, diag := run("--apply", "--expect-plan", p.Digest); code != 0 {
		t.Fatal(code, diag)
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.Base(file))); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("source survived")
	}
	run("--apply", "--expect-plan", p.Digest)
	journal, err := (pose.Store{Root: root}).ReadRelocations()
	if err != nil || len(journal) != 1 {
		t.Fatal("duplicate or missing journal", err, len(journal))
	}
}

func TestStorageCleanupListingsCreateNothing(t *testing.T) {
	root := newGitRepo(t)
	var out bytes.Buffer
	for _, cmd := range []struct {
		name string
		run  func(string, []string, io.Writer, io.Writer) int
		mode string
	}{
		{"knowledge", cmdKnowledgeHousekeeping, "list-expired"}, {"knowledge", cmdKnowledgeHousekeeping, "archive-expired"}, {"reports", cmdReportsHousekeeping, "list-stale"}, {"reports", cmdReportsHousekeeping, "archive-stale"}, {"events", cmdEventsHousekeeping, "list-expired"}, {"events", cmdEventsHousekeeping, "purge"},
	} {
		if cmd.run(root, []string{cmd.mode}, &out, &out) != 0 {
			t.Fatal(cmd.mode, out.String())
		}
		if _, err := os.Stat(filepath.Join(root, ".pose", cmd.name)); !os.IsNotExist(err) {
			t.Fatal("created", cmd.name)
		}
	}
}

func TestStorageCleanupReplacement(t *testing.T) {
	root, file := archiveFixture(t)
	writeArtifactTestFile(t, root, ".pose/specs/example.md", "---\nslug: example\nstatus: draft\n---\n")
	var out bytes.Buffer
	args := []string{"cleanup", "--select", ".pose/knowledge/" + filepath.Base(file), "--json"}
	if cmdStorage(root, args, &out, &out) != 0 {
		t.Fatal(out.String())
	}
	var p pose.CleanupPlan
	if err := json.Unmarshal(out.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	before := betweenArchiveCheckAndMove
	defer func() { betweenArchiveCheckAndMove = before }()
	betweenArchiveCheckAndMove = func() {
		if err := os.WriteFile(file, []byte("new"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if cmdStorage(root, append(args, "--apply", "--expect-plan", p.Digest), &out, &out) == 0 {
		t.Fatal("stale plan applied")
	}
	if b, e := os.ReadFile(file); e != nil || string(b) != "new" {
		t.Fatal("new data lost", e)
	}
}
