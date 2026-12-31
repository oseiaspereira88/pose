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

func TestValidationScratchRotation(t *testing.T) {
	root := newGitRepo(t)
	for _, failed := range []bool{false, true} {
		v := publishValidationRecord(root)
		if v == nil {
			t.Fatal("missing writer")
		}
		data := bytes.Repeat([]byte("prefixEND"), 300000)
		if n, err := v.Write(data); err != nil || n != len(data) {
			t.Fatal(n, err)
		}
		if v.output.Class != "ephemeral" || v.output.Owner != "publish-validation" || v.output.Complete {
			t.Fatal(v.output)
		}
		kept := v.finish(failed)
		if !v.output.Complete || v.output.Size != int64(len(data)) || (v.output.Class == "diagnostic") != failed {
			t.Fatal(v.output)
		}
		if (kept != "") != failed || len(v.parts) != 3 {
			t.Fatal(kept, len(v.parts))
		}
		var got []byte
		for i := range v.parts {
			raw, err := os.ReadFile(filepath.Join(v.folder, v.segment(i)))
			if !failed {
				if !os.IsNotExist(err) {
					t.Fatal("left segment", i)
				}
				continue
			}
			if err != nil || len(raw) > validationSegmentBytes {
				t.Fatal(i, err)
			}
			got = append(got, raw...)
		}
		if failed && !bytes.Equal(data, got) {
			t.Fatal("lost output")
		}
	}
	v := publishValidationRecord(root)
	if v == nil {
		t.Fatal("missing writer")
	}
	if err := os.Link(filepath.Join(v.folder, v.name), filepath.Join(v.folder, "shared")); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Write([]byte("private")); err == nil {
		t.Fatal("wrote shared output")
	}
	if v.finish(true) != "" {
		t.Fatal("claimed complete diagnostic")
	}
}

func TestValidationScratchReplacedDuringRotation(t *testing.T) {
	t.Parallel()
	v := publishValidationRecord(newGitRepo(t))
	if v == nil {
		t.Fatal("missing writer")
	}
	defer v.finish(false)
	if _, err := v.Write(bytes.Repeat([]byte("a"), validationSegmentBytes+1)); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(v.folder, v.segment(1))
	if err := os.Rename(name, name+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if n, err := v.Write([]byte("private")); n != 0 || err != os.ErrPermission {
		t.Errorf("continued writing after replacement: %d %v", n, err)
	}
	for path, want := range map[string]string{name: "new", name + ".old": "a"} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Fatal(path, string(got), err)
		}
	}
}

func TestValidationScratchPrivateUntilFinish(t *testing.T) {
	root := newGitRepo(t)
	v := publishValidationRecord(root)
	if v == nil {
		t.Fatal("missing writer")
	}
	if _, err := v.Write([]byte("private")); err != nil {
		t.Fatal(err)
	}
	if err := v.file.Chmod(0644); err != nil {
		t.Fatal(err)
	}
	if name := v.finish(true); name != "" {
		t.Fatal("published after privacy loss")
	}
}

func TestStorageAutomaticOutputs(t *testing.T) {
	root := newGitRepo(t)
	writeArtifactTestFile(t, root, ".pose/policy/delivery.json", `{"schema_version":1,"results_path":".pose/results/custom.json"}`)
	outputs := closeoutOutputs(root)
	for _, name := range []string{"custom.json", "validation.log", "validation-abc.tmp", ".custom.json.123.tmp", "other.json", "script.py"} {
		rel := ".pose/results/" + name
		want := name == "custom.json"
		if closeoutOutput(outputs, rel) != want || closeEvidenceOutput(root, rel) != want {
			t.Fatal(rel, outputs)
		}
	}
}

func TestStorageAutomaticOutputsBatch(t *testing.T) {
	root := newGitRepo(t)
	artifactGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "--allow-empty", "-qm", "baseline")
	head := artifactGit(t, root, "rev-parse", "HEAD")
	writeArtifactTestFile(t, root, "operator", "staged")
	artifactGit(t, root, "add", "operator")
	tree := artifactGit(t, root, "write-tree")
	for _, dir := range []string{".pose/indexes/", ".pose/index/"} {
		for _, name := range []string{"runner.log", "RUN.LOG.1.gz", "hidden.tmp/data.json", ".probe/log", "run.log.json"} {
			if closeoutOutput([]string{dir}, dir+name) || closeEvidenceOutput(root, dir+name) {
				t.Fatal(name)
			}
		}
	}
	if !closeoutOutput([]string{".pose/results/selected.log"}, ".pose/results/selected.log") {
		t.Fatal("lost explicit destination")
	}
	writeArtifactTestFile(t, root, ".pose/indexes/summary.json", "{}")
	writeArtifactTestFile(t, root, ".pose/indexes/run.log", "temporary")
	_, err := commitStepUnder(root, "batch", "sample", []string{".pose/indexes/", "operator"})
	if err == nil || !strings.Contains(err.Error(), "run.log") || strings.Contains(err.Error(), "summary.json") || head != artifactGit(t, root, "rev-parse", "HEAD") || tree != artifactGit(t, root, "write-tree") {
		t.Fatal(err)
	}
}

func TestStorageDispositionRevalidation(t *testing.T) {
	root := newGitRepo(t)
	const source = ".pose/investigations/sample/2026-12-01-findings.md"
	const second = ".pose/investigations/another/2026-12-01-findings.md"
	const dest = ".pose/reports/target.md"
	const other = ".pose/specs/other.md"
	for _, rel := range []string{source, second, dest, other} {
		writeArtifactTestFile(t, root, rel, "same private content")
	}
	call := func(want int, args ...string) string {
		t.Helper()
		var out, diag bytes.Buffer
		code := cmdStorage(root, append([]string{"disposition"}, args...), &out, &diag)
		if code != want || code != 0 && out.Len() != 0 || strings.Contains(out.String()+diag.String(), "private content") {
			t.Fatal(code, out.String(), diag.String())
		}
		return out.String()
	}
	args := []string{"--choice", "consolidate", "--findings", source, "--destination", dest, "--json"}
	raw := call(0, args...)
	var p struct {
		Digest string `json:"plan_digest"`
	}
	if err := json.Unmarshal([]byte(raw), &p); err != nil || p.Digest == "" {
		t.Fatal(err)
	}
	check := append(args, "--expect-plan", p.Digest)
	if got := call(0, check...); got != raw {
		t.Fatal(got)
	}
	if got := call(0, "--choice", "consolidate", "--findings", source, "--destination", dest, "--expect-plan", p.Digest); !strings.Contains(got, "storage.plan_digest="+p.Digest) {
		t.Fatal(got)
	}
	call(2, append(check, "--expect-plan", p.Digest)...)
	call(2, append(args, "--expect-plan=")...)
	call(2, append(args, "--apply")...)
	call(1, "--choice", "triage", "--findings", source, "--expect-plan", p.Digest)
	call(1, "--choice", "consolidate", "--findings", second, "--destination", dest, "--expect-plan", p.Digest)
	call(1, "--choice", "consolidate", "--findings", source, "--destination", other, "--expect-plan", p.Digest)
	writeArtifactTestFile(t, root, dest, "changed private content")
	call(1, check...)
	writeArtifactTestFile(t, root, dest, "same private content")
	writeArtifactTestFile(t, root, source, "changed private content")
	call(1, check...)
}
