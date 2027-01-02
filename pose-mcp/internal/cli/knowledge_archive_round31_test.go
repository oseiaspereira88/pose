package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// Batch round 31, Slug: an archived artifact whose slug is quoted still
// resolves its citation, as the live artifact did.
func TestAQuotedArchivedSlugStillResolves(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	archive := filepath.Join(root, ".pose", "knowledge", "archive")
	os.MkdirAll(archive, 0o755)
	os.WriteFile(filepath.Join(archive, "2020-01-01-note-old.md"), []byte("---\ntype: note\nslug: \"old\"\nexpires_at: 2020-02-01\n---\n\n# note\n"), 0o644)
	os.MkdirAll(filepath.Join(root, ".pose", "specs", "cites"), 0o755)
	os.WriteFile(filepath.Join(root, ".pose", "specs", "cites", "spec.md"), []byte("---\nslug: cites\n---\n\nSee knowledge:old.\n"), 0o644)
	var out, errOut bytes.Buffer
	if failures := validateKnowledgeRefsWith(root, render(&out, &errOut)); failures != 0 {
		t.Fatalf("a quoted archived slug does not resolve: %s %s", out.String(), errOut.String())
	}
}
