package pose

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// typedModuleMetadata declares the typed fields validate's scope selection
// reads beside the string fields the other readers use (spec
// pose-module-metadata-typed-fields-keep-string-readers).
const typedModuleMetadata = `{
  "schemaVersion": 1,
  "defaults": {"owner": "platform", "strict": true},
  "modules": {
    "backend": {"criticality": "high", "domain": "go", "owner": "core", "selfContained": true, "dependsOn": ["lib"], "note": null},
    "cli": {"criticality": "medium", "domain": "go", "deliveryRole": "product-surface", "entrypoints": "cmd/tool, cmd/other", "dependsOn": ["backend"]}
  }
}`

func writeTypedModuleMetadata(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{".pose/indexes", ".pose/policy", "backend", "cli"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, ".pose/indexes/module-metadata.json"), []byte(typedModuleMetadata), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestDecodeModuleMetadataStringsSkipsTypedFields(t *testing.T) {
	defaults, modules, err := DecodeModuleMetadataStrings([]byte(typedModuleMetadata))
	if err != nil {
		t.Fatalf("a document with typed fields did not decode: %v", err)
	}
	if defaults["owner"] != "platform" || len(defaults) != 1 {
		t.Fatalf("defaults: %v", defaults)
	}
	backend := modules["backend"]
	if backend["criticality"] != "high" || backend["owner"] != "core" || backend["domain"] != "go" {
		t.Fatalf("backend string fields: %v", backend)
	}
	if _, ok := backend["selfContained"]; ok {
		t.Fatalf("a boolean field read as a string: %v", backend)
	}
	if _, ok := backend["dependsOn"]; ok {
		t.Fatalf("a list field read as a string: %v", backend)
	}
	if v, ok := backend["note"]; !ok || v != "" {
		t.Fatalf("a null field is not the empty string, as before: %v", backend)
	}
	for _, bad := range []string{`{`, `{"modules":{"a":["x"]}}`, `{"modules":[]}`} {
		if _, _, err := DecodeModuleMetadataStrings([]byte(bad)); err == nil {
			t.Fatalf("%s decoded", bad)
		}
	}
	// Review round 2, N3: defaults of another shape cost no module.
	for _, defaults := range []string{`"x"`, `[1]`, `null`, `7`} {
		d, m, err := DecodeModuleMetadataStrings([]byte(`{"defaults":` + defaults + `,"modules":{"a":{"domain":"go"}}}`))
		if err != nil || m["a"]["domain"] != "go" || len(d) != 0 {
			t.Fatalf("defaults %s: %v %v %v", defaults, d, m, err)
		}
	}
	// Review round 3, N9: repeated defaults objects merge, as the index read
	// them.
	if d, _, err := DecodeModuleMetadataStrings([]byte(`{"defaults":{"owner":"a"},"defaults":{"domain":"go"},"modules":{}}`)); err != nil || d["owner"] != "a" || d["domain"] != "go" {
		t.Fatalf("repeated defaults: %v %v", d, err)
	}
	// Review round 4, N14: a defaults occurrence of another shape costs the
	// other occurrences nothing.
	if d, _, err := DecodeModuleMetadataStrings([]byte(`{"defaults":{"owner":"a"},"defaults":"x","defaults":{"domain":"go"},"modules":{}}`)); err != nil || d["owner"] != "a" || d["domain"] != "go" {
		t.Fatalf("mixed defaults: %v %v", d, err)
	}
	// Review round 7: a later value of another type never replaces an earlier
	// string, in repeated defaults or inside an entry, as the map-of-strings
	// decoding read it; a repeated module replaces the earlier one.
	d, m, err := DecodeModuleMetadataStrings([]byte(`{"defaults":{"criticality":"high"},"defaults":{"criticality":false},"Modules":{"a":{"domain":"go","domain":true},"b":{"owner":"x"},"b":{"domain":"py"}}}`))
	if err != nil || d["criticality"] != "high" || m["a"]["domain"] != "go" || m["b"]["owner"] != "" || m["b"]["domain"] != "py" {
		t.Fatalf("later typed values: %v %v %v", d, m, err)
	}
	if d, m, err := DecodeModuleMetadataStrings([]byte(`{}`)); err != nil || d == nil || m == nil {
		t.Fatalf("an empty document: %v %v %v", d, m, err)
	}
}

func TestComponentMetadataReadsStringsBesideTypedFields(t *testing.T) {
	root := writeTypedModuleMetadata(t)
	got := componentMetadata(root, "backend")
	if got["criticality"] != "high" || got["owner"] != "core" {
		t.Fatalf("component metadata lost its string fields: %v", got)
	}
}

func TestDeliveryRootsDerivedBesideTypedFields(t *testing.T) {
	root := writeTypedModuleMetadata(t)
	if err := os.WriteFile(filepath.Join(root, ".pose/policy/delivery.json"), []byte(`{"schema_version": 1, "enabled": true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	policy, err := LoadDeliveryPolicyIn(NativeFiles(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(policy.Roots) != 1 || policy.Roots[0].Path != "cli" || policy.Roots[0].Kind != "surface" || policy.Roots[0].Entrypoint != "cmd/tool" {
		t.Fatalf("the derived delivery root is missing: %+v", policy.Roots)
	}
}

// The map-of-strings decoding the readers used is the oracle for every
// document holding only string or null fields (review rounds 7 and 8).
func TestDecodeModuleMetadataStringsMatchesTheMapOfStringsReading(t *testing.T) {
	inputs := []string{
		`null`, `{}`, `{"modules":null}`, `{"defaults":null,"modules":{}}`,
		`{"Defaults":{"a":"1"},"defaults":{"b":"2"},"modules":{"x":{"k":"v","k":"w"},"x":{"j":null}},"MODULES":{"y":{}}}`,
		`{"modules":{"x":null}}`, `{"defaults":{"a":null,"a":"z"}}`,
		`{"modules":{"a":{"domain":"go"}},"Modules":null}`,
		`{"defaults":{"owner":"x"},"Defaults":null,"defaults":{"domain":"go"}}`,
		`{"modules":{"a":{"domain":"go"}},"modules":null,"modules":{"b":{"owner":"y"}}}`,
	}
	for _, in := range inputs {
		var old struct {
			Defaults map[string]string            `json:"defaults"`
			Modules  map[string]map[string]string `json:"modules"`
		}
		if err := json.Unmarshal([]byte(in), &old); err != nil {
			t.Fatalf("the oracle refused %s: %v", in, err)
		}
		if old.Defaults == nil {
			old.Defaults = map[string]string{}
		}
		if old.Modules == nil {
			old.Modules = map[string]map[string]string{}
		}
		for k, v := range old.Modules {
			if v == nil {
				old.Modules[k] = map[string]string{}
			}
		}
		d, m, err := DecodeModuleMetadataStrings([]byte(in))
		if err != nil || !reflect.DeepEqual(old.Defaults, d) || !reflect.DeepEqual(old.Modules, m) {
			t.Fatalf("%s:\nmap of strings %v %v\ndecoder %v %v %v", in, old.Defaults, old.Modules, d, m, err)
		}
	}
	// The entry named in an error is bounded (review round 8).
	if _, _, err := DecodeModuleMetadataStrings([]byte(`{"modules":{"` + strings.Repeat("k", 4096) + `":"x"}}`)); err == nil || len(err.Error()) > 200 {
		t.Fatalf("an unbounded entry error: %d", len(err.Error()))
	}
}

// Review round 9: a valid number outside the range of a float64 costs the
// component discovery none of the declared modules.
func TestFindComponentDirectoriesKeepsModulesBesideLargeNumbers(t *testing.T) {
	root := writeTypedModuleMetadata(t)
	if err := os.WriteFile(filepath.Join(root, ".pose/indexes/module-metadata.json"), []byte(`{"modules":{"backend":{"domain":"go","weight":1e400},"cli":{"domain":"go"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got := Assessments(Store{Root: root}).FindComponentDirectories()
	if strings.Join(got, ",") != "backend,cli" {
		t.Fatalf("declared modules lost: %v", got)
	}
}
