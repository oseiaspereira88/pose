package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-engine-diagnoses-operating-pitfalls R8: a list line under
// ### Artifacts or ### Delivery targets that is not a claim or a target is
// named by lint, before index or the seal stop on it.
func TestLintNamesProseBulletsInParsedSections(t *testing.T) {
	root, _ := suggestChangesRepo(t)
	spec := filepath.Join(root, ".pose/specs/alpha.md")
	raw, _ := os.ReadFile(spec)
	body := string(raw) + "- the reader is documented elsewhere\n\n### Delivery targets\n- the help points to it\n"
	if err := os.WriteFile(spec, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out := runPose(t, root, "lint-spec", "alpha")
	flat := strings.Join(strings.Fields(out), " ")
	if code == 0 || !strings.Contains(flat, `malformed artifact claim "- the reader is documented elsewhere"`) || !strings.Contains(flat, `malformed delivery target "- the help points to it"`) {
		t.Fatalf("prose bullets were not named: %d %s", code, out)
	}
}

// Batch round 30, N9, and round 31, Grammar and Lists: a list item written
// with *, +, a tab or a number under either section is named by lint as a
// warning; the readers skip it, so a valid declaration beside it still reads.
func TestLintWarnsAboutOtherListMarkersInParsedSections(t *testing.T) {
	for _, bullet := range []string{"* ", "+ ", "*\t", "-\t", "1. ", "2) "} {
		root, _ := suggestChangesRepo(t)
		spec := filepath.Join(root, ".pose/specs/alpha.md")
		raw, _ := os.ReadFile(spec)
		body := string(raw) + bullet + "prose about the claims\n\n### Delivery targets\n" + bullet + "prose about the targets\n"
		if err := os.WriteFile(spec, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		code, out := runPose(t, root, "lint-spec", "alpha")
		flat := strings.Join(strings.Fields(out), " ")
		for _, section := range []string{"### Artifacts", "### Delivery targets"} {
			if !strings.Contains(flat, section+": ") || !strings.Contains(out, "is not read as a declaration") {
				t.Fatalf("%q under %s was not named: %d %s", bullet, section, code, out)
			}
		}
		if strings.Contains(flat, "malformed artifact claim") || strings.Contains(flat, "malformed delivery target") {
			t.Fatalf("Grammar: %q is fatal again: %s", bullet, out)
		}
		claims, _, err := posemodel.ParseArtifactClaims(posemodel.Spec{Slug: "alpha", Body: body}, posemodel.ArtifactPolicy{})
		if err != nil || len(claims) != 1 {
			t.Fatalf("Grammar: the valid claim beside %q does not read: %v %v", bullet, claims, err)
		}
	}
}
