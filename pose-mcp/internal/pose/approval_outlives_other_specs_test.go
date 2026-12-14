package pose

import "testing"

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
