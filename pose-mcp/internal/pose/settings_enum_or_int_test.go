package pose

import (
	"encoding/json"
	"strings"
	"testing"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// Batch round 27, F1: an enum-or-int setting reads a word as a string and a
// number only as a JSON number, as an int setting does.
func TestAnEnumOrIntSettingRefusesAQuotedNumber(t *testing.T) {
	var def settingapi.SettingDefinition
	for _, d := range settingapi.SettingDefinitions() {
		if d.Key == settingapi.SettingReviewBatchParallelGroups {
			def = d
		}
	}
	if def.Key == "" {
		t.Fatal("no definition")
	}
	if _, err := settingapi.SettingText(def, json.RawMessage(`"3"`)); err == nil || !strings.Contains(err.Error(), "JSON number") {
		t.Fatalf("F1: a quoted number was accepted: %v", err)
	}
	for _, ok := range []string{`3`, `"groups"`} {
		if _, err := settingapi.SettingText(def, json.RawMessage(ok)); err != nil {
			t.Fatalf("%s: %v", ok, err)
		}
	}
}
