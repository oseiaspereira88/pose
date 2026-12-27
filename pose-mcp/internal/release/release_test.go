package release

import (
	"strings"
	"testing"
)

func TestReleaseRendering(t *testing.T) {
	if CompareReleasePrecedence("v2.1.0-rc.11", "v2.1.0-rc.2") <= 0 || ValidateReleaseVersion("v1.0.0-01") == nil {
		t.Fatal("prerelease ordering")
	}
	p := ChangelogPolicy{Categories: []string{"custom", "fixed"}}
	f := WriteFragment("one", "feature", []byte("# Spec: title"), p.ValidCategories())
	if string(f) != "---\nspec: one\ncategory: fixed\nbreaking: false\n---\ntitle\n" {
		t.Fatal(string(f))
	}
	notes := RenderReleaseNotes("v1.2.3", []ReleaseFragment{{Spec: "one", Category: "custom", Body: "a\nb"}}, p, nil, "")
	if notes != "# POSE v1.2.3\n\n## Custom\n\n- a b (one)\n\n" {
		t.Fatal(notes)
	}
	if _, err := ParseChecksums(strings.Repeat("x", 64) + " file"); err == nil {
		t.Fatal("invalid checksum accepted")
	}
}
