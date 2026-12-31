package pose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fixtureStore builds a hermetic .pose/specs tree: two canonical specs, one
// section-split directory and one legacy flat file carrying template-style
// trailing comments.
func fixtureStore(t *testing.T) ProjectRead {
	t.Helper()
	root := t.TempDir()
	write := func(rel, content string) {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".pose/specs/alpha/spec.md", `---
slug: alpha
status: done
created_at: 2026-06-01
completed_at: 2026-06-02
components: semantic-enricher
---

# Spec: alpha

## 1. Intent
Alpha body text.
`)
	write(".pose/specs/beta/spec.md", `---
slug: beta
status: draft
created_at: 2026-06-03
components: mcp-server, cli
---

# Spec: beta
`)
	write(".pose/specs/legacy-flat.md", `---
slug: legacy-flat
status: done        # draft | in-progress | done
created_at: 2026-05-01
completed_at: 2026-05-02   # stamped on done
supersedes:          # slug da spec substituída
components: cli
---

# Spec: legacy-flat
`)
	write(".pose/specs/split-spec/intent.md", `# Intent: split-spec

Split spec intent.
`)
	write(".pose/specs/split-spec/requirements.md", `# Requirements: split-spec

- Keep section files visible to the board.
`)
	write(".pose/specs/split-spec/tasks.md", `# Tasks: split-spec

- [ ] Exercise split layout parsing.
`)
	write(".pose/specs/split-spec/STATUS.md", `# Status

- **Estado:** in-progress
`)
	write(".pose/specs/.gitkeep", "")
	return ProjectRead{Root: root}
}

func TestValidateSlug(t *testing.T) {
	for _, ok := range []string{"alpha", "semql-entity-aliases", "a.b_c-1"} {
		if err := ValidateSlug(ok); err != nil {
			t.Errorf("ValidateSlug(%q) = %v, want nil", ok, err)
		}
	}
	for _, bad := range []string{"", "..", "../etc", "a/b", "a\\b", "UPPER", "-lead", ".hidden"} {
		if err := ValidateSlug(bad); err == nil {
			t.Errorf("ValidateSlug(%q) = nil, want error (traversal guard)", bad)
		}
	}
}

func TestGetSpec_Canonical(t *testing.T) {
	s := fixtureStore(t)
	sp, err := Specs(s).Get("alpha")
	if err != nil {
		t.Fatalf("GetSpec(alpha): %v", err)
	}
	if sp.Status != "done" || sp.CreatedAt != "2026-06-01" || sp.CompletedAt != "2026-06-02" {
		t.Errorf("frontmatter mismatch: %+v", sp)
	}
	if sp.Title != "Spec: alpha" {
		t.Errorf("Title = %q, want %q", sp.Title, "Spec: alpha")
	}
	if !strings.Contains(sp.Body, "Alpha body text.") {
		t.Errorf("body not included: %q", sp.Body)
	}
	if len(sp.Components) != 1 || sp.Components[0] != "semantic-enricher" {
		t.Errorf("Components = %v, want [semantic-enricher]", sp.Components)
	}
}

func TestGetSpec_LegacyFlatWithComments(t *testing.T) {
	s := fixtureStore(t)
	sp, err := Specs(s).Get("legacy-flat")
	if err != nil {
		t.Fatalf("GetSpec(legacy-flat): %v", err)
	}
	if sp.Status != "done" {
		t.Errorf("Status = %q, want done (template comment must be stripped)", sp.Status)
	}
	if sp.CompletedAt != "2026-05-02" {
		t.Errorf("CompletedAt = %q, want 2026-05-02", sp.CompletedAt)
	}
	if sp.Supersedes != "" {
		t.Errorf("Supersedes = %q, want empty (comment-only value)", sp.Supersedes)
	}
}

func TestGetSpec_SplitDirectory(t *testing.T) {
	s := fixtureStore(t)
	sp, err := Specs(s).Get("split-spec")
	if err != nil {
		t.Fatalf("GetSpec(split-spec): %v", err)
	}
	if sp.Status != "in-progress" {
		t.Errorf("Status = %q, want in-progress", sp.Status)
	}
	if sp.Title != "Intent: split-spec" {
		t.Errorf("Title = %q, want %q", sp.Title, "Intent: split-spec")
	}
	for _, want := range []string{"Split spec intent.", "Keep section files visible", "Exercise split layout parsing"} {
		if !strings.Contains(sp.Body, want) {
			t.Errorf("body missing %q: %q", want, sp.Body)
		}
	}
}

func TestGetSpec_NotFoundAndInvalid(t *testing.T) {
	s := fixtureStore(t)
	if _, err := Specs(s).Get("missing"); err == nil {
		t.Error("expected not-found error")
	}
	if _, err := Specs(s).Get("../escape"); err == nil {
		t.Error("expected slug validation error")
	}
}

func TestListSpecs_SortedNoBody(t *testing.T) {
	s := fixtureStore(t)
	specs, err := Specs(s).List("", "")
	if err != nil {
		t.Fatalf("ListSpecs: %v", err)
	}
	if len(specs) != 4 {
		t.Fatalf("len = %d, want 4 (%+v)", len(specs), specs)
	}
	want := []string{"alpha", "beta", "legacy-flat", "split-spec"}
	for i, w := range want {
		if specs[i].Slug != w {
			t.Errorf("specs[%d].Slug = %q, want %q (sorted)", i, specs[i].Slug, w)
		}
		if specs[i].Body != "" {
			t.Errorf("listing must not carry body (slug %s)", specs[i].Slug)
		}
	}
}

func TestListSpecs_StatusFilter(t *testing.T) {
	s := fixtureStore(t)
	done, err := Specs(s).List("DONE", "") // case-insensitive
	if err != nil {
		t.Fatalf("ListSpecs(done): %v", err)
	}
	if len(done) != 2 {
		t.Errorf("done count = %d, want 2", len(done))
	}
	draft, _ := Specs(s).List("draft", "")
	if len(draft) != 1 || draft[0].Slug != "beta" {
		t.Errorf("draft filter mismatch: %+v", draft)
	}
	inProgress, _ := Specs(s).List("in-progress", "")
	if len(inProgress) != 1 || inProgress[0].Slug != "split-spec" {
		t.Errorf("in-progress filter mismatch: %+v", inProgress)
	}
}

// TestListSpecs_MultiStatusFilter exercises the comma-separated status
// filter (spec pose-mcp-query-ergonomics R1): a caller wanting "everything
// open" should get it in one call instead of one round trip per status.
func TestListSpecs_MultiStatusFilter(t *testing.T) {
	s := fixtureStore(t)

	open, err := Specs(s).List("draft,in-progress", "")
	if err != nil {
		t.Fatalf("ListSpecs(draft,in-progress): %v", err)
	}
	gotSlugs := map[string]bool{}
	for _, sp := range open {
		gotSlugs[sp.Slug] = true
	}
	if len(open) != 2 || !gotSlugs["beta"] || !gotSlugs["split-spec"] {
		t.Errorf("multi-status filter = %+v, want [beta split-spec]", open)
	}

	// Case-insensitive and tolerant of stray whitespace around commas.
	spaced, err := Specs(s).List(" DRAFT , In-Progress ", "")
	if err != nil {
		t.Fatalf("ListSpecs(spaced): %v", err)
	}
	if len(spaced) != 2 {
		t.Errorf("spaced multi-status filter = %+v, want 2 items", spaced)
	}

	// A single value keeps behaving exactly as before comma-splitting existed.
	draftOnly, err := Specs(s).List("draft", "")
	if err != nil {
		t.Fatalf("ListSpecs(draft): %v", err)
	}
	if len(draftOnly) != 1 || draftOnly[0].Slug != "beta" {
		t.Errorf("single-value filter regressed: %+v", draftOnly)
	}
}

// TestListSpecs_ComponentsFilter exercises the `components` filter (spec
// pose-spec-components-scope R2): OR semantics across a comma-separated
// list, case-insensitive, composable with the status filter, and a spec
// with no `components:` tag never matches a non-empty filter.
func TestListSpecs_ComponentsFilter(t *testing.T) {
	s := fixtureStore(t)

	cli, err := Specs(s).List("", "cli")
	if err != nil {
		t.Fatalf("ListSpecs(components=cli): %v", err)
	}
	gotSlugs := map[string]bool{}
	for _, sp := range cli {
		gotSlugs[sp.Slug] = true
	}
	if len(cli) != 2 || !gotSlugs["beta"] || !gotSlugs["legacy-flat"] {
		t.Errorf("components=cli = %+v, want [beta legacy-flat]", cli)
	}

	// Case-insensitive.
	ciCli, err := Specs(s).List("", "CLI")
	if err != nil {
		t.Fatalf("ListSpecs(components=CLI): %v", err)
	}
	if len(ciCli) != len(cli) {
		t.Errorf("case-insensitive components filter = %+v, want same as lowercase (%+v)", ciCli, cli)
	}

	// OR across a comma-separated list, each value matching a different spec.
	orFilter, err := Specs(s).List("", "mcp-server,semantic-enricher")
	if err != nil {
		t.Fatalf("ListSpecs(components=mcp-server,semantic-enricher): %v", err)
	}
	gotSlugs = map[string]bool{}
	for _, sp := range orFilter {
		gotSlugs[sp.Slug] = true
	}
	if len(orFilter) != 2 || !gotSlugs["alpha"] || !gotSlugs["beta"] {
		t.Errorf("OR components filter = %+v, want [alpha beta]", orFilter)
	}

	// Composable with the status filter: intersection, not just an
	// independent OR.
	draftCli, err := Specs(s).List("draft", "cli")
	if err != nil {
		t.Fatalf("ListSpecs(status=draft, components=cli): %v", err)
	}
	if len(draftCli) != 1 || draftCli[0].Slug != "beta" {
		t.Errorf("status+components filter = %+v, want [beta]", draftCli)
	}

	// A spec with no components: tag never matches a non-empty filter.
	noneMatch, err := Specs(s).List("", "nonexistent-component")
	if err != nil {
		t.Fatalf("ListSpecs(components=nonexistent-component): %v", err)
	}
	if len(noneMatch) != 0 {
		t.Errorf("components=nonexistent-component = %+v, want empty", noneMatch)
	}

	// Empty filter applies no filtering (regression: pre-existing behavior).
	all, err := Specs(s).List("", "")
	if err != nil || len(all) != 4 {
		t.Errorf("ListSpecs(\"\", \"\") = %+v (err=%v), want all 4 specs", all, err)
	}
}

// TestIntegration_DogfoodRepo exercises the store against the real .pose/ of
// this repository (the platform reading its own governance).
func TestIntegration_DogfoodRepo(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	if _, err := os.Stat(filepath.Join(root, ".pose", "specs", "semql-entity-aliases")); err != nil {
		t.Skip("monorepo instance not available (standalone dist repo)")
	}
	s := ProjectRead{Root: root}
	sp, err := Specs(s).Get("semql-entity-aliases")
	if err != nil {
		t.Fatalf("GetSpec(semql-entity-aliases): %v", err)
	}
	if sp.Status != "done" {
		t.Errorf("semql-entity-aliases status = %q, want done", sp.Status)
	}
	all, err := Specs(s).List("", "")
	if err != nil || len(all) < 2 {
		t.Errorf("ListSpecs on repo: len=%d err=%v, want >=2 specs", len(all), err)
	}
}

func TestGetSpec_HybridResolution(t *testing.T) {
	root := t.TempDir()
	write := func(rel, content string) {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Date-prefixed folder
	write(".pose/specs/2026-08-21-auth-flow/spec.md", "---\nslug: auth-flow\nstatus: done\ncreated_at: 2026-08-21\n---\n# Auth Flow\n")
	// 2. Date-prefixed flat file
	write(".pose/specs/2026-08-21-billing-api.md", "---\nslug: billing-api\nstatus: in-progress\ncreated_at: 2026-08-21\n---\n# Billing API\n")
	// 3. Legacy folder
	write(".pose/specs/legacy-folder/spec.md", "---\nslug: legacy-folder\nstatus: draft\n---\n# Legacy\n")

	s := ProjectRead{Root: root}

	sp1, err := Specs(s).Get("auth-flow")
	if err != nil || sp1.Slug != "auth-flow" || sp1.Status != "done" {
		t.Fatalf("failed to resolve date-prefixed folder: %v, %+v", err, sp1)
	}

	sp2, err := Specs(s).Get("billing-api")
	if err != nil || sp2.Slug != "billing-api" || sp2.Status != "in-progress" {
		t.Fatalf("failed to resolve date-prefixed flat file: %v, %+v", err, sp2)
	}

	sp3, err := Specs(s).Get("legacy-folder")
	if err != nil || sp3.Slug != "legacy-folder" {
		t.Fatalf("failed to resolve legacy folder: %v, %+v", err, sp3)
	}

	all, err := Specs(s).List("", "")
	if err != nil || len(all) != 3 {
		t.Fatalf("ListSpecs hybrid: len=%d err=%v, want 3", len(all), err)
	}
}

// Batch review round 10 of pose-lint-spec-validates-delivery-profiles, F1: a
// spec.md directly under the specs directory is a flat spec named spec.
func TestSpecSlugForAFlatSpecMd(t *testing.T) {
	if got := SpecSlugForPath(filepath.Join("x", ".pose", "specs", "spec.md")); got != "spec" {
		t.Fatalf("flat spec.md is named %q", got)
	}
	if got := SpecSlugForPath(filepath.Join("x", ".pose", "specs", "2026-01-01-dir", "spec.md")); got != "dir" {
		t.Fatalf("a directory spec is named %q", got)
	}
	if got := SpecSlugForPath(filepath.Join("x", ".pose", "specs", "specs", "spec.md")); got != "specs" {
		t.Fatalf("a folder spec named specs is named %q", got)
	}
	if CleanFrontmatterValue("# optional") != "" {
		t.Fatal("a template comment was kept as a slug")
	}
}
