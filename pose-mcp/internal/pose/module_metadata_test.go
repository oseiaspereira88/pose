package pose

import (
	"os"
	"path/filepath"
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
	got := Store{Root: root}.componentMetadata("backend")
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
