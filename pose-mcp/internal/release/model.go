package release

import (
	"time"

	"github.com/harne8/pose-mcp/internal/core"
)

type ReleasePolicy struct {
	EvidenceContract int    `json:"evidence_contract,omitempty"`
	PublisherKey     string `json:"publisher_key,omitempty"`
	VerifierKey      string `json:"verifier_key,omitempty"`
	VerifierProvider string `json:"verifier_provider,omitempty"`
	SchemaVersion    int    `json:"schema_version"`
	AdoptedAt        string `json:"adopted_at"`
	TagPattern       string `json:"tag_pattern"`
	AllowEmpty       bool   `json:"allow_empty"`
	LegacyCutoff     string `json:"legacy_cutoff"`
	Provider         string `json:"provider"`
	Repository       string `json:"repository"`
	RequireVerify    bool   `json:"require_verification"`
	// VersionSource names the project file that holds the project's own version.
	// It is a pointer with omitempty so a policy that leaves it unset serializes,
	// and therefore digests, exactly as it did before the field existed.
	VersionSource *ReleaseVersionSource `json:"version_source,omitempty"`
}

type ReleaseManifest struct {
	Selection          *ReleaseSelection `json:"selection,omitempty"`
	SchemaVersion      int               `json:"schema_version"`
	Version            string            `json:"version"`
	PreviousVersion    string            `json:"previous_version,omitempty"`
	PreparedAt         string            `json:"prepared_at"`
	Specs              []string          `json:"specs"`
	Categories         map[string]int    `json:"categories"`
	Fragments          []ReleaseFragment `json:"fragments"`
	Breaking           bool              `json:"breaking"`
	NotesDigest        string            `json:"notes_digest"`
	ReleaseInputDigest string            `json:"release_input_digest"`
	PolicyDigest       string            `json:"policy_digest"`
	VersionEvidence    map[string]string `json:"version_evidence"`
}

// The extension is absent on whole-queue v1 cuts. The digest commits to
// exactly the selected members, their evidence and the preview's boundaries.
type ReleaseSelection struct {
	Residuals  []core.ResidualDimensions `json:"residuals,omitempty"`
	Schema     int                       `json:"schema_version"`
	Scope      string                    `json:"scope"`
	Specs      []string                  `json:"specs"`
	Sources    map[string]string         `json:"sources"`
	Conditions []ReleaseCondition        `json:"conditions"`
	Plan       string                    `json:"plan_digest"`
}

type ReleaseCondition struct {
	Source    string `json:"source"`
	Phase     string `json:"phase"`
	Cause     string `json:"cause"`
	Condition string `json:"condition"`
	State     string `json:"state"`
}

type ReleaseEvidence struct {
	Supersedes    string            `json:"supersedes,omitempty"`
	Signature     string            `json:"signature,omitempty"`
	Methods       map[string]string `json:"methods,omitempty"`
	Platforms     map[string]string `json:"platforms,omitempty"`
	SchemaVersion int               `json:"schema_version"`
	Provider      string            `json:"provider"`
	Repository    string            `json:"repository"`
	Version       string            `json:"version"`
	Tag           string            `json:"tag"`
	Commit        string            `json:"commit"`
	PublishedAt   string            `json:"published_at"`
	URL           string            `json:"url"`
	WorkflowRun   string            `json:"workflow_run,omitempty"`
	Assets        map[string]string `json:"assets,omitempty"`
	Publication   string            `json:"publication_digest,omitempty"`
}

type ReleaseEvent struct {
	SchemaVersion  int             `json:"schema_version"`
	Version        string          `json:"version"`
	State          string          `json:"state"`
	RecordedAt     string          `json:"recorded_at"`
	Evidence       ReleaseEvidence `json:"evidence"`
	EvidenceDigest string          `json:"evidence_digest"`
}

func NewReleaseEvent(version, state string, evidence ReleaseEvidence, now time.Time) ReleaseEvent {
	return ReleaseEvent{SchemaVersion: 1, Version: version, State: state, RecordedAt: now.UTC().Format(time.RFC3339), Evidence: evidence, EvidenceDigest: ReleaseDigest(evidence)}
}

type ReleaseAssetObservation struct {
	Digest   string `json:"digest"`
	Platform string `json:"platform"`
	Method   string `json:"method"`
	Matched  bool   `json:"matched"`
}

type ReleaseAssurance struct {
	Mode             string                             `json:"mode"`
	EvidenceContract int                                `json:"evidence_contract"`
	Publisher        string                             `json:"publisher,omitempty"`
	Verifier         string                             `json:"verifier,omitempty"`
	Run              string                             `json:"run,omitempty"`
	Publication      string                             `json:"publication_digest,omitempty"`
	Assets           map[string]ReleaseAssetObservation `json:"assets,omitempty"`
	Complete         bool                               `json:"complete"`
	Trust            string                             `json:"trust"`
	TagPattern       string                             `json:"tag_pattern,omitempty"`
	RequireVerify    bool                               `json:"require_verification"`
	Limits           []string                           `json:"limits"`
}

type ReleaseProjection struct {
	Assurance ReleaseAssurance `json:"assurance"`
	Version   string           `json:"version"`
	State     string           `json:"state"`
	Manifest  *ReleaseManifest `json:"manifest,omitempty"`
	Events    []ReleaseEvent   `json:"events"`
	Gaps      []string         `json:"gaps"`
	// Snapshot is what the tree of the release's tag says, read from the tag and not from
	// the working tree. It is absent while the release has no tag.
	Snapshot *ReleaseSnapshot `json:"snapshot,omitempty"`
}

// Sound reports a release whose record can be relied on as evidence: no gap in its events or in
// what the tag holds, and, once it has a tag, a snapshot that is intact. A state an event
// claimed on top of a snapshot that is not intact is a claim, not evidence.
func (p ReleaseProjection) Sound() bool {
	if len(p.Gaps) > 0 {
		return false
	}
	if p.Snapshot != nil && !p.Snapshot.Intact() {
		return false
	}
	switch p.State {
	case "tagged", "published", "verified", "yanked":
		return p.Snapshot != nil
	}
	return true
}

// ReleaseManifestIssue is one reason a manifest is not valid, localized to its field.
type ReleaseManifestIssue struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (i ReleaseManifestIssue) String() string { return i.Field + ": " + i.Message }

// ReleaseSnapshot is what the tree a tag points at says about its release.
type ReleaseSnapshot struct {
	Tag string `json:"tag"`
	// ManifestDigest is the digest of the manifest as the tagged tree holds it, which the
	// working tree's manifest is bound to.
	ManifestDigest string                 `json:"manifest_digest,omitempty"`
	Commit         string                 `json:"commit"`
	Annotated      bool                   `json:"annotated"`
	Manifest       *ReleaseManifest       `json:"manifest,omitempty"`
	Issues         []ReleaseManifestIssue `json:"issues,omitempty"`
	Gaps           []string               `json:"gaps,omitempty"`
	// Limits say what could not be re-verified from the snapshot, which is not a failure.
	Limits []string `json:"limits,omitempty"`
}

// Intact reports a snapshot with a valid manifest and nothing contradicting it.
func (s ReleaseSnapshot) Intact() bool {
	return s.Manifest != nil && len(s.Issues) == 0 && len(s.Gaps) == 0
}

// CanonicalJSON is core.CanonicalJSON, the form of every release record.
func CanonicalJSON(value any) []byte { return core.CanonicalJSON(value) }
