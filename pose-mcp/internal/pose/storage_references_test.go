package pose

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func storageProject(t *testing.T, id string, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("POSE_PROJECT_ROOTS", "")
	t.Setenv("POSE_DEFAULT_PROJECT_ID", "")
	t.Setenv("HARNE8_PROJECTS_DIR", "")
	storageFixture(t, root, "project.json", `{"schema_version":1,"project_id":"`+id+`"}`)
	for rel, raw := range files {
		storageFixture(t, root, rel, raw)
	}
	runStateTestGit(t, root, "init", "-q")
	runStateTestGit(t, root, "add", ".pose")
	runStateTestGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-qm", "fixture")
	return root
}

func readStorageTest(t *testing.T, root string) *storageReferences {
	t.Helper()
	g, err := storageReferenceView(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestStorageReferencesExplainAndRevalidate(t *testing.T) {
	const closed = "---\nslug: old\nstatus: done\ncompleted_at: 2024-01-01\n---\n# Old\n"
	const active = "---\nslug: new\nstatus: blocked\ndepends_on: old\n---\n"
	root := storageProject(t, "proj.one", map[string]string{
		"specs/old.md":                  closed + "## 7. Final Report\n### Follow-ups\n- [open] hidden-body\n",
		"specs/new.md":                  active,
		"specs/mention.md":              "---\nslug: mention\nstatus: draft\n---\nsee spec:old",
		"releases/v1/manifest.json":     `{"version":"v1","specs":["old"]}`,
		"policy/storage-retention.json": `{"schema_version":1,"holds":["spec:old"],"readers":[{"scope":"spec:old","requires":"bytes"}]}`,
		"roadmaps/plan.md":              "---\nslug: plan\nstatus: active\n---\n## Milestone: first\n- specs: new\n",
	})
	if err := os.Link(filepath.Join(root, ".pose/specs/old.md"), filepath.Join(root, ".pose/NOTICE")); err != nil {
		t.Skip(err)
	}
	g := readStorageTest(t, root)
	if len(g.losses) > 0 || g.revalidate(t.Context(), root) != nil || g.inventory.Unique.Files != g.inventory.Logical.Files-1 {
		t.Fatalf("unexpected losses: %v", g.losses)
	}
	reasons, complete := g.explain("spec:old")
	raw, _ := json.Marshal(reasons)
	for _, want := range []string{"open-followup", "release", "explicit-hold", "declared-reader", `"spec:new","spec:old"`, `"roadmap:plan","milestone:plan/first"`} {
		if !complete || !strings.Contains(string(raw), want) {
			t.Fatalf("%s missing in %s", want, raw)
		}
	}
	if strings.Contains(string(raw), "hidden-body") || strings.Contains(string(raw), "mention") {
		t.Fatal(string(raw))
	}
	storageFixture(t, root, "specs/new.md", strings.Replace(active, "depends_on: old", "description: old", 1))
	if g.revalidate(t.Context(), root) == nil {
		t.Fatal("accepted stale input")
	}
	updated := readStorageTest(t, root)
	if updated.digest == g.digest || len(updated.losses) != 0 {
		t.Fatal(updated.losses)
	}
}

func TestStorageReferencesLossesBlock(t *testing.T) {
	root := storageProject(t, "proj.one", map[string]string{
		"specs/a.md":                    "---\nslug: a\nstatus: done\ndepends_on: b\n---\n## 7. Final Report\n### Follow-ups\n- [bogus] private words\n",
		"specs/b.md":                    "---\nslug: b\nstatus: draft\ndepends_on: a\n---\n",
		"actions/act-err.jsonl":         "{",
		"policy/storage-retention.json": `{"schema_version":2}`, "unknown/unclassified": "secret",
	})
	g := readStorageTest(t, root)
	for _, loss := range []string{"invalid-followup", "reference-cycle", "action-journal", "unknown-producer", "invalid-retention-policy"} {
		if g.losses[loss] == 0 {
			t.Errorf("%s missing in %v", loss, g.losses)
		}
	}
	if g.revalidate(t.Context(), root) == nil {
		t.Fatal("accepted missing coverage")
	}
}

func TestStorageReferencesRemoteAuthority(t *testing.T) {
	a := storageProject(t, "proj.one", map[string]string{"specs/a.md": "---\nslug: a\nstatus: draft\ndepends_on: xref:proj.two/spec:b\n---\n"})
	b := storageProject(t, "proj.two", map[string]string{"specs/b.md": "---\nslug: b\nstatus: done\n---\n"})
	absent := readStorageTest(t, a)
	if absent.losses["remote-unavailable"] == 0 {
		t.Fatal(absent.losses)
	}
	roots, _ := json.Marshal(map[string]string{"proj.two": b})
	t.Setenv("POSE_PROJECT_ROOTS", string(roots))
	g := readStorageTest(t, a)
	if len(g.losses) != 0 || len(g.remote) != 1 || g.digest == absent.digest {
		t.Fatalf("coverage %v, remote %+v", g.losses, g.remote)
	}
	storageFixture(t, b, "specs/b.md", "---\nslug: b\nstatus: draft\n---\n")
	if g.revalidate(t.Context(), a) == nil {
		t.Fatal("remote input change ignored")
	}
}

func TestStorageReferencesReal(t *testing.T) {
	if os.Getenv("POSE_STORAGE_REFERENCES_REAL") != "1" {
		t.Skip("opt in to the repository census")
	}
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	g := readStorageTest(t, root)
	totals := map[string]int{}
	for _, pins := range g.pins {
		for k, count := range pins {
			if strings.HasSuffix(k.source, "result-claim") || strings.HasSuffix(k.source, "result-dependency") || k.source == "sealed-result" || strings.Contains(k.source, "findings") {
				totals[k.source] += count
			}
		}
	}
	t.Logf("result protections by scope and path: %v", totals)
	t.Logf("scopes=%d edges=%d unique=%v losses=%v", len(g.scopes), g.edges, g.inventory.Unique, g.losses)
}

func TestStorageReferencesReleaseClaims(t *testing.T) {
	root := storageProject(t, "proj.one", map[string]string{
		"specs/old.md":              "---\nslug: old\nstatus: done\ncompleted_at: 2024-01-01\n---\n### Artifacts\n- modified: .pose/delivery/results/current.json\n- renamed: .pose/results/prior.json -> .pose/results/current.json\n- removed: .pose/results/absent.json\n",
		"specs/mention.md":          "---\nslug: mention\nstatus: draft\n---\nsee .pose/results/current.json\n",
		"results/current.json":      "current",
		"results/prior.json":        "prior",
		"releases/v1/manifest.json": `{"version":"v1","specs":["old","mention"]}`,
	})
	g := readStorageTest(t, root)
	if len(g.losses) > 0 {
		t.Fatal(g.losses)
	}
	for _, source := range []string{"historical-result-claim", "release-result-claim"} {
		if g.pins["spec:old"][storagePin{"bytes", source}] != 2 || g.pins["spec:mention"][storagePin{"bytes", source}] != 0 {
			t.Fatal(g.pins)
		}
	}
}
