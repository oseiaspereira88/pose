//go:build unix

package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// Batch round 34, relocation N161: the results directory swapped for a
// link after its check is not published through: the staging file and the
// rename go through the directory checked, and the file behind the link is
// left as it was.
func TestResultsSwappedForALinkAfterTheCheckAreNotRedirected(t *testing.T) {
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
	results := filepath.Join(root, ".pose", "archive", "results")
	if err := os.MkdirAll(results, 0o755); err != nil {
		t.Fatal(err)
	}
	beforeResultsPublished = func(dir string) {
		os.Rename(dir, dir+".checked")
		if err := os.Symlink("../../fixtures/results", dir); err != nil {
			t.Error(err)
		}
	}
	defer func() { beforeResultsPublished = nil }()
	var stdout, stderr bytes.Buffer
	cmdValidate(root, []string{"--json-out", relative}, &stdout, &stderr)
	if got, _ := os.ReadFile(filepath.Join(fixtures, "delivery-validation.json")); !bytes.Equal(got, fixture) {
		t.Fatalf("N161: the file behind the link was replaced: %q", got)
	}
	entries, _ := os.ReadDir(fixtures)
	if len(entries) != 1 {
		t.Fatalf("N161: staging reached the link's target: %v", entries)
	}
	if _, err := os.Stat(filepath.Join(results+".checked", "delivery-validation.json")); err != nil {
		t.Fatalf("N161: the results were not published in the directory checked: %v", err)
	}
}
