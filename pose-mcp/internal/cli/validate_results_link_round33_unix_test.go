//go:build unix

package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// Batch round 33, N1511: an authorized results path whose parent is a link
// to other files is never published through: the file the link reaches is
// left as it was.
func TestResultsAreNotPublishedThroughALinkedParent(t *testing.T) {
	t.Parallel()
	root := resultFixture(t)
	relative := ".pose/archive/results/delivery-validation.json"
	configureCanonicalValidationResults(t, root, relative)
	fixtures := filepath.Join(root, "fixtures", "results")
	if err := os.MkdirAll(fixtures, 0o755); err != nil {
		t.Fatal(err)
	}
	fixture := []byte("a fixture\n")
	if err := os.WriteFile(filepath.Join(fixtures, "delivery-validation.json"), fixture, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".pose", "archive"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../fixtures/results", filepath.Join(root, ".pose", "archive", "results")); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := cmdValidate(root, []string{"--json-out", relative}, &stdout, &stderr); code == 0 {
		t.Fatalf("N1511: validation published through a linked parent: %s", stdout.String())
	}
	if got, _ := os.ReadFile(filepath.Join(fixtures, "delivery-validation.json")); !bytes.Equal(got, fixture) {
		t.Fatalf("N1511: the file behind the link was replaced: %q", got)
	}
}
