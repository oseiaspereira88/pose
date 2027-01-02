package specs

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/harne8/pose-mcp/internal/core"
)

// lossyFiles reads the disk and refuses one path.
type lossyFiles struct{ refused string }

func (f lossyFiles) ReadFile(path string) ([]byte, error) {
	if filepath.Base(path) == f.refused {
		return nil, errors.New("refused")
	}
	return os.ReadFile(path)
}
func (lossyFiles) ReadDir(path string) ([]fs.DirEntry, error) { return os.ReadDir(path) }
func (lossyFiles) Lstat(path string) (fs.FileInfo, error)     { return os.Lstat(path) }
func (lossyFiles) Stat(path string) (fs.FileInfo, error)      { return os.Stat(path) }

// The three layouts are read through the caller's files, what could not be
// read is a loss of its spec, and test names are asked only when a follow-up
// is routed.
func TestFollowupSourceReadsEveryLayoutThroughItsPorts(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "governed")
	for name, text := range map[string]string{
		"2026-10-01-flat.md":               "---\nslug: flat\nstatus: done\n---\n## 7. Final Report\n### Follow-ups\n- [open] one\n- @id(two) two\n<!-- - [open] hidden -->\n",
		"2026-10-02-folder/spec.md":        "---\nslug: folder\nstatus: done\n---\n## 7. Final Report\n### Follow-ups\n- [done] three\n",
		"2026-10-03-split/STATUS.md":       "done\n",
		"2026-10-03-split/final-report.md": "## 7. Final Report\n### Follow-ups\n- [open] four\n",
		"2026-10-04-lost.md":               "---\nslug: other\nstatus: done\n---\n",
		"2026-10-05-cut.md":                "---\nslug: cut\n",
	} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	asked := 0
	source := FollowupSource{Files: lossyFiles{"2026-10-04-lost.md"}, Root: root, Dir: dir, DirName: "governed",
		Tests: func() (map[string]bool, []core.SourceLoss) { asked++; return nil, nil }}
	read := source.Read(&ResidualCatalog{})
	got := map[string]string{}
	open := 0
	for _, f := range read.Items {
		got[f.Text] = f.Spec
		if f.Unresolved() {
			open++
		}
	}
	if len(got) != 4 || got["one"] != "flat" || got["two"] != "flat" || got["three"] != "folder" || got["four"] != "split" || open != 3 || asked != 0 {
		t.Fatalf("items %+v, %d open, tests asked %d", read.Items, open, asked)
	}
	if read.Items[1].TrackedID != "" || read.Items[1].IdentityLimit == "" {
		t.Fatalf("an incomplete source cannot certify an identity: %+v", read.Items[1])
	}
	losses := map[string]string{}
	for _, l := range read.Coverage.Losses {
		losses[l.Scope] = l.Kind
	}
	if len(losses) != 2 || losses["lost"] != core.LossReadError || losses["cut"] != core.LossParseError {
		t.Fatalf("losses %+v", read.Coverage.Losses)
	}
	absent := source
	absent.Dir = filepath.Join(root, "absent")
	if read := absent.Read(&ResidualCatalog{}); len(read.Items) != 0 || !read.Coverage.Complete() {
		t.Fatalf("an absent directory is not a loss: %+v", read)
	}
}
