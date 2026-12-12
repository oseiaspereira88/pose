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

// Batch round 30, N9: a list item written with * or + under either section
// is named as malformed too, not skipped.
func TestLintNamesStarAndPlusBulletsInParsedSections(t *testing.T) {
	for _, bullet := range []string{"*", "+"} {
		root, _ := suggestChangesRepo(t)
		spec := filepath.Join(root, ".pose/specs/alpha.md")
		raw, _ := os.ReadFile(spec)
		body := string(raw) + bullet + " modified: app/x.go\n\n### Delivery targets\n" + bullet + " capability:x module:app profile:composed-capability entrypoint:app/main.go\n"
		if err := os.WriteFile(spec, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		code, out := runPose(t, root, "lint-spec", "alpha")
		flat := strings.Join(strings.Fields(out), " ")
		if code == 0 || !strings.Contains(flat, `malformed artifact claim "`+bullet+` modified: app/x.go"`) {
			t.Fatalf("N9: a %s claim was not named: %d %s", bullet, code, out)
		}
		lines := strings.Split(body, "\n")
		kept := []string{}
		for _, l := range lines {
			if !strings.HasPrefix(l, bullet+" modified:") {
				kept = append(kept, l)
			}
		}
		if err := os.WriteFile(spec, []byte(strings.Join(kept, "\n")), 0o644); err != nil {
			t.Fatal(err)
		}
		code, out = runPose(t, root, "lint-spec", "alpha")
		flat = strings.Join(strings.Fields(out), " ")
		if code == 0 || !strings.Contains(flat, `malformed delivery target "`+bullet+` capability:x`) {
			t.Fatalf("N9: a %s target was not named: %d %s", bullet, code, out)
		}
	}
}

// Batch round 30, N7 and N10: the undeclared-delivery warning shows each
// claim bounded and quoted, and does not promise a refusal for a spec that
// predates the policy.
func TestTheUndeclaredDeliveryWarningShowsClaimsSafely(t *testing.T) {
	long := "app/" + strings.Repeat("x", 400) + ".go (delivery root app/)"
	got := undeclaredDeliveryWarning([]string{"app/a\x1b[2Jb.go (delivery root app/)", long, "app/c.go", "app/d.go"}, localeEN)
	if strings.ContainsRune(got, '\x1b') || strings.Contains(got, strings.Repeat("x", 200)) || !strings.Contains(got, "1 more") {
		t.Fatalf("N10: a claim reached the warning raw or unbounded: %q", got)
	}
	if !strings.Contains(got, "unless the spec predates the policy's adoption") {
		t.Fatalf("N7: the warning overstates the seal: %q", got)
	}
}
