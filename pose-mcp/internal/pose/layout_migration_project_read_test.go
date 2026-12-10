package pose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 25, N8-ProjectRead: the migration reads the project file as the
// declaration reader does, a regular file of bounded size.
func TestTheMigrationReadsTheProjectFileBounded(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".pose")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if doc, err := readProjectDocument(root); err != nil || len(doc) != 0 {
		t.Fatalf("an absent file is not an empty object: %v %v", doc, err)
	}
	big := `{"pad":"` + strings.Repeat("x", 1<<20) + `"}`
	if err := os.WriteFile(filepath.Join(dir, "project.json"), []byte(big), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readProjectDocument(root); err == nil {
		t.Fatal("a project file past the declaration bound was read whole")
	}
	other := filepath.Join(root, "elsewhere.json")
	if err := os.WriteFile(other, []byte(`{"project_id":"proj.x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "project.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(dir, "project.json")); err != nil {
		t.Skip("symlinks unavailable")
	}
	if _, err := readProjectDocument(root); err == nil {
		t.Fatal("a linked project file was followed")
	}
}
