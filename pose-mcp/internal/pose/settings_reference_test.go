package pose

import (
	"os"
	"strings"
	"testing"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// Spec pose-settings-reference-page R3: the page is what the registry
// renders now, and every definition has its reference text.
func TestTheSettingsPageFollowsTheRegistry(t *testing.T) {
	for _, def := range settingapi.SettingDefinitions() {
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
	for _, def := range settingapi.SettingDefinitions() {
		if !strings.Contains(page, "\n## `"+def.Key+"`\n") || !strings.Contains(page, "](#"+settingAnchor(def.Key)+")") {
			t.Errorf("the page has no section for %s", def.Key)
		}
	}
	if !strings.Contains(page, "- Minimum: 1\n") || !strings.Contains(page, "- Kind: one of `full`, `deferred`\n") {
		t.Fatal("the page omits the kind or the minimum")
	}
}

// Batch round 32, N41 and N42: the page says which readers stop on an
// invalid value, and that a batch prepare groups as pose review groups
// does, while the list keeps its one-line summary.
func TestTheSettingsPageQualifiesItsReaders(t *testing.T) {
	page := SettingsReferencePage()
	for _, want := range []string{"most commands that read one fall back", "`pose activity status` and `pose activity flush` fail on it", "delegated review routing", "pose review batch prepare always groups as pose review groups does", "forms its own as `pose review groups` does"} {
		if !strings.Contains(page, want) {
			t.Errorf("N41/N42: the page does not say %q", want)
		}
	}
	for _, def := range settingapi.SettingDefinitions() {
		if def.Key == settingapi.SettingReviewBatchGrouping && strings.Contains(def.DescriptionEN, "always groups") {
			t.Error("N42: the listed summary changed")
		}
	}
}
