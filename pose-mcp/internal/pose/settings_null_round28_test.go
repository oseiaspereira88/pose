package pose

import (
	"strings"
	"testing"
)

// Batch round 28, GroupsNullDiagnostic: a stored null is reported as null.
func TestANullSettingIsReportedAsNull(t *testing.T) {
	root := t.TempDir()
	writeSettingsFile(t, root, `{"schema_version":1,"values":{"review.batch_grouping":null}}`)
	settings, err := SettingsReader(Store{Root: root}).Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := settings.Resolve("review.batch_grouping"); err == nil || !strings.Contains(err.Error(), "null") {
		t.Fatalf("GroupsNullDiagnostic: %v", err)
	}
}
