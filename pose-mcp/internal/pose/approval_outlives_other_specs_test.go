package pose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// carryBundle is a bundle approvalCarries reads: a scope, an attribution
// and a plan with a structure.
func carryBundle(input, subject string) ReviewBundle {
	var b ReviewBundle
	b.Payload.Scope.Ref = "spec:alpha"
	b.Payload.Subject.Attribution = []ReviewBundlePathAttribution{{Path: "a.go"}}
	b.Payload.Subject.ChangeSets = []string{"cs-1"}
	b.Payload.Plan.Structure = &ReviewPlanStructure{Observed: true, InputDigest: input, SubjectDigest: subject, Kinds: []string{"go"}}
	return b
}

// TestACarryIgnoresOnlyTheStructureDigests covers spec
// pose-approval-outlives-other-specs-changes R1: the content digests of the
// plan's structure move with another spec's commit to a shared file and do
// not refuse the carry; any other difference of the plan still does.
func TestACarryIgnoresOnlyTheStructureDigests(t *testing.T) {
	approved := carryBundle("sha256:in-1", "sha256:subject-1")
	moved := carryBundle("sha256:in-2", "sha256:subject-2")
	if !approvalCarries(approved, moved) {
		t.Fatal("R1: a plan differing only in its structure digests refused the carry")
	}
	if approved.Payload.Plan.Structure.InputDigest != "sha256:in-1" {
		t.Fatal("R1: the comparison changed the approved bundle")
	}
	other := carryBundle("sha256:in-1", "sha256:subject-1")
	other.Payload.Plan.Structure.Kinds = []string{"go", "ts"}
	if approvalCarries(approved, other) {
		t.Fatal("R1: a plan whose structural facts moved was carried")
	}
	criteria := carryBundle("sha256:in-2", "sha256:subject-2")
	criteria.Payload.Plan.Limitations = []string{"another"}
	if approvalCarries(approved, criteria) {
		t.Fatal("R1: a plan with another field moved was carried")
	}
	sets := carryBundle("sha256:in-2", "sha256:subject-2")
	sets.Payload.Subject.ChangeSets = []string{"cs-2"}
	if approvalCarries(approved, sets) {
		t.Fatal("R1: another change set was carried")
	}
}

// TestADependencyQualifiedWithThisProjectIsLocal covers round 45, F1: a
// dependency qualified with this project's id, typed or as an xref, is a
// local spec the closeout records it closes ahead of; another project's is
// left out.
func TestADependencyQualifiedWithThisProjectIsLocal(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".pose/project.json", `{"schema_version":1,"project_id":"proj.local"}`)
	write(".pose/specs/dep.md", "---\nslug: dep\nstatus: in-progress\ncreated_at: 2026-12-14\n---\n\n# Spec: dep\n")
	t.Setenv("POSE_PROJECT_ROOTS", "")
	t.Setenv("POSE_PROJECT_ROOT", "")
	t.Setenv("POSE_DEFAULT_PROJECT_ID", "")
	store := ProjectRead{Root: root}
	for _, raw := range []string{"dep", "spec:dep", "proj.local:spec:dep", "xref:proj.local/spec:dep"} {
		if _, err := ParseArtifactRef(raw); err != nil {
			continue
		}
		if got := localSpecDependency(store.Federation.ProjectID, ProjectFor(store.Root, store.FS).WriteProjectID, raw); got != "dep" {
			t.Errorf("F1: %s was not read as the local spec: %q", raw, got)
		}
		open := specDependencyReaderFor(store).openSpecDependencies(Spec{Slug: "top", DependsOn: []string{raw}})
		if len(open) != 1 || !strings.Contains(open[0], "(in-progress)") {
			t.Errorf("F1: the closeout did not record %s: %v", raw, open)
		}
	}
	for _, raw := range []string{"xref:proj.other/spec:dep", "milestone:serie/m1", "roadmap:serie"} {
		if got := localSpecDependency(store.Federation.ProjectID, ProjectFor(store.Root, store.FS).WriteProjectID, raw); got != "" {
			t.Errorf("F1: %s was read as a local spec: %q", raw, got)
		}
	}
}
