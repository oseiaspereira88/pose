package pose

import "testing"

// Batch round 35, spec-need Delimiter8: a frontmatter whose delimiter line
// carries a trailing space is read as the catalogue reads it.
func TestASpacedDelimiterStillOpensTheFrontmatter(t *testing.T) {
	raw := []byte("--- \nslug: alpha\nstatus: done\n---\n# Spec\n")
	if !specTextSlug(raw, "alpha") || !specTextIsDone(raw) {
		t.Fatal("Delimiter8: a spaced delimiter hid a closed spec")
	}
	if fm, _ := SplitFrontmatter(string(raw)); fm["status"] != "done" {
		t.Fatal("control: the catalogue does not read it either")
	}
	if specTextIsDone([]byte("--- \nslug: alpha\nstatus: done\n")) {
		t.Fatal("an unterminated frontmatter was read")
	}
}
