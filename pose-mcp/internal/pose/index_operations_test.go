package pose

import (
	"errors"
	"testing"
)

func TestIndexConsumersKeepProjectionPin(t *testing.T) {
	s := newIndexStore(t)
	publishTag(t, s, "before")
	pinned := PinIndexes(s)
	delivery := DeliveryFor(pinned)
	obligations := ObligationsFor(pinned)
	publishTag(t, s, "after")
	for _, tc := range []struct {
		name string
		read indexFileReader
		want string
	}{
		{"delivery", delivery.readIndex, "before"},
		{"obligations", obligations.readIndex, "before"},
		{"fresh", IndexReads(s).ReadIndex, "after"},
	} {
		raw, status, err := tc.read("delivery-integrity.json")
		if err != nil || status != IndexGenerationCurrent {
			t.Fatalf("%s: %v %v", tc.name, status, err)
		}
		if got := tagOf(t, raw); got != tc.want {
			t.Errorf("%s read %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestIndexWriterRejectsRetiredGuard(t *testing.T) {
	s := newIndexStore(t)
	publishTag(t, s, "original")
	var retained IndexWriter
	if err := withGovernanceWriteGuard(s, "index.publish", func(g ProjectRead) error {
		retained = IndexWrites(g)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	_, err := retained.PublishIndexGeneration(outputsFor("lost"), map[string]string{"specs": "sha256:lost"})
	if !errors.Is(err, ErrGovernanceWriteGuardReleased) {
		t.Fatalf("expired publisher: %v", err)
	}
	assertWholeSet(t, IndexReads(s).ReadIndexGeneration(), "original")
}

func TestReviewReadersPinPerOperation(t *testing.T) {
	s := newIndexStore(t)
	publishTag(t, s, "before")
	planner := ReviewPlans(s)
	inputs := bundleInputsFor(s)
	plan := planner.open()
	bundle := inputs.open()
	publishTag(t, s, "after")
	for _, tc := range []struct {
		name string
		read indexFileReader
		want string
	}{
		{"plan", plan.index.ReadIndex, "before"},
		{"bundle evidence", bundle.delivery.readIndex, "before"},
		{"plan inside bundle", bundle.plans.open().index.ReadIndex, "before"},
		{"next plan", planner.open().index.ReadIndex, "after"},
		{"next bundle", inputs.open().delivery.readIndex, "after"},
	} {
		raw, status, err := tc.read("delivery-integrity.json")
		if err != nil || status != IndexGenerationCurrent {
			t.Fatalf("%s: %v %v", tc.name, status, err)
		}
		if got := tagOf(t, raw); got != tc.want {
			t.Errorf("%s read %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestSpecFactReaderKeepsGenerationUntilNextCall(t *testing.T) {
	s := newIndexStore(t)
	publishTag(t, s, "before")
	reader := SpecFactsFor(s)
	first := reader.open()
	before := IndexReads(s).ReadIndexGeneration().Descriptor.GenerationID
	publishTag(t, s, "after")
	after := IndexReads(s).ReadIndexGeneration().Descriptor.GenerationID
	if got := first.freshness(); got.Generation != before || got.Status != SpecFactsStale {
		t.Fatalf("first observation = %+v, want stale %s", got, before)
	}
	if got := reader.open().freshness(); got.Generation != after || before == after {
		t.Fatalf("new observation = %+v, want %s", got, after)
	}
}
