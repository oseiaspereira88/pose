package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStorageReadOnlyCLI(t *testing.T) {
	root := newGitRepo(t)
	usage := t.TempDir()
	t.Setenv("POSE_USAGE_DIR", usage)
	t.Setenv("POSE_USAGE_DISABLED", "")
	dir := filepath.Join(root, ".pose", "review-private")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "alice-secret"), []byte("hidden"), 0600); err != nil {
		t.Fatal(err)
	}
	inDir(t, root, func() {
		for _, tc := range []struct {
			args string
			code int
		}{
			{"storage status", 1}, {"storage analyze --json", 1}, {"storage status --limit 7", 2}, {"storage analyze --limit 0", 2}, {"storage analyze --compare --help-me", 2}, {"storage status --unexpected", 2}, {"storage --help", 0},
		} {
			var out, diag bytes.Buffer
			if code := Main(strings.Fields(tc.args), &out, &diag); code != tc.code {
				t.Errorf("%s: %d %s", tc.args, code, diag.String())
			}
			if strings.Contains(out.String()+diag.String(), "alice-secret") {
				t.Fatal("private name")
			}
			if strings.HasSuffix(tc.args, "--json") && (!json.Valid(out.Bytes()) || !strings.Contains(out.String(), `"complete":false`)) {
				t.Fatal(out.String())
			}
		}
	})
	for _, d := range []string{usage, filepath.Join(root, ".pose")} {
		entries, err := os.ReadDir(d)
		if err != nil || len(entries) > 0 && (d == usage || len(entries) != 1 || entries[0].Name() != "review-private") {
			t.Fatalf("writes: %v %v", err, entries)
		}
	}
}

func TestStorageDisposition(t *testing.T) {
	root := newGitRepo(t)
	source := ".pose/investigations/example/2026-10-01-findings.md"
	dest := ".pose/reports/example.md"
	writeArtifactTestFile(t, root, source, "original")
	writeArtifactTestFile(t, root, dest, "summary")
	for _, c := range []struct {
		args string
		ok   bool
	}{
		{"keep", true}, {"triage", true}, {"consolidate", false}, {"keep --destination " + dest, false},
		{"consolidate --destination " + dest, true}, {"consolidate --destination .pose/review-private/log.md", false},
		{"consolidate --destination .pose/reports/missing.md", false}, {"remove", false},
	} {
		var out, diag bytes.Buffer
		code := cmdStorage(root, strings.Fields("disposition --json --findings "+source+" --choice "+c.args), &out, &diag)
		if (code == 0) != c.ok || c.ok && (!json.Valid(out.Bytes()) || !strings.Contains(out.String(), `"preserve_original":true`) || strings.Contains(out.String(), `"original"`)) {
			t.Fatal(c, code, out.String())
		}
	}
	if raw, err := os.ReadFile(filepath.Join(root, source)); err != nil || string(raw) != "original" {
		t.Fatal("findings changed")
	}
}

func TestValidationScratchIsolated(t *testing.T) {
	root := newGitRepo(t)
	a, b := publishValidationRecord(root), publishValidationRecord(root)
	if a == nil || b == nil || a.name == b.name {
		t.Fatal("shared staging")
	}
	if _, err := a.file.WriteString("first"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.file.WriteString("second"); err != nil {
		t.Fatal(err)
	}
	first, second := a.finish(true), b.finish(true)
	if first == second {
		t.Fatal("overwrote another attempt")
	}
	for name, want := range map[string]string{first: "first", second: "second"} {
		got, err := os.ReadFile(name)
		if err != nil || string(got) != want || closeEvidenceOutput(root, name) {
			t.Fatal("unsafe record", name, err)
		}
	}
}
