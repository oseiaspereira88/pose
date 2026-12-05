package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Batch review of pose-check-strict-remaining-cost-measured: the CPU profile
// goes to a new file only, never over an existing one or the JSON output; an
// empty path and --quiet with --timings are refused; a failed write is kept.
func TestCheckCPUProfileIsWrittenToANewFileOnly(t *testing.T) {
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
	root := t.TempDir()
	if err := os.Symlink(root, filepath.Join(t.TempDir(), "alias")); err != nil {
		t.Skip(err)
	}
	link := filepath.Join(t.TempDir(), "via")
	os.Symlink(root, link)
	var out, errOut bytes.Buffer
	if code := cmdCheck(root, []string{"--cpu-profile", filepath.Join(link, "out.json"), "--json-out", "out.json"}, &out, &errOut); code != 2 {
		t.Fatalf("a profile aliasing the JSON output: %d %s%s", code, out.String(), errOut.String())
	}
}
