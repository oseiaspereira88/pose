package scaffold

// Drift guard (spec pose-cli-embed-standalone): the embedded dist/ must be
// byte-identical to pose-dist/ (minus .claude symlinks and binaries). When
// this fails, run `go generate ./internal/scaffold` and commit the sync.

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/harne8/pose-mcp/internal/scaffold/distpolicy"
	"github.com/harne8/pose-mcp/internal/scaffold/distsource"
)

func poseDistDir(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Clean(filepath.Join(wd, "..", "..", "..", "pose-dist"))
	if _, err := os.Stat(filepath.Join(dir, "install.sh")); err != nil {
		dir = filepath.Clean(filepath.Join(wd, "..", "..", ".."))
	}
	if _, err := os.Stat(filepath.Join(dir, "install.sh")); err != nil {
		t.Skipf("pose dist not available at %s", dir)
	}
	return dir
}

func listSource(t *testing.T, root string) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if rel == "." {
			return nil
		}
		if strings.HasPrefix(rel, ".claude") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		// The allowlist comes from distpolicy, the same source the generator
		// uses. This file used to carry its own copy annotated "Mirrors
		// gen/main.go", which drifted the moment one side was edited alone.
		// The checkout's own layout is mapped to the scaffold's layout-1
		// vocabulary by distsource, as the generator maps it.
		if d.IsDir() {
			if !distsource.Descend(rel) {
				return filepath.SkipDir
			}
			return nil
		}
		distRel, included := distsource.Rel(root, rel)
		if !included {
			return nil
		}
		base := filepath.Base(rel)
		if base == "pose-mcp" || base == "pose-mcp-claude" || d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[distRel] = b
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestEmbeddedDistMatchesPoseDist(t *testing.T) {
	src := listSource(t, poseDistDir(t))
	embedded := map[string][]byte{}
	err := fs.WalkDir(Dist(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(Dist(), path)
		if err != nil {
			return err
		}
		embedded[path] = b
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// Self-referential policy files (distpolicy.SelfReferentialPolicyFiles)
	// are deliberately NOT a byte copy of pose-dist's own live policy — see
	// distpolicy.NeutralPolicyTemplates. IsIncluded already drops them from
	// `src`, so the generic diff below would otherwise flag the embedded
	// copy as spurious "extra". Check them against the known placeholder
	// instead, then remove from `embedded` before the generic diff.
	neutralTemplates := map[string][]byte{}
	for rel, content := range distpolicy.NeutralPolicyTemplates() {
		neutralTemplates[rel] = content
	}
	for rel, content := range distpolicy.NeutralIndexTemplates() {
		neutralTemplates[rel] = content
	}
	for rel, want := range neutralTemplates {
		got, ok := embedded[rel]
		if !ok {
			t.Fatalf("embedded dist missing neutral placeholder %s — run `go generate ./internal/scaffold`", rel)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("embedded dist %s does not match its neutral template — run `go generate ./internal/scaffold`\ngot:\n%s\nwant:\n%s", rel, got, want)
		}
		delete(embedded, rel)
	}

	var missing, extra, differs []string
	for rel := range src {
		if _, ok := embedded[rel]; !ok {
			missing = append(missing, rel)
		} else if !bytes.Equal(distpolicy.StripDynamicContributorSectionBytes(src[rel]), distpolicy.StripDynamicContributorSectionBytes(embedded[rel])) {
			differs = append(differs, rel)
		}
	}
	for rel := range embedded {
		if _, ok := src[rel]; !ok {
			extra = append(extra, rel)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	sort.Strings(differs)
	if len(missing)+len(extra)+len(differs) > 0 {
		t.Fatalf("embedded dist drifted from pose-dist — run `go generate ./internal/scaffold`\nmissing: %v\nextra: %v\ndiffers: %v",
			missing, extra, differs)
	}
	if len(embedded) < 50 {
		t.Fatalf("embedded dist suspiciously small: %d files", len(embedded))
	}
}

func TestSubOrErrorReturnsFailureFS(t *testing.T) {
	broken := subOrError(fstest.MapFS{}, "../invalid")
	if _, err := broken.Open("."); err == nil {
		t.Fatal("invalid embedded subtree did not preserve its construction error")
	}
}

func TestClaudeSkillLinksMatchAgentsSkills(t *testing.T) {
	var fromEmbed []string
	entries, err := fs.ReadDir(Dist(), ".agents/skills")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() {
			fromEmbed = append(fromEmbed, e.Name())
		}
	}
	sort.Strings(fromEmbed)
	var fromMap []string
	for name := range ClaudeSkillLinks {
		fromMap = append(fromMap, name)
	}
	sort.Strings(fromMap)
	if strings.Join(fromEmbed, ",") != strings.Join(fromMap, ",") {
		t.Fatalf("ClaudeSkillLinks drifted from .agents/skills:\nembed: %v\nmap:   %v", fromEmbed, fromMap)
	}
}

func TestEditorialDefaultsAreEnglishAndPtBROverlayIsComplete(t *testing.T) {
	root := poseDistDir(t)
	portugueseAccent := regexp.MustCompile(`[áéíóúãõâêôçÁÉÍÓÚÃÕÂÊÔÇ]`)
	prefixes := []string{".pose/workflows/", ".pose/rules/", ".agents/skills/", ".pose/templates/"}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)
		inEditorialScope := false
		for _, prefix := range prefixes {
			if strings.HasPrefix(rel, prefix) {
				inEditorialScope = true
				break
			}
		}
		if !inEditorialScope || filepath.Ext(path) != ".md" {
			return nil
		}
		if !distpolicy.IsIncluded(rel) {
			// Extension-only content (e.g. pose-rule-backend-go's local
			// dogfooded copy at .pose/rules/backend-go.md) never ships
			// through core machinery, so it is not held to the shipped
			// editorial locale-parity contract — see spec
			// pose-domain-rule-extension-migration's Known gaps.
			return nil
		}
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if portugueseAccent.Match(content) {
			t.Errorf("English-default editorial artifact still contains Portuguese text: %s", rel)
		}
		localized := filepath.Join(root, "locales", "pt-BR", filepath.FromSlash(rel))
		if _, statErr := os.Stat(localized); statErr != nil {
			t.Errorf("pt-BR overlay missing for %s", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
