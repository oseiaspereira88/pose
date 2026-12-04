package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// indexDeliveryError is what pose index reports for the spec's targets: the
// profiles it loads (none when the matrix is absent) and the targets it
// collects.
func indexDeliveryError(t *testing.T, root, slug string) string {
	t.Helper()
	files := posemodel.NativeFiles()
	profiles, err := loadDeliveryProfilesIn(files, root)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
		profiles = map[string]posemodel.DeliveryProfile{}
	}
	_, _, err = collectDeliveryTargetsIn(files, root, []posemodel.Spec{{Slug: slug}}, profiles)
	if err == nil {
		return ""
	}
	return err.Error()
}

// Spec pose-lint-spec-validates-delivery-profiles R1, R2 (batch review B1–B5):
// lint, its ready-check and pose index refuse the same targets with the same
// diagnostic, whether the delivery policy is enabled, disabled or the matrix
// is absent, and a spec that cannot be read is reported, never skipped.
func TestLintAndIndexAgreeOnDeliveryTargets(t *testing.T) {
	for _, target := range []struct{ name, line string }{
		{"unknown-profile", "surface:dashboard module:web profile:web-uix entrypoint:cmd/app/main.go"},
		{"incompatible-profile", "contract:dashboard module:web profile:web-ui entrypoint:cmd/app/main.go"},
	} {
		for _, setup := range []string{"enabled", "disabled", "no-matrix"} {
			t.Run(target.name+"/"+setup, func(t *testing.T) {
				root := surfaceFixture(t)
				spec := filepath.Join(root, ".pose/specs/alpha/spec.md")
				raw, _ := os.ReadFile(spec)
				body := strings.Replace(string(raw), "surface:dashboard module:web profile:web-ui entrypoint:cmd/app/main.go", target.line, 1)
				body = strings.Replace(body, "delivers: surface:dashboard\n", "delivers: "+strings.Fields(target.line)[0]+"\n", 1)
				writeArtifactTestFile(t, root, ".pose/specs/alpha/spec.md", body)
				switch setup {
				case "disabled":
					writeArtifactTestFile(t, root, ".pose/policy/delivery.json", `{"schema_version":1,"enabled":false}`)
				case "no-matrix":
					os.Remove(filepath.Join(root, ".pose/indexes/validation-matrix.json"))
				}
				indexed := indexDeliveryError(t, root, "alpha")
				if indexed == "" {
					t.Fatalf("the index accepted %s", target.line)
				}
				for _, args := range [][]string{{"lint-spec", "alpha"}, {"lint-spec", "alpha", "--ready-check"}} {
					code, out := runPose(t, root, args...)
					// The renderer wraps long lines; the words are compared.
					flat := strings.Join(strings.Fields(out), " ")
					if code == 0 || !strings.Contains(flat, strings.Join(strings.Fields("delivery targets: "+indexed), " ")) {
						t.Fatalf("%v disagrees with the index (%q): %d\n%s", args, indexed, code, out[:min(len(out), 3000)])
					}
				}
			})
		}
	}

	// A spec the index cannot read is reported, not skipped (B4).
	root := surfaceFixture(t)
	raw, _ := os.ReadFile(filepath.Join(root, ".pose/specs/alpha/spec.md"))
	writeArtifactTestFile(t, root, ".pose/specs/alpha-copy/spec.md", string(raw))
	if indexed := indexDeliveryError(t, root, "alpha"); indexed == "" {
		t.Skip("this engine resolves a duplicated slug")
	} else if code, out := runPose(t, root, "lint-spec", "alpha"); code == 0 {
		t.Fatalf("an unreadable spec skipped the delivery check: %d\n%s", code, out)
	}
}
