package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-instance-layout-switch R4: an install delivers .pose/README.md,
// in the instance's locale, naming every family and three common routes, and
// every file it names exists in the fresh instance.
func TestTheInstanceReadmeTeachesTheFamiliesAndRoutes(t *testing.T) {
	t.Parallel()
	families := []string{"project/", "governance/", "execution/", "evidence/", "delivery/", "knowledge/", "index/", "cache/"}
	routes := map[string]string{"en": "## Three common routes", "pt-BR": "## Três percursos comuns"}
	cited := regexp.MustCompile("`((?:project|governance|execution|evidence|delivery|knowledge|index)/[A-Za-z0-9._/-]+\\.[a-z]+)`")
	for locale, heading := range routes {
		repo := newGitRepo(t)
		var out, errB bytes.Buffer
		if code := Main([]string{"install", repo, "--skip-mcp", "--locale", locale}, &out, &errB); code != 0 {
			t.Fatalf("%s: install exit=%d\n%s\n%s", locale, code, out.String(), errB.String())
		}
		raw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(posemodel.InstanceReadmeRel)))
		if err != nil {
			t.Fatalf("%s: no instance README: %v", locale, err)
		}
		text := string(raw)
		if !strings.Contains(text, heading) || strings.Count(text, "\n- **") != 3 {
			t.Errorf("%s: the README does not give three common routes under %q", locale, heading)
		}
		for _, family := range families {
			if !strings.Contains(text, "| `"+family+"` |") {
				t.Errorf("%s: the README does not describe the family %s", locale, family)
			}
		}
		if !strings.Contains(text, "`pose path <ref>`") {
			t.Errorf("%s: the README does not point scripts at pose path", locale)
		}
		for _, m := range cited.FindAllStringSubmatch(text, -1) {
			if _, err := os.Stat(filepath.Join(repo, ".pose", filepath.FromSlash(m[1]))); err != nil {
				t.Errorf("%s: the README names %s, which a fresh instance does not have", locale, m[1])
			}
		}
	}
}
