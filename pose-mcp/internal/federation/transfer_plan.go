package federation

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/harne8/pose-mcp/internal/core"
)

const SpecTransferSchemaVersion = 1

// SpecReconcileSchemaVersion marks plans and redirects of a terminal
// reconciliation. Engines that only know SpecTransferSchemaVersion refuse
// them instead of reading them as an ordinary transfer.
const SpecReconcileSchemaVersion = 2

// SpecTransferModeReconcileTerminal retires a coordinator spec onto an
// executor that is already done and closed in its own project. The executor
// file is never written, and every original requirement keeps a disposition.
const SpecTransferModeReconcileTerminal = "reconcile-terminal"

const (
	maxSpecTransferProjects       = 256
	maxSpecTransferImpacts        = 10000
	maxSpecTransferArtifactBytes  = 8 << 20
	maxSpecTransferOperationsRead = 1024
	maxSpecTransferJournalEntries = 16
)

var specTransferIDRE = regexp.MustCompile(`^stf-[0-9a-f]{24}$`)

var specRequirementIDRE = regexp.MustCompile(`(?m)^\s*[-*]?\s*(R[0-9]+)\s*:`)

type SpecTransferRequirementMapping struct {
	SourceRequirement      string `json:"source_requirement,omitempty"`
	DestinationRequirement string `json:"destination_requirement,omitempty"`
	Disposition            string `json:"disposition"`
	// DestinationRef and Rationale exist only in reconcile-terminal plans:
	// a requirement answered by another spec, and why a requirement is
	// withdrawn or still owed.
	DestinationRef string `json:"destination_ref,omitempty"`
	Rationale      string `json:"rationale,omitempty"`
}

type SpecTransferRequest struct {
	Source      core.ArtifactRef                 `json:"source"`
	Destination core.ArtifactRef                 `json:"destination"`
	Mappings    []SpecTransferRequirementMapping `json:"requirement_map"`
	Mode        string                           `json:"mode,omitempty"`
}

type SpecTransferProjectRevision struct {
	ProjectID string `json:"project_id"`
	Revision  string `json:"expected_revision"`
}

type SpecTransferImpact struct {
	ProjectID    string           `json:"project_id"`
	Owner        core.ArtifactRef `json:"owner"`
	Path         string           `json:"path"`
	BeforeDigest string           `json:"before_digest"`
	AfterDigest  string           `json:"after_digest"`
	From         []string         `json:"references"`
	To           string           `json:"replacement"`
}

// SpecTransferPlan is a deterministic, path-root-free snapshot. Paths are
// project-relative artifact paths; project roots and absolute paths are never
// serialized.
type SpecTransferPlan struct {
	SchemaVersion          int                              `json:"schema_version"`
	OperationID            string                           `json:"operation_id"`
	Digest                 string                           `json:"digest"`
	Request                SpecTransferRequest              `json:"request"`
	Source                 core.ArtifactRef                 `json:"source"`
	Destination            core.ArtifactRef                 `json:"destination"`
	EffectiveDate          string                           `json:"effective_date"`
	SourceRevision         string                           `json:"source_revision"`
	DestinationRevision    string                           `json:"destination_revision"`
	SourceDigest           string                           `json:"source_digest"`
	DestinationDigest      string                           `json:"destination_digest,omitempty"`
	DestinationExists      bool                             `json:"destination_exists"`
	SourcePath             string                           `json:"source_path"`
	DestinationPath        string                           `json:"destination_path"`
	DestinationStageDigest string                           `json:"destination_stage_digest"`
	DestinationFinalDigest string                           `json:"destination_final_digest"`
	SourceRedirectDigest   string                           `json:"source_redirect_digest"`
	SourceStubDigest       string                           `json:"source_stub_digest"`
	SourceStatus           string                           `json:"source_status"`
	DestinationStatus      string                           `json:"destination_status"`
	FinalDestinationStatus string                           `json:"final_destination_status"`
	RequiresFreshEvidence  bool                             `json:"requires_fresh_evidence"`
	Mappings               []SpecTransferRequirementMapping `json:"requirement_map"`
	ImpactedReferences     []SpecTransferImpact             `json:"impacted_references,omitempty"`
	ProjectRevisions       []SpecTransferProjectRevision    `json:"project_revisions"`
	AffectedProjects       []string                         `json:"affected_projects"`
	Blockers               []string                         `json:"blockers,omitempty"`
	// ActionRequests lists the source spec's action requests and what the
	// transfer does with each (spec pose-transfer-preserves-obligations).
	// A request and its answer are bound to the source project; neither
	// carries authority into the destination.
	ActionRequests []SpecTransferAction `json:"action_requests,omitempty"`
}

// SpecTransferAction is one source request and its transfer disposition:
// `invalidate-in-source` for an open or answered request (the destination
// re-opens it if it still applies), `history-only` for one already closed.
type SpecTransferAction struct {
	ID          string `json:"id"`
	State       string `json:"state"`
	Disposition string `json:"disposition"`
}

type SpecTransferStatus struct {
	SchemaVersion int              `json:"schema_version"`
	OperationID   string           `json:"operation_id"`
	PlanDigest    string           `json:"plan_digest"`
	ProjectID     string           `json:"project_id"`
	Phase         string           `json:"phase"`
	Source        core.ArtifactRef `json:"source"`
	Destination   core.ArtifactRef `json:"destination"`
	UpdatedAt     string           `json:"updated_at,omitempty"`
}

// SpecTransferFailureHook stops a run after a phase it names, as a crash there would.
type SpecTransferFailureHook func(phase string) error

type SpecTransferReceipt struct {
	SchemaVersion int      `json:"schema_version"`
	OperationID   string   `json:"operation_id"`
	PlanDigest    string   `json:"plan_digest"`
	ProjectID     string   `json:"project_id"`
	Phase         string   `json:"phase"`
	Files         []string `json:"files,omitempty"`
	RecordedAt    string   `json:"recorded_at"`
}

type SpecTransferRedirect struct {
	SchemaVersion int              `json:"schema_version"`
	OperationID   string           `json:"operation_id"`
	Source        core.ArtifactRef `json:"source"`
	Destination   core.ArtifactRef `json:"destination"`
	// Mode and OpenObligations are written only by a terminal
	// reconciliation, so the retired record still names what is owed.
	Mode            string                           `json:"mode,omitempty"`
	OpenObligations []SpecTransferRequirementMapping `json:"open_obligations,omitempty"`
}

func validateTransferIdentity(ref core.ArtifactRef) error {
	if ref.Project == "" || ref.Kind != "spec" || ref.Slug == "" || core.ValidateSlug(ref.Project) != nil || core.ValidateSlug(ref.Slug) != nil || ref.Milestone != "" {
		return transferError("qualified-spec-identity-required")
	}
	return nil
}

func canonicalRequirementMappings(in []SpecTransferRequirementMapping) []SpecTransferRequirementMapping {
	out := append([]SpecTransferRequirementMapping{}, in...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].SourceRequirement != out[j].SourceRequirement {
			return out[i].SourceRequirement < out[j].SourceRequirement
		}
		if out[i].Disposition != out[j].Disposition {
			return out[i].Disposition < out[j].Disposition
		}
		if out[i].DestinationRequirement != out[j].DestinationRequirement {
			return out[i].DestinationRequirement < out[j].DestinationRequirement
		}
		return out[i].DestinationRef < out[j].DestinationRef
	})
	return out
}

func RequirementIDs(body string) []string {
	section := body
	if start := strings.Index(body, "## 2."); start >= 0 {
		section = body[start:]
		if end := strings.Index(section, "## 3."); end >= 0 {
			section = section[:end]
		}
	}
	seen := map[string]bool{}
	var ids []string
	for _, match := range specRequirementIDRE.FindAllStringSubmatch(section, -1) {
		if !seen[match[1]] {
			seen[match[1]] = true
			ids = append(ids, match[1])
		}
	}
	sort.Strings(ids)
	return ids
}

func validateRequirementMap(source, destination []string, mappings []SpecTransferRequirementMapping) error {
	sourceSet, destinationSet := map[string]bool{}, map[string]bool{}
	for _, id := range source {
		sourceSet[id] = true
	}
	for _, id := range destination {
		destinationSet[id] = true
	}
	coveredSource, coveredDestination := map[string]bool{}, map[string]bool{}
	for _, mapping := range mappings {
		if mapping.Disposition != "equivalent" && mapping.Disposition != "reformulated" && mapping.Disposition != "withdrawn" && mapping.Disposition != "pending" {
			return transferError("invalid-requirement-disposition")
		}
		if mapping.SourceRequirement != "" {
			if !sourceSet[mapping.SourceRequirement] || coveredSource[mapping.SourceRequirement] {
				return transferError("requirement-map-source-mismatch")
			}
			coveredSource[mapping.SourceRequirement] = true
		}
		if mapping.DestinationRequirement != "" {
			if !destinationSet[mapping.DestinationRequirement] {
				return transferError("requirement-map-destination-mismatch")
			}
			coveredDestination[mapping.DestinationRequirement] = true
		}
		switch mapping.Disposition {
		case "equivalent", "reformulated":
			if mapping.SourceRequirement == "" || mapping.DestinationRequirement == "" {
				return transferError("requirement-map-incomplete")
			}
		case "withdrawn":
			if mapping.SourceRequirement == "" || mapping.DestinationRequirement != "" {
				return transferError("requirement-map-incomplete")
			}
		case "pending":
			if mapping.SourceRequirement == "" && mapping.DestinationRequirement == "" {
				return transferError("requirement-map-incomplete")
			}
		}
	}
	for _, id := range source {
		if !coveredSource[id] {
			return transferError("requirement-map-incomplete")
		}
	}
	for _, id := range destination {
		if !coveredDestination[id] {
			return transferError("requirement-map-incomplete")
		}
	}
	return nil
}

func RedirectStub(source, destination core.ArtifactRef) string {
	return fmt.Sprintf("---\nslug: %s\nstatus: superseded\n---\n# Authority transferred\n\nCanonical task: `%s`.\n", source.Slug, destination.String())
}

func redirectBytes(source, destination core.ArtifactRef, operationID string) []byte {
	return core.CanonicalJSON(SpecTransferRedirect{SchemaVersion: 1, OperationID: operationID, Source: source, Destination: destination})
}

func PlanRedirect(plan SpecTransferPlan) []byte {
	if plan.Request.Mode != SpecTransferModeReconcileTerminal {
		return redirectBytes(plan.Source, plan.Destination, plan.OperationID)
	}
	return core.CanonicalJSON(SpecTransferRedirect{SchemaVersion: SpecReconcileSchemaVersion, OperationID: plan.OperationID, Source: plan.Source, Destination: plan.Destination, Mode: plan.Request.Mode, OpenObligations: pendingTransferMappings(plan.Mappings)})
}

// expectedTransferPlanSchema is the only schema a plan of this mode may carry.
func expectedTransferPlanSchema(plan SpecTransferPlan) int {
	switch plan.Request.Mode {
	case "":
		return SpecTransferSchemaVersion
	case SpecTransferModeReconcileTerminal:
		return SpecReconcileSchemaVersion
	}
	return -1
}

func pendingTransferMappings(mappings []SpecTransferRequirementMapping) []SpecTransferRequirementMapping {
	var out []SpecTransferRequirementMapping
	for _, mapping := range mappings {
		if mapping.Disposition == "pending" {
			out = append(out, mapping)
		}
	}
	return out
}

func OperationID(plan SpecTransferPlan) string {
	plan.OperationID, plan.Digest = "", ""
	plan.SourceRedirectDigest = ""
	raw, _ := json.Marshal(plan)
	return "stf-" + core.DigestHex(raw)[:24]
}

func PlanDigest(plan SpecTransferPlan) string {
	plan.Digest = ""
	raw, _ := json.Marshal(plan)
	return core.DigestHex(raw)
}

func (l InstanceLayout) ValidatePlan(plan SpecTransferPlan) error {
	if plan.SchemaVersion != expectedTransferPlanSchema(plan) || !IsTransferID(plan.OperationID) || plan.OperationID != OperationID(plan) || plan.Digest == "" || plan.Digest != PlanDigest(plan) {
		return transferError("plan-digest-mismatch")
	}
	if err := validateTransferIdentity(plan.Source); err != nil {
		return err
	}
	if err := validateTransferIdentity(plan.Destination); err != nil {
		return err
	}
	if plan.Source != plan.Request.Source || plan.Destination != plan.Request.Destination || plan.Source.Project == plan.Destination.Project || !slices.Contains(plan.AffectedProjects, plan.Source.Project) || !slices.Contains(plan.AffectedProjects, plan.Destination.Project) {
		return transferError("invalid-plan")
	}
	terminal := plan.Request.Mode == SpecTransferModeReconcileTerminal
	if terminal {
		if !validTransferLifecycle(plan.SourceStatus) || !plan.DestinationExists || plan.DestinationStatus != "done" || plan.FinalDestinationStatus != "done" || plan.RequiresFreshEvidence || plan.DestinationStageDigest != plan.DestinationDigest || plan.DestinationFinalDigest != plan.DestinationDigest {
			return transferError("invalid-plan")
		}
		for _, mapping := range plan.Mappings {
			if mapping.Disposition == "pending" && mapping.DestinationRef == "" || mapping.Disposition == "withdrawn" && strings.TrimSpace(mapping.Rationale) == "" {
				return transferError("invalid-plan")
			}
		}
	} else {
		if !validTransferLifecycle(plan.SourceStatus) || plan.DestinationExists && !validTransferLifecycle(plan.DestinationStatus) || !plan.DestinationExists && plan.DestinationStatus != "" || !validTransferLifecycle(plan.FinalDestinationStatus) {
			return transferError("invalid-plan")
		}
		for _, mapping := range plan.Mappings {
			if mapping.DestinationRef != "" || mapping.Rationale != "" {
				return transferError("invalid-plan")
			}
		}
	}
	if !reflect.DeepEqual(plan.Mappings, plan.Request.Mappings) || !reflect.DeepEqual(plan.Mappings, canonicalRequirementMappings(plan.Mappings)) {
		return transferError("invalid-plan")
	}
	if !IsRevision(plan.SourceRevision) || !IsRevision(plan.DestinationRevision) || !isDigest(plan.SourceDigest) || !isDigest(plan.DestinationStageDigest) || !isDigest(plan.DestinationFinalDigest) || !isDigest(plan.SourceStubDigest) || !isDigest(plan.SourceRedirectDigest) {
		return transferError("invalid-plan")
	}
	if _, err := time.Parse(time.DateOnly, plan.EffectiveDate); err != nil {
		return transferError("invalid-plan")
	}
	if len(plan.AffectedProjects) == 0 || len(plan.AffectedProjects) > maxSpecTransferProjects || len(plan.ProjectRevisions) != len(plan.AffectedProjects) || len(plan.ImpactedReferences) > maxSpecTransferImpacts || len(plan.Mappings) > 10000 || len(plan.Blockers) > 10000 {
		return transferError("invalid-plan")
	}
	seenProjects := map[string]bool{}
	revisionsByProject := map[string]string{}
	for _, snapshot := range plan.ProjectRevisions {
		if core.ValidateSlug(snapshot.ProjectID) != nil || !slices.Contains(plan.AffectedProjects, snapshot.ProjectID) || seenProjects[snapshot.ProjectID] || !IsRevision(snapshot.Revision) {
			return transferError("invalid-plan")
		}
		seenProjects[snapshot.ProjectID] = true
		revisionsByProject[snapshot.ProjectID] = snapshot.Revision
	}
	for _, projectID := range plan.AffectedProjects {
		if !seenProjects[projectID] {
			return transferError("invalid-plan")
		}
	}
	if revisionsByProject[plan.Source.Project] != plan.SourceRevision || revisionsByProject[plan.Destination.Project] != plan.DestinationRevision {
		return transferError("invalid-plan")
	}
	expectedProjects := map[string]bool{plan.Source.Project: true, plan.Destination.Project: true}
	seenImpactPaths := map[string]bool{}
	for _, impact := range plan.ImpactedReferences {
		path := filepath.ToSlash(filepath.Clean(filepath.FromSlash(impact.Path)))
		key := impact.ProjectID + "\x00" + path
		if core.ValidateSlug(impact.ProjectID) != nil || !slices.Contains(plan.AffectedProjects, impact.ProjectID) || impact.Owner.Project != impact.ProjectID || core.ValidateSlug(impact.Owner.Project) != nil || core.ValidateSlug(impact.Owner.Slug) != nil || path != impact.Path || impact.To != plan.Destination.String() || len(impact.From) == 0 || !isDigest(impact.BeforeDigest) || !isDigest(impact.AfterDigest) || !l.impactPathMatchesOwner(path, impact.Owner) || seenImpactPaths[key] {
			return transferError("invalid-plan")
		}
		seenImpactPaths[key] = true
		expectedProjects[impact.ProjectID] = true
		seenRefs := map[string]bool{}
		for _, rawRef := range impact.From {
			ref, err := core.ParseArtifactRef(rawRef)
			if err != nil || seenRefs[rawRef] {
				return transferError("invalid-plan")
			}
			seenRefs[rawRef] = true
			if ref.Project == "" {
				ref.Project = impact.ProjectID
			}
			if ref != plan.Source {
				return transferError("invalid-plan")
			}
		}
	}
	if len(expectedProjects) != len(plan.AffectedProjects) {
		return transferError("invalid-plan")
	}
	for _, projectID := range plan.AffectedProjects {
		if !expectedProjects[projectID] {
			return transferError("invalid-plan")
		}
	}
	if !l.specPathMatchesSlug(plan.SourcePath, plan.Source.Slug) || !l.specPathMatchesSlug(plan.DestinationPath, plan.Destination.Slug) {
		return transferError("path-escape")
	}
	if plan.DestinationExists && !isDigest(plan.DestinationDigest) {
		return transferError("invalid-plan")
	}
	requiresFreshEvidence := false
	for _, mapping := range plan.Mappings {
		if !terminal && (mapping.Disposition == "reformulated" || mapping.Disposition == "pending") {
			requiresFreshEvidence = true
		}
	}
	if plan.RequiresFreshEvidence != requiresFreshEvidence || requiresFreshEvidence && plan.FinalDestinationStatus != "blocked" {
		return transferError("invalid-plan")
	}
	expectedFinalStatus := plan.SourceStatus
	if plan.DestinationExists {
		expectedFinalStatus = plan.DestinationStatus
	}
	if requiresFreshEvidence {
		expectedFinalStatus = "blocked"
	}
	if plan.FinalDestinationStatus != expectedFinalStatus {
		return transferError("invalid-plan")
	}
	return nil
}

func validTransferLifecycle(status string) bool {
	return status == "draft" || status == "in-progress" || status == "blocked"
}

func isDigest(value string) bool { return len(value) == 64 && IsRevision(value) }

// transferSpecPathMatchesSlug accepts the spec directory of every layout: the
// plan carries the layout of each project, and a finished plan outlives a
// migration. validateSpecTransferPlanRoots holds the path to the live layout.
func (l InstanceLayout) specPathMatchesSlug(path, slug string) bool {
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(path)))
	for _, dir := range l.Spellings("specs") {
		name, ok := strings.CutPrefix(clean, dir+"/")
		if !ok || !strings.HasSuffix(name, ".md") {
			continue
		}
		if core.SpecFileSlug(strings.TrimSuffix(filepath.Base(name), ".md")) == slug {
			return true
		}
		if strings.Count(name, "/") == 1 && filepath.Base(name) == "spec.md" && core.SpecFileSlug(filepath.Base(filepath.Dir(name))) == slug {
			return true
		}
	}
	return false
}

func (l InstanceLayout) impactPathMatchesOwner(path string, owner core.ArtifactRef) bool {
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(path)))
	if core.ValidateSlug(owner.Slug) != nil || owner.Project == "" || core.ValidateSlug(owner.Project) != nil {
		return false
	}
	switch owner.Kind {
	case "spec":
		return l.specPathMatchesSlug(clean, owner.Slug)
	case "roadmap":
		return slices.Contains(l.Spellings("roadmaps/"+owner.Slug+".md"), clean)
	default:
		return false
	}
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	sort.Strings(out)
	return out
}

// IsTransferID reports whether value names a transfer operation.
func IsTransferID(value string) bool { return specTransferIDRE.MatchString(value) }

// IsRevision reports a full Git object id, in either hash.
func IsRevision(value string) bool {
	if len(value) != 40 && len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}
