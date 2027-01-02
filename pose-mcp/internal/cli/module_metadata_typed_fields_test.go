package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	"github.com/harne8/pose-mcp/internal/scaffold/distpolicy"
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
	t.Parallel()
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
	t.Parallel()
	root := doctorTrailerFixture(t)
	mustWrite(t, filepath.Join(root, ".pose", "indexes", "module-metadata.json"), typedFieldsMetadata)
	f, ok := findDoctorFinding(runDoctorJSON(t, root), "rules.stack-extension-available")
	if !ok || f.Level != "next" || !strings.Contains(f.Message, "pose extension install pose-rule-backend-go") {
		t.Fatalf("typed fields hid the rule extension recommendation: %+v %v", f, ok)
	}
}

func seedLog(lines *[]string) func(english, portuguese string, a ...any) {
	return func(english, _ string, a ...any) { *lines = append(*lines, fmt.Sprintf(english, a...)) }
}

func TestUpdateSeedKeepsTypedFieldsWhenItAddsAModule(t *testing.T) {
	t.Parallel()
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

// oldSeedRewrite is the rewrite of the map-of-strings seed this spec
// replaced: the header, the defaults and the modules, each object sorted.
func oldSeedRewrite(t *testing.T, raw []byte, added map[string]map[string]string) string {
	t.Helper()
	var before struct {
		SchemaVersion int                          `json:"schemaVersion"`
		Defaults      map[string]string            `json:"defaults"`
		Modules       map[string]map[string]string `json:"modules"`
	}
	if err := json.Unmarshal(raw, &before); err != nil {
		t.Fatal(err)
	}
	if before.Modules == nil {
		before.Modules = map[string]map[string]string{}
	}
	for path, entry := range added {
		before.Modules[path] = entry
	}
	want, err := json.MarshalIndent(before, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return string(want) + "\n"
}

// R3: a string-only document, the template the engine installs included
// (review round 1, F1), is rewritten as the map-of-strings seed rewrote it.
func TestUpdateSeedRewritesStringOnlyMetadataAsBefore(t *testing.T) {
	t.Parallel()
	for name, input := range map[string]string{
		"engine-sorted": `{"schemaVersion":1,"defaults":{"domain":"go","owner":"core"},"modules":{"backend":{"criticality":"high","domain":"go","validationProfile":"baseline"}}}`,
		"template":      string(distpolicy.NeutralIndexTemplates()[".pose/indexes/module-metadata.json"]),
		"unsorted":      `{"modules":{"backend":{"validationProfile":"baseline","domain":"go"}},"schemaVersion":1}`,
	} {
		root := t.TempDir()
		path := filepath.Join(root, ".pose", "indexes", "module-metadata.json")
		mustWrite(t, path, input)
		mustWrite(t, filepath.Join(root, "svc", "go.mod"), "module example.com/svc\n\ngo 1.22\n")
		var lines []string
		seedModuleMetadataFromDiscoveryIn(posemodel.NativeFiles(), root, seedLog(&lines))
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var after struct {
			Modules map[string]map[string]string `json:"modules"`
		}
		if err := json.Unmarshal(raw, &after); err != nil || after.Modules["svc"] == nil {
			t.Fatalf("%s: the discovered module was not added: %s", name, raw)
		}
		if want := oldSeedRewrite(t, []byte(input), map[string]map[string]string{"svc": after.Modules["svc"]}); string(raw) != want {
			t.Fatalf("%s: a string-only document was rewritten differently:\n%s\nwant:\n%s", name, raw, want)
		}
	}
}

// Review round 1, F2: a top-level key the seed does not write survives the
// rewrite.
func TestUpdateSeedKeepsTopLevelKeysItDoesNotWrite(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, ".pose", "indexes", "module-metadata.json")
	mustWrite(t, path, `{"$comment":"hand-curated","schemaVersion":1,"defaults":{},"modules":{"backend":{"domain":"go","selfContained":true}},"x-owner":{"team":"core"}}`)
	mustWrite(t, filepath.Join(root, "svc", "go.mod"), "module example.com/svc\n\ngo 1.22\n")
	var lines []string
	seedModuleMetadataFromDiscoveryIn(posemodel.NativeFiles(), root, seedLog(&lines))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["$comment"] != "hand-curated" || fmt.Sprint(doc["x-owner"]) != "map[team:core]" {
		t.Fatalf("a top-level key was dropped: %s", raw)
	}
	if !strings.HasPrefix(string(raw), "{\n  \"schemaVersion\": 1,\n  \"defaults\": {},\n  \"modules\": {") {
		t.Fatalf("the header order changed: %s", raw)
	}
}

func seedOnce(t *testing.T, input string) (string, []string) {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, ".pose", "indexes", "module-metadata.json")
	mustWrite(t, path, input)
	mustWrite(t, filepath.Join(root, "svc", "go.mod"), "module example.com/svc\n\ngo 1.22\n")
	var lines []string
	seedModuleMetadataFromDiscoveryIn(posemodel.NativeFiles(), root, seedLog(&lines))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw), lines
}

// Review round 2, N1: an explicit null is a value the rewrite keeps.
func TestUpdateSeedKeepsNullValues(t *testing.T) {
	t.Parallel()
	raw, _ := seedOnce(t, `{"schemaVersion":1,"defaults":{"owner":null},"modules":{"backend":{"domain":"go","note":null},"lib":{"domain":"go","selfContained":true}}}`)
	var doc struct {
		Defaults map[string]any            `json:"defaults"`
		Modules  map[string]map[string]any `json:"modules"`
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatal(err)
	}
	if v, ok := doc.Defaults["owner"]; !ok || v != nil {
		t.Fatalf("a null default was rewritten: %s", raw)
	}
	if v, ok := doc.Modules["backend"]["note"]; !ok || v != nil {
		t.Fatalf("a null field was rewritten: %s", raw)
	}
	if doc.Modules["svc"] == nil {
		t.Fatalf("the discovered module was not added: %s", raw)
	}
}

// Review round 2, N2: a header key spelled in another case is the header,
// never an extra key appended after it; two spellings are reported.
func TestUpdateSeedReadsHeaderKeysInAnyCase(t *testing.T) {
	t.Parallel()
	raw, lines := seedOnce(t, `{"schemaVersion":1,"Modules":null}`)
	_, modules, err := posemodel.DecodeModuleMetadataStrings([]byte(raw))
	if err != nil || modules["svc"] == nil || strings.Contains(raw, `"Modules"`) {
		t.Fatalf("the added module did not survive a reread (%v, %q): %s", err, lines, raw)
	}
	input := `{"schemaVersion":1,"modules":{"backend":{"domain":"go"}},"Modules":null}`
	raw, lines = seedOnce(t, input)
	if raw != input || !strings.Contains(strings.Join(lines, "\n"), "module metadata discovery") {
		t.Fatalf("two spellings of the modules key were not reported (%q): %s", lines, raw)
	}
}

// Review round 2, N4: a write that fails is reported.
func TestUpdateSeedReportsAFailedWrite(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dir := filepath.Join(root, ".pose", "indexes")
	mustWrite(t, filepath.Join(dir, "module-metadata.json"), typedFieldsMetadata)
	mustWrite(t, filepath.Join(root, "svc", "go.mod"), "module example.com/svc\n\ngo 1.22\n")
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if f, err := os.CreateTemp(dir, "probe"); err == nil {
		f.Close()
		t.Skip("the directory stays writable (running as root)")
	}
	var lines []string
	seedModuleMetadataFromDiscoveryIn(posemodel.NativeFiles(), root, seedLog(&lines))
	if !strings.Contains(strings.Join(lines, "\n"), "module metadata discovery") {
		t.Fatalf("a failed write was not reported: %q", lines)
	}
}

// Review round 2, N5: a module path outside the project never reads a
// manifest there.
func TestPackageDependencyStaysInsideTheProject(t *testing.T) {
	t.Parallel()
	parent := t.TempDir()
	root := filepath.Join(parent, "project")
	mustWrite(t, filepath.Join(parent, "outside", "package.json"), `{"dependencies":{"react":"1"}}`)
	mustWrite(t, filepath.Join(root, "web", "package.json"), `{"dependencies":{"react":"1"}}`)
	// Review round 3, N8: a directory name with brackets is an ordinary path.
	mustWrite(t, filepath.Join(root, "web[1]", "package.json"), `{"dependencies":{"react":"1"}}`)
	escapes := []string{"../outside", filepath.Join(parent, "outside")}
	// Review round 3, N10: the link cases need a system that allows links.
	if err := os.Symlink(filepath.Join(parent, "outside"), filepath.Join(root, "linked")); err == nil {
		escapes = append(escapes, "linked")
		// Review round 4, N15: a relative link out of the project too.
		if err := os.Symlink(filepath.Join("..", "outside"), filepath.Join(root, "relout")); err == nil {
			escapes = append(escapes, "relout")
		}
		// A relative link that stays inside is read; os.Root refuses a link
		// with an absolute target, inside or not (fail-closed).
		if err := os.Symlink("web", filepath.Join(root, "inner")); err == nil && !hasReactDependency(root, "inner") {
			t.Fatal("a link that stays inside the project was refused")
		}
	} else {
		t.Logf("links unavailable, link cases skipped: %v", err)
	}
	for _, module := range []string{"web", "web[1]"} {
		if !hasReactDependency(root, module) {
			t.Fatalf("the module %s inside the project was not read", module)
		}
	}
	for _, escape := range escapes {
		if hasReactDependency(root, escape) {
			t.Fatalf("%s read a manifest outside the project", escape)
		}
	}
}

// Review round 3, N6: repeated header keys are counted as written, before a
// map folds them.
func TestUpdateSeedReportsRepeatedHeaderKeys(t *testing.T) {
	t.Parallel()
	input := `{"schemaVersion":1,"modules":{"a":{"domain":"go"}},"modules":{"b":{"domain":"go","selfContained":true}}}`
	raw, lines := seedOnce(t, input)
	if raw != input || !strings.Contains(strings.Join(lines, "\n"), "module metadata discovery") {
		t.Fatalf("a repeated modules key was not reported (%q): %s", lines, raw)
	}
}

// Review round 3, N11: an oversized manifest is not read.
func TestPackageDependencySkipsAnOversizedManifest(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	big := `{"dependencies":{"react":"1"},"pad":"` + strings.Repeat("x", maxProjectManifestBytes) + `"}`
	mustWrite(t, filepath.Join(root, "web", "package.json"), big)
	if hasReactDependency(root, "web") {
		t.Fatal("an oversized manifest was read")
	}
}

// Review round 4, N12: a key repeated inside a module entry, a repeated
// module or a repeated extra key is reported and the file left as it was.
func TestUpdateSeedReportsRepeatedKeysAtAnyLevel(t *testing.T) {
	t.Parallel()
	for name, input := range map[string]string{
		"entry":  `{"schemaVersion":1,"modules":{"a":{"domain":"go","selfContained":true,"selfContained":"yes"}}}`,
		"module": `{"schemaVersion":1,"modules":{"a":{"domain":"go","dependsOn":["b"]},"a":{"domain":"go"}}}`,
		"extra":  `{"schemaVersion":1,"modules":{},"x":{"keep":true},"x":"later"}`,
		"nested": `{"schemaVersion":1,"modules":{"a":{"domain":"go","x":[{"k":1,"k":2}]}}}`,
	} {
		raw, lines := seedOnce(t, input)
		if raw != input || !strings.Contains(strings.Join(lines, "\n"), "appears twice") {
			t.Fatalf("%s: a repeated key was not reported (%q): %s", name, lines, raw)
		}
	}
}

// Review round 5, N17: a valid number outside the range of a float64 is
// kept, and the discovered module is added.
func TestUpdateSeedKeepsOutOfRangeNumbers(t *testing.T) {
	t.Parallel()
	raw, lines := seedOnce(t, `{"schemaVersion":1,"modules":{"a":{"domain":"go","weight":1e400}},"x-big":-1e400}`)
	if strings.Contains(strings.Join(lines, "\n"), "module metadata discovery") || !strings.Contains(raw, "1e400") || !strings.Contains(raw, "-1e400") || !strings.Contains(raw, `"svc"`) {
		t.Fatalf("an out-of-range number stopped the seed (%q): %s", lines, raw)
	}
}

// Review round 5, N18: the repeated-key diagnostic is bounded.
func TestUpdateSeedBoundsTheRepeatedKeyDiagnostic(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("k", 4096)
	_, lines := seedOnce(t, `{"schemaVersion":1,"modules":{"a":{"`+long+`":"x","`+long+`":"y"}}}`)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "appears twice") || len(joined) > 2*maxRepeatedKeyPathBytes+512 {
		t.Fatalf("the diagnostic is unbounded (%d bytes)", len(joined))
	}
	// Review round 6, N21: the repeated key is named after a long ancestor,
	// and no character is cut.
	where, err := firstRepeatedJSONKey([]byte(`{"` + strings.Repeat("é", 400) + `":{"dup":1,"dup":2}}`))
	if err != nil || !strings.HasSuffix(where, `/"dup"`) || !utf8.ValidString(where) || len(where) > maxRepeatedKeyPathBytes+8 {
		t.Fatalf("the diagnostic lost the key or split a character: %q %v", where, err)
	}
	if where, err := firstRepeatedJSONKey([]byte(strings.Repeat(`{"a":`, 5000) + "1" + strings.Repeat("}", 5000))); err != nil || where != "" {
		t.Fatalf("deep unique keys: %q %v", where, err)
	}
}

// Review round 8: a repeated header is reported before the type error of a
// value, and a file holding only null gains the discovered modules.
func TestUpdateSeedReportsRepeatedHeaderBeforeItsValue(t *testing.T) {
	t.Parallel()
	input := `{"modules":{},"Modules":false}`
	raw, lines := seedOnce(t, input)
	if raw != input || !strings.Contains(strings.Join(lines, "\n"), "keep one") {
		t.Fatalf("the repeated header was not named (%q): %s", lines, raw)
	}
	raw, lines = seedOnce(t, "null\n")
	if !strings.Contains(raw, `"svc"`) || strings.Contains(strings.Join(lines, "\n"), "module metadata discovery") {
		t.Fatalf("a null file was not seeded (%q): %s", lines, raw)
	}
}

// Review round 9: a malformed file is never read as null, and the
// diagnostic of an overflowing schemaVersion is bounded.
func TestUpdateSeedKeepsAMalformedNullFile(t *testing.T) {
	t.Parallel()
	input := "\vnull\n"
	raw, lines := seedOnce(t, input)
	if raw != input || !strings.Contains(strings.Join(lines, "\n"), "module metadata discovery") {
		t.Fatalf("a malformed file was rewritten or not reported (%q): %q", lines, raw)
	}
	_, lines = seedOnce(t, `{"schemaVersion":`+strings.Repeat("9", 4096)+`,"modules":{}}`)
	if joined := strings.Join(lines, "\n"); !strings.Contains(joined, "module metadata discovery") || len(joined) > maxRepeatedKeyPathBytes+256 {
		t.Fatalf("an unbounded schemaVersion diagnostic (%d bytes)", len(joined))
	}
}
