package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 33, N3: a cited note archived with a body larger than any
// whole-file bound still resolves: its frontmatter is read whatever the
// body's size.
func TestALargeArchivedNoteStillResolves(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	archive := filepath.Join(root, ".pose", "knowledge", "archive")
	if err := os.MkdirAll(archive, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\ntype: note\nslug: big\n---\n\n" + strings.Repeat("text of the note\n", 5<<20/17+1)
	if err := os.WriteFile(filepath.Join(archive, "2020-01-01-note-big.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".pose", "specs", "cites"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".pose", "specs", "cites", "spec.md"), []byte("---\nslug: cites\n---\n\nSee knowledge:big.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if failures := validateKnowledgeRefsWith(root, render(&out, &errOut)); failures != 0 {
		t.Fatalf("N3: a large archived note's citation does not resolve: %s", out.String())
	}
}

// Batch round 34, knowledge Header4: a note whose frontmatter is longer
// than any fixed prefix, with its slug after 70 KiB of comments, still
// resolves once archived: the header is read through its closing line.
func TestALongFrontmatterArchivedNoteStillResolves(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	archive := filepath.Join(root, ".pose", "knowledge", "archive")
	if err := os.MkdirAll(archive, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\ntype: note\n" + strings.Repeat("# a comment of the header\n", 70<<10/26+1) + "slug: long-head\n---\n\nbody\n"
	if err := os.WriteFile(filepath.Join(archive, "2020-01-01-note-long-head.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".pose", "specs", "cites"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".pose", "specs", "cites", "spec.md"), []byte("---\nslug: cites\n---\n\nSee knowledge:long-head.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if failures := validateKnowledgeRefsWith(root, render(&out, &errOut)); failures != 0 {
		t.Fatalf("Header4: an archived note with a long frontmatter does not resolve: %s", out.String())
	}
}
