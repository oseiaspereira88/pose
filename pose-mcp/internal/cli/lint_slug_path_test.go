package cli

import (
	"os"
	"path/filepath"
	"testing"

	posepkg "github.com/harne8/pose-mcp/internal/pose"
)

// Batch review round 3 of pose-lint-spec-validates-delivery-profiles, F1: a
// spec without a slug field is linted under the slug the index gives it, flat
// or in a dated directory, so its delivery targets resolve.
func TestLintUsesTheIndexSlugForASpecWithoutOne(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	body := "---\nstatus: draft\ncreated_at: 2026-01-02\n---\n\n# Spec\n"
	paths := []string{".pose/specs/2026-01-02-flatspec.md", ".pose/specs/2026-01-02-dirspec/spec.md"}
	for _, rel := range paths {
		path := filepath.Join(root, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	listed, err := posepkg.Specs(posepkg.Store{Root: root}).List("", "")
	if err != nil || len(listed) != 2 {
		t.Fatalf("listed %v %v", listed, err)
	}
	indexed := map[string]bool{}
	for _, spec := range listed {
		indexed[spec.Slug] = true
	}
	for _, rel := range paths {
		slug := posepkg.SpecSlugForPath(filepath.Join(root, filepath.FromSlash(rel)))
		if !indexed[slug] {
			t.Fatalf("%s: lint slug %q is not the index's %v", rel, slug, indexed)
		}
		if problems := lintDeliveryTargetProblems(root, slug); len(problems) > 0 {
			t.Fatalf("%s: %v", rel, problems)
		}
	}
}
