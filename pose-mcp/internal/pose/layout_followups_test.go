package pose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func followupPlan(t *testing.T, s ProjectRead) LayoutPlan {
	t.Helper()
	p, err := LayoutFor(s).PlanLayoutMigration()
	if err != nil || len(p.Conflicts)+len(p.Unknown) > 0 {
		t.Fatalf("%+v %v", p, err)
	}
	return p
}
func migrationIgnore(t *testing.T, root, rule string) string {
	t.Helper()
	name := filepath.Join(root, ".gitignore")
	if err := os.WriteFile(name, []byte(rule+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	return name
}
func TestMigrationPublicationModes(t *testing.T) {
	s := ProjectRead{Root: layoutFixture(t)}
	files := map[string]os.FileMode{migrationIgnore(t, s.Root, "/.pose/review-runs/"): 0640, filepath.Join(s.Root, ".pose/project.json"): 0644}
	for path, mode := range files {
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := LayoutFor(s).applyLayoutMigration(followupPlan(t, s).Digest); err != nil {
		t.Fatal(err)
	}
	for path, mode := range files {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != mode {
			t.Fatalf("%s %v %v", path, info, err)
		}
	}
}
func TestMigrationBracketIgnore(t *testing.T) {
	s := ProjectRead{Root: layoutFixture(t)}
	migrationIgnore(t, s.Root, "/[.]pose/review-runs/")
	p, err := LayoutFor(s).PlanLayoutMigration()
	if err != nil || !strings.Contains(strings.Join(p.Conflicts, " "), "[.]pose") {
		t.Fatalf("%+v %v", p, err)
	}
}
func TestMigrationEmptyIndexes(t *testing.T) {
	s := ProjectRead{Root: relocationRepo(t)}
	dir := filepath.Join(s.Root, ".pose/indexes")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := LayoutFor(s).applyLayoutMigration(followupPlan(t, s).Digest); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
func TestMigrationDeclarationResidue(t *testing.T) {
	s := ProjectRead{Root: relocationRepo(t)}
	if err := os.MkdirAll(filepath.Join(s.Root, ".pose"), 0755); err != nil {
		t.Fatal(err)
	}
	p := followupPlan(t, s)
	writeJSONFile(t, layoutProgressPath(s.Root), layoutProgress{SchemaVersion: 1, Plan: p, PlanDigest: p.Digest})
	tmp := filepath.Join(s.Root, ".pose/.project.json.123.tmp")
	if err := os.WriteFile(tmp, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LayoutFor(s).applyLayoutMigration(p.Digest); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(tmp); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
func TestMigrationExplicitVersionInput(t *testing.T) {
	s := ProjectRead{Root: layoutFixture(t)}
	p := followupPlan(t, s)
	qualifiedFile(t, s.Root, "project.json", `{"project_id":"p","layout_version":1}`)
	if followupPlan(t, s).Digest == p.Digest {
		t.Fatal("same plan")
	}
}
func TestMigrationResumeIgnoreSource(t *testing.T) {
	s := ProjectRead{Root: layoutFixture(t)}
	migrationIgnore(t, s.Root, "/.pose/review-runs/")
	p := followupPlan(t, s)
	writeJSONFile(t, layoutProgressPath(s.Root), layoutProgress{SchemaVersion: 1, Plan: p, PlanDigest: p.Digest})
	if changed, err := rewriteIgnoredLayoutPaths(s.Root, p.Moves); err != nil || len(changed) == 0 {
		t.Fatalf("%v %v", changed, err)
	}
	if _, err := LayoutFor(s).applyLayoutMigration(p.Digest); err == nil || !strings.Contains(err.Error(), ".gitignore changed") {
		t.Fatalf("unexpected resume: %v", err)
	}
}
