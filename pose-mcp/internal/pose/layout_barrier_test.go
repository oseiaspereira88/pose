package pose

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTheMigrationLeavesTheBarrierForOlderEngines covers spec
// pose-instance-layout-switch R7 and R9: the migration publishes schema 2
// in the project file and in .pose/schema-version, and leaves a barrier
// file at every layout-1 directory path, the ones the instance never had and
// the layout-1 writer lock's included; the engine reads the instance as
// before, and the barrier is complete.
func TestTheMigrationLeavesTheBarrierForOlderEngines(t *testing.T) {
	root := layoutFixture(t)
	store := Store{Root: root}
	defer func(was bool) { layoutV2ReadersReady = was }(layoutV2ReadersReady)
	layoutV2ReadersReady = true
	plan, err := LayoutFor(store).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LayoutFor(store).ApplyLayoutMigration(plan.Digest); err != nil {
		t.Fatalf("apply: %v", err)
	}
	var doc map[string]any
	raw, _ := os.ReadFile(filepath.Join(root, ".pose", "project.json"))
	if err := json.Unmarshal(raw, &doc); err != nil || doc["schema_version"] != float64(2) || doc["layout_version"] != float64(2) {
		t.Fatalf("R7: the project file: %s %v", raw, err)
	}
	if sv, _ := os.ReadFile(filepath.Join(root, ".pose", "schema-version")); string(sv) != "2\n" {
		t.Fatalf("R7: .pose/schema-version is %q", sv)
	}
	for _, name := range []string{"specs", "adr", "roadmaps", "state", "indexes", "transfers", "archive"} {
		path := filepath.Join(root, ".pose", name)
		if !IsLayoutMarker(path) {
			info, err := os.Lstat(path)
			t.Fatalf("R9: .pose/%s holds no barrier file: %v %v", name, info, err)
		}
		if info, _ := os.Stat(path); info.Mode().Perm() != 0o644 {
			t.Fatalf("R9: .pose/%s has mode %v", name, info.Mode().Perm())
		}
		// An engine from before layout 2 cannot create the directory.
		if err := os.MkdirAll(filepath.Join(path, "x"), 0o755); err == nil {
			t.Fatalf("R7: a layout-1 directory could be created under .pose/%s", name)
		}
	}
	// A directory that keeps its place, a file and the private stores of
	// R8 get no barrier: the engine still writes there.
	names := strings.Join(LayoutMarkerNames(), ",")
	for _, kept := range []string{"cache", "docs.json", "review-private", "private-evidence", "indexes/validation-matrix.json"} {
		if strings.Contains(","+names+",", ","+kept+",") {
			t.Fatalf("R7: %s gets a barrier: %s", kept, names)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".pose", "cache")); err == nil && IsLayoutMarker(filepath.Join(root, ".pose", "cache")) {
		t.Fatal("R7: .pose/cache holds a barrier file")
	}
	if missing := MissingLayoutBarrier(root); len(missing) != 0 {
		t.Fatalf("R7: the barrier is incomplete: %v", missing)
	}
	if id, ok, err := ReadProjectFile(root); err != nil || !ok || id != "p" {
		t.Fatalf("R7: the engine no longer reads the project file: %q %v %v", id, ok, err)
	}
	if _, err := os.Stat(InstancePath(root, "specs/2026-12-02-a.md")); err != nil {
		t.Fatalf("R7: the moved spec is not found: %v", err)
	}
	// The barrier is idempotent: a second run writes nothing new.
	before, _ := os.ReadFile(filepath.Join(root, ".pose", "specs"))
	if left, err := EnsureLayoutBarrier(root); err != nil || len(left) != 0 {
		t.Fatalf("R7: a second barrier run: %v %v", left, err)
	}
	if after, _ := os.ReadFile(filepath.Join(root, ".pose", "specs")); string(after) != string(before) || !strings.Contains(string(after), ".pose/project/specs") {
		t.Fatalf("R7: the barrier file changed or does not name the destination: %q", after)
	}
}

// TestTheBarrierIsCompletedAndLeavesContentAlone covers R7: a partial
// barrier of a migrated instance is reported and completed, a layout-1 path
// that holds content is left as it is and named, and an instance installed
// in layout 2, which never had layout-1 directories, owes no barrier.
func TestTheBarrierIsCompletedAndLeavesContentAlone(t *testing.T) {
	root := layoutFixture(t)
	defer func(was bool) { layoutV2ReadersReady = was }(layoutV2ReadersReady)
	layoutV2ReadersReady = true
	plan, err := LayoutFor(Store{Root: root}).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LayoutFor(Store{Root: root}).ApplyLayoutMigration(plan.Digest); err != nil {
		t.Fatal(err)
	}
	pose := filepath.Join(root, ".pose")
	os.Remove(filepath.Join(pose, "adr"))
	os.MkdirAll(filepath.Join(pose, "adr"), 0o755)
	os.WriteFile(filepath.Join(pose, "adr", "keep.md"), []byte("content\n"), 0o644)
	os.Remove(filepath.Join(pose, "roadmaps"))
	os.MkdirAll(filepath.Join(pose, "roadmaps"), 0o755)
	os.WriteFile(filepath.Join(pose, "schema-version"), []byte("1\n"), 0o644)
	// A migration from before the barrier declared schema 1.
	os.WriteFile(filepath.Join(pose, "project.json"), []byte(`{"layout_version":2,"name":"n","project_id":"p","schema_version":1}`+"\n"), 0o644)
	ForgetInstanceLayoutVersion(root)
	missing := MissingLayoutBarrier(root)
	if strings.Join(missing, ",") != ".pose/project.json schema_version,.pose/schema-version,.pose/adr,.pose/roadmaps" {
		t.Fatalf("R7: a partial barrier: %v", missing)
	}
	left, err := RepairLayoutBarrier(root)
	if err != nil || len(left) != 1 || left[0] != ".pose/adr" {
		t.Fatalf("R7: %v %v", left, err)
	}
	if raw, _ := os.ReadFile(filepath.Join(pose, "adr", "keep.md")); string(raw) != "content\n" {
		t.Fatal("R7: content at a layout-1 path was touched")
	}
	if raw, _ := os.ReadFile(filepath.Join(pose, "project.json")); !strings.Contains(string(raw), `"schema_version": 2`) || !strings.Contains(string(raw), `"name": "n"`) || InstanceLayoutVersion(root) != LayoutVersion2 {
		t.Fatalf("R7: the declaration was not moved to schema 2 with its fields: %s", raw)
	}
	if !IsLayoutMarker(filepath.Join(pose, "roadmaps")) {
		t.Fatal("R7: an empty layout-1 directory got no barrier")
	}
	if got := MissingLayoutBarrier(root); len(got) != 1 || got[0] != ".pose/adr" {
		t.Fatalf("R7: what the barrier still lacks: %v", got)
	}
	// An instance installed in layout 2 owes the barrier too: an older
	// engine's state init ignores schema 2 (ADR section 5, amended
	// 2026-12-16); completing it leaves nothing owed.
	fresh := t.TempDir()
	if _, err := DeclareNewInstanceLayoutIn(NativeFiles(), fresh, "proj.p", "p", LayoutVersion2); err != nil {
		t.Fatal(err)
	}
	if got := MissingLayoutBarrier(fresh); len(got) == 0 {
		t.Fatal("R9: a fresh layout-2 instance owes no barrier")
	}
	if left, err := RepairLayoutBarrier(fresh); err != nil || len(left) != 0 {
		t.Fatalf("R9: completing a fresh instance's barrier: %v %v", left, err)
	}
	if got := MissingLayoutBarrier(fresh); len(got) != 0 {
		t.Fatalf("R9: the completed barrier still lacks %v", got)
	}
	if !isLayoutMarkerPath(".pose/specs") || isLayoutMarkerPath(".pose/project/specs") || isLayoutMarkerPath(".pose/project.json") {
		t.Fatal("R9: a barrier path was misread")
	}
	// A large file or one without the prefix is no barrier.
	os.WriteFile(filepath.Join(root, "big"), []byte(layoutMarkerPrefix+strings.Repeat("x", layoutMarkerMaxBytes)), 0o644)
	os.WriteFile(filepath.Join(root, "plain"), []byte("moved\n"), 0o644)
	if IsLayoutMarker(filepath.Join(root, "big")) || IsLayoutMarker(filepath.Join(root, "plain")) {
		t.Fatal("R7: content was taken for a barrier file")
	}
}

// TestTheProjectFileReadsSchemaTwo covers R7: this engine reads schema 1 and
// 2 and refuses a later one; a fresh layout-2 install declares schema 2.
func TestTheProjectFileReadsSchemaTwo(t *testing.T) {
	for v, ok := range map[string]bool{"1": true, "2": true, "3": false, "0": false} {
		root := t.TempDir()
		os.MkdirAll(filepath.Join(root, ".pose"), 0o755)
		os.WriteFile(filepath.Join(root, ".pose", "project.json"), []byte(`{"schema_version":`+v+`,"project_id":"p"}`), 0o644)
		if _, _, err := ReadProjectFile(root); (err == nil) != ok {
			t.Errorf("R7: schema_version %s: %v", v, err)
		}
	}
	root := t.TempDir()
	if _, err := DeclareNewInstanceLayoutIn(NativeFiles(), root, "proj.p", "p", LayoutVersion2); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(filepath.Join(root, ".pose", "project.json")); !strings.Contains(string(raw), `"schema_version": 2`) {
		t.Fatalf("R7: a fresh layout-2 install: %s", raw)
	}
	if SchemaVersionOfLayout(LayoutVersion1) != 1 || SchemaVersionOfLayout(LayoutVersion2) != 2 {
		t.Fatal("R7: the schema of each layout")
	}
}
