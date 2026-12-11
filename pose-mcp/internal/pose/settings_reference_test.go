package pose

import (
	"os"
	"strings"
	"testing"
)

// Spec pose-settings-reference-page R3: the page is what the registry
// renders now, and every definition has its reference text.
func TestTheSettingsPageFollowsTheRegistry(t *testing.T) {
	for _, def := range SettingDefinitions() {
		if strings.TrimSpace(def.Reference) == "" {
			t.Errorf("%s has no reference text", def.Key)
		}
		if !strings.HasPrefix(strings.TrimSpace(def.Reference), "Values:") {
			t.Errorf("%s: the reference text starts with the accepted values", def.Key)
		}
	}
	raw, err := os.ReadFile("../../../docs-site/docs/settings.md")
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != SettingsReferencePage() {
		t.Fatal("docs-site/docs/settings.md is not what the registry renders: run `go generate ./internal/pose` in pose-mcp")
	}
	page := SettingsReferencePage()
	for _, def := range SettingDefinitions() {
		if !strings.Contains(page, "\n## `"+def.Key+"`\n") || !strings.Contains(page, "](#"+settingAnchor(def.Key)+")") {
			t.Errorf("the page has no section for %s", def.Key)
		}
	}
	if !strings.Contains(page, "- Minimum: 1\n") || !strings.Contains(page, "- Kind: one of `full`, `deferred`\n") {
		t.Fatal("the page omits the kind or the minimum")
	}
}
