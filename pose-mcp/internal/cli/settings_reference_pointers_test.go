package cli

import (
	"os"
	"strings"
	"testing"
)

// Spec pose-settings-reference-page R4: the settings help, the CLI page and
// the manual, in each language, point to the settings page.
func TestTheSettingsPointersReachThePage(t *testing.T) {
	t.Parallel()
	const url = "https://docs.harne8.com/POSE/settings/"
	help := commandHelpCatalog["settings"]
	if !strings.Contains(help.DescriptionEN, url) || !strings.Contains(help.DescriptionPtBR, url) {
		t.Fatal("pose settings --help does not point to the settings page")
	}
	for path, want := range map[string]string{
		"../../../docs-site/docs/cli.md":         "](settings.md)",
		"../../../POSE.md":                       url,
		"../../../locales/pt-BR/POSE.md":         url,
		"../scaffold/dist/POSE.md":               url,
		"../scaffold/dist/locales/pt-BR/POSE.md": url,
		"../../../docs-site/mkdocs.yml":          "Settings: settings.md",
	} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), want) {
			t.Errorf("%s does not point to the settings page", path)
		}
	}
}
