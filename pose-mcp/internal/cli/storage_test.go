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
