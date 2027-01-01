package federation

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/harne8/pose-mcp/internal/core"
)

func TestOwnershipConflicts(t *testing.T) {
	fail := func() ([]Roadmap, error) { return nil, errors.New("unavailable") }
	owned := func(slug string, active bool) []Roadmap {
		return []Roadmap{{Slug: slug, Active: active, Milestones: []Milestone{{Specs: []string{"xref:peer/spec:shared", "local"}}}}}
	}
	sources := map[string]Source{
		"broken": {Roadmaps: fail},
		"peer":   {Roadmaps: func() ([]Roadmap, error) { return owned("first", true), nil }},
		"other":  {Roadmaps: func() ([]Roadmap, error) { return owned("second", true), nil }},
		"closed": {Roadmaps: func() ([]Roadmap, error) { return owned("third", false), nil }},
	}
	got := OwnershipConflicts(sources, func(project, raw string) Resolution {
		ref, err := core.ParseArtifactRef(raw)
		if ref.Project == "" {
			ref.Project = project
		}
		return Resolution{Identity: ref, Resolved: err == nil}
	})
	want := []string{"conflicting-roadmap-ownership:xref:peer/spec:shared", "federated-ownership-unavailable:broken"}
	if !slices.Equal(got, want) {
		t.Fatalf("conflicts = %v", got)
	}
}

// walkFixture is a coordinator whose one dependency is proven in a trusted
// project. Each case breaks one input and must be refused for it.
func walkFixture() (Acceptance, *int) {
	pin := FederatedProjectTrust{ContractDigest: "c", PolicyDigest: "p", Revision: "r"}
	proofs := 0
	head := map[string]string{"/local": "h", "/peer": "r"}
	peer := Source{
		Root: "/peer", Roadmaps: func() ([]Roadmap, error) { return nil, nil },
		AtRevision: func(core.ArtifactRef, Resolution) error { return nil },
		Trust:      func() (FederatedProjectTrust, error) { return pin, nil },
		Prove: func(core.ArtifactRef, string) SourceProof {
			proofs++
			return SourceProof{BundleID: "rvb-1"}
		},
	}
	return Acceptance{
		Project: "local", Coordinator: core.ArtifactRef{Project: "local", Kind: "spec", Slug: "consumer"},
		Policy: FederatedRoadmapPolicy{Enabled: true, TrustedProjects: map[string]FederatedProjectTrust{"peer": pin}},
		Local:  Source{Root: "/local", Roadmaps: func() ([]Roadmap, error) { return nil, nil }, LastChange: func(core.ArtifactRef) string { return "own" }},
		Resolve: func(_, raw string) Resolution {
			ref, _ := core.ParseArtifactRef(raw)
			return Resolution{Identity: ref, Resolved: true, State: "resolved", Status: "done", Revision: "r"}
		},
		Graph:   func(string, string) string { return "" },
		Open:    func(string) (Source, error) { return peer, nil },
		Gitlink: func(string, Source, string) error { return nil },
		Head:    func(root string) string { return head[root] },
	}, &proofs
}

func TestAcceptanceProvesOnlyATrustedSource(t *testing.T) {
	edges := ForeignEdges("local", []string{"spec:own", "xref:peer/spec:done"})
	if len(edges) != 1 {
		t.Fatalf("edges = %+v", edges)
	}
	accepted, proofs := walkFixture()
	report := accepted.Report(edges)
	if !report.Ready || *proofs != 1 || report.Manifest.CoordinatorRevision != "own" || report.Manifest.Dependencies[0].ReviewBundleID != "rvb-1" {
		t.Fatalf("report = %+v", report)
	}
	for blocker, breaks := range map[string]func(*Acceptance){
		"consumer-trust-not-adopted": func(a *Acceptance) { a.Policy.Enabled = false },
		"consumer-trust-stale": func(a *Acceptance) {
			a.Policy.TrustedProjects["peer"] = FederatedProjectTrust{Revision: "older"}
		},
		"gitlink-revision-mismatch": func(a *Acceptance) {
			a.Gitlink = func(string, Source, string) error { return StateError("gitlink-revision-mismatch") }
		},
		"dependency-cycle": func(a *Acceptance) { a.Graph = func(string, string) string { return "dependency-cycle" } },
		"unavailable-project": func(a *Acceptance) {
			a.Open = func(string) (Source, error) { return Source{}, StateError("unavailable-project") }
		},
		"source-snapshot-changed-during-resolution:peer": func(a *Acceptance) {
			a.Head = func(root string) string { return "moved" }
		},
		UncommittedSource: func(a *Acceptance) {
			open := a.Open
			a.Open = func(id string) (Source, error) {
				source, err := open(id)
				source.AtRevision = func(core.ArtifactRef, Resolution) error { return StateError(UncommittedSource) }
				return source, err
			}
		},
	} {
		t.Run(blocker, func(t *testing.T) {
			acceptance, proofs := walkFixture()
			breaks(&acceptance)
			report := acceptance.Report(edges)
			if report.Ready || !strings.Contains(strings.Join(report.Blockers, "\n"), blocker) {
				t.Fatalf("blockers = %v", report.Blockers)
			}
			if *proofs != 0 && !strings.HasPrefix(blocker, "source-snapshot") {
				t.Fatal("the source was asked for a proof its trust does not reach")
			}
		})
	}
}

func TestSourceProofNeedsCoveredTargets(t *testing.T) {
	head, run, pinned := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40)
	record := EvidenceRecord{FederatedDependencyEvidence: FederatedDependencyEvidence{ID: "1", EvidenceClass: "integration", SubjectObservation: "carried-forward"}, Module: "api", Outcome: "pass", ProvenanceDigest: "p", GitHead: run}
	reader := SourceReader{
		Close: func(string) (SourceClose, error) { return SourceClose{Terminal: true}, nil },
		Review: func(string) SourceReview {
			return SourceReview{Approved: true, SourceProof: SourceProof{BundleID: "rvb-1"}, SubjectHead: head, Evidence: []EvidenceRecord{record}}
		},
		Targets: func(string) ([]DeliveryTarget, error) {
			return []DeliveryTarget{{Ref: "contract:x", Kind: "contract", Module: "api", Profile: "one"}}, nil
		},
		Profiles: func() (map[string]DeliveryProfile, error) {
			return map[string]DeliveryProfile{"one": {Kind: "contract", Required: []string{"integration"}}}, nil
		},
		Ancestor: func(older, newer string) bool { return older < newer },
		Covers:   func(module, target string) bool { return module == target },
	}
	spec := core.ArtifactRef{Kind: "spec", Slug: "x"}
	if proof := reader.Prove(spec, pinned); len(proof.Blockers) != 0 || len(proof.Evidence) != 1 || proof.BundleID != "rvb-1" {
		t.Fatalf("proof = %+v", proof)
	}
	// The pinned history does not hold the run that produced the result.
	if proof := reader.Prove(spec, head); len(proof.Evidence) != 0 || !slices.Equal(proof.Blockers, []string{"spec:x:source-delivery-evidence-missing:contract:x:integration"}) {
		t.Fatalf("proof = %+v", proof)
	}
	reader.Review = func(string) SourceReview { return SourceReview{} }
	if proof := reader.Prove(spec, pinned); !slices.Equal(proof.Blockers, []string{"spec:x:source-review-not-approved"}) {
		t.Fatalf("proof = %+v", proof)
	}
}
