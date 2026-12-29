package pose

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Spec pose-instance-layout-switch R5: the docs gate flags a .pose/ path a
// declared doc cites when it does not exist, or when it spells a layout-1
// path a layout-2 instance keeps elsewhere; a path that exists where the
// layout keeps it, and a placeholder, pass.
func TestCheckDocsFlagsAPosePathThatDoesNotExist(t *testing.T) {
	doc := "---\ntitle: A\ndoc_type: reference\n---\n" +
		"Specs live in `.pose/specs/`.\n" +
		"Follow `.pose/governance/workflows/feature.md`.\n" +
		"See `.pose/governance/nope.md`.\n" +
		"Name it `.pose/project/specs/YYYY-MM-DD-<slug>.md`.\n"
	for _, layout := range []int{1, 2} {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, ".pose"), 0o755); err != nil {
			t.Fatal(err)
		}
		feature := ".pose/workflows/feature.md"
		if layout == 2 {
			if err := os.WriteFile(filepath.Join(root, ".pose", "project.json"), []byte(`{"schema_version":1,"project_id":"p","layout_version":2}`), 0o644); err != nil {
				t.Fatal(err)
			}
			feature = ".pose/governance/workflows/feature.md"
		} else {
			writeDocsFile(t, root, ".pose/specs/a.md", "x\n")
		}
		writeDocsFile(t, root, feature, "x\n")
		if layout == 2 {
			if _, err := EnsureLayoutBarrier(root); err != nil {
				t.Fatal(err)
			}
		}
		writeDocsFile(t, root, "docs/a.md", doc)
		manifest := &DocsManifest{SchemaVersion: 1, Entries: []DocsEntry{{Path: "docs/a.md", DocType: "reference"}}}
		var got []string
		for _, issue := range Docs(Store{Root: root}).CheckDocs(context.Background(), manifest).Issues {
			if issue.Rule == "broken_pose_path" {
				if issue.Severity != "error" {
					t.Errorf("layout %d: broken_pose_path is %s by default", layout, issue.Severity)
				}
				got = append(got, issue.Message)
			}
		}
		joined := strings.Join(got, "\n")
		want := map[int][]string{
			// Layout 1 keeps the layout-1 spelling; the layout-2 paths do not exist there.
			1: {`cites ".pose/governance/workflows/feature.md", which does not exist`, `cites ".pose/governance/nope.md", which does not exist`},
			2: {`cites ".pose/specs", a layout-1 path this instance keeps at ".pose/project/specs"`, `cites ".pose/governance/nope.md", which does not exist`},
		}[layout]
		if len(got) != len(want) {
			t.Fatalf("layout %d: broken_pose_path issues:\n%s", layout, joined)
		}
		for _, w := range want {
			if !strings.Contains(joined, w) {
				t.Errorf("layout %d: missing %q in:\n%s", layout, w, joined)
			}
		}
	}
}
