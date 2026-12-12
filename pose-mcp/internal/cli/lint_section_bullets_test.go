package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
