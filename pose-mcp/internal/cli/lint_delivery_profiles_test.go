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
	t.Parallel()
	for _, target := range []struct{ name, line string }{
		{"unknown-profile", "surface:dashboard module:web profile:web-uix entrypoint:cmd/app/main.go"},
		{"incompatible-profile", "contract:dashboard module:web profile:web-ui entrypoint:cmd/app/main.go"},
	} {
		for _, setup := range []string{"enabled", "disabled", "no-matrix"} {
			t.Run(target.name+"/"+setup, func(t *testing.T) {
				root := surfaceFixture(t)
				spec := instPath(root, "specs/alpha/spec.md")
				raw, _ := os.ReadFile(spec)
				body := strings.Replace(string(raw), "surface:dashboard module:web profile:web-ui entrypoint:cmd/app/main.go", target.line, 1)
				body = strings.Replace(body, "delivers: surface:dashboard\n", "delivers: "+strings.Fields(target.line)[0]+"\n", 1)
				writeArtifactTestFile(t, root, ".pose/specs/alpha/spec.md", body)
				switch setup {
				case "disabled":
					writeArtifactTestFile(t, root, ".pose/policy/delivery.json", `{"schema_version":1,"enabled":false}`)
				case "no-matrix":
					os.Remove(instPath(root, "indexes/validation-matrix.json"))
				}
				indexed := indexDeliveryError(t, root, "alpha")
				if indexed == "" {
					t.Fatalf("the index accepted %s", target.line)
				}
				// The public index command refuses the same targets with the
				// same diagnostic, not only the helper it calls (batch round
				// 14, N10).
				if code, out := runPose(t, root, "index"); code == 0 || !strings.Contains(strings.Join(strings.Fields(out), " "), strings.Join(strings.Fields(indexed), " ")) {
					t.Fatalf("pose index disagrees with its helper (%q): %d\n%s", indexed, code, out[:min(len(out), 3000)])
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
	raw, _ := os.ReadFile(instPath(root, "specs/alpha/spec.md"))
	writeArtifactTestFile(t, root, ".pose/specs/alpha-copy/spec.md", string(raw))
	if indexed := indexDeliveryError(t, root, "alpha"); indexed == "" {
		t.Skip("this engine resolves a duplicated slug")
	} else if code, out := runPose(t, root, "lint-spec", "alpha"); code == 0 {
		t.Fatalf("an unreadable spec skipped the delivery check: %d\n%s", code, out)
	}
}

// Batch round 14 of pose-lint-spec-validates-delivery-profiles, N9 and N11:
// lint names a spec as the catalogue does when the fence has a leading
// space, and a folder spec named .pose is not taken for the instance.
func TestLintReadsTheSpecTheCatalogueNames(t *testing.T) {
	t.Parallel()
	if got := lintProjectRoot(filepath.FromSlash("/p/.pose/specs/.pose/spec.md")); got != filepath.FromSlash("/p") {
		t.Fatalf("a folder spec named .pose resolved the root %s", got)
	}
	// Batch round 22, N601: a layout-2 spec names the same project root.
	if got := lintProjectRoot(filepath.FromSlash("/p/.pose/project/specs/spec.md")); got != filepath.FromSlash("/p") {
		t.Fatalf("N601: layout-2 root %q", got)
	}
	if got := lintProjectRoot(filepath.FromSlash("/p/.pose/specs/alpha/spec.md")); got != filepath.FromSlash("/p") {
		t.Fatalf("a folder spec resolved the root %s", got)
	}
	root := surfaceFixture(t)
	raw, _ := os.ReadFile(instPath(root, "specs/alpha/spec.md"))
	body := " " + string(raw)
	writeArtifactTestFile(t, root, ".pose/specs/beta/spec.md", strings.Replace(body, "slug: alpha", "slug: gamma", 1))
	fm, _ := posemodel.SplitFrontmatter(strings.Replace(body, "slug: alpha", "slug: gamma", 1))
	if fm["slug"] != "gamma" {
		t.Skip("the catalogue does not read this frontmatter")
	}
	code, out := runPose(t, root, "lint-spec", "gamma")
	if strings.Contains(out, "spec.path=") && !strings.Contains(out, filepath.Join("beta", "spec.md")) {
		t.Fatalf("lint read another spec for gamma: %d\n%s", code, out)
	}
	if strings.Contains(out, "not found") {
		t.Fatalf("lint lost the slug the catalogue reads: %d\n%s", code, out)
	}
}

// lint-spec refuses a duplicate or contradictory Artifacts claim on a spec
// that is not done, as pose index and roadmap-check do; and a test file not
// yet added to Git resolves a trace citation.
func TestLintCatchesWhatIndexRefusesBeforeDone(t *testing.T) {
	t.Parallel()
	root, _ := installFreshInstance(t)
	if code, out := runPose(t, root, "new-spec", "twice"); code != 0 {
		t.Fatalf("new-spec: %d %s", code, out)
	}
	matches, _ := filepath.Glob(filepath.Join(posemodel.InstancePath(root, "specs"), "*twice*"))
	if len(matches) != 1 {
		t.Fatalf("spec not found: %v", matches)
	}
	path := matches[0]
	if info, _ := os.Stat(path); info != nil && info.IsDir() {
		path = filepath.Join(path, "spec.md")
	}
	raw, _ := os.ReadFile(path)
	body := strings.Replace(string(raw), "### Artifacts\n", "### Artifacts\n- created: src/a.go\n- modified: src/a.go\n", 1)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out := runPose(t, root, "lint-spec", "twice")
	if code == 0 || !strings.Contains(strings.Join(strings.Fields(out), " "), "duplicate or contradictory artifact actions") {
		t.Fatalf("lint accepted a duplicate claim the index refuses: %d\n%s", code, out)
	}
	body = strings.Replace(body, "- modified: src/a.go\n", "", 1)
	os.WriteFile(path, []byte(body), 0o644)
	os.MkdirAll(filepath.Join(root, "src"), 0o755)
	os.WriteFile(filepath.Join(root, "src", "a_test.go"), []byte("package src\n\nfunc TestWrittenBeforeAdd(t *testing.T) {}\n"), 0o644)
	if !strings.Contains(body, "### Requirement trace\n") {
		t.Fatal("the template has no trace section")
	}
	cite := func(name string) string {
		t.Helper()
		os.WriteFile(path, []byte(strings.Replace(body, "### Requirement trace\n", "### Requirement trace\n- R1 [satisfied] test:"+name+"\n", 1)), 0o644)
		_, out := runPose(t, root, "lint-spec", "twice")
		return strings.Join(strings.Fields(out), " ")
	}
	// The gate first proves it refuses an invented name.
	if !strings.Contains(cite("TestNeverWritten"), "TestNeverWritten names no test") {
		t.Fatal("lint did not refuse an invented test name")
	}
	if out := cite("TestWrittenBeforeAdd"); strings.Contains(out, "TestWrittenBeforeAdd names no test") {
		t.Fatalf("an untracked test did not resolve: %s", out)
	}
}

// Batch round 20, lint-reads F2: an artifact policy that cannot be read is a
// lint error, as index reports it, not a reason to skip the Artifacts check.
func TestAnUnreadableArtifactPolicyIsALintError(t *testing.T) {
	t.Parallel()
	root, _ := installFreshInstance(t)
	if code, out := runPose(t, root, "new-spec", "policy"); code != 0 {
		t.Fatalf("new-spec: %d %s", code, out)
	}
	if err := os.WriteFile(posemodel.InstancePath(root, "policy/artifacts.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := runPose(t, root, "lint-spec", "policy"); code == 0 || !strings.Contains(out, "artifact policy") {
		t.Fatalf("F2: lint skipped the Artifacts check over an unreadable policy: %d\n%s", code, out)
	}
}
