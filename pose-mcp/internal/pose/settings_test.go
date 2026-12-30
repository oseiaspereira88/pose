package pose

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	cfg "github.com/harne8/pose-mcp/internal/settings"
)

func writeSettingsFile(t *testing.T, root, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, ".pose", "policy"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(SettingsPath(root), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsDefaultWithoutAFile(t *testing.T) {
	settings, err := SettingsReader(Store{Root: t.TempDir()}).Load()
	if err != nil {
		t.Fatal(err)
	}
	mode, err := settings.Resolve(cfg.SettingGatesMode)
	if err != nil || mode.Value != cfg.GateModeFull || mode.Source != "default" {
		t.Fatalf("mode %+v %v", mode, err)
	}
	ceiling, err := settings.Resolve(cfg.SettingGatesBatchCeiling)
	if err != nil || ceiling.Value != "5" {
		t.Fatalf("ceiling %+v %v", ceiling, err)
	}
	if _, err := settings.Resolve("no.such"); err == nil {
		t.Fatal("an unknown key resolved")
	}
}

func TestSettingValuesAreValidatedByKind(t *testing.T) {
	mode, _ := cfg.LookupSetting(cfg.SettingGatesMode)
	ceiling, _ := cfg.LookupSetting(cfg.SettingGatesBatchCeiling)
	if _, err := cfg.ParseSettingValue(mode, "fast"); err == nil {
		t.Fatal("an enum accepted a value outside its list")
	}
	if raw, err := cfg.ParseSettingValue(mode, cfg.GateModeDeferred); err != nil || string(raw) != `"deferred"` {
		t.Fatalf("%s %v", raw, err)
	}
	for _, bad := range []string{"0", "-1", "x", "1.5"} {
		if _, err := cfg.ParseSettingValue(ceiling, bad); err == nil {
			t.Fatalf("ceiling accepted %q", bad)
		}
	}
	if raw, err := cfg.ParseSettingValue(ceiling, " 7 "); err != nil || string(raw) != "7" {
		t.Fatalf("%s %v", raw, err)
	}
}

func TestStoredSettingsReportProblemsInsteadOfDefaults(t *testing.T) {
	root := t.TempDir()
	writeSettingsFile(t, root, `{"schema_version":1,"values":{"gates.mode":"fast","gates.batch_ceiling":0,"later.key":true}}`)
	settings, err := SettingsReader(Store{Root: root}).Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := settings.Resolve(cfg.SettingGatesMode); err == nil {
		t.Fatal("an invalid stored mode read as a value")
	}
	unknown, invalid := settings.Problems()
	if strings.Join(unknown, ",") != "later.key" || len(invalid) != 2 {
		t.Fatalf("unknown %v invalid %v", unknown, invalid)
	}
	for _, body := range []string{`{`, `{"schema_version":2}`, `{"schema_version":1,"extra":1}`} {
		writeSettingsFile(t, root, body)
		if _, err := SettingsReader(Store{Root: root}).Load(); err == nil {
			t.Fatalf("%s loaded", body)
		}
	}
}

func TestSettingsRoundTripAndUnset(t *testing.T) {
	root := t.TempDir()
	settings, _ := SettingsReader(Store{Root: root}).Load()
	settings = settings.WithValue(cfg.SettingGatesMode, json.RawMessage(`"deferred"`))
	if err := SettingsDisk(root).Replace(settings); err != nil {
		t.Fatal(err)
	}
	read, err := SettingsReader(Store{Root: root}).Load()
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := read.Resolve(cfg.SettingGatesMode); v.Value != cfg.GateModeDeferred || v.Source == "default" {
		t.Fatalf("%+v", v)
	}
	read = read.WithValue(cfg.SettingGatesMode, nil)
	if v, _ := read.Resolve(cfg.SettingGatesMode); v.Value != cfg.GateModeFull || v.Source != "default" {
		t.Fatalf("unset %+v", v)
	}
}

func TestDeferredGatesCountsInProgressSpecs(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".pose", "specs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i, status := range []string{"in-progress", "in-progress", "done", "draft"} {
		slug := "spec-" + string(rune('a'+i))
		body := "---\nslug: " + slug + "\nstatus: " + status + "\ncreated_at: 2026-12-02\n---\n\n# Spec\n"
		if err := os.WriteFile(filepath.Join(dir, "2026-12-02-"+slug+".md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	store := Store{Root: root}
	settings, _ := SettingsReader(Store{Root: root}).Load()
	full, err := SettingsReader(store).DeferredGates(settings)
	if err != nil || full.Mode != cfg.GateModeFull || len(full.Waiting) != 0 || full.Due {
		t.Fatalf("full %+v %v", full, err)
	}
	settings = settings.WithValue(cfg.SettingGatesMode, json.RawMessage(`"deferred"`))
	deferred, err := SettingsReader(store).DeferredGates(settings)
	if err != nil || strings.Join(deferred.Waiting, ",") != "spec-a,spec-b" || deferred.Due {
		t.Fatalf("deferred %+v %v", deferred, err)
	}
	settings = settings.WithValue(cfg.SettingGatesBatchCeiling, json.RawMessage(`1`))
	if due, _ := SettingsReader(store).DeferredGates(settings); !due.Due {
		t.Fatalf("above the ceiling: %+v", due)
	}
}

func TestMachineJobsAcceptsAWordOrANumber(t *testing.T) {
	root := t.TempDir()
	if choice := SettingsReader(Store{Root: root}).MachineJobs(); choice.Mode != cfg.MachineJobsAuto || choice.N != 0 {
		t.Fatalf("default %s %d", choice.Mode, choice.N)
	}
	def, _ := cfg.LookupSetting(cfg.SettingMachineJobs)
	for _, bad := range []string{"0", "max", "-2"} {
		if _, err := cfg.ParseSettingValue(def, bad); err == nil {
			t.Fatalf("machine.jobs accepted %q", bad)
		}
	}
	// In order: the last value written is the number checked below.
	for _, c := range [][2]string{{"all", `"all"`}, {"12", "12"}} {
		text, want := c[0], c[1]
		raw, err := cfg.ParseSettingValue(def, text)
		if err != nil || string(raw) != want {
			t.Fatalf("%s: %s %v", text, raw, err)
		}
		settings, _ := SettingsReader(Store{Root: root}).Load()
		if err := SettingsDisk(root).Replace(settings.WithValue(cfg.SettingMachineJobs, raw)); err != nil {
			t.Fatal(err)
		}
	}
	if choice := SettingsReader(Store{Root: root}).MachineJobs(); choice.Mode != "fixed" || choice.N != 12 {
		t.Fatalf("fixed %s %d", choice.Mode, choice.N)
	}
	writeSettingsFile(t, root, `{"schema_version":1,"values":{"machine.jobs":"all"}}`)
	if choice := SettingsReader(Store{Root: root}).MachineJobs(); choice.Mode != cfg.MachineJobsAll {
		t.Fatalf("all %s", choice.Mode)
	}
	writeSettingsFile(t, root, `{"schema_version":1,"values":{"machine.jobs":0}}`)
	if choice := SettingsReader(Store{Root: root}).MachineJobs(); choice.Mode != cfg.MachineJobsAuto {
		t.Fatalf("an invalid value is not auto for a parallel command: %s", choice.Mode)
	}
}

// Spec pose-batch-review-checks-out-the-batch-head R3, R4: the review mode of
// the deferred gates follows its setting; auto proposes one and asks for the
// person's acceptance.
func TestDeferredReviewModeFollowsItsSetting(t *testing.T) {
	for _, c := range []struct {
		setting string
		waiting int
		mode    string
		ask     bool
	}{
		{cfg.ReviewModeAuto, 3, cfg.ReviewModeBatch, true},
		{cfg.ReviewModeAuto, 1, cfg.ReviewModePerSpec, true},
		{cfg.ReviewModeBatch, 1, cfg.ReviewModeBatch, false},
		{cfg.ReviewModePerSpec, 5, cfg.ReviewModePerSpec, false},
	} {
		got := proposeDeferredReviewMode(c.setting, cfg.BatchGroupingAuto, c.waiting)
		if got.Mode != c.mode || got.NeedsAcceptance != c.ask || got.Grouping != cfg.BatchGroupingAuto || got.Reason == "" {
			t.Fatalf("%s with %d waiting: %+v", c.setting, c.waiting, got)
		}
	}
	settings := cfg.ProjectSettings{SchemaVersion: 1}.WithValue(cfg.SettingReviewDeferredMode, json.RawMessage(`"sometimes"`))
	if _, err := settings.Resolve(cfg.SettingReviewDeferredMode); err == nil {
		t.Fatal("an unknown review mode was accepted")
	}
}

// Batch review of pose-settings-and-deferred-gates-mode: a quoted integer and
// a duplicate key are refused; only a regular file inside the project is
// read; concurrent changes of different keys both stand.
func TestSettingsFileIsReadStrictlyAndUpdatedWithoutLosingChanges(t *testing.T) {
	root := t.TempDir()
	path := SettingsPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"schema_version":1,"values":{"gates.batch_ceiling":"5"}}`)
	if settings, err := SettingsReader(Store{Root: root}).Load(); err == nil {
		if _, err := settings.Resolve(cfg.SettingGatesBatchCeiling); err == nil {
			t.Fatal("a quoted integer was accepted")
		}
	}
	write(`{"schema_version":1,"values":{"gates.mode":"bogus","gates.mode":"full"}}`)
	if _, err := SettingsReader(Store{Root: root}).Load(); err == nil {
		t.Fatal("a duplicate key was accepted")
	}
	write(strings.Repeat(" ", cfg.MaxBytes+1))
	if _, err := SettingsReader(Store{Root: root}).Load(); err == nil {
		t.Fatal("an oversized settings file was read")
	}
	os.Remove(path)
	// A policy directory that leads out of the project is refused.
	outsideRoot := t.TempDir()
	linked := t.TempDir()
	os.MkdirAll(filepath.Join(linked, ".pose"), 0o755)
	if err := os.Symlink(outsideRoot, filepath.Join(linked, ".pose", "policy")); err != nil {
		t.Fatal(err)
	}
	if err := SettingsDisk(linked).Update(func(s cfg.ProjectSettings) cfg.ProjectSettings {
		return s.WithValue(cfg.SettingGatesMode, json.RawMessage(`"deferred"`))
	}); err == nil {
		t.Fatal("settings were written through a link out of the project")
	}
	if entries, _ := os.ReadDir(outsideRoot); len(entries) != 0 {
		t.Fatalf("a file was written outside the project: %v", entries)
	}
	// Two changes of different keys at once both stand.
	var wg sync.WaitGroup
	for _, change := range []struct {
		key   string
		value json.RawMessage
	}{{cfg.SettingGatesMode, json.RawMessage(`"deferred"`)}, {cfg.SettingGatesBatchCeiling, json.RawMessage(`7`)}} {
		wg.Add(1)
		go func(key string, value json.RawMessage) {
			defer wg.Done()
			if err := SettingsDisk(root).Update(func(s cfg.ProjectSettings) cfg.ProjectSettings { return s.WithValue(key, value) }); err != nil {
				t.Error(err)
			}
		}(change.key, change.value)
	}
	wg.Wait()
	settings, err := SettingsReader(Store{Root: root}).Load()
	if err != nil || settings.Values[cfg.SettingGatesMode] == nil || settings.Values[cfg.SettingGatesBatchCeiling] == nil {
		t.Fatalf("a concurrent change was lost: %+v %v", settings.Values, err)
	}
}

// Batch review round 6: keys that differ only in case collide, as Go's
// decoder matches them; an update whose result could not be read back is
// refused; a policy directory reached through a link is never created.
func TestSettingsRefuseCaseAliasesAndUnreadableResults(t *testing.T) {
	root := t.TempDir()
	path := SettingsPath(root)
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, []byte(`{"schema_version":1,"values":{"gates.mode":"full"},"Values":{"gates.mode":"bogus"}}`), 0o644)
	if _, err := SettingsReader(Store{Root: root}).Load(); err == nil {
		t.Fatal("a case alias of a field was accepted")
	}
	os.Remove(path)
	huge := json.RawMessage(`"` + strings.Repeat("x", cfg.MaxBytes) + `"`)
	if err := SettingsDisk(root).Update(func(s cfg.ProjectSettings) cfg.ProjectSettings { return s.WithValue(cfg.SettingGatesMode, huge) }); err == nil {
		t.Fatal("an update past the read limit was published")
	}
	linked := t.TempDir()
	outside := t.TempDir()
	os.Symlink(outside, filepath.Join(linked, ".pose"))
	if err := SettingsDisk(linked).Update(func(s cfg.ProjectSettings) cfg.ProjectSettings {
		return s.WithValue(cfg.SettingGatesMode, json.RawMessage(`"deferred"`))
	}); err == nil {
		t.Fatal("settings were written through a linked instance directory")
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("something was created outside the project: %v", entries)
	}
}

// Batch review round 6, settings-validation-echoes-rejected-values: a
// rejected value is shown bounded.
func TestSettingsRejectedValueIsBounded(t *testing.T) {
	def, _ := cfg.LookupSetting(cfg.SettingGatesMode)
	_, err := cfg.ParseSettingValue(def, strings.Repeat("z", 5000))
	if err == nil || len(err.Error()) > 400 {
		t.Fatalf("the rejected value was echoed whole: %d bytes", len(fmt.Sprint(err)))
	}
}

// Batch review round 10: the document's fields collide under Unicode simple
// folding, as encoding/json matches them (N1); keys inside values are exact,
// so a registered key beside an unregistered capitalization is two keys, the
// second unknown (N2).
func TestSettingsDuplicateScanFoldsOnlyDocumentFields(t *testing.T) {
	if key, _ := cfg.FindDuplicateJSONKey([]byte(`{"values":{},"VALUES":{}}`)); key == "" {
		t.Fatal("two spellings of the values field were accepted")
	}
	// The long s folds with s under Unicode simple folding.
	if key, _ := cfg.FindDuplicateJSONKey([]byte("{\"values\":{},\"value\u017f\":{}}")); key == "" {
		t.Fatal("a Unicode-folded spelling of the values field was accepted")
	}
	if key, _ := cfg.FindDuplicateJSONKey([]byte(`{"values":{"gates.mode":"full","Gates.Mode":"full"}}`)); key != "" {
		t.Fatalf("keys inside values were folded: %q", key)
	}
	if key, _ := cfg.FindDuplicateJSONKey([]byte(`{"values":{"gates.mode":"full","gates.mode":"deferred"}}`)); key == "" {
		t.Fatal("an exact repeat inside values was accepted")
	}
}

// Batch round 14, N504: a set value names the settings file where the
// project's layout puts it.
func TestASettingNamesItsFileInTheProjectsLayout(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, ".pose", "governance", "policy"), 0o755)
	os.WriteFile(filepath.Join(root, ".pose", "project.json"), []byte(`{"layout_version":2}`), 0o644)
	os.WriteFile(filepath.Join(root, ".pose", "governance", "policy", cfg.SettingsPolicyFile), []byte(`{"schema_version":1,"values":{"work.max_parallel_specs":3}}`), 0o644)
	settings, err := SettingsReader(Store{Root: root}).Load()
	if err != nil {
		t.Fatal(err)
	}
	v, err := settings.Resolve("work.max_parallel_specs")
	if err != nil || v.Value != "3" || v.Source != ".pose/governance/policy/settings.json" {
		t.Fatalf("the setting reads %+v %v", v, err)
	}
}

// Batch round 14, N511: an update keeps a restrictive settings file's mode.
func TestASettingsUpdateKeepsTheFileMode(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(SettingsPath(root)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(SettingsPath(root), []byte(`{"schema_version":1,"values":{"gates.mode":"full"}}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SettingsDisk(root).Update(func(s cfg.ProjectSettings) cfg.ProjectSettings {
		return s.WithValue(cfg.SettingMachineJobs, json.RawMessage(`2`))
	}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(SettingsPath(root))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("the update widened the settings file to %o", info.Mode().Perm())
	}
}

// Batch round 15, settings N601: a repeated empty key is a duplicate, and
// the walk does not stop inside it and miss a later duplicate field.
func TestARepeatedEmptyKeyIsADuplicate(t *testing.T) {
	for _, doc := range []string{`{"values":{"":1,"":2}}`, `{"values":{"":{"":1,"":2}},"values":{}}`} {
		if _, found := cfg.FindDuplicateJSONKey([]byte(doc)); !found {
			t.Errorf("%s: no duplicate found", doc)
		}
	}
}

func accumulationGroups(ordered []string, ceiling, maxMembers int) [][]string {
	return cfg.AccumulationGroups(ordered, ceiling, maxMembers, ReviewGroupMaxMembers)
}
func proposeDeferredReviewMode(setting, grouping string, waiting int) *cfg.DeferredReviewMode {
	return cfg.ProposeDeferredReviewMode(setting, grouping, waiting)
}

func TestSettingsDiskReadOnlyCannotCreatePolicy(t *testing.T) {
	root := t.TempDir()
	disk := readOnlySettingsDisk(root)
	if disk.Lock != nil || disk.Publish != nil {
		t.Fatal("reader has write capabilities")
	}
	if dir, err := disk.OpenDir(root, disk.PolicyDir(), true); !os.IsPermission(err) {
		if dir != nil {
			dir.Close()
		}
		t.Fatalf("creation should be denied, got %v", err)
	}
	if _, found, err := readSettingsRaw(nil, root); err != nil || found {
		t.Fatalf("missing settings: found=%v err=%v", found, err)
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatalf("read changed the project: %v %v", entries, err)
	}
}
