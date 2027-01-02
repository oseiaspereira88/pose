package release

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type diskFiles struct{ fixtureFiles }

func (diskFiles) ReadFile(p string) ([]byte, error)                 { return os.ReadFile(p) }
func (diskFiles) Stat(p string) (os.FileInfo, error)                { return os.Stat(p) }
func (diskFiles) WriteFile(p string, b []byte, m os.FileMode) error { return os.WriteFile(p, b, m) }

func TestFragmentsOwing(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	glob := func(pattern string) []string { paths, _ := filepath.Glob(pattern); return paths }
	ledger := Fragments{
		Files: diskFiles{}, Dir: filepath.Join(root, "changelogs"), Policy: filepath.Join(root, "policy.json"),
		Glob: glob, Specs: func() []string { return glob(filepath.Join(root, "specs", "*.md")) },
		Frontmatter: func(text string) map[string]string {
			fields := map[string]string{}
			for _, line := range strings.Split(text, "\n") {
				if key, value, ok := strings.Cut(line, ": "); ok {
					fields[key] = value
				}
			}
			return fields
		},
		Body:       func(text string) string { return text[strings.LastIndex(text, "---")+3:] },
		Categories: ChangelogPolicy{}.ValidCategories,
	}
	done := "status: done\ncompleted_at: 2027-01-02\n"
	write("specs/a.md", "slug: owes\ntask_type: feature\n"+done+"# Spec: A title\n")
	write("specs/b.md", "slug: pending\n"+done)
	write("specs/c.md", "slug: shipped\n"+done)
	write("specs/d.md", "slug: silent\nchangelog: none\n"+done)
	write("specs/e.md", "slug: before\nstatus: done\ncompleted_at: 2026-12-31\n")
	write("specs/f.md", "slug: open\nstatus: in-progress\n")
	write("changelogs/v1.0.0.md", "- text (`shipped`)")
	write("changelogs/unreleased/README.md", "")
	write("changelogs/unreleased/other.md", "---\nspec: pending\ncategory: fixed\n---\ntext")
	write("changelogs/unreleased/zero.md", "---\ncategory: novel\n---\n")
	if _, err := ledger.Owing(); !errors.Is(err, ErrNoChangelogPolicy) {
		t.Fatalf("R1: no policy: %v", err)
	}
	if path, err := ledger.WriteClosed("owes"); path != "" || err != nil {
		t.Fatalf("R1: a fragment without a policy: %q %v", path, err)
	}
	write("policy.json", `{"adopted_at":""}`)
	if owing, err := ledger.Owing(); len(owing) != 0 || err != nil {
		t.Fatalf("R1: an unadopted policy: %v %v", owing, err)
	}
	write("policy.json", `{"adopted_at":"2027-01-01"}`)
	if got := ledger.Pending(); !slices.Equal(got, []FragmentReport{{Name: "other.md", Spec: "pending"}, {"zero.md", "zero", true, true}}) {
		t.Fatalf("R1: pending %+v", got)
	}
	owing, err := ledger.Owing()
	if err != nil || len(owing) != 1 || owing[0].Slug != "owes" {
		t.Fatalf("R1: owing %v %v", owing, err)
	}
	path, err := ledger.WriteClosed("owes")
	if raw, _ := os.ReadFile(path); err != nil || string(raw) != "---\nspec: owes\ncategory: added\nbreaking: false\n---\nA title\n" {
		t.Fatalf("R1: fragment %q %v", raw, err)
	}
	if _, err := ledger.Write(owing[0]); err == nil {
		t.Fatal("R1: an existing fragment was written over")
	}
	if owing, _ := ledger.Owing(); len(owing) != 0 {
		t.Fatalf("R1: owing after the write: %v", owing)
	}
}

func TestPreviewNotes(t *testing.T) {
	t.Parallel()
	if got := PreviewNotes("", "", []PreviewSource{{Name: "x.md", Text: "no frontmatter"}, {Name: "y.md", Text: "---\n---\n<!-- only -->"}}); got != "## Unreleased\n\n_No user-facing changes recorded._\n" {
		t.Fatalf("%q", got)
	}
	source := func(name, body string, fields map[string]string) PreviewSource {
		return PreviewSource{Name: name, Text: "---\n---\n" + body, Fields: fields}
	}
	got := PreviewNotes("v2", "a", []PreviewSource{
		source("a1.md", "one\n <!-- x --> two <!-- open", map[string]string{"category": "novel"}),
		source("f.md", "three", map[string]string{"category": "security", "spec": "a2", "breaking": "TRUE"}),
		source("b.md", "left out", nil),
	})
	if want := "## POSE v2\n\n### ⚠️ Breaking changes\n- three (`a2`)\n\n### Security\n- three (`a2`)\n\n### Changed\n- one two (`a1`)\n\n"; got != want {
		t.Fatalf("%q", got)
	}
}
