package pose

import (
	"path"
	"strings"
	"testing"
)

func TestStorageProducerCoverage(t *testing.T) {
	if _, ok := buildStorageKinds(append(storageRules, storageRule{"other", "writer", "starts"})); ok {
		t.Fatal("duplicate accepted")
	}
	for logical := range layoutV2Map {
		name := logical
		if logical == "indexes" {
			name += "/task-map.json"
		} else if !strings.Contains(path.Base(logical), ".") {
			name += "/sample.md"
		}
		rel := storageRoot + "/" + name
		k := StorageArtifact(1, rel)
		other := StorageArtifact(2, SpellInLayout(rel, 2))
		if k == unknownStorage || k != other || k.Producer == "" {
			t.Errorf("%s: %+v / %+v", logical, k, other)
		}
	}
	for _, name := range LayoutMarkerNames() {
		if k := StorageArtifact(2, storageRoot+"/"+name); k.Type != "layout-barrier" {
			t.Errorf("barrier %s: %v", name, k)
		}
	}
	for _, p := range []string{"new-writer/sample", "index/unknown.json", "execution/new/hello", "specs/wrong.md", "../escape", "evidence/spec/name/rvb-1234567890abcdef/runs/rrn-1234567890abcdef/other"} {
		if k := StorageArtifact(2, storageRoot+"/"+p); k != unknownStorage {
			t.Errorf("unexpected classification %s %+v", p, k)
		}
	}
}
func TestStorageMixedProducers(t *testing.T) {
	kinds := map[StorageKind]bool{}
	for _, name := range append([]string{"generation.json", "task-map.json"}, IndexGenerationFiles...) {
		k := StorageArtifact(2, storageRoot+"/index/"+name)
		if k.Family != "index" || kinds[k] {
			t.Fatalf("collision %s: %v", name, k)
		}
		kinds[k] = true
	}
	for name, want := range map[string]string{
		"knowledge/state/x": "state", "knowledge/reports/a": "reports", "execution/review-attempts/x": "review-attempts",
		"review-private/sensitive.json": "restricted", "index/generations/gen-1234567890abcdef/services.json": "snapshot-services.json",
		"evidence/spec/example/rvb-1234567890abcdef/runs/rrn-1234567890abcdef/transcript": "transcript",
	} {
		if k := StorageArtifact(2, storageRoot+"/"+name); k.Type != want {
			t.Errorf("%s: %v", name, k)
		}
	}
}
