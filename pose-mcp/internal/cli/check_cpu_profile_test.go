package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch review of pose-check-strict-remaining-cost-measured: the CPU profile
// goes to a new file only, never over an existing one or the JSON output; an
// empty path and --quiet with --timings are refused; a failed write is kept.
func TestCheckCPUProfileIsWrittenToANewFileOnly(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	existing := filepath.Join(t.TempDir(), "kept.prof")
	if err := os.WriteFile(existing, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string][]string{
		"existing file":     {"--cpu-profile", existing},
		"empty path":        {"--cpu-profile", ""},
		"same as json-out":  {"--cpu-profile", filepath.Join(root, "out.json"), "--json-out", "out.json"},
		"quiet and timings": {"--quiet", "--timings"},
	} {
		var out, errOut bytes.Buffer
		if code := cmdCheck(root, args, &out, &errOut); code != 2 {
			t.Errorf("%s: exit %d, want 2: %s%s", name, code, out.String(), errOut.String())
		}
	}
	if raw, _ := os.ReadFile(existing); string(raw) != "keep me" {
		t.Fatalf("the existing file was changed: %q", raw)
	}
	if _, err := os.Stat(filepath.Join(root, "out.json")); err == nil {
		t.Fatal("a refused run wrote its JSON output")
	}
	failing := &profileSink{w: failingWriter{}}
	if _, err := failing.Write([]byte("x")); err == nil || failing.err == nil {
		t.Fatal("a failed profile write was not kept")
	}
	if _, err := failing.Write([]byte("y")); err == nil {
		t.Fatal("a profile write after a failure succeeded")
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("device full") }

// Batch review round 4: the profile and the JSON output named through a
// linked directory are the same file, and refused.
func TestCheckCPUProfileAndJSONThroughALinkAreOneFile(t *testing.T) {
	// The diagnostic is read in English (batch review round 7, N3).
	t.Setenv("POSE_LOCALE", "en")
	root := t.TempDir()
	// The link the command is given is the one checked (batch review round
	// 6, F7), and the refusal names the same-destination reason.
	link := filepath.Join(t.TempDir(), "via")
	if err := os.Symlink(root, link); err != nil {
		t.Skip(err)
	}
	var out, errOut bytes.Buffer
	if code := cmdCheck(root, []string{"--cpu-profile", filepath.Join(link, "out.json"), "--json-out", "out.json"}, &out, &errOut); code != 2 || !strings.Contains(out.String()+errOut.String(), "same file") {
		t.Fatalf("a profile aliasing the JSON output: %d %s%s", code, out.String(), errOut.String())
	}
}

// Batch review round 6, F3–F5 and F9: through the command, the profile is
// published at its destination when the run ends, and no staged file stays.
func TestCheckCPUProfileIsPublishedWhole(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dir := t.TempDir()
	dest := filepath.Join(dir, "run.pprof")
	var out, errOut bytes.Buffer
	cmdCheck(root, []string{"--cpu-profile", dest}, &out, &errOut)
	info, err := os.Stat(dest)
	if err != nil || info.Size() == 0 {
		t.Fatalf("the profile was not published: %v\n%s%s", err, out.String(), errOut.String())
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("a staged file stayed beside the profile: %v", entries)
	}
}

// Batch review round 8, N10: destinations that differ only in case are one
// file on a case-insensitive volume, and are refused as one.
func TestProfileAndJSONDifferingInCaseAreOneDestination(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if !sameDestination(filepath.Join(dir, "Out.json"), filepath.Join(dir, "out.JSON")) {
		t.Fatal("two spellings of one name were judged distinct")
	}
	// Composed and decomposed forms of one name (batch review round 9, N43).
	if !sameDestination(filepath.Join(dir, "caf\u00e9.json"), filepath.Join(dir, "cafe\u0301.json")) {
		t.Fatal("two normalizations of one name were judged distinct")
	}
}

// Batch review round 11, N52: a profile that would occupy the directory of the
// JSON report, or sit inside it, is refused before the run.
func TestProfileNestedWithTheJSONOutputIsRefused(t *testing.T) {
	t.Setenv("POSE_LOCALE", "en")
	root := t.TempDir()
	var out, errOut bytes.Buffer
	if code := cmdCheck(root, []string{"--cpu-profile", filepath.Join(root, "reports"), "--json-out", "reports/check.json"}, &out, &errOut); code != 2 {
		t.Fatalf("a profile at the JSON report's directory was accepted: %d %s%s", code, out.String(), errOut.String())
	}
	if !strings.Contains(out.String()+errOut.String(), "conflict") {
		t.Fatalf("a directory conflict was reported as something else: %s%s", out.String(), errOut.String())
	}
	if _, err := os.Stat(filepath.Join(root, "reports")); err == nil {
		t.Fatal("the refused run created the profile")
	}
}

// Batch round 14 of pose-check-strict-remaining-cost-measured, N702 and N703:
// a profile that reaches the report's directory through an alias the
// preflight cannot see still fails the check's verdict, never an exit 1
// after a printed success, and the JSON outcome says fail.
func TestAnUnwritableReportFailsTheVerdict(t *testing.T) {
	t.Setenv("POSE_LOCALE", "en")
	root, _ := installFreshInstance(t)
	if err := os.Mkdir(filepath.Join(root, "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code := 0
	code = cmdCheck(root, []string{"--json", "--cpu-profile", filepath.Join(root, "real", "reports"), "--json-out", "alias/reports/check.json"}, &out, &errOut)
	if code != 1 {
		t.Fatalf("an unwritable report did not fail the check: %d %s%s", code, out.String(), errOut.String())
	}
	var doc map[string]any
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("stdout is not one JSON document: %v %s", err, out.String())
	}
	if raw, _ := json.Marshal(doc); strings.Contains(string(raw), `"outcome":"pass"`) || strings.Contains(string(raw), `"state":"pass"`) {
		t.Fatalf("the JSON verdict says pass while the check fails: %s", raw)
	}
}
