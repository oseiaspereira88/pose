package federation

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/harne8/pose-mcp/internal/core"
	"sort"
	"strings"
)

type FederatedProjectTrust struct {
	ContractDigest string `json:"contract_digest"`
	PolicyDigest   string `json:"policy_digest"`
	Revision       string `json:"revision"`
}

type FederatedRoadmapPolicy struct {
	SchemaVersion   int                              `json:"schema_version"`
	Enabled         bool                             `json:"enabled"`
	AdoptedAt       string                           `json:"adopted_at,omitempty"`
	TrustedProjects map[string]FederatedProjectTrust `json:"trusted_projects,omitempty"`
}

type FederatedDependencyEvidence struct {
	ID                 string `json:"id"`
	Check              string `json:"check"`
	EvidenceClass      string `json:"evidence_class"`
	SubjectObservation string `json:"subject_observation"`
}

type FederatedDependency struct {
	Ref                  string                        `json:"ref"`
	Relationship         string                        `json:"relationship"`
	Relationships        []string                      `json:"relationships,omitempty"`
	Identity             core.ArtifactRef              `json:"identity"`
	ResolutionState      string                        `json:"resolution_state"`
	Status               string                        `json:"status,omitempty"`
	SourceRevision       string                        `json:"source_revision,omitempty"`
	SourceDigest         string                        `json:"source_digest,omitempty"`
	SourceContractDigest string                        `json:"source_contract_digest,omitempty"`
	SourcePolicyDigest   string                        `json:"source_policy_digest,omitempty"`
	ReviewBundleID       string                        `json:"review_bundle_id,omitempty"`
	ReviewBundleDigest   string                        `json:"review_bundle_digest,omitempty"`
	ImplementationDigest string                        `json:"implementation_digest,omitempty"`
	PlanDigest           string                        `json:"plan_digest,omitempty"`
	GoverningContracts   []string                      `json:"governing_contracts,omitempty"`
	Evidence             []FederatedDependencyEvidence `json:"evidence,omitempty"`
}

type FederatedRoadmapManifest struct {
	SchemaVersion       int                   `json:"schema_version"`
	Coordinator         core.ArtifactRef      `json:"coordinator"`
	CoordinatorRevision string                `json:"coordinator_revision,omitempty"`
	TrustPolicyDigest   string                `json:"trust_policy_digest,omitempty"`
	Dependencies        []FederatedDependency `json:"dependencies"`
	Ready               bool                  `json:"ready"`
	Blockers            []string              `json:"blockers"`
	Digest              string                `json:"digest"`
}

type FederatedRoadmapAcceptanceReport struct {
	Manifest FederatedRoadmapManifest `json:"manifest"`
	Ready    bool                     `json:"ready"`
	Blockers []string                 `json:"blockers"`
}

func CanonicalDigest(value any) string {
	raw, _ := json.Marshal(value)
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}
func Finalize(report FederatedRoadmapAcceptanceReport) FederatedRoadmapAcceptanceReport {
	sort.Slice(report.Manifest.Dependencies, func(i, j int) bool {
		left, right := report.Manifest.Dependencies[i], report.Manifest.Dependencies[j]
		if left.Identity.String() != right.Identity.String() {
			return left.Identity.String() < right.Identity.String()
		}
		return left.Relationship < right.Relationship
	})
	report.Blockers = uniqueSorted(report.Blockers)
	report.Manifest.Ready = len(report.Blockers) == 0
	report.Manifest.Blockers = append([]string{}, report.Blockers...)
	report.Manifest.Digest = ""
	report.Manifest.Digest = CanonicalDigest(report.Manifest)
	report.Ready = report.Manifest.Ready
	return report
}
func uniqueSorted(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" && !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	sort.Strings(out)
	return out
}

// IndexAcceptance drops only local repository revisions whose
// changes do not alter the accepted artifact projection. This normalized copy
// is used only for the input binding; generated output keeps the exact report
// produced by the federated acceptance operation. The acceptance code already
// uses artifact-level resolution and trust digests for meaningful local and
// foreign changes, so recompute the binding copy's digest after normalization.
func IndexAcceptance(localProject string, report FederatedRoadmapAcceptanceReport) FederatedRoadmapAcceptanceReport {
	report.Manifest.Dependencies = append([]FederatedDependency(nil), report.Manifest.Dependencies...)
	report.Manifest.CoordinatorRevision = ""
	for i := range report.Manifest.Dependencies {
		if report.Manifest.Dependencies[i].Identity.Project == localProject {
			report.Manifest.Dependencies[i].SourceRevision = ""
		}
	}
	report.Manifest.Digest = ""
	report.Manifest.Digest = CanonicalDigest(report.Manifest)
	return report
}
