package pose

import (
	"os"
	"path/filepath"
	"testing"
)

// Spec pose-check-strict-remaining-cost-measured R2 (batch round 14, N701):
// a lookup of many slugs answers as GetSpec does — the spec, a missing slug,
// a duplicated identity — from one listing of the catalogue.
func TestASpecLookupAnswersAsGetSpec(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".pose", "specs")
	os.MkdirAll(dir, 0o755)
	write := func(name, slug string) {
		body := "---\nslug: " + slug + "\nstatus: draft\ncreated_at: 2026-12-08\n---\n\n# Spec: " + slug + "\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("2026-12-08-alpha.md", "alpha")
	write("2026-12-08-twin.md", "twin")
	write("2026-12-09-twin.md", "twin")
	s := Store{Root: root}
	lookup, err := SpecDiscoveryFor(s).SpecLookup()
	if err != nil {
		t.Fatal(err)
	}
	for _, slug := range []string{"alpha", "twin", "absent"} {
		want, wantErr := Specs(s).Get(slug)
		got, gotErr := lookup(slug)
		if (wantErr == nil) != (gotErr == nil) || (wantErr != nil && wantErr.Error() != gotErr.Error()) {
			t.Fatalf("%s: lookup error %v, GetSpec error %v", slug, gotErr, wantErr)
		}
		if want != nil && (got == nil || got.Path != want.Path || got.Body != want.Body) {
			t.Fatalf("%s: lookup read %+v, GetSpec read %+v", slug, got, want)
		}
	}
}
