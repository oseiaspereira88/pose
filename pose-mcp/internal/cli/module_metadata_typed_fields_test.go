package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-module-metadata-typed-fields-keep-string-readers: the typed
// fields validate's scope selection reads (`dependsOn`, `selfContained`) do
// not make the document unreadable for the readers of string fields.
const typedFieldsMetadata = `{
  "schemaVersion": 1,
  "defaults": {"owner": "platform"},
  "modules": {
    "backend": {"selfContained": true, "domain": "go", "criticality": "high", "owner": "core", "dependsOn": ["lib"]}
  }
}
`

func TestIndexModuleMetadataReadsStringsBesideTypedFields(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, ".pose", "indexes", "module-metadata.json"), typedFieldsMetadata)
	defaults, modules := loadModuleMetadata(root)
	if defaults["owner"] != "platform" {
		t.Fatalf("defaults lost: %v", defaults)
	}
	if got := modules["backend"]; got["criticality"] != "high" || got["domain"] != "go" || got["owner"] != "core" {
		t.Fatalf("the index read the module as empty: %v", modules)
	}
}

func TestDoctorRecommendsExtensionBesideTypedFields(t *testing.T) {
	root := doctorTrailerFixture(t)
	mustWrite(t, filepath.Join(root, ".pose", "indexes", "module-metadata.json"), typedFieldsMetadata)
	if _, ok := findDoctorFinding(runDoctorJSON(t, root), "rules.stack-extension-available"); !ok {
		t.Fatal("typed fields hid the rule extension recommendation")
	}
}

func seedLog(lines *[]string) func(english, portuguese string, a ...any) {
	return func(english, _ string, a ...any) { *lines = append(*lines, fmt.Sprintf(english, a...)) }
}

func TestUpdateSeedKeepsTypedFieldsWhenItAddsAModule(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".pose", "indexes", "module-metadata.json")
	mustWrite(t, path, typedFieldsMetadata)
	mustWrite(t, filepath.Join(root, "svc", "go.mod"), "module example.com/svc\n\ngo 1.22\n")
	var lines []string
	seedModuleMetadataFromDiscoveryIn(posemodel.NativeFiles(), root, seedLog(&lines))
	if joined := strings.Join(lines, "\n"); strings.Contains(joined, "module metadata discovery") || !strings.Contains(joined, "svc") {
		t.Fatalf("the seed was not evaluated: %q", joined)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		SchemaVersion int                       `json:"schemaVersion"`
		Defaults      map[string]string         `json:"defaults"`
		Modules       map[string]map[string]any `json:"modules"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	backend := doc.Modules["backend"]
	if backend["selfContained"] != true || fmt.Sprint(backend["dependsOn"]) != "[lib]" || backend["criticality"] != "high" || backend["owner"] != "core" {
		t.Fatalf("the rewrite lost a field of an existing entry: %v", backend)
	}
	if doc.SchemaVersion != 1 || doc.Defaults["owner"] != "platform" {
		t.Fatalf("the rewrite lost the header: %s", raw)
	}
	if svc := doc.Modules["svc"]; svc["domain"] == nil || svc["criticality"] != "medium" {
		t.Fatalf("the discovered module was not added: %s", raw)
	}
	// The hand-written order of an existing entry is kept.
	if strings.Index(string(raw), `"selfContained"`) > strings.Index(string(raw), `"criticality": "high"`) {
		t.Fatalf("the entry was reordered: %s", raw)
	}
}

// R3: a document the engine wrote with string fields only is rewritten as
// the map-of-strings seed rewrote it.
func TestUpdateSeedRewritesStringOnlyMetadataAsBefore(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".pose", "indexes", "module-metadata.json")
	const stringOnly = `{"schemaVersion":1,"defaults":{"domain":"go","owner":"core"},"modules":{"backend":{"criticality":"high","domain":"go","validationProfile":"baseline"}}}`
	mustWrite(t, path, stringOnly)
	mustWrite(t, filepath.Join(root, "svc", "go.mod"), "module example.com/svc\n\ngo 1.22\n")
	var lines []string
	seedModuleMetadataFromDiscoveryIn(posemodel.NativeFiles(), root, seedLog(&lines))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var before struct {
		SchemaVersion int                          `json:"schemaVersion"`
		Defaults      map[string]string            `json:"defaults"`
		Modules       map[string]map[string]string `json:"modules"`
	}
	if err := json.Unmarshal([]byte(stringOnly), &before); err != nil {
		t.Fatal(err)
	}
	var added map[string]map[string]string
	var after struct {
		Modules map[string]map[string]string `json:"modules"`
	}
	if err := json.Unmarshal(raw, &after); err != nil {
		t.Fatal(err)
	}
	added = after.Modules
	before.Modules["svc"] = added["svc"]
	want, _ := json.MarshalIndent(before, "", "  ")
	if string(raw) != string(want)+"\n" {
		t.Fatalf("a string-only document was rewritten differently:\n%s\nwant:\n%s", raw, want)
	}
}
