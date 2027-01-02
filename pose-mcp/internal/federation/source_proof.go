package federation

import (
	"encoding/json"
	"sort"

	"github.com/harne8/pose-mcp/internal/core"
)

// SourceProof is what a source's own closeout says of a dependency.
type SourceProof struct {
	BundleID, BundleDigest, SubjectDigest, PlanDigest string
	Contracts                                         []string
	Evidence                                          []FederatedDependencyEvidence
	Blockers                                          []string
}

// EvidenceRecord is one sealed result of the source's review bundle.
type EvidenceRecord struct {
	FederatedDependencyEvidence
	Module, Outcome                          string
	SubjectDigest, ProvenanceDigest, GitHead string
}

// SourceReview is the review a source has for a scope.
type SourceReview struct {
	// Approved is a fresh approval whose declaration still holds.
	Approved bool
	// Declared marks a milestone review that stands on its roadmap's.
	Declared    bool
	SourceProof // without Evidence and Blockers
	SubjectHead string
	Evidence    []EvidenceRecord
}

// SourceClose is how the source closed a scope.
type SourceClose struct {
	Terminal bool
	// Receipt is set when the source closed without a review of its own.
	Receipt                     any
	ReceiptSubject, ReceiptPlan string
}

type DeliveryTarget struct{ Ref, Kind, Module, Profile string }

type DeliveryProfile struct {
	Kind          string
	Required, Any []string
}

// SourceReader reads the closeout of one source project.
type SourceReader struct {
	Close    func(scope string) (SourceClose, error)
	Review   func(scope string) SourceReview
	Targets  func(slug string) ([]DeliveryTarget, error)
	Profiles func() (map[string]DeliveryProfile, error)
	Ancestor func(older, newer string) bool
	Covers   func(module, target string) bool
}

// ErrNoTargets is a spec whose delivery targets cannot be read.
const ErrNoTargets = StateError("source-delivery-target-missing")

// LocalScope names an identity inside its own project.
func LocalScope(identity core.ArtifactRef) string {
	if identity.Kind == "milestone" {
		return "milestone:" + identity.Slug + "/" + identity.Milestone
	}
	return identity.Kind + ":" + identity.Slug
}

// Prove decides whether the source's closeout proves a dependency pinned at a
// revision.
func (r SourceReader) Prove(identity core.ArtifactRef, pinnedRevision string) SourceProof {
	scope := LocalScope(identity)
	refused := func(reason string) SourceProof { return SourceProof{Blockers: []string{scope + ":" + reason}} }
	state, err := r.Close(scope)
	if err != nil || !state.Terminal {
		return refused("source-closeout-not-terminal")
	}
	// A milestone or roadmap the source closed without its own review, under
	// its adopted closeout review policy, is proven by the receipt of that
	// close: the source's policy decides, never the consumer's. Its members
	// are federated with their own reviews (spec
	// pose-closeout-review-policy-by-cost-benefit).
	if state.Receipt != nil && (identity.Kind == "milestone" || identity.Kind == "roadmap") {
		raw, err := json.Marshal(state.Receipt)
		if err != nil {
			return refused("source-closeout-receipt-unreadable")
		}
		return SourceProof{BundleID: "closeout-receipt:" + scope, BundleDigest: "sha256:" + core.DigestHex(raw), SubjectDigest: state.ReceiptSubject, PlanDigest: state.ReceiptPlan}
	}
	review := r.Review(scope)
	// A milestone its roadmap declares has no review of its own: what a consumer can
	// hold is the review of that roadmap, which sealed the declaration.
	if identity.Kind == "milestone" && review.Declared {
		review = r.Review("roadmap:" + identity.Slug)
	}
	if !review.Approved {
		return refused("source-review-not-approved")
	}
	proof := review.SourceProof
	eligible := EvidenceEligibility(pinnedRevision, review.SubjectHead, r.Ancestor)
	if identity.Kind == "spec" {
		targets, err := r.Targets(identity.Slug)
		if err != nil {
			if err == ErrNoTargets {
				proof.Blockers = refused(err.Error()).Blockers
				return proof
			}
			return refused("unavailable-artifact")
		}
		profiles, err := r.Profiles()
		if err != nil {
			proof.Blockers = refused("source-delivery-profile-unavailable").Blockers
			return proof
		}
		proof.Blockers = r.uncovered(scope, targets, profiles, review.Evidence, eligible)
	}
	proof.Evidence = acceptedEvidence(review.Evidence, eligible)
	return proof
}

// uncovered names the evidence classes each delivery target still lacks.
func (r SourceReader) uncovered(scope string, targets []DeliveryTarget, profiles map[string]DeliveryProfile, records []EvidenceRecord, eligible func(EvidenceRecord) bool) []string {
	blockers := []string{}
	for _, target := range targets {
		profile, ok := profiles[target.Profile]
		if !ok || profile.Kind != target.Kind {
			blockers = append(blockers, scope+":source-delivery-profile-unsupported")
			continue
		}
		seen := map[string]bool{}
		for _, record := range records {
			if eligible(record) && r.Covers(record.Module, target.Module) {
				seen[record.EvidenceClass] = true
			}
		}
		missing := scope + ":source-delivery-evidence-missing:" + target.Ref + ":"
		for _, required := range profile.Required {
			if !seen[required] {
				blockers = append(blockers, missing+required)
			}
		}
		found := len(profile.Any) == 0
		for _, class := range profile.Any {
			found = found || seen[class]
		}
		if !found {
			blockers = append(blockers, missing+"one-of")
		}
	}
	return uniqueSorted(blockers)
}

// EvidenceEligibility accepts a result that observed the reviewed subject. A
// fresh approved source bundle already checked provenance. A carried result
// can additionally prove delivery only if it ran after the reviewed subject
// and belongs to the pinned source history. An earlier or unknown result never
// observed the implementation being federated.
func EvidenceEligibility(pinnedHead, subjectHead string, ancestor func(older, newer string) bool) func(EvidenceRecord) bool {
	ancestry := map[string]bool{}
	return func(record EvidenceRecord) bool {
		if record.Outcome != "pass" {
			return false
		}
		if record.SubjectObservation == "observed" {
			return true
		}
		if record.SubjectObservation != "carried-forward" || record.SubjectDigest != "" || record.ProvenanceDigest == "" ||
			!IsRevision(subjectHead) || !IsRevision(record.GitHead) || !IsRevision(pinnedHead) {
			return false
		}
		if allowed, ok := ancestry[record.GitHead]; ok {
			return allowed
		}
		allowed := ancestor(subjectHead, record.GitHead) && ancestor(record.GitHead, pinnedHead)
		ancestry[record.GitHead] = allowed
		return allowed
	}
}

func acceptedEvidence(records []EvidenceRecord, eligible func(EvidenceRecord) bool) []FederatedDependencyEvidence {
	evidence := []FederatedDependencyEvidence{}
	for _, record := range records {
		if eligible(record) {
			evidence = append(evidence, record.FederatedDependencyEvidence)
		}
	}
	sort.Slice(evidence, func(i, j int) bool {
		if evidence[i].EvidenceClass != evidence[j].EvidenceClass {
			return evidence[i].EvidenceClass < evidence[j].EvidenceClass
		}
		return evidence[i].ID < evidence[j].ID
	})
	return evidence
}
