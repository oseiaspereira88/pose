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

func TestStorageProducerCustody(t *testing.T) {
	for name, k := range storageKinds {
		c := k.Custody()
		if c.Class == StorageUnknown || c.Clock == "" || c.Source == "" || c.ReleaseCondition == "" || c.Git == "" || c.Consumers == "" || c.Promotion == "" || c.Sensitivity == "" || k.Family == "" || k.Producer == "" {
			t.Errorf("incomplete producer %s: %+v", name, c)
		}
	}
	for name, class := range map[string]StorageClass{
		"execution/review-attempts/first.json":        StorageProbative,
		"execution/closeout-plans/first.json":         StorageOperational,
		"execution/transfers/a/journal/prepared.json": StoragePermanent,
		"knowledge/reports/history/first.json":        StorageProbative,
		"index/task-map.json":                         StoragePermanent,
		"index/generation.json":                       StorageProbative,
		"index/services.json":                         StorageDerived,
		"index/.services.json.144.tmp":                StorageTemporary,
		"index/.unknown.144.tmp":                      StorageUnknown,
		"knowledge/reports/unrelated.tmp":             StorageUnknown,
		"review-private/a.key":                        StorageOperational,
		"execution/starts/.locks/blocked":             StorageOperational,
		"actions":                                     StoragePermanent,
		"unknown":                                     StorageUnknown,
	} {
		kind := StorageArtifact(2, storageRoot+"/"+name)
		if got := kind.Custody(); got.Class != class {
			t.Errorf("%s: %+v", name, got)
		}
	}
	for _, name := range []string{"unknown-path", "review-private/run", "cache/example", "index/.services.json.144.tmp", "execution/starts/actor.key"} {
		if _, ok := StorageArtifact(2, storageRoot+"/"+name).BeforeEvidenceReference(); ok {
			t.Errorf("promoted %s", name)
		}
	}
	k := StorageArtifact(2, storageRoot+"/delivery/results/check.json")
	if c, ok := k.BeforeEvidenceReference(); !ok || c.Class != StorageProbative || k.Custody().Class != StorageOperational {
		t.Fatal("promotion must preserve original type")
	}
}
