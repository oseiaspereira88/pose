package pose

import (
	reviewcap "github.com/harne8/pose-mcp/internal/review"

	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"time"
)

const ReviewSchemaVersion = 1
const ReviewPolicySchemaVersion = 2

// Qualified references are an opt-in incompatible adoption, never stamped by update.
const QualifiedArtifactPolicySchemaVersion = 3

// Spec authority transfer is another explicit opt-in contract. Schema 4 is
// refused by older engines so they cannot silently operate on transfer state.
const SpecAuthorityTransferPolicySchemaVersion = 4

// CloseoutReviewPolicySchemaVersion carries milestone_review_required and
// roadmap_review_required (spec pose-closeout-review-policy-by-cost-benefit).
// Older engines refuse it, so none of them reads an adopted exemption as the
// legacy rule. It decouples the schema number from qualified references and
// authority transfer: both stay optional under it.
const CloseoutReviewPolicySchemaVersion = 5

// ScopeRef is the canonical address of a reviewable POSE scope.
type ScopeRef struct {
	Kind      string `json:"kind"`
	Slug      string `json:"slug,omitempty"`
	Roadmap   string `json:"roadmap,omitempty"`
	Milestone string `json:"milestone,omitempty"`
}

func (r ScopeRef) String() string {
	if r.Kind == "milestone" {
		return "milestone:" + r.Roadmap + "/" + r.Milestone
	}
	return r.Kind + ":" + r.Slug
}

func ParseScopeRef(value string) (ScopeRef, error) {
	parts := strings.SplitN(strings.TrimSpace(value), ":", 2)
	if len(parts) != 2 {
		return ScopeRef{}, fmt.Errorf("pose: invalid scope ref %q", value)
	}
	if !reviewScopeKindSupported(parts[0]) {
		return ScopeRef{}, fmt.Errorf("pose: unsupported scope kind %q", parts[0])
	}
	switch parts[0] {
	case "spec", "roadmap":
		if err := ValidateSlug(parts[1]); err != nil {
			return ScopeRef{}, fmt.Errorf("pose: invalid %s scope: %w", parts[0], err)
		}
		return ScopeRef{Kind: parts[0], Slug: parts[1]}, nil
	case "milestone":
		pair := strings.Split(parts[1], "/")
		if len(pair) != 2 || ValidateSlug(pair[0]) != nil || ValidateSlug(pair[1]) != nil {
			return ScopeRef{}, fmt.Errorf("pose: invalid milestone scope %q", value)
		}
		return ScopeRef{Kind: "milestone", Roadmap: pair[0], Milestone: pair[1]}, nil
	default:
		return ScopeRef{}, fmt.Errorf("pose: unsupported scope kind %q", parts[0])
	}
}

type ReviewCriterionProfile struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	// Kind is `mechanical` or `judgment`, and says who may answer this
	// criterion. A mechanical one is answered by a registered producer: it
	// names evidence classes, a check emits them, and citing a sealed result
	// of that class is a complete answer. A judgment one is not — it asks
	// whether the change is safe, compatible, operable or in scope, and no
	// check emits that. Absent, it is derived rather than defaulted; see
	// ReviewCriterionKind.
	Kind            string   `json:"kind,omitempty"`
	Rules           []string `json:"rules,omitempty"`
	EvidenceClasses []string `json:"evidence_classes,omitempty"`
	Required        *bool    `json:"required,omitempty"`
	// RequiresStructuralMapping says this criterion answers for the material
	// structural facts observed on the sealed subject: passing it then has to
	// map each of them to a decision basis, or dispose of it explicitly. The
	// profile declares which criterion carries that obligation, so the engine
	// never has to know a criterion id by name.
	RequiresStructuralMapping bool `json:"requires_structural_mapping,omitempty"`
}

// ReviewCriterionKindMechanical and ReviewCriterionKindJudgment are the closed
// set. There is deliberately no third value: a criterion nobody can answer is
// not a weaker criterion, it is an unstated one.
const (
	ReviewCriterionKindMechanical = "mechanical"
	ReviewCriterionKindJudgment   = "judgment"
)

// DeriveReviewCriterionKind answers what a criterion is when it does not say.
//
// The rule is the one the engine can defend: a criterion that names evidence
// classes has a registered producer and can be answered by citing what that
// producer emitted; a criterion that names none has no producer at all, so
// nothing mechanical can satisfy it. Deriving rather than defaulting matters
// because the distributed profiles predate the field — `spec-closeout` has five
// criteria with no class, `roadmap-outcome` has six, and every one of them was
// being answered by whatever sealed result happened to be first in the bundle.
func DeriveReviewCriterionKind(evidenceClasses []string) string {
	if len(evidenceClasses) > 0 {
		return ReviewCriterionKindMechanical
	}
	return ReviewCriterionKindJudgment
}

type ReviewProfileSelectors struct {
	Languages     []string `json:"languages,omitempty"`
	Domains       []string `json:"domains,omitempty"`
	ComponentIDs  []string `json:"component_ids,omitempty"`
	DeliveryKinds []string `json:"delivery_kinds,omitempty"`
	Criticalities []string `json:"criticalities,omitempty"`
	// StructuralKinds selects on what the subject was observed to do, not on
	// what the scope declared. It composes conjunctively with the selectors
	// above, exactly like DeliveryKinds: a profile naming both matches only a
	// scope that satisfies both. It is what lets an undeclared scope still be
	// material — a dependency the author did not mention is a fact — without
	// making a Markdown extension proof of low risk.
	//
	// The vocabulary is closed to the kinds a detector can emit as material.
	// A profile selecting a kind nothing can observe would plan a gate only a
	// fabricated disposition could pass, which is the failure the evidence-class
	// vocabulary already refuses one level up.
	StructuralKinds []string `json:"structural_kinds,omitempty"`
}

type ReviewProfileTool struct {
	ID              string   `json:"id"`
	Requiredness    string   `json:"requiredness,omitempty"`
	EvidenceClasses []string `json:"evidence_classes,omitempty"`
	Criteria        []string `json:"criteria,omitempty"`
	Preconditions   []string `json:"preconditions,omitempty"`
}

type ReviewProfile struct {
	SchemaVersion int                      `json:"schema_version"`
	ID            string                   `json:"id"`
	Version       int                      `json:"version"`
	Scope         string                   `json:"scope"`
	Criteria      []ReviewCriterionProfile `json:"criteria"`
	Selectors     ReviewProfileSelectors   `json:"selectors,omitempty"`
	Tools         []ReviewProfileTool      `json:"tools,omitempty"`
	Independence  string                   `json:"independence,omitempty"`
}

func (p ReviewProfile) Ref() string { return fmt.Sprintf("%s@%d", p.ID, p.Version) }

type ReviewPolicy struct {
	QualifiedArtifactRefsVersion int `json:"qualified_artifact_refs_version,omitempty"`
	SpecAuthorityTransferVersion int `json:"spec_authority_transfer_version,omitempty"`
	// ContractNodesVersion adopts the R/A/D amendment gate (spec
	// pose-abm-contract-nodes); 0 keeps the requirement-only gate.
	ContractNodesVersion int `json:"contract_nodes_version,omitempty"`
	// AtomicStartVersion adopts `pose start --apply` (spec
	// pose-abm-atomic-start); preview needs no adoption.
	AtomicStartVersion int `json:"atomic_start_version,omitempty"`
	// AtomicStartAdoptedAt (YYYY-MM-DD) limits the capability to specs
	// created on or after it; older in-progress specs are reported without a
	// reconciliation (spec pose-atomic-start-adoption-cutoff).
	AtomicStartAdoptedAt string `json:"atomic_start_adopted_at,omitempty"`
	// AgencyReadinessVersion adopts governed effects: unsatisfied action
	// requests refuse the transitions they restrict (spec
	// pose-governed-effect-enforcement); 0 keeps the legacy behaviour.
	AgencyReadinessVersion int `json:"agency_readiness_version,omitempty"`
	// CausalityCloseoutVersion stamps the causality-closeout contract on new
	// bundles (spec pose-abm-causality-attestation).
	CausalityCloseoutVersion int `json:"causality_closeout_version,omitempty"`
	// CausalityCloseoutAdoptedAt (YYYY-MM-DD) limits the contract to scopes
	// with a spec created on or after it (spec
	// pose-causality-closeout-adoption-cutoff).
	CausalityCloseoutAdoptedAt string `json:"causality_closeout_adopted_at,omitempty"`
	// OverlayAdoptedAt dates an overlay adopted after work was under way: a
	// dated overlay selects only scopes with a spec created on or after its
	// date. An overlay without a date applies to every scope, as before.
	OverlayAdoptedAt              map[string]string `json:"overlay_adopted_at,omitempty"`
	SchemaVersion                 int               `json:"schema_version"`
	Enabled                       bool              `json:"enabled"`
	AdoptedAt                     string            `json:"adopted_at,omitempty"`
	Profiles                      map[string]string `json:"profiles"`
	AllowApprovedWithReservations bool              `json:"allow_approved_with_reservations,omitempty"`
	AcceptedRiskSeverities        []string          `json:"accepted_risk_severities,omitempty"`
	ReviewerIndependence          map[string]string `json:"reviewer_independence,omitempty"`
	// ReviewerFloor is the weakest independence a delegated agent review of
	// each scope kind approves at: vendor, model or session (spec
	// pose-reviewer-independence-levels R1). Absent, delegated review keeps
	// requiring another vendor or model.
	ReviewerFloor map[string]string `json:"reviewer_floor,omitempty"`
	// Convergence is the rule a reviewer is briefed with (spec
	// pose-review-convergence-is-policy); absent, briefs say nothing of it.
	Convergence                      *ReviewConvergence `json:"convergence,omitempty"`
	ContinuousCloseout               bool               `json:"continuous_closeout,omitempty"`
	AllowInScopeRemediationSpec      bool               `json:"allow_in_scope_remediation_spec,omitempty"`
	RequireReviewForLegacyDoneScopes bool               `json:"require_review_for_legacy_done_scopes,omitempty"`
	ComponentAware                   bool               `json:"component_aware,omitempty"`
	ComponentAwareAdoptedAt          string             `json:"component_aware_adopted_at,omitempty"`
	EvidenceVocabularyReconciledAt   string             `json:"evidence_vocabulary_reconciled_at,omitempty"`
	ContractAdoptions                map[string]string  `json:"contract_adoptions,omitempty"`
	UnmappedComponentBehavior        string             `json:"unmapped_component_behavior,omitempty"`
	OverlayProfiles                  []string           `json:"overlay_profiles,omitempty"`
	ReviewBundles                    bool               `json:"review_bundles,omitempty"`
	ReviewBundlesAdoptedAt           string             `json:"review_bundles_adopted_at,omitempty"`
	// ExplicitJudgmentAdoptedAt and StructuralCausalityAdoptedAt are the legacy
	// keys the registry names for the two 6.0.0 contracts. They were declared
	// in policies and named by the registry long before the typed policy read
	// them, so a configured cutoff produced no effect (spec
	// pose-legacy-contract-cutoffs). `contract_adoptions` still wins.
	ExplicitJudgmentAdoptedAt    string   `json:"explicit_judgment_adopted_at,omitempty"`
	StructuralCausalityAdoptedAt string   `json:"structural_causality_adopted_at,omitempty"`
	AllowCriterionReuse          bool     `json:"allow_criterion_reuse,omitempty"`
	RequireSignedAttestations    bool     `json:"require_signed_attestations,omitempty"`
	TrustedAttestationIssuers    []string `json:"trusted_attestation_issuers,omitempty"`
	DelegatedReview              bool     `json:"delegated_review,omitempty"`
	DelegatedReviewAdoptedAt     string   `json:"delegated_review_adopted_at,omitempty"`
	// Missing in an old policy is not a new refusal of delegation.
	DelegatedReviewConfigured bool   `json:"-"`
	DelegatedReviewDisabledAt string `json:"delegated_review_disabled_at,omitempty"`
	// IdentityAssurance is per scope kind and holds `declared` or `verified`.
	//
	// It is a second axis, not a stronger value of the first. Independence says
	// what separation the review requires; assurance says whether the reviewer's
	// identity is taken from the string they wrote or from an authority an
	// authorized issuer signed. `different-actor` under `declared` is satisfied
	// by the prefix `agent:independent-`, which anyone can type — a real
	// property of the current engine, and one the enum alone reads as proof.
	//
	// Absent means `declared`, which is what every instance does today.
	IdentityAssurance map[string]string `json:"identity_assurance,omitempty"`
	// HumanAuthorityIssuers are the pins, in the same `<issuer>#sha256:<digest>`
	// form as TrustedAttestationIssuers, permitted to assert that a principal is
	// a person. Signing is not the same authority as vouching for who someone
	// is, so asserting a human role needs its own grant.
	HumanAuthorityIssuers []string `json:"human_authority_issuers,omitempty"`
	// AuthorityAudience is the identifier this repository answers to. A claim
	// issued for another project names that project and stops satisfying this
	// one, which is what makes replay across repositories fail. It lives in the
	// policy rather than being derived from a path, so it comes from the
	// protected baseline an administrator controls and not from whatever
	// directory the engine happens to be run in.
	AuthorityAudience string `json:"authority_audience,omitempty"`
	// AuthorityProject is the project id a claim must name as the project its
	// decision governs. AuthorityAudience names the verifier installation the
	// claim is addressed to, which several projects can share; only this binding
	// stops a claim issued for one of them from satisfying another (spec
	// pose-authority-claim-project-is-not-the-audience). Like the audience it is
	// read from the protected policy, never from the environment.
	AuthorityProject string `json:"authority_project,omitempty"`
	// MilestoneReviewRequired and RoadmapReviewRequired decide whether the close
	// of an aggregate scope owes its own independent review: never,
	// when-justified or always. Both are present exactly under schema 5; an
	// older schema keeps the legacy rule (ADR
	// closeout-review-policy-by-cost-and-benefit).
	MilestoneReviewRequired string `json:"milestone_review_required,omitempty"`
	RoadmapReviewRequired   string `json:"roadmap_review_required,omitempty"`
}

// ReviewIdentityAssurance resolves the assurance a scope kind requires,
// defaulting to `declared` for supported kinds. Unsupported kinds have no assurance.
func (p ReviewPolicy) ReviewIdentityAssurance(kind string) string {
	if !reviewScopeKindSupported(kind) {
		return ""
	}
	if value := p.IdentityAssurance[kind]; value == ReviewIdentityAssuranceVerified {
		return ReviewIdentityAssuranceVerified
	}
	return ReviewIdentityAssuranceDeclared
}

const (
	ReviewIdentityAssuranceDeclared = "declared"
	ReviewIdentityAssuranceVerified = "verified"
)

// ReviewPolicyKnownKeys lists the top-level keys the engine models, derived from
// the struct rather than restated, so the list cannot drift from what is read.
//
// The decoder deliberately ignores unknown keys: refusing the whole policy over
// one makes every future field break every older binary reading the same
// repository, which happened once with `contract_adoptions`. What that gave up
// was telling an operator that a key they wrote is not a key the engine knows —
// a misspelling now reads as a default. This is how that is recovered, as a
// finding rather than a refusal.
func ReviewPolicyKnownKeys() []string {
	return PolicyKnownKeys(ReviewPolicy{})
}

// PolicyKnownKeys lists the top-level json keys the given policy structs model,
// derived from the structs rather than restated so the list cannot drift from
// what is read.
//
// It takes more than one because a policy file may be read by more than one
// struct: `.pose/policy/capabilities.json` is decoded once for the staleness
// thresholds and again for the trigger thresholds, and neither half alone
// describes the file. Passing one of them would report the other's keys as
// unread, which is the opposite of the finding.
func PolicyKnownKeys(values ...any) []string {
	keys := []string{}
	seen := map[string]bool{}
	for _, value := range values {
		t := reflect.TypeOf(value)
		for i := 0; i < t.NumField(); i++ {
			tag := t.Field(i).Tag.Get("json")
			if tag == "" || tag == "-" {
				continue
			}
			name := strings.Split(tag, ",")[0]
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			keys = append(keys, name)
		}
	}
	sort.Strings(keys)
	return keys
}

// PolicyKeyIsAnnotation reports whether a key is one the convention marks as
// documentation rather than configuration. The shipped policies carry
// `_comment` to say what the file is for and why it ships disabled; reporting
// it as unread would make the finding noisy on every fresh install and teach
// operators to ignore it.
func PolicyKeyIsAnnotation(key string) bool {
	return strings.HasPrefix(key, "_")
}

type ReviewCriterion struct {
	ID          string `json:"id"`
	Disposition string `json:"disposition"`
	Evidence    string `json:"evidence,omitempty"`
	Rationale   string `json:"rationale,omitempty"`
	// Mappings answer the material structural facts a criterion carrying
	// RequiresStructuralMapping is responsible for. Absent on every attempt
	// recorded before the contract existed, which is why it is omitempty: an
	// older attempt marshals byte-identically and keeps its digest.
	Mappings []ReviewCriterionMapping `json:"mappings,omitempty"`
}

// ReviewCriterionMapping is one reviewer answer about one observed structural
// fact. Either it points at the decision basis that justifies the fact, or it
// says explicitly why it does not — and the three ways of not pointing are kept
// apart, because "we have no evidence yet", "this does not apply" and "we accept
// this risk" are three different statements that a single blank used to hide.
type ReviewCriterionMapping struct {
	// Delta is the structural fact's stable display id, as the plan published it.
	Delta string `json:"delta"`
	// Basis is a decision-basis ref: a requirement or constraint directly, or an
	// assumption/decision that reaches one. Required when Disposition is mapped.
	Basis string `json:"basis,omitempty"`
	// Disposition is mapped, missing-evidence, not-applicable or accepted-risk.
	Disposition string `json:"disposition,omitempty"`
	Rationale   string `json:"rationale,omitempty"`
	// Owner and ReviewBy bound an accepted risk under the causality-closeout
	// contract; absent everywhere else, so older attempts keep their digest.
	Owner    string `json:"owner,omitempty"`
	ReviewBy string `json:"review_by,omitempty"`
}

// The closed set of mapping dispositions.
const (
	ReviewMappingMapped          = "mapped"
	ReviewMappingMissingEvidence = "missing-evidence"
	ReviewMappingNotApplicable   = "not-applicable"
	ReviewMappingAcceptedRisk    = "accepted-risk"
)

type ReviewFinding struct {
	ID          string `json:"id"`
	Severity    string `json:"severity"`
	Evidence    string `json:"evidence,omitempty"`
	Action      string `json:"action,omitempty"`
	Disposition string `json:"disposition"`
	Owner       string `json:"owner,omitempty"`
	Rationale   string `json:"rationale,omitempty"`
	ReviewBy    string `json:"review_by,omitempty"`
	// Limit is the declared accepted limit a finding disposed within-limit
	// falls inside (spec pose-review-declared-threat-model R3).
	Limit string `json:"limit,omitempty"`
}

type ReviewToolDisposition struct {
	ID          string `json:"id"`
	Component   string `json:"component,omitempty"`
	Disposition string `json:"disposition"`
	Evidence    string `json:"evidence,omitempty"`
	Rationale   string `json:"rationale,omitempty"`
}

type ReviewAttempt struct {
	SchemaVersion int                     `json:"schema_version"`
	ReviewID      string                  `json:"review_id"`
	Scope         string                  `json:"scope"`
	ScopeDigest   string                  `json:"scope_digest"`
	PlanDigest    string                  `json:"plan_digest,omitempty"`
	Profile       string                  `json:"profile"`
	Reviewer      string                  `json:"reviewer"`
	Decision      string                  `json:"decision"`
	ReviewedAt    string                  `json:"reviewed_at"`
	Supersedes    string                  `json:"supersedes,omitempty"`
	EvidenceRefs  []string                `json:"evidence_refs,omitempty"`
	Criteria      []ReviewCriterion       `json:"criteria"`
	Tools         []ReviewToolDisposition `json:"tools,omitempty"`
	Findings      []ReviewFinding         `json:"findings"`
	Path          string                  `json:"path,omitempty"`
}

type ReviewEvaluation struct {
	Required      bool           `json:"required"`
	Scope         string         `json:"scope"`
	ScopeDigest   string         `json:"scope_digest"`
	PlanDigest    string         `json:"plan_digest,omitempty"`
	Profile       string         `json:"profile,omitempty"`
	Current       *ReviewAttempt `json:"current,omitempty"`
	Fresh         bool           `json:"fresh"`
	Approved      bool           `json:"approved"`
	Blockers      []string       `json:"blockers"`
	Warnings      []string       `json:"warnings,omitempty"`
	PolicyEnabled bool           `json:"policy_enabled"`
	BundleID      string         `json:"bundle_id,omitempty"`
	BundleDigest  string         `json:"bundle_digest,omitempty"`
	AttestationID string         `json:"attestation_id,omitempty"`
	BundleState   string         `json:"bundle_state,omitempty"`
	// ApprovalOrigin names where an approval not attested on the scope itself
	// came from: an inherited member, a roadmap declaration, or
	// not-required:<key>=<value> under an adopted closeout review policy.
	ApprovalOrigin string `json:"approval_origin,omitempty"`
	// CloseoutReview is the closeout-review@1 decision for an aggregate scope
	// under an adopted policy (spec pose-closeout-review-policy-by-cost-benefit).
	CloseoutReview *CloseoutReviewDecision `json:"closeout_review,omitempty"`
	// Assurance discloses what the current review record proves about its
	// reviewer (spec pose-review-assurance-disclosure).
	Assurance *ReviewAssurance `json:"assurance,omitempty"`
	// ReadView describes the observed closure used for this review decision.
	// It is an observation, never a reusable write authorization.
	ReadView *ReadViewMetadata `json:"read_view,omitempty"`
	// The records the evaluation settled on, kept so the assurance is
	// described without reading every attestation again.
	settledBundle      *ReviewBundle
	settledAttestation *ReviewAttestation
}

type CloseoutState struct {
	VerificationBasis   string                            `json:"verification_basis,omitempty"`
	Limitations         []string                          `json:"limitations,omitempty"`
	ReadView            *ReadViewMetadata                 `json:"read_view,omitempty"`
	SchemaVersion       int                               `json:"schema_version"`
	Scope               string                            `json:"scope"`
	ScopeDigest         string                            `json:"scope_digest"`
	Review              ReviewEvaluation                  `json:"review"`
	FederatedAcceptance *FederatedRoadmapAcceptanceReport `json:"federated_acceptance,omitempty"`
	Children            []CloseoutState                   `json:"children,omitempty"`
	LifecycleDone       bool                              `json:"lifecycle_done"`
	Terminal            bool                              `json:"terminal"`
	NextAction          string                            `json:"next_action"`
	Blockers            []string                          `json:"blockers"`
	// Diagnostics type the blockers (spec pose-typed-producer-diagnostics).
	// Blockers this function builds are rendered from them; review and
	// federated blockers that arrive as text are carried as opaque items.
	Diagnostics []Diagnostic `json:"diagnostics,omitempty"`
	// NextStep is NextAction as a code and refs, for a consumer that must not
	// parse the sentence.
	NextStep *Diagnostic `json:"next_step,omitempty"`
	// CloseoutReceipt is the receipt an explicit close published under an
	// adopted closeout review policy; CloseRequired says the scope is
	// eligible but still owes that close (spec
	// pose-closeout-review-policy-by-cost-benefit R4).
	CloseoutReceipt *CloseoutReceipt `json:"closeout_receipt,omitempty"`
	CloseRequired   bool             `json:"close_required,omitempty"`
}

func withGovernanceReviewReadView[T any](s Store, producer string, run func(Store) (T, error), attach func(*T, *ReadViewMetadata, governanceReadViewAudit)) (T, error) {
	if governanceReviewReadViewFromFiles(s.fsys()) != nil {
		// A closeout call may invoke ReviewCheck and child closeouts. They all
		// participate in the caller's active view; only its owner finalizes it.
		return run(s)
	}
	return withGovernanceReviewReadViewAttempt(s, producer, 0, run, attach)
}

func withGovernanceReviewReadViewAttempt[T any](s Store, producer string, attempt int, run func(Store) (T, error), attach func(*T, *ReadViewMetadata, governanceReadViewAudit)) (T, error) {
	if err := CheckInstanceLayoutVersion(s.Root); err != nil {
		var zero T
		return zero, err
	}
	base, view := s.beginGovernanceReadView()
	store := base.withGovernanceReadView(view, producer).PinIndexes()
	_, _ = captureGovernanceSourceRevision(store.fsys(), store.Root, producer)
	result, operationErr := run(store)
	audit := view.audit()
	if attempt == 0 && governanceReviewAuditChanged(audit) {
		// Discard the complete mixed attempt. Re-run once from a new view;
		// the second attempt's changed or unknown closure remains visible.
		return withGovernanceReviewReadViewAttempt(base.withoutGovernanceReadView(), producer, 1, run, attach)
	}
	metadata := governanceReviewReadViewMetadata(store, view, audit)
	attach(&result, &metadata, audit)
	return result, operationErr
}

func governanceReviewAuditChanged(audit governanceReadViewAudit) bool {
	if len(audit.ChangedPaths) > 0 {
		return true
	}
	for _, changed := range audit.ChangedProducers {
		if changed {
			return true
		}
	}
	return false
}

func governanceReviewReadViewFromFiles(files Files) *governanceReadView {
	for depth := 0; depth < maxGovernanceFilesWrappers; depth++ {
		files = FilesOrNative(files)
		if provider, ok := files.(interface{ GovernanceReadView() *governanceReadView }); ok {
			if view := provider.GovernanceReadView(); view != nil {
				view.mu.Lock()
				active := !view.closed
				view.mu.Unlock()
				if active {
					return view
				}
				// A Store escaped its read-only callback. Its finalized bytes cannot
				// serve as this operation's current input; let the caller unwrap it
				// and start a fresh operation over the original Files binding.
				return nil
			}
		}
		underlying, ok := files.(interface{ UnderlyingFiles() Files })
		if !ok {
			return nil
		}
		files = underlying.UnderlyingFiles()
	}
	return nil
}

func governanceReviewReadViewMetadata(store Store, view *governanceReadView, audit governanceReadViewAudit) ReadViewMetadata {
	project := store.FederatedProjectID
	if project == "" {
		project = DefaultProjectIDIn(store.fsys(), store.Root)
	}
	revision, indexGeneration := "unknown", "legacy"
	if view.operation != nil {
		for _, root := range view.operation.roots {
			if root.view == view {
				if root.revision != "" {
					revision = root.revision
				}
				indexGeneration = root.indexGeneration
				break
			}
		}
	}
	if store.indexPin != nil {
		switch store.indexPin.Status {
		case IndexGenerationCurrent:
			indexGeneration = store.indexPin.Descriptor.GenerationID
		case IndexGenerationUnavailable:
			indexGeneration = "unknown"
		}
	}
	metadata, _ := view.metadata(project, revision, indexGeneration, audit)
	return metadata
}

func applyReviewReadView(eval *ReviewEvaluation, metadata *ReadViewMetadata, audit governanceReadViewAudit) {
	if metadata == nil {
		return
	}
	copy := *metadata
	copy.Scope = eval.Scope
	eval.ReadView = &copy
	if copy.Freshness == ReadViewFreshnessCurrent {
		return
	}
	if retainedHistoricalReviewApproval(eval) && !governanceReviewAuditChanged(audit) {
		// A completed scope keeps the approval it closed with. The attached
		// operation view still says unknown, so this historical retention is
		// not a claim that current inputs were captured or a new write is allowed.
		// A final audit that observes a change means this retained result was
		// computed from inputs that did not remain stable through validation.
		return
	}
	eval.Fresh = false
	if eval.Required {
		eval.Approved = false
		eval.Blockers = appendUnique(eval.Blockers, "governance read view is unknown; review inputs were not proven stable")
	} else {
		eval.Warnings = appendUnique(eval.Warnings, "governance read view is unknown; this observation does not establish current review state")
	}
}

func retainedHistoricalReviewApproval(eval *ReviewEvaluation) bool {
	if eval == nil || !eval.Approved || !eval.Fresh {
		return false
	}
	if eval.BundleID != "" && eval.BundleState == "closed" {
		return true
	}
	for _, warning := range eval.Warnings {
		if warning == retainedCompletedReviewWarning || strings.HasPrefix(warning, "completed scope retains its approved ") {
			return true
		}
	}
	return false
}

func applyCloseoutReadView(state *CloseoutState, metadata *ReadViewMetadata, scope string, audit governanceReadViewAudit) {
	if metadata == nil {
		return
	}
	for i := range state.Children {
		applyCloseoutReadView(&state.Children[i], metadata, state.Children[i].Scope, audit)
	}
	copy := *metadata
	copy.Scope = scope
	state.ReadView = &copy
	applyReviewReadView(&state.Review, metadata, audit)
	if copy.Freshness == ReadViewFreshnessCurrent {
		return
	}
	message := "governance read view is unknown; closeout inputs were not proven stable"
	state.Limitations = appendUnique(state.Limitations, message)
	for _, limitation := range copy.Limitations {
		state.Limitations = appendUnique(state.Limitations, limitation)
	}
	state.Diagnostics = dedupeDiagnostics(append(state.Diagnostics, NewDiagnostic("governance-read-view-unknown", message, scope)))
	if state.LifecycleDone && state.Terminal && !governanceReviewAuditChanged(audit) &&
		(!state.Review.Required || retainedHistoricalReviewApproval(&state.Review)) {
		// Keep a previously terminal historical result readable when this
		// operation cannot prove a current generation. Its explicit unknown
		// view and limitations are not authority for another transition; the
		// CLI's done branch is read-only. A final audit that observed an input
		// change makes the evaluation incoherent and must block this result.
		return
	}
	state.Blockers = appendUnique(state.Blockers, message)
	state.Review.Fresh = false
	state.Review.Approved = false
	if state.Review.Required {
		state.Review.Blockers = appendUnique(state.Review.Blockers, "governance read view is unknown; review inputs were not proven stable")
	}
	state.Terminal = false
	state.NextAction = "verify current governance inputs before closeout for " + scope
	state.Blockers = uniqueSorted(state.Blockers)
	state.Review.Blockers = uniqueSorted(state.Review.Blockers)
	nextStep := NewDiagnostic("verify-governance-read-view", state.NextAction, scope)
	state.NextStep = &nextStep
}

var reviewLineRE = regexp.MustCompile(`^-\s+([A-Za-z0-9._-]+)\s+\[([^]]+)\](?:\s+(.*))?$`)

func loadReviewPolicy(projectRoot string, sourceFS Files) (ReviewPolicy, []byte, error) {
	path := InstancePath(projectRoot, "policy/review.json")
	raw, err := sourceFS.ReadFile(path)
	if os.IsNotExist(err) {
		return ReviewPolicy{}, nil, nil
	}
	if err != nil {
		return ReviewPolicy{}, nil, fmt.Errorf("pose: reading review policy: %w", err)
	}
	// Keep the observed read above for every consumer. Only the pure parse
	// is shared, within this operation, project and producer. Each caller
	// owns its maps, slices and convergence settings, even on the first hit.
	if view, carrier := governanceReadViewFromFiles(sourceFS); view != nil && view.operation != nil && carrier != nil {
		key := fmt.Sprintf("review-policy\x00%s\x00%x", path, sha256.Sum256(raw))
		policy, _, err := memoizedLedgerRead(sourceFS, key, func() (ReviewPolicy, error) {
			return parseReviewPolicy(raw)
		})
		if err != nil {
			return ReviewPolicy{}, nil, err
		}
		return deepCopyValue(policy), raw, nil
	}
	policy, err := parseReviewPolicy(raw)
	if err != nil {
		return ReviewPolicy{}, nil, err
	}
	return policy, raw, nil
}

// parseReviewPolicy validates policy bytes whatever their source. The
// protected-baseline comparison reads the governing policy from a revision
// instead of the working tree, and it has to pass through exactly these gates:
// a baseline admitted on weaker terms than the tree would be a second contract.
func parseReviewPolicy(raw []byte) (ReviewPolicy, error) {
	var p ReviewPolicy
	if err := json.Unmarshal(raw, &p); err != nil {
		return ReviewPolicy{}, fmt.Errorf("pose: invalid review policy: %w", err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return ReviewPolicy{}, err
	}
	if value, found := fields["delegated_review"]; found {
		if string(value) == "null" {
			return ReviewPolicy{}, fmt.Errorf("pose: delegated_review must be a boolean")
		}
		p.DelegatedReviewConfigured = true
	}
	if err := ValidateDelegationAdoptionDate(p.DelegatedReviewAdoptedAt); err != nil {
		return ReviewPolicy{}, err
	}
	if err := ValidateDelegationAdoptionDate(p.DelegatedReviewDisabledAt); err != nil {
		return ReviewPolicy{}, err
	}
	if err := validateCloseoutReviewPolicyKeys(raw, fields, p.SchemaVersion); err != nil {
		return ReviewPolicy{}, err
	}
	qualifiedRefsRequired := p.SchemaVersion == QualifiedArtifactPolicySchemaVersion || p.SchemaVersion == SpecAuthorityTransferPolicySchemaVersion
	if p.SchemaVersion == CloseoutReviewPolicySchemaVersion {
		// Schema 5 recognizes the closeout pair without adopting references or
		// transfer: each stays at 0, or 1 as the earlier schemas define it.
		if p.QualifiedArtifactRefsVersion != 0 && p.QualifiedArtifactRefsVersion != 1 {
			return ReviewPolicy{}, fmt.Errorf("pose: unsupported qualified_artifact_refs_version %d", p.QualifiedArtifactRefsVersion)
		}
	} else if (qualifiedRefsRequired && p.QualifiedArtifactRefsVersion != 1) || (!qualifiedRefsRequired && p.QualifiedArtifactRefsVersion != 0) {
		return ReviewPolicy{}, fmt.Errorf("pose: qualified artifact references require review policy schema 3 and qualified_artifact_refs_version 1")
	}
	if p.CausalityCloseoutVersion != 0 && p.CausalityCloseoutVersion != CausalityCloseoutPolicyVersion {
		return ReviewPolicy{}, fmt.Errorf("pose: unsupported causality_closeout_version %d (engine supports %d)", p.CausalityCloseoutVersion, CausalityCloseoutPolicyVersion)
	}
	if p.AgencyReadinessVersion != 0 && p.AgencyReadinessVersion != AgencyReadinessPolicyVersion {
		return ReviewPolicy{}, fmt.Errorf("pose: unsupported agency_readiness_version %d (engine supports %d)", p.AgencyReadinessVersion, AgencyReadinessPolicyVersion)
	}
	if p.AtomicStartVersion != 0 && p.AtomicStartVersion != AtomicStartPolicyVersion {
		return ReviewPolicy{}, fmt.Errorf("pose: unsupported atomic_start_version %d (engine supports %d)", p.AtomicStartVersion, AtomicStartPolicyVersion)
	}
	if p.CausalityCloseoutAdoptedAt != "" {
		if _, err := time.Parse("2006-01-02", p.CausalityCloseoutAdoptedAt); err != nil {
			return ReviewPolicy{}, fmt.Errorf("pose: causality_closeout_adopted_at must be YYYY-MM-DD, got %q", p.CausalityCloseoutAdoptedAt)
		}
	}
	for ref, date := range p.OverlayAdoptedAt {
		listed := false
		for _, overlay := range p.OverlayProfiles {
			listed = listed || overlay == ref
		}
		if !listed {
			return ReviewPolicy{}, fmt.Errorf("pose: overlay_adopted_at dates %q, which overlay_profiles does not list", ref)
		}
		if _, err := time.Parse("2006-01-02", date); err != nil {
			return ReviewPolicy{}, fmt.Errorf("pose: overlay_adopted_at[%q] must be YYYY-MM-DD, got %q", ref, date)
		}
	}
	if p.AtomicStartAdoptedAt != "" {
		if _, err := time.Parse("2006-01-02", p.AtomicStartAdoptedAt); err != nil {
			return ReviewPolicy{}, fmt.Errorf("pose: atomic_start_adopted_at must be YYYY-MM-DD, got %q", p.AtomicStartAdoptedAt)
		}
	}
	if p.ContractNodesVersion != 0 && p.ContractNodesVersion != ContractNodesPolicyVersion {
		return ReviewPolicy{}, fmt.Errorf("pose: unsupported contract_nodes_version %d (engine supports %d)", p.ContractNodesVersion, ContractNodesPolicyVersion)
	}
	if p.SchemaVersion == CloseoutReviewPolicySchemaVersion {
		if p.SpecAuthorityTransferVersion != 0 && p.SpecAuthorityTransferVersion != 1 {
			return ReviewPolicy{}, fmt.Errorf("pose: unsupported spec_authority_transfer_version %d", p.SpecAuthorityTransferVersion)
		}
		if p.SpecAuthorityTransferVersion == 1 && p.QualifiedArtifactRefsVersion != 1 {
			return ReviewPolicy{}, fmt.Errorf("pose: spec authority transfer requires qualified_artifact_refs_version 1")
		}
	} else if (p.SchemaVersion == SpecAuthorityTransferPolicySchemaVersion && p.SpecAuthorityTransferVersion != 1) || (p.SchemaVersion != SpecAuthorityTransferPolicySchemaVersion && p.SpecAuthorityTransferVersion != 0) {
		return ReviewPolicy{}, fmt.Errorf("pose: spec authority transfer requires review policy schema 4 and spec_authority_transfer_version 1")
	}
	if p.SchemaVersion >= ReviewPolicySchemaVersion {
		decoder := json.NewDecoder(bytes.NewReader(raw))
		// Deliberately permissive: a field this engine does not know is a field a
		// newer one added, and refusing the whole policy over it makes every
		// future addition break every older binary reading the same repository.
		// That already happened once, with contract_adoptions.
		// decoder.DisallowUnknownFields() intentionally omitted.
		if err := decoder.Decode(&p); err != nil {
			return ReviewPolicy{}, fmt.Errorf("pose: invalid schema-v2 review policy: %w", err)
		}
	}
	if p.SchemaVersion != ReviewSchemaVersion && p.SchemaVersion != ReviewPolicySchemaVersion && p.SchemaVersion != QualifiedArtifactPolicySchemaVersion && p.SchemaVersion != SpecAuthorityTransferPolicySchemaVersion && p.SchemaVersion != CloseoutReviewPolicySchemaVersion {
		return ReviewPolicy{}, fmt.Errorf("pose: unsupported review policy schema %d", p.SchemaVersion)
	}
	if err := validateReviewPolicyScopes("identity_assurance", p.IdentityAssurance); err != nil {
		return ReviewPolicy{}, err
	}
	if err := validateReviewPolicyScopes("reviewer_independence", p.ReviewerIndependence); err != nil {
		return ReviewPolicy{}, err
	}
	if p.SchemaVersion >= ReviewPolicySchemaVersion {
		if p.UnmappedComponentBehavior == "" {
			p.UnmappedComponentBehavior = "warning"
		}
		if p.UnmappedComponentBehavior != "warning" && p.UnmappedComponentBehavior != "blocker" {
			return ReviewPolicy{}, fmt.Errorf("pose: invalid unmapped component behavior %q", p.UnmappedComponentBehavior)
		}
		// Read through the registry, not the legacy field: a policy that
		// records these dates in `contract_adoptions` is valid, and requiring
		// the old key as well would make the map-first contract true for one
		// contract and false for the other two.
		if p.ComponentAware {
			if _, err := time.Parse(time.DateOnly, p.ContractAdoptedAt("component-aware")); err != nil {
				return ReviewPolicy{}, fmt.Errorf("pose: component-aware adoption date must be YYYY-MM-DD when component-aware review is enabled")
			}
		}
		if p.ReviewBundles {
			if _, err := time.Parse(time.DateOnly, p.ContractAdoptedAt("review-bundles")); err != nil {
				return ReviewPolicy{}, fmt.Errorf("pose: review-bundles adoption date must be YYYY-MM-DD when review bundles are enabled")
			}
		}
		// Every registered contract's date, wherever it is declared, is a date
		// or empty. An unparsable value would otherwise read as "no cutoff",
		// and reviewPredatesAdoption would exempt nothing without anyone being
		// told why.
		for _, contract := range reviewContracts {
			if date := p.ContractAdoptedAt(contract.ID); date != "" {
				if _, err := time.Parse(time.DateOnly, date); err != nil {
					key := contract.LegacyField
					if _, inMap := p.ContractAdoptions[contract.ID]; inMap || key == "" {
						key = "contract_adoptions." + contract.ID
					}
					return ReviewPolicy{}, fmt.Errorf("pose: %s must be YYYY-MM-DD, got %q", key, date)
				}
			}
		}
		for _, issuer := range p.TrustedAttestationIssuers {
			if strings.TrimSpace(issuer) == "" || strings.ContainsAny(issuer, "\r\n") {
				return ReviewPolicy{}, fmt.Errorf("pose: invalid trusted attestation issuer")
			}
		}
		verified := p.DelegatedReview
		for scope, assurance := range p.IdentityAssurance {
			switch assurance {
			case ReviewIdentityAssuranceDeclared:
			case ReviewIdentityAssuranceVerified:
				verified = true
			default:
				return ReviewPolicy{}, fmt.Errorf("pose: invalid identity assurance %q for %s", assurance, scope)
			}
		}
		if verified {
			if strings.TrimSpace(p.AuthorityAudience) == "" || strings.ContainsAny(p.AuthorityAudience, "\r\n") {
				return ReviewPolicy{}, fmt.Errorf("pose: verified identity assurance requires a non-empty authority_audience")
			}
			if !validGovernanceProjectID(p.AuthorityProject) {
				return ReviewPolicy{}, fmt.Errorf("pose: verified identity assurance requires authority_project, the project id claims must name (got %q)", p.AuthorityProject)
			}
			if len(p.TrustedAttestationIssuers) == 0 {
				return ReviewPolicy{}, fmt.Errorf("pose: verified identity assurance requires at least one trusted attestation issuer")
			}
		}
		for _, issuer := range p.HumanAuthorityIssuers {
			if !validHumanAuthorityIssuerPin(issuer) {
				return ReviewPolicy{}, fmt.Errorf("pose: invalid human authority issuer pin; expected <issuer>#sha256:<64 hex digits>")
			}
		}
	}
	for scope, independence := range p.ReviewerIndependence {
		if !validReviewIndependence(independence) {
			return ReviewPolicy{}, fmt.Errorf("pose: invalid reviewer independence %q for %s", independence, scope)
		}
	}
	if err := validateReviewPolicyScopes("reviewer_floor", p.ReviewerFloor); err != nil {
		return ReviewPolicy{}, err
	}
	for scope, level := range p.ReviewerFloor {
		if !ValidReviewerLevel(level) {
			return ReviewPolicy{}, fmt.Errorf("pose: invalid reviewer floor %q for %s (use vendor, model or session)", level, scope)
		}
	}
	// A floor is what a delegated review approves at: declared without
	// delegated review, no dispatch would apply it, so it is refused rather
	// than reported as a constraint the runtime does not enforce (batch
	// round 27, N403).
	if len(p.ReviewerFloor) > 0 && !p.DelegatedReview {
		return ReviewPolicy{}, fmt.Errorf("pose: reviewer_floor needs delegated_review: true; a floor applies only to a delegated review")
	}
	return p, nil
}

func validHumanAuthorityIssuerPin(pin string) bool {
	issuer, digest, found := strings.Cut(pin, "#sha256:")
	if !found || strings.TrimSpace(issuer) == "" || strings.TrimSpace(issuer) != issuer || strings.ContainsAny(issuer, "\r\n#") || len(digest) != 64 {
		return false
	}
	_, err := hex.DecodeString(digest)
	return err == nil
}

// ReviewSettings reads policy, profiles and reviewer configuration in the operation's file view.
type ReviewSettings struct {
	Root string
	FS   Files
}

// ReviewSettingsFor selects only the project and its file view.
func ReviewSettingsFor(s Store) ReviewSettings { return ReviewSettings{Root: s.Root, FS: s.FS} }

// GetReviewPolicy exposes the validated provider-neutral policy to command
// frontends without allowing them to bypass its gates.
func (s ReviewSettings) GetReviewPolicy() (ReviewPolicy, error) {
	policy, _, err := loadReviewPolicy(s.Root, FilesOrNative(s.FS))
	return policy, err
}

func loadReviewProfile(projectRoot string, sourceFS Files, ref string) (ReviewProfile, []byte, error) {
	parts := strings.Split(ref, "@")
	if len(parts) != 2 || ValidateSlug(parts[0]) != nil {
		return ReviewProfile{}, nil, fmt.Errorf("pose: invalid review profile ref %q", ref)
	}
	path := filepath.Join(InstancePath(projectRoot, "review-profiles"), parts[0]+".json")
	raw, err := sourceFS.ReadFile(path)
	if err != nil {
		return ReviewProfile{}, nil, fmt.Errorf("pose: reading review profile %q: %w", ref, err)
	}
	profile, err := parseReviewProfile(projectRoot, sourceFS, ref, raw)
	if err != nil {
		return ReviewProfile{}, nil, err
	}
	return profile, raw, nil
}

// ReviewProfileMigrationIssue projects a profile onto schema v2 for diagnostics.
// It never rewrites the profile or changes the schema accepted by planning.
func (s ReviewSettings) ReviewProfileMigrationIssue(raw []byte) string {
	var fields map[string]json.RawMessage
	var profile ReviewProfile
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err.Error()
	}
	if err := json.Unmarshal(raw, &profile); err != nil {
		return err.Error()
	}
	fields["schema_version"] = json.RawMessage("2")
	projected, err := json.Marshal(fields)
	if err != nil {
		return err.Error()
	}
	if _, err := parseReviewProfile(s.Root, FilesOrNative(s.FS), profile.Ref(), projected); err != nil {
		return err.Error()
	}
	return ""
}

// parseReviewProfile validates profile bytes whatever their source. Rule and
// evidence-class refs are still checked against the current tree, because a
// baseline criterion whose rule no longer exists is a gap now, not then.
func parseReviewProfile(projectRoot string, sourceFS Files, ref string, raw []byte) (ReviewProfile, error) {
	var p ReviewProfile
	if err := json.Unmarshal(raw, &p); err != nil {
		return ReviewProfile{}, fmt.Errorf("pose: invalid review profile %q: %w", ref, err)
	}
	if p.SchemaVersion == ReviewPolicySchemaVersion {
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&p); err != nil {
			return ReviewProfile{}, fmt.Errorf("pose: invalid schema-v2 review profile %q: %w", ref, err)
		}
	}
	if (p.SchemaVersion != ReviewSchemaVersion && p.SchemaVersion != ReviewPolicySchemaVersion) || p.Ref() != ref || p.Scope == "" || len(p.Criteria) == 0 {
		return ReviewProfile{}, fmt.Errorf("pose: malformed review profile %q", ref)
	}
	seen := map[string]bool{}
	for _, c := range p.Criteria {
		if !slugPattern.MatchString(c.ID) || seen[c.ID] {
			return ReviewProfile{}, fmt.Errorf("pose: invalid or duplicate criterion %q in %s", c.ID, ref)
		}
		// Closed rule/evidence catalogs are a schema-v2 contract. Schema-v1
		// profiles keep their historical namespaces so repositories that never
		// opted into component-aware planning remain readable (spec R29).
		if p.SchemaVersion == ReviewPolicySchemaVersion {
			if err := validateReviewContractRefs(projectRoot, sourceFS, ref, c.Rules, c.EvidenceClasses); err != nil {
				return ReviewProfile{}, err
			}
		}
		switch c.Kind {
		case "", ReviewCriterionKindJudgment:
		case ReviewCriterionKindMechanical:
			// A profile may declare a criterion judgment even though a producer
			// exists — asking a reviewer to look at something a check also
			// covers is always allowed. The reverse is not: declaring
			// `mechanical` with no evidence class would re-open the hole the
			// derivation closes, because nothing could ever answer it and the
			// engine would accept any sealed result as if something had.
			if len(c.EvidenceClasses) == 0 {
				return ReviewProfile{}, fmt.Errorf("pose: criterion %q in %s is mechanical but names no evidence class, so no registered check can answer it; declare the classes a check emits, or leave it to judgment", c.ID, ref)
			}
		default:
			return ReviewProfile{}, fmt.Errorf("pose: invalid criterion kind %q in %s: expected %s or %s", c.Kind, ref, ReviewCriterionKindMechanical, ReviewCriterionKindJudgment)
		}
		seen[c.ID] = true
	}
	if p.SchemaVersion == ReviewSchemaVersion && (hasReviewSelectors(p.Selectors) || len(p.Tools) > 0 || p.Independence != "") {
		return ReviewProfile{}, fmt.Errorf("pose: schema-v1 review profile %q cannot declare selectors, tools or independence", ref)
	}
	if p.Independence != "" && !validReviewIndependence(p.Independence) {
		return ReviewProfile{}, fmt.Errorf("pose: invalid reviewer independence %q in %s", p.Independence, ref)
	}
	for _, kind := range p.Selectors.StructuralKinds {
		if !MaterialStructuralKinds[kind] {
			return ReviewProfile{}, fmt.Errorf("pose: structural kind %q in %s is not one a detector may observe as material (%s)", kind, ref, strings.Join(sortedMaterialStructuralKinds(), ", "))
		}
	}
	for _, selector := range append(append(append(append([]string{}, p.Selectors.Languages...), p.Selectors.Domains...), p.Selectors.DeliveryKinds...), p.Selectors.Criticalities...) {
		if !slugPattern.MatchString(selector) {
			return ReviewProfile{}, fmt.Errorf("pose: invalid review selector %q in %s", selector, ref)
		}
	}
	for _, component := range p.Selectors.ComponentIDs {
		if !slugPattern.MatchString(component) {
			if _, err := validateArtifactPathSyntax(component); err != nil {
				return ReviewProfile{}, fmt.Errorf("pose: invalid component selector %q in %s", component, ref)
			}
		}
	}
	for _, tool := range p.Tools {
		if !slugPattern.MatchString(tool.ID) || (tool.Requiredness != "" && tool.Requiredness != "recommended" && tool.Requiredness != "required") {
			return ReviewProfile{}, fmt.Errorf("pose: invalid review tool %q in %s", tool.ID, ref)
		}
		if err := validateReviewContractRefs(projectRoot, sourceFS, ref, nil, tool.EvidenceClasses); err != nil {
			return ReviewProfile{}, err
		}
		for _, precondition := range tool.Preconditions {
			if !reviewPreconditionCatalog[precondition] {
				return ReviewProfile{}, fmt.Errorf("pose: unknown review tool precondition %q in %s", precondition, ref)
			}
		}
	}
	return p, nil
}

func validateReviewContractRefs(projectRoot string, sourceFS Files, ref string, rules, evidenceClasses []string) error {
	for _, rule := range rules {
		if !slugPattern.MatchString(rule) {
			return fmt.Errorf("pose: invalid review rule %q in %s", rule, ref)
		}
		if err := ValidateArtifactPathIn(sourceFS, projectRoot, filepath.ToSlash(filepath.Join(".pose", "rules", rule+".md")), false); err != nil {
			return fmt.Errorf("pose: unsafe review rule %q in %s: %w", rule, ref, err)
		}
	}
	// One vocabulary. A profile used to declare from a list of sixteen while a
	// check could emit from a different nine, and the two agreed on six: ten
	// classes a profile could demand were impossible to satisfy, and three a
	// check could emit were impossible to ask for. A profile demanding a class
	// no check may emit plans a gate that only a fabricated disposition can
	// pass, which is the failure the attestation work spent four specs closing
	// downstream; refusing the profile is where it stops being possible.
	for _, class := range evidenceClasses {
		if !ValidEvidenceClasses[class] {
			return fmt.Errorf("pose: evidence class %q in %s is not one a registered check may emit (%s)", class, ref, strings.Join(sortedEvidenceClasses(), ", "))
		}
	}
	return nil
}

func hasReviewSelectors(selectors ReviewProfileSelectors) bool {
	return len(selectors.Languages)+len(selectors.Domains)+len(selectors.ComponentIDs)+len(selectors.DeliveryKinds)+len(selectors.Criticalities)+len(selectors.StructuralKinds) > 0
}

func validReviewIndependence(value string) bool {
	return value == "same-actor-separate-execution" || value == "different-actor" || value == "mandatory-human"
}

// ReviewProfileForScope returns the profile selected by policy for a typed
// scope. It is used by mutation-capable frontends to scaffold a complete
// immutable attempt without duplicating policy parsing.
func (s ReviewSettings) ReviewProfileForScope(ref string) (ReviewProfile, error) {
	scope, err := ParseScopeRef(ref)
	if err != nil {
		return ReviewProfile{}, err
	}
	policy, _, err := loadReviewPolicy(s.Root, FilesOrNative(s.FS))
	if err != nil {
		return ReviewProfile{}, err
	}
	if !policy.Enabled {
		return ReviewProfile{}, fmt.Errorf("pose: review policy is absent or disabled")
	}
	profileRef := policy.Profiles[scope.Kind]
	if profileRef == "" {
		return ReviewProfile{}, fmt.Errorf("pose: no review profile configured for %s", scope.Kind)
	}
	profile, _, err := loadReviewProfile(s.Root, FilesOrNative(s.FS), profileRef)
	if err == nil && profile.Scope != scope.Kind {
		return ReviewProfile{}, fmt.Errorf("pose: profile %s cannot review %s scopes", profile.Ref(), scope.Kind)
	}
	return profile, err
}

func parseReviewAttempt(files Files, path string) (ReviewAttempt, error) {
	raw, err := files.ReadFile(path)
	if err != nil {
		return ReviewAttempt{}, err
	}
	fm, body := SplitFrontmatter(string(raw))
	if repeated := FrontmatterRepeats(string(raw), "schema_version", "review_id", "scope", "scope_digest", "plan_digest", "profile", "reviewer", "decision", "reviewed_at", "supersedes", "evidence_refs"); len(repeated) > 0 {
		return ReviewAttempt{}, fmt.Errorf("pose: review record declares %s more than once", strings.Join(repeated, ", "))
	}
	a := ReviewAttempt{SchemaVersion: ReviewSchemaVersion, ReviewID: fm["review_id"], Scope: fm["scope"], ScopeDigest: fm["scope_digest"], PlanDigest: fm["plan_digest"], Profile: fm["profile"], Reviewer: fm["reviewer"], Decision: fm["decision"], ReviewedAt: fm["reviewed_at"], Supersedes: fm["supersedes"], Path: path}
	if v := fm["schema_version"]; v != "" && v != "1" {
		return a, fmt.Errorf("pose: review %s has unsupported schema_version %s", a.ReviewID, v)
	}
	if refs := strings.TrimSpace(fm["evidence_refs"]); refs != "" {
		a.EvidenceRefs = splitListValue(refs)
	}
	section := ""
	lineNo := 0
	scanner := bufio.NewScanner(strings.NewReader(body))
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		switch line {
		case "## Criteria":
			section = "criteria"
			continue
		case "## Tools":
			section = "tools"
			continue
		case "## Findings":
			section = "findings"
			continue
		}
		match := reviewLineRE.FindStringSubmatch(line)
		if len(match) == 0 {
			if section != "" && strings.HasPrefix(line, "-") {
				// A list item of a structured section that does not parse is a record cut
				// short, wherever it was cut, not an item that is not there. The line itself
				// is not copied into the diagnostic.
				return a, fmt.Errorf("pose: review %s has a malformed or truncated item in its %s section (line %d of the body)", a.ReviewID, section, lineNo)
			}
			continue
		}
		id, disposition, rest := match[1], strings.ToLower(match[2]), strings.TrimSpace(match[3])
		if section == "criteria" {
			a.Criteria = append(a.Criteria, ReviewCriterion{ID: id, Disposition: disposition, Evidence: fieldValue(rest, "evidence"), Rationale: fieldValue(rest, "rationale")})
		} else if section == "tools" {
			component := fieldValue(rest, "component")
			if decoded, decodeErr := url.QueryUnescape(component); decodeErr == nil {
				component = decoded
			}
			a.Tools = append(a.Tools, ReviewToolDisposition{ID: id, Component: component, Disposition: disposition, Evidence: fieldValue(rest, "evidence"), Rationale: fieldValue(rest, "rationale")})
		} else if section == "findings" {
			a.Findings = append(a.Findings, ReviewFinding{ID: id, Disposition: disposition, Severity: fieldValue(rest, "severity"), Evidence: fieldValue(rest, "evidence"), Action: fieldValue(rest, "action"), Owner: fieldValue(rest, "owner"), Rationale: fieldValue(rest, "rationale"), ReviewBy: fieldValue(rest, "review_by")})
		}
	}
	if err := scanner.Err(); err != nil {
		return a, err
	}
	return a, nil
}

func splitListValue(value string) []string {
	value = strings.TrimSpace(strings.Trim(value, "[]"))
	if value == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(strings.Trim(p, `"'`)); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func fieldValue(rest, key string) string {
	prefix := key + ":"
	for _, part := range strings.Fields(rest) {
		if strings.HasPrefix(part, prefix) {
			return strings.TrimPrefix(part, prefix)
		}
	}
	return ""
}

// ReviewRecords reads attempts and attribution supplements in the operation's file view.
type ReviewRecords struct {
	Root string
	FS   Files
}

// ReviewRecordsFor selects only the project and its file view.
func ReviewRecordsFor(s Store) ReviewRecords { return ReviewRecords{Root: s.Root, FS: s.FS} }

func (s ReviewRecords) ListReviewAttempts(scope string) ([]ReviewAttempt, error) {
	read, err := s.ReadReviewAttempts(scope)
	if err == nil && !read.Coverage.CompleteFor(scope) {
		// This reader returns no coverage, so it does not return a history with a hole
		// as if it were whole: callers that can use the coverage call ReadReviewAttempts.
		return nil, fmt.Errorf("pose: the review history is incomplete: %s", read.Coverage.Describe(scope))
	}
	return read.Attempts, err
}

// ReviewAttemptsRead is the review attempts a read found, in order, and the records it
// could not read (spec pose-source-coverage-integrity). The attempts are a sequence
// that is known only as far as the records were readable: a record lost to a read
// error may be a later attempt, so the last attempt read is not the last attempt made
// unless HistoryUncertainAfter says nothing could be later.
type ReviewAttemptsRead struct {
	Attempts []ReviewAttempt
	Coverage SourceCoverage
}

var reviewAttemptFileTimeRE = regexp.MustCompile(`^rvw-(\d{4})(\d{2})(\d{2})T(\d{2})(\d{2})(\d{2})Z-`)

// reviewAttemptFileTime is when an attempt file's name says it was recorded.
func reviewAttemptFileTime(name string) string {
	m := reviewAttemptFileTimeRE.FindStringSubmatch(name)
	if m == nil {
		return ""
	}
	return fmt.Sprintf("%s-%s-%sT%s:%s:%sZ", m[1], m[2], m[3], m[4], m[5], m[6])
}

// HistoryUncertainAfter lists the losses that can concern scope and may be later than
// the attempt a consumer selected (its ReviewedAt and ReviewID; both empty when none was
// read): every one whose name does not prove it earlier. The order of attempts is
// (ReviewedAt, ReviewID), so a record is provably older only if its instant is strictly
// earlier, or equal and its id sorts before; the same second proves nothing.
func (r ReviewAttemptsRead) HistoryUncertainAfter(scope, at, id string) []SourceLoss {
	out := []SourceLoss{}
	selected, selectedOK := reviewInstant(at)
	for _, loss := range r.Coverage.LossesFor(scope) {
		// Instants, not strings: "2026-08-02T12:00:00+09:00" is earlier than a record
		// named 20260802T090000Z, and text order says the opposite.
		if lossInstant, ok := reviewInstant(loss.At); ok && selectedOK {
			if lossInstant.Before(selected) || (lossInstant.Equal(selected) && loss.ID != "" && id != "" && loss.ID < id) {
				continue
			}
		}
		out = append(out, loss)
	}
	return out
}

// reviewInstant parses a review timestamp: RFC3339 with any offset or fraction.
func reviewInstant(value string) (time.Time, bool) {
	if value == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, false
	}
	return t.UTC(), true
}

// reviewInstantLess orders attempts by instant, then by id; an unparseable time sorts by text.
func reviewInstantLess(aAt, aID, bAt, bID string) bool {
	a, aok := reviewInstant(aAt)
	b, bok := reviewInstant(bAt)
	if aok && bok && !a.Equal(b) {
		return a.Before(b)
	}
	if !(aok && bok) && aAt != bAt {
		return aAt < bAt
	}
	return aID < bID
}

// attestationLess orders attestations by instant. Attestation times have a resolution of a
// second, and the identifier is a hash, so two attestations of one instant have no
// demonstrable order: the one that does not approve sorts last, which is the one a reader
// takes as the current word. A later rejection is never hidden behind an earlier approval
// by the luck of a hash.
func attestationLess(a, b ReviewAttestation) bool {
	ai, aok := reviewInstant(a.AttestedAt)
	bi, bok := reviewInstant(b.AttestedAt)
	if aok && bok && ai.Equal(bi) {
		aApproves, bApproves := reviewDecisionApproves(a.Decision), reviewDecisionApproves(b.Decision)
		if aApproves != bApproves {
			return aApproves
		}
	}
	return reviewInstantLess(a.AttestedAt, a.AttestationID, b.AttestedAt, b.AttestationID)
}

// ReadReviewAttempts lists review attempts and reports the records it could not read.
// With a scope, an attempt file whose header cannot be read is a loss that could
// concern any scope; a file whose header names the scope and does not parse is
// an error, as before, because it is certainly part of this history.
func (s ReviewRecords) ReadReviewAttempts(scope string) (ReviewAttemptsRead, error) {
	coverage := SourceCoverage{Losses: []SourceLoss{}}
	dir := InstancePath(s.Root, "reviews")
	entries, err := FilesOrNative(s.FS).ReadDir(dir)
	if os.IsNotExist(err) {
		if _, lerr := FilesOrNative(s.FS).Lstat(dir); lerr == nil {
			// A link to nowhere reads as "does not exist": the history is there and lost.
			coverage.Add(SourceLoss{Producer: "review-attempts", Artifact: InstanceRel(s.Root, "reviews"), Kind: LossReadError, Detail: err.Error()})
			coverage.Normalize()
		}
		return ReviewAttemptsRead{Attempts: []ReviewAttempt{}, Coverage: coverage}, nil
	}
	if err != nil {
		return ReviewAttemptsRead{}, fmt.Errorf("pose: reading reviews: %w", err)
	}
	attempts := []ReviewAttempt{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		rel := filepath.ToSlash(filepath.Join(".pose", "reviews", entry.Name()))
		at := reviewAttemptFileTime(entry.Name())
		if scope != "" {
			raw, readErr := FilesOrNative(s.FS).ReadFile(path)
			if readErr != nil {
				coverage.Add(SourceLoss{Producer: "review-attempts", Artifact: rel, Kind: LossReadError, Detail: readErr.Error(), At: at, ID: strings.TrimSuffix(entry.Name(), ".md")})
				continue
			}
			fm, _ := SplitFrontmatter(string(raw))
			if repeated := FrontmatterRepeats(string(raw), "scope"); len(repeated) > 0 {
				// Which scope a record belongs to is not settled by its last line.
				coverage.Add(SourceLoss{Producer: "review-attempts", Artifact: rel, Kind: LossInvalid, Detail: "the record names its scope more than once", At: at, ID: strings.TrimSuffix(entry.Name(), ".md")})
				continue
			}
			if fm["scope"] != scope {
				if fm["scope"] == "" {
					// No readable scope: it may be an attempt of this one.
					coverage.Add(SourceLoss{Producer: "review-attempts", Artifact: rel, Kind: LossParseError, Detail: "the record names no scope", At: at, ID: strings.TrimSuffix(entry.Name(), ".md")})
				}
				continue
			}
		}
		a, err := parseReviewAttempt(FilesOrNative(s.FS), path)
		if err == nil {
			// A record must carry what a consumer selects by: a truncated one that parses
			// is not an attempt with empty fields, it is a record that was not fully read.
			var missing []string
			for name, value := range map[string]string{"review_id": a.ReviewID, "scope": a.Scope, "decision": a.Decision, "reviewed_at": a.ReviewedAt} {
				if strings.TrimSpace(value) == "" {
					missing = append(missing, name)
				}
			}
			if len(missing) > 0 {
				sort.Strings(missing)
				err = fmt.Errorf("pose: review record lacks %s", strings.Join(missing, ", "))
			} else if !knownReviewDecisions[a.Decision] {
				err = fmt.Errorf("pose: review record has an unknown decision %q", a.Decision)
			} else if _, timeErr := time.Parse(time.RFC3339, a.ReviewedAt); timeErr != nil {
				// The history is selected and ordered by this field.
				err = fmt.Errorf("pose: review record has reviewed_at %q, which is not RFC3339", a.ReviewedAt)
			} else if raw, readErr := FilesOrNative(s.FS).ReadFile(path); readErr == nil && !frontmatterClosed(string(raw)) {
				err = fmt.Errorf("pose: review record header is not closed")
			}
		}
		if err != nil {
			loss := SourceLoss{Producer: "review-attempts", Artifact: rel, Kind: LossParseError, Detail: err.Error(), At: at, ID: strings.TrimSuffix(entry.Name(), ".md")}
			if strings.Contains(err.Error(), "unsupported schema_version") {
				// A format this engine does not read, as opposed to a corrupt record.
				loss.Kind = LossUnsupported
			}
			if raw, readErr := FilesOrNative(s.FS).ReadFile(path); readErr == nil {
				if fm, _ := SplitFrontmatter(string(raw)); fm["scope"] != "" && len(FrontmatterRepeats(string(raw), "scope")) == 0 {
					// A scope named twice belongs to neither line: the loss is unattributed and
					// concerns every scope.
					loss.Scope, loss.AttributedBy = fm["scope"], "header"
				}
			} else {
				loss.Kind, loss.Detail = LossReadError, readErr.Error()
			}
			coverage.Add(loss)
			continue
		}
		if scope == "" || a.Scope == scope {
			attempts = append(attempts, a)
		}
	}
	sort.Slice(attempts, func(i, j int) bool {
		return reviewInstantLess(attempts[i].ReviewedAt, attempts[i].ReviewID, attempts[j].ReviewedAt, attempts[j].ReviewID)
	})
	coverage.Normalize()
	return ReviewAttemptsRead{Attempts: attempts, Coverage: coverage}, nil
}

// knownReviewDecisions are the decisions a review record can carry.
var knownReviewDecisions = map[string]bool{"approved": true, "approved-with-reservations": true, "changes-requested": true, "rejected": true}

func digestJSON(value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func (s Store) ScopeDigest(ref string) (string, error) {
	scope, err := ParseScopeRef(ref)
	if err != nil {
		return "", err
	}
	policy, policyRaw, err := loadReviewPolicy(s.Root, s.fsys())
	if err != nil {
		return "", err
	}
	profileRef := policy.Profiles[scope.Kind]
	var profileRaw []byte
	if profileRef != "" {
		_, profileRaw, err = loadReviewProfile(s.Root, s.fsys(), profileRef)
		// An absent profile contributes empty bytes, which is itself a distinct
		// digest input. Refusing to compute the digest would make a diff that
		// removes the profile impossible to review — the profile governing the
		// review would be the one the review is about. A profile that exists but
		// is malformed is still a hard error.
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	}
	base := map[string]any{"schema_version": ReviewSchemaVersion, "scope": ref, "policy": string(policyRaw), "profile": string(profileRaw)}
	switch scope.Kind {
	case "spec":
		sp, err := Specs(s).Get(scope.Slug)
		if err != nil {
			return "", err
		}
		base["content"] = strings.ReplaceAll(strings.TrimSpace(sp.Body), "\r\n", "\n")
		base["depends_on"] = sp.DependsOn
		if len(sp.Remediates) > 0 {
			if err := s.ValidateRemediationLineage(*sp); err != nil {
				return "", err
			}
			links := append([]string{}, sp.Remediates...)
			sort.Strings(links)
			base["remediates"] = links
		}
		base["components"] = sp.Components
	case "milestone":
		rm, err := Roadmaps(s).Get(scope.Roadmap)
		if err != nil {
			return "", err
		}
		var target *Milestone
		for i := range rm.Milestones {
			if rm.Milestones[i].ID == scope.Milestone {
				target = &rm.Milestones[i]
				break
			}
		}
		if target == nil {
			return "", fmt.Errorf("pose: milestone %s/%s not found", scope.Roadmap, scope.Milestone)
		}
		children := map[string]string{}
		for _, raw := range target.Specs {
			slug, external := closeoutMembersFor(s).canonicalMember(raw)
			if external {
				// Another project's member is sealed by the federated
				// manifest; its identity is what this scope depends on.
				children[raw] = "external"
				continue
			}
			d, err := s.ScopeDigest("spec:" + slug)
			if err != nil {
				return "", err
			}
			children[slug] = d
		}
		base["milestone"] = target
		base["section"] = roadmapMilestoneSection(rm.Body, target.ID)
		base["children"] = children
	case "roadmap":
		rm, err := Roadmaps(s).Get(scope.Slug)
		if err != nil {
			return "", err
		}
		children := map[string]string{}
		for _, milestone := range rm.Milestones {
			d, err := s.ScopeDigest("milestone:" + rm.Slug + "/" + milestone.ID)
			if err != nil {
				return "", err
			}
			children[milestone.ID] = d
		}
		base["content"] = strings.ReplaceAll(strings.TrimSpace(rm.Body), "\r\n", "\n")
		base["children"] = children
		if rm.UnreviewedMilestones != "" {
			base["unreviewed_milestones"] = rm.UnreviewedMilestones
		}
	}
	return digestJSON(base)
}

func roadmapMilestoneSection(body, id string) string {
	start := "## Milestone: " + id
	idx := strings.Index(body, start)
	if idx < 0 {
		return ""
	}
	rest := body[idx:]
	if next := strings.Index(rest[len(start):], "\n## Milestone: "); next >= 0 {
		return strings.TrimSpace(rest[:len(start)+next])
	}
	return strings.TrimSpace(rest)
}

func (s Store) ReviewCheck(ref string) (ReviewEvaluation, error) {
	return withGovernanceReviewReadView(s, "review", func(store Store) (ReviewEvaluation, error) {
		eval, err := store.reviewCheck(ref)
		if err == nil {
			evaluationAssuranceFor(store).attachEvaluationAssurance(&eval)
		}
		return eval, err
	}, func(eval *ReviewEvaluation, metadata *ReadViewMetadata, audit governanceReadViewAudit) {
		applyReviewReadView(eval, metadata, audit)
	})
}

// attachEvaluationAssurance discloses the record the evaluation settled on:
// the sealed bundle and attestation when there is one, the legacy attempt
// otherwise.
func (s evaluationAssurance) attachEvaluationAssurance(eval *ReviewEvaluation) {
	if eval.settledBundle != nil {
		assurance := s.describeReviewAssurance(*eval.settledBundle, eval.settledAttestation)
		eval.Assurance = &assurance
		return
	}
	if eval.BundleID != "" {
		if bundle, err := s.loadBundle(eval.BundleID); err == nil {
			var att *ReviewAttestation
			if eval.AttestationID != "" {
				if attestations, listErr := s.listReviewAttestations(eval.BundleID); listErr == nil {
					for i := range attestations {
						if attestations[i].AttestationID == eval.AttestationID {
							att = &attestations[i]
						}
					}
				}
			}
			assurance := s.describeReviewAssurance(bundle, att)
			eval.Assurance = &assurance
			return
		}
	}
	if !eval.Required && eval.Current == nil {
		return
	}
	independence, required := "", ""
	if scope, err := ParseScopeRef(eval.Scope); err == nil {
		if policy, policyErr := s.getReviewPolicy(); policyErr == nil {
			independence = policy.ReviewerIndependence[scope.Kind]
			required = policy.ReviewIdentityAssurance(scope.Kind)
		}
	}
	assurance := describeAttemptAssurance(required, independence, eval.Current)
	eval.Assurance = &assurance
}

func (s Store) reviewCheck(ref string) (ReviewEvaluation, error) {
	if s.indexPin == nil {
		s = s.PinIndexes()
	}
	s = s.reviewOperation()
	scope, err := ParseScopeRef(ref)
	if err != nil {
		return ReviewEvaluation{}, err
	}
	digest, err := s.ScopeDigest(ref)
	if err != nil {
		return ReviewEvaluation{}, err
	}
	policy, _, err := loadReviewPolicy(s.Root, s.fsys())
	if err != nil {
		return ReviewEvaluation{}, err
	}
	eval := ReviewEvaluation{Scope: ref, ScopeDigest: digest, PolicyEnabled: policy.Enabled, Required: policy.Enabled, Fresh: false, Approved: false, Blockers: []string{}}
	// An adopted closeout review policy decides an aggregate scope before the
	// legacy shortcuts: neither enabled=false nor an adoption cutoff weakens
	// what it requires (spec pose-closeout-review-policy-by-cost-benefit).
	decision, exempt, err := CloseoutPolicyFor(s).closeoutReviewGate(ref, policy)
	if err != nil {
		return eval, err
	}
	eval.CloseoutReview = decision
	if decision != nil {
		if exempt {
			eval.Required = false
			eval.Fresh = true
			eval.ApprovalOrigin = closeoutApprovalOrigin(*decision)
			eval.Warnings = append(eval.Warnings, closeoutExemptionWarning(ref, *decision))
			return eval, nil
		}
		eval.Required = true
		if !decision.Known {
			eval.Blockers = append(eval.Blockers, decision.Diagnostics...)
			return eval, nil
		}
	}
	if !policy.Enabled && decision == nil {
		eval.Warnings = append(eval.Warnings, "review policy is absent or disabled; closeout review is not enforced")
		return eval, nil
	}
	profileRef := policy.Profiles[scope.Kind]
	eval.Profile = profileRef
	required := true
	if decision == nil {
		required, err = closeoutMembersFor(s).reviewRequiredForScope(scope, policy)
		if err != nil {
			return eval, err
		}
	}
	eval.Required = required
	if !required {
		eval.Warnings = append(eval.Warnings, "review is not required for a legacy done scope created before policy adoption")
		return eval, nil
	}
	if profileRef == "" {
		eval.Blockers = append(eval.Blockers, "review policy has no profile for "+scope.Kind)
		return eval, nil
	}
	if policy.SchemaVersion >= ReviewPolicySchemaVersion && policy.ReviewBundles {
		done, _ := scopeLifecycleFor(s).scopeLifecycleDone(scope)
		verification, verifyErr := Verification(s).VerifyReviewBundle(ref)
		if verifyErr == nil && verification.Approved {
			eval.Fresh = verification.Fresh
			eval.Approved = verification.Approved
			eval.Blockers = append(eval.Blockers, verification.Blockers...)
			eval.Warnings = append(eval.Warnings, verification.Warnings...)
			eval.BundleState = verification.State
			if verification.Bundle != nil {
				eval.ScopeDigest = verification.Bundle.BundleDigest
				eval.BundleID = verification.Bundle.BundleID
				eval.settledBundle = verification.Bundle
				eval.BundleDigest = verification.Bundle.BundleDigest
				eval.PlanDigest = verification.Bundle.Payload.Plan.PlanDigest
			}
			if verification.Attestation != nil {
				eval.AttestationID = verification.Attestation.AttestationID
				eval.settledAttestation = verification.Attestation
				att := verification.Attestation
				eval.Current = &ReviewAttempt{SchemaVersion: ReviewBundleSchemaVersion, ReviewID: att.AttestationID, Scope: ref, ScopeDigest: att.BundleDigest, PlanDigest: eval.PlanDigest, Profile: profileRef, Reviewer: att.Reviewer, Decision: att.Decision, ReviewedAt: att.AttestedAt, Supersedes: att.Supersedes, EvidenceRefs: att.EvidenceRefs, Criteria: att.Criteria, Tools: att.Tools, Findings: att.Findings, Path: att.Path}
			}
			eval.Blockers = uniqueSorted(eval.Blockers)
			eval.Warnings = uniqueSorted(eval.Warnings)
			return eval, nil
		}
		if done {
			bundle, att, retainLost, childBlockers := reviewStandingFor(s).retainedCompletedReviewWithHistory(scope, ref, policy)
			if len(retainLost) > 0 {
				eval.Blockers = append(eval.Blockers, "the approval of "+ref+" cannot be retained: the attestation history of its bundle is incomplete, so the latest readable attestation is not known to be the current one: "+(SourceCoverage{Losses: retainLost}).Describe("")+"; restore or remove the unreadable record")
			}
			eval.Blockers = append(eval.Blockers, childBlockers...)
			refused := bundle != nil && (!closeoutMembersFor(s).sealedDeclarationHolds(bundle) || s.FederatedResolver != nil && (verifyErr != nil || !manifestReaderFor(s).retainedApprovalStands(bundle, verification.currentManifest)))
			if bundle != nil && !refused {
				eval.Fresh = true
				eval.Approved = true
				eval.BundleState = "closed"
				eval.ScopeDigest = bundle.BundleDigest
				eval.BundleID = bundle.BundleID
				eval.settledBundle = bundle
				eval.BundleDigest = bundle.BundleDigest
				eval.PlanDigest = bundle.Payload.Plan.PlanDigest
				eval.AttestationID = att.AttestationID
				eval.settledAttestation = att
				eval.Current = &ReviewAttempt{SchemaVersion: ReviewBundleSchemaVersion, ReviewID: att.AttestationID, Scope: ref, ScopeDigest: att.BundleDigest, PlanDigest: eval.PlanDigest, Profile: profileRef, Reviewer: att.Reviewer, Decision: att.Decision, ReviewedAt: att.AttestedAt, Supersedes: att.Supersedes, EvidenceRefs: att.EvidenceRefs, Criteria: att.Criteria, Tools: att.Tools, Findings: att.Findings, Path: att.Path}
				eval.Warnings = append(eval.Warnings, retainedCompletedReviewWarning)
				return eval, nil
			}
			// A closed scope whose newest review rejected it or requested changes
			// has a review; saying none exists sent operators looking for a
			// missing record instead of the findings (spec
			// review-check-names-a-negative-verdict).
			if bundle, att := latestNegativeReview(ReviewArchiveFor(s), ref); bundle != nil {
				eval.BundleState = att.Decision
				eval.ScopeDigest = bundle.BundleDigest
				eval.BundleID = bundle.BundleID
				eval.settledBundle = bundle
				eval.BundleDigest = bundle.BundleDigest
				eval.PlanDigest = bundle.Payload.Plan.PlanDigest
				eval.AttestationID = att.AttestationID
				eval.settledAttestation = att
				eval.Current = &ReviewAttempt{SchemaVersion: ReviewBundleSchemaVersion, ReviewID: att.AttestationID, Scope: ref, ScopeDigest: att.BundleDigest, PlanDigest: eval.PlanDigest, Profile: profileRef, Reviewer: att.Reviewer, Decision: att.Decision, ReviewedAt: att.AttestedAt, Supersedes: att.Supersedes, EvidenceRefs: att.EvidenceRefs, Criteria: att.Criteria, Tools: att.Tools, Findings: att.Findings, Path: att.Path}
				eval.Blockers = append(eval.Blockers, "latest review "+att.AttestationID+" of "+ref+" decided "+att.Decision+"; remediate its findings and seal a superseding bundle")
				for _, finding := range att.Findings {
					if finding.Disposition == "open" || finding.Disposition == "changes-requested" {
						eval.Blockers = append(eval.Blockers, "finding "+finding.ID+" ("+finding.Severity+") is "+finding.Disposition+": "+finding.Action)
					}
				}
				eval.Blockers = uniqueSorted(eval.Blockers)
				return eval, nil
			}
			if verifyErr != nil && (refused || !scopeLifecycleFor(s).reviewBundlesLegacyAttemptExempt(scope, policy)) {
				return eval, verifyErr
			}
			if refused {
				eval.BundleState = verification.State
				eval.Blockers = uniqueSorted(append(append(eval.Blockers, verification.Blockers...), retainedManifestChanged(bundle, ref)))
				eval.Warnings = uniqueSorted(append(eval.Warnings, verification.Warnings...))
				return eval, nil
			}
			// Fall through to legacy check
		} else if verifyErr != nil {
			return eval, verifyErr
		} else {
			eval.Fresh = verification.Fresh
			eval.Approved = verification.Approved
			eval.Blockers = append(eval.Blockers, verification.Blockers...)
			eval.Warnings = append(eval.Warnings, verification.Warnings...)
			eval.BundleState = verification.State
			if verification.Bundle != nil {
				eval.ScopeDigest = verification.Bundle.BundleDigest
				eval.BundleID = verification.Bundle.BundleID
				eval.settledBundle = verification.Bundle
				eval.BundleDigest = verification.Bundle.BundleDigest
				eval.PlanDigest = verification.Bundle.Payload.Plan.PlanDigest
			}
			if verification.Attestation != nil {
				eval.AttestationID = verification.Attestation.AttestationID
				eval.settledAttestation = verification.Attestation
				att := verification.Attestation
				eval.Current = &ReviewAttempt{SchemaVersion: ReviewBundleSchemaVersion, ReviewID: att.AttestationID, Scope: ref, ScopeDigest: att.BundleDigest, PlanDigest: eval.PlanDigest, Profile: profileRef, Reviewer: att.Reviewer, Decision: att.Decision, ReviewedAt: att.AttestedAt, Supersedes: att.Supersedes, EvidenceRefs: att.EvidenceRefs, Criteria: att.Criteria, Tools: att.Tools, Findings: att.Findings, Path: att.Path}
			}
			eval.Blockers = uniqueSorted(eval.Blockers)
			eval.Warnings = uniqueSorted(eval.Warnings)
			return eval, nil
		}
	}
	profile, _, err := loadReviewProfile(s.Root, s.fsys(), profileRef)
	if err != nil {
		return eval, err
	}
	baseRequiredCriteria := append([]ReviewCriterionProfile{}, profile.Criteria...)
	requiredCriteria := append([]ReviewCriterionProfile{}, baseRequiredCriteria...)
	effectiveTools := []ReviewPlanTool{}
	baseIndependence := policy.ReviewerIndependence[scope.Kind]
	independence := baseIndependence
	if policy.SchemaVersion >= ReviewPolicySchemaVersion && policy.ComponentAware {
		plan, planErr := s.ReviewPlan(ref)
		if planErr != nil {
			return eval, planErr
		}
		eval.PlanDigest = plan.PlanDigest
		eval.Warnings = append(eval.Warnings, plan.Warnings...)
		eval.Blockers = append(eval.Blockers, plan.Blockers...)
		requiredCriteria = requiredCriteria[:0]
		for _, criterion := range plan.Criteria {
			if !criterion.Required {
				continue
			}
			required := true
			requiredCriteria = append(requiredCriteria, ReviewCriterionProfile{ID: criterion.ID, Description: criterion.Description, Rules: criterion.Rules, EvidenceClasses: criterion.EvidenceClasses, Required: &required})
		}
		effectiveTools = append(effectiveTools, plan.Tools...)
		independence = plan.Independence
	}
	attemptsRead, err := ReviewRecordsFor(s).ReadReviewAttempts(ref)
	if err != nil {
		return eval, err
	}
	attempts := attemptsRead.Attempts
	if len(attempts) == 0 {
		if lost := attemptsRead.HistoryUncertainAfter(ref, "", ""); len(lost) > 0 {
			// Records that could not be read may be attempts: absence is not proven.
			eval.Blockers = append(eval.Blockers, "no readable review attempt exists for "+ref+", and the review history is incomplete: "+(SourceCoverage{Losses: lost}).Describe(""))
			return eval, nil
		}
		eval.Blockers = append(eval.Blockers, "no review attempt exists for "+ref)
		return eval, nil
	}
	current := attempts[len(attempts)-1]
	eval.Current = &current
	// An attempt that could not be read may be a later one, a rejection among them:
	// the latest readable attempt is not taken as the current one until the history is
	// readable. A record whose name shows it is older than the current attempt cannot
	// have superseded it and is only disclosed.
	if lost := attemptsRead.HistoryUncertainAfter(ref, current.ReviewedAt, current.ReviewID); len(lost) > 0 {
		eval.Blockers = append(eval.Blockers, "review history for "+ref+" is incomplete, so the latest readable attempt is not known to be the current one: "+(SourceCoverage{Losses: lost}).Describe("")+"; restore or remove the unreadable record")
	}
	if older := len(attemptsRead.Coverage.LossesFor(ref)) - len(attemptsRead.HistoryUncertainAfter(ref, current.ReviewedAt, current.ReviewID)); older > 0 {
		eval.Warnings = append(eval.Warnings, fmt.Sprintf("%d unreadable review record(s) predate the current attempt and cannot have superseded it", older))
	}
	legacyPlanExempt := componentAwareLegacyAttemptExempt(scopeLifecycleFor(s).scopeLifecycleDone, scope, policy, current)
	// Reconciling a profile's evidence classes changes the effective plan, and a
	// completed scope's attempt is compared against the plan as it is today. So
	// renaming `test` to the three classes that can actually be produced makes
	// every past closeout stale, without any of them having become less
	// reviewed. This exemption is narrower than legacyPlanExempt: the criteria
	// and tools still stand, only the digest comparison and the class match are
	// waived, and only for a scope already done whose review predates the date.
	vocabularyExempt := evidenceVocabularyLegacyExempt(scopeLifecycleFor(s).scopeLifecycleDone, scope, policy, current)
	if vocabularyExempt {
		eval.Warnings = append(eval.Warnings, "completed scope retains its approved review recorded before the evidence vocabulary was reconciled")
	}
	// The same shape again, one contract later. Resolving a criterion's kind put
	// a field into the sealed plan, so every plan digest moved — including those
	// of scopes closed years of commits ago, whose reviews became `superseded`
	// without anything about them having become less reviewed.
	//
	// The spec that introduced the field predicted this and claimed the existing
	// exemption covered completed scopes. It did not: the two above are keyed to
	// their own contracts, and `pose check --strict` failed on the first
	// unrelated done spec it reached. Naming the third one is the fix the
	// pattern already prescribes.
	judgmentExempt := explicitJudgmentLegacyExempt(scopeLifecycleFor(s).scopeLifecycleDone, scope, policy, current)
	if judgmentExempt {
		eval.Warnings = append(eval.Warnings, "completed scope retains its approved review recorded before criterion kinds entered the plan")
	}
	if legacyPlanExempt {
		requiredCriteria = append([]ReviewCriterionProfile{}, baseRequiredCriteria...)
		effectiveTools = nil
		independence = baseIndependence
		eval.Warnings = append(eval.Warnings, "completed scope retains its approved pre-component-aware review attempt")
	}
	if len(attempts) > 1 && current.Supersedes != attempts[len(attempts)-2].ReviewID {
		eval.Blockers = append(eval.Blockers, "latest review does not supersede the previous attempt")
	}
	if current.ScopeDigest != digest && !legacyPlanExempt {
		eval.Blockers = append(eval.Blockers, "review is stale: scope digest changed")
	} else {
		eval.Fresh = true
	}
	if eval.PlanDigest != "" && current.PlanDigest != eval.PlanDigest && !legacyPlanExempt && !vocabularyExempt && !judgmentExempt {
		eval.Fresh = false
		if current.PlanDigest == "" {
			eval.Blockers = append(eval.Blockers, "review is stale: effective plan digest is missing")
		} else {
			eval.Blockers = append(eval.Blockers, "review is stale: effective plan digest changed")
		}
	}
	if current.Profile != profile.Ref() {
		eval.Blockers = append(eval.Blockers, "review profile does not match current policy")
	}
	for _, ref := range current.EvidenceRefs {
		if err := validateReviewEvidenceRef(s.fsys(), s.Root, ref); err != nil {
			eval.Blockers = append(eval.Blockers, err.Error())
		}
	}
	if len(effectiveTools) > 0 {
		toolWarnings, toolBlockers := // The legacy attempt path has no sealed bundle to check against.
			evaluateReviewToolCoverageIn(s.fsys(), s.Root, effectiveTools, current.Tools, nil, true)
		eval.Warnings = append(eval.Warnings, toolWarnings...)
		eval.Blockers = append(eval.Blockers, toolBlockers...)
	}
	if current.Reviewer == "" || strings.ContainsAny(current.Reviewer, "\r\n") {
		eval.Blockers = append(eval.Blockers, "reviewer execution identity is missing or malformed")
	}
	switch independence {
	case "", "same-actor-separate-execution":
		if !strings.HasPrefix(current.Reviewer, "agent:") && !strings.HasPrefix(current.Reviewer, "human:") {
			eval.Blockers = append(eval.Blockers, "reviewer must use an agent: or human: execution identity")
		}
	case "different-actor":
		if !strings.HasPrefix(current.Reviewer, "agent:independent-") && !strings.HasPrefix(current.Reviewer, "human:") {
			eval.Blockers = append(eval.Blockers, "review policy requires a different-actor reviewer identity; under declared assurance that is read from the reviewer prefix, not authenticated")
		}
	case "mandatory-human":
		if !strings.HasPrefix(current.Reviewer, "human:") {
			eval.Blockers = append(eval.Blockers, "review policy requires human approval")
		}
	default:
		eval.Blockers = append(eval.Blockers, "review policy has invalid independence mode "+independence)
	}
	if _, err := time.Parse(time.RFC3339, current.ReviewedAt); err != nil {
		eval.Blockers = append(eval.Blockers, "reviewed_at must be RFC3339")
	}
	criteria := map[string]ReviewCriterion{}
	profileCriteria := map[string]bool{}
	for _, required := range requiredCriteria {
		profileCriteria[required.ID] = true
	}
	for _, criterion := range current.Criteria {
		if _, duplicate := criteria[criterion.ID]; duplicate {
			eval.Blockers = append(eval.Blockers, "duplicate criterion "+criterion.ID)
		}
		criteria[criterion.ID] = criterion
		if !profileCriteria[criterion.ID] {
			eval.Blockers = append(eval.Blockers, "unknown criterion "+criterion.ID)
		}
		if criterion.Evidence != "" {
			if err := validateReviewEvidenceRef(s.fsys(), s.Root, criterion.Evidence); err != nil {
				eval.Blockers = append(eval.Blockers, err.Error())
			}
		}
	}
	for _, required := range requiredCriteria {
		criterion, ok := criteria[required.ID]
		if !ok {
			eval.Blockers = append(eval.Blockers, "missing criterion "+required.ID)
			continue
		}
		switch criterion.Disposition {
		case "passed":
			if criterion.Evidence == "" && len(current.EvidenceRefs) == 0 {
				eval.Blockers = append(eval.Blockers, "criterion "+required.ID+" has no evidence")
			}
		case "finding":
			if len(current.Findings) == 0 {
				eval.Blockers = append(eval.Blockers, "criterion "+required.ID+" references a missing finding")
			}
		case "not-applicable":
			if criterion.Rationale == "" {
				eval.Blockers = append(eval.Blockers, "criterion "+required.ID+" lacks not-applicable rationale")
			}
		default:
			eval.Blockers = append(eval.Blockers, "criterion "+required.ID+" has invalid disposition")
		}
		if len(required.EvidenceClasses) > 0 && criterion.Disposition == "passed" && !vocabularyExempt {
			matched := false
			refs := append([]string{criterion.Evidence}, current.EvidenceRefs...)
			for _, ref := range refs {
				class := strings.SplitN(ref, ":", 2)[0]
				for _, requiredClass := range required.EvidenceClasses {
					if class == requiredClass {
						matched = true
					}
				}
			}
			if !matched {
				eval.Blockers = append(eval.Blockers, "criterion "+required.ID+" lacks a required evidence class")
			}
		}
	}
	allowedRisk := map[string]bool{}
	for _, severity := range policy.AcceptedRiskSeverities {
		allowedRisk[severity] = true
	}
	seenFindings := map[string]bool{}
	for _, finding := range current.Findings {
		if seenFindings[finding.ID] {
			eval.Blockers = append(eval.Blockers, "duplicate finding "+finding.ID)
		}
		seenFindings[finding.ID] = true
		if finding.Severity == "" || finding.Action == "" {
			eval.Blockers = append(eval.Blockers, "finding "+finding.ID+" lacks severity or action")
		}
		switch finding.Disposition {
		case "resolved", "wont-fix":
		case "accepted-risk":
			if !allowedRisk[finding.Severity] || finding.Owner == "" || finding.Rationale == "" || finding.ReviewBy == "" {
				eval.Blockers = append(eval.Blockers, "finding "+finding.ID+" has unapproved or incomplete accepted risk")
			}
		case "open", "changes-requested":
			eval.Blockers = append(eval.Blockers, "finding "+finding.ID+" is "+finding.Disposition)
		default:
			eval.Blockers = append(eval.Blockers, "finding "+finding.ID+" has invalid disposition")
		}
	}
	decisionAllowed := current.Decision == "approved" || (current.Decision == "approved-with-reservations" && policy.AllowApprovedWithReservations)
	if !decisionAllowed {
		eval.Blockers = append(eval.Blockers, "review decision does not permit closeout: "+current.Decision)
	}
	sort.Strings(eval.Blockers)
	eval.Approved = len(eval.Blockers) == 0
	return eval, nil
}

// evaluateReviewToolCoverage reports why a set of tool dispositions does not
// cover the plan.
//
// scopeHasDeliveryTarget says whether the scope collects validation evidence at
// all. A tool gated on `delivery-target-declared` cannot run in a scope that has
// none, and requiring it to have passed there is requiring a fabricated
// disposition — which is what auto-attest used to produce. Such a tool is
// treated the way `review-complete` already is: deferrable, with a reason.
func evaluateReviewToolCoverageIn(files Files, root string, planTools []ReviewPlanTool, dispositions []ReviewToolDisposition, sealed map[string]ReviewBundleEvidence, scopeHasDeliveryTarget bool) ([]string, []string) {
	warnings, blockers := []string{}, []string{}
	planned := map[string]ReviewPlanTool{}
	for _, tool := range planTools {
		planned[reviewToolKey(tool.ID, tool.Component)] = tool
	}
	observed := map[string]ReviewToolDisposition{}
	for _, disposition := range dispositions {
		key := reviewToolKey(disposition.ID, disposition.Component)
		label := reviewToolLabel(disposition.ID, disposition.Component)
		tool, ok := planned[key]
		if !ok {
			blockers = append(blockers, "unknown review tool disposition "+label)
			continue
		}
		if _, duplicate := observed[key]; duplicate {
			blockers = append(blockers, "duplicate review tool disposition "+label)
			continue
		}
		observed[key] = disposition
		if disposition.Evidence != "" {
			if err := validateReviewEvidenceRef(files, root, disposition.Evidence); err != nil {
				blockers = append(blockers, err.Error())
			}
		}
		completion := containsFold(tool.Preconditions, "review-complete") ||
			(!scopeHasDeliveryTarget && containsFold(tool.Preconditions, "delivery-target-declared"))
		switch disposition.Disposition {
		case "passed", "failed":
			message := reviewToolEvidenceBlocker(tool, disposition, sealed)
			if message != "" {
				if tool.Requiredness == "required" {
					blockers = append(blockers, message)
				} else {
					warnings = append(warnings, message)
				}
			}
			if disposition.Disposition == "failed" {
				message = "review tool " + label + " failed"
				if tool.Requiredness == "required" {
					blockers = append(blockers, message)
				} else {
					warnings = append(warnings, message)
				}
			}
		case "not-used":
			if tool.Requiredness == "required" && tool.ProducerCoverage != "none" {
				blockers = append(blockers, "required review tool "+label+" was not used")
			} else if tool.Requiredness == "required" && disposition.Rationale == "" {
				// The one required tool that may be not-used is the one the
				// matrix says nothing can feed. It still owes a reason, because
				// the reviewer is recording a fact about the repository and not
				// simply skipping a step.
				blockers = append(blockers, "required review tool "+label+" has no registered producer and still needs a not-used rationale")
			} else if disposition.Rationale == "" {
				warnings = append(warnings, "recommended review tool "+label+" lacks not-used rationale")
			}
		case "deferred":
			if !completion || disposition.Rationale == "" {
				message := "review tool " + label + " has invalid deferred disposition"
				if tool.Requiredness == "required" {
					blockers = append(blockers, message)
				} else {
					warnings = append(warnings, message)
				}
			}
		default:
			blockers = append(blockers, "review tool "+label+" has invalid disposition")
		}
		if tool.Requiredness == "required" && !completion && disposition.Disposition != "passed" &&
			!(tool.ProducerCoverage == "none" && disposition.Disposition == "not-used" && disposition.Rationale != "") {
			blockers = append(blockers, "required review tool "+label+" did not pass")
		}
	}
	for key, tool := range planned {
		if _, ok := observed[key]; ok {
			continue
		}
		label := reviewToolLabel(tool.ID, tool.Component)
		if tool.Requiredness == "required" {
			blockers = append(blockers, "missing required review tool disposition "+label)
		} else {
			warnings = append(warnings, "recommended review tool "+label+" has no disposition")
		}
	}
	return uniqueSorted(warnings), uniqueSorted(blockers)
}

// evaluateReviewToolCoverage reads the filesystem directly; evaluateReviewToolCoverageIn reads the operation's files.
func evaluateReviewToolCoverage(root string, planTools []ReviewPlanTool, dispositions []ReviewToolDisposition, sealed map[string]ReviewBundleEvidence, scopeHasDeliveryTarget bool) ([]string, []string) {
	return evaluateReviewToolCoverageIn(NativeFiles(), root, planTools, dispositions, sealed, scopeHasDeliveryTarget)
}

// reviewToolEvidenceBlocker reports why a tool disposition is not supported.
//
// `sealed` is the bundle's evidence, keyed `class:id`, or nil where there is no
// bundle to check against — the legacy attempt path, which has none.
//
// The class was already checked; presence was not, so a disposition could name
// a class the tool asks for and an id that appears nowhere. Only a tool that
// declares evidence classes is held to the sealed set: tools that declare none
// cite other kinds of reference — a check id, a report path — which the bundle
// does not carry and is not meant to.
func reviewToolEvidenceBlocker(tool ReviewPlanTool, disposition ReviewToolDisposition, sealed map[string]ReviewBundleEvidence) string {
	label := reviewToolLabel(tool.ID, tool.Component)
	if disposition.Evidence == "" {
		return "review tool " + label + " has no evidence"
	}
	if len(tool.EvidenceClasses) == 0 {
		return ""
	}
	class := strings.SplitN(disposition.Evidence, ":", 2)[0]
	if !containsFold(tool.EvidenceClasses, class) {
		return "review tool " + label + " lacks a required evidence class"
	}
	if sealed == nil {
		return ""
	}
	evidence, present := sealed[disposition.Evidence]
	if !present {
		blocker := "review tool " + label + " cites evidence absent from the sealed bundle: " + disposition.Evidence
		// When nothing sealed could answer the tool, another citation
		// will not either: the blocker says so (batch round 26,
		// N7-BR18-ClassfulAbsence).
		if !sealedAnswersTool(tool, sealed) {
			blocker += "; the bundle seals no evidence of class " + strings.Join(tool.EvidenceClasses, " or ") + " for it, so no citation can pass until the subject is resealed with that evidence"
		}
		return blocker
	}
	// A tool scoped to a component answers for that component. Evidence from a
	// sibling is real, of a demanded class, and says nothing about the thing the
	// tool was planned to check.
	if tool.Component != "" && !moduleMatchesTarget(evidence.Module, tool.Component) {
		return "review tool " + label + " cites evidence from " + evidenceModuleLabel(evidence) + ": " + disposition.Evidence
	}
	return ""
}

// sealedAnswersTool reports sealed evidence of a class the tool declares,
// from its component when it has one.
func sealedAnswersTool(tool ReviewPlanTool, sealed map[string]ReviewBundleEvidence) bool {
	for id, ev := range sealed {
		class := ev.EvidenceClass
		if class == "" {
			class = strings.SplitN(id, ":", 2)[0]
		}
		if containsFold(tool.EvidenceClasses, class) && (tool.Component == "" || moduleMatchesTarget(ev.Module, tool.Component)) {
			return true
		}
	}
	return false
}

func reviewToolKey(id, component string) string {
	return id + "\x00" + component
}

func reviewToolLabel(id, component string) string {
	if component == "" {
		return id
	}
	return id + " (component " + component + ")"
}

// ReviewContract names a governance contract whose rules judge work that was
// completed before the contract existed.
//
// Every one of these has arrived the same way: a rule tightens, and every
// closeout recorded under the previous rule starts failing — not because it
// became less considered, but because it is being read against a contract that
// did not exist when it was written. The engine's answer each time has been a
// dated field in the review policy, and by the fourth one the pattern was
// clearly accreting: a field, a validation, a bespoke exemption, and an
// adopting instance that breaks on update until someone finds the field.
//
// The registry makes the date lookup one mechanism. What stays per-contract is
// the predicate — what "completed before" means differs, and pretending
// otherwise would be a worse abstraction than four fields.
type ReviewContract struct {
	// ID is how a policy names the contract in `contract_adoptions`.
	ID string
	// LegacyField is the top-level policy key that carried this date before
	// the registry existed. Policies written against it keep working, and are
	// never rewritten to the map.
	LegacyField string
	// Summary says what the contract requires, for `pose doctor` to quote when
	// an instance has history and no date.
	Summary string
	// IntroducedIn is the release that first shipped this contract, without a
	// leading v. An engine older than it does not know the id, so it never
	// applies the contract; whether it can still read the policy at all depends
	// on LegacyField. The release notes say both, and this is where they get the
	// version from.
	IntroducedIn string
}

// StrictPolicyDecoderDroppedIn is the release that stopped refusing a review
// policy over a key the engine does not model. It is the compatibility boundary
// for a contract carried by a top-level field: before it, an unknown key
// invalidates the whole file; from it on, the key is ignored.
const StrictPolicyDecoderDroppedIn = "2.0.2"

// AdoptionAddsATopLevelKey reports whether adopting this contract writes a key
// at the top level of the review policy rather than an id inside
// `contract_adoptions`.
//
// The distinction is the whole compatibility story. A top-level key is what an
// older strict decoder refuses the file over. An id inside the map is not a new
// key to anything that already models the map, so the policy still loads and the
// older engine simply does not apply the contract. stampContractAdoption prefers
// the legacy field wherever a contract has one, which is why this is the test.
func (c ReviewContract) AdoptionAddsATopLevelKey() bool { return c.LegacyField != "" }

// ReviewContracts returns the registry. Adding a contract to it is what makes
// `pose update` stamp it and `pose doctor` report it; nothing else needs to
// learn about it.
func ReviewContracts() []ReviewContract {
	out := make([]ReviewContract, len(reviewContracts))
	copy(out, reviewContracts)
	return out
}

// reviewContracts is the registry. Adding a contract here is what makes
// `pose update` stamp it and `pose doctor` report it; nothing else needs to
// learn about it.
var reviewContracts = []ReviewContract{
	{
		ID:           "component-aware",
		LegacyField:  "component_aware_adopted_at",
		Summary:      "review plans are resolved per component",
		IntroducedIn: "1.1.0",
	},
	{
		ID:           "review-bundles",
		LegacyField:  "review_bundles_adopted_at",
		Summary:      "review approval is recorded against an immutable sealed bundle",
		IntroducedIn: "1.1.0",
	},
	{
		ID:           "evidence-vocabulary",
		LegacyField:  "evidence_vocabulary_reconciled_at",
		Summary:      "a passed criterion must cite evidence the sealed bundle contains, of a class the criterion asks for",
		IntroducedIn: "2.0.0",
	},
	{
		ID:           "explicit-judgment",
		LegacyField:  "explicit_judgment_adopted_at",
		Summary:      "a judgment criterion is answered by a reviewer with a conclusion, never filled from collected evidence",
		IntroducedIn: "6.0.0",
	},
	{
		ID:           "structural-causality",
		LegacyField:  "structural_causality_adopted_at",
		Summary:      "a criterion answering for observed structure maps each material fact to a decision basis, or disposes of it as missing evidence, not applicable or accepted risk",
		IntroducedIn: "6.0.0",
	},
	{
		ID:           "validate-sealed-result",
		Summary:      "a validate tool listing no evidence class, answered with check:validate, needs a passing sealed result of its component",
		IntroducedIn: "7.5.0",
	},
}

// ContractsIntroducedIn returns the contracts a release first shipped, in
// registry order. It is what lets the release notes say, without anyone
// remembering to, that this release is one an older engine cannot follow a
// repository through.
func ContractsIntroducedIn(version string) []ReviewContract {
	// Both sides are normalised. Stripping the v from the argument alone was
	// enough for today's registry and silently wrong for the first entry written
	// as `v3.1.0` — the release would carry no Compatibility section and nothing
	// would say so, which is the failure this exists to prevent, one contract
	// later.
	want := strings.TrimPrefix(version, "v")
	out := []ReviewContract{}
	for _, contract := range reviewContracts {
		if strings.TrimPrefix(contract.IntroducedIn, "v") == want {
			out = append(out, contract)
		}
	}
	return out
}

// ContractAdoptedAt is the date this instance received the named contract, or
// "" if it has not recorded one.
//
// `contract_adoptions` wins over the legacy field so a project can migrate at
// its own pace, and an explicitly empty value in either place is a decision —
// judge my whole history by the current contract — not an absence.
func (p ReviewPolicy) ContractAdoptedAt(id string) string {
	if p.ContractAdoptions != nil {
		if date, ok := p.ContractAdoptions[id]; ok {
			return date
		}
	}
	for _, contract := range reviewContracts {
		if contract.ID == id {
			return p.legacyContractDate(contract.LegacyField)
		}
	}
	return ""
}

// legacyContractDate reads a registry contract's legacy top-level key. Every
// LegacyField in the registry must have a case here; a table test walks the
// registry so a contract added without one fails instead of reading as a
// cutoff nobody applies.
func (p ReviewPolicy) legacyContractDate(field string) string {
	switch field {
	case "component_aware_adopted_at":
		return p.ComponentAwareAdoptedAt
	case "review_bundles_adopted_at":
		return p.ReviewBundlesAdoptedAt
	case "evidence_vocabulary_reconciled_at":
		return p.EvidenceVocabularyReconciledAt
	case "explicit_judgment_adopted_at":
		return p.ExplicitJudgmentAdoptedAt
	case "structural_causality_adopted_at":
		return p.StructuralCausalityAdoptedAt
	}
	return ""
}

// Where a contract's adoption date comes from. The typed policy renders an
// absent key and an explicitly empty one identically, so these are read from
// the raw document.
const (
	ContractAdoptionAbsent      = "absent"
	ContractAdoptionMap         = "map"
	ContractAdoptionMapEmpty    = "map-explicit-empty"
	ContractAdoptionLegacy      = "legacy"
	ContractAdoptionLegacyEmpty = "legacy-explicit-empty"
)

// ContractAdoptionSource reports how a policy declares one contract's adoption.
// LegacyShadowed is true when a legacy key is present but the map entry is the
// one in force.
type ContractAdoptionSource struct {
	Contract       string `json:"contract"`
	Source         string `json:"source"`
	Date           string `json:"date,omitempty"`
	LegacyField    string `json:"legacy_field,omitempty"`
	LegacyShadowed bool   `json:"legacy_shadowed,omitempty"`
}

// ContractAdoptionSourceOf classifies the raw review policy's declaration for
// a registered contract.
func ContractAdoptionSourceOf(raw []byte, id string) (ContractAdoptionSource, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		return ContractAdoptionSource{}, err
	}
	out := ContractAdoptionSource{Contract: id, Source: ContractAdoptionAbsent, LegacyField: LegacyContractField(id)}
	var legacy *string
	if out.LegacyField != "" {
		if value, ok := doc[out.LegacyField]; ok {
			var date string
			if err := json.Unmarshal(value, &date); err != nil {
				return ContractAdoptionSource{}, fmt.Errorf("pose: %s must be a string", out.LegacyField)
			}
			legacy = &date
		}
	}
	if value, ok := doc["contract_adoptions"]; ok {
		var adoptions map[string]string
		if err := json.Unmarshal(value, &adoptions); err != nil {
			return ContractAdoptionSource{}, fmt.Errorf("pose: contract_adoptions must map ids to dates")
		}
		if date, ok := adoptions[id]; ok {
			out.Date = date
			out.Source = ContractAdoptionMap
			if date == "" {
				out.Source = ContractAdoptionMapEmpty
			}
			out.LegacyShadowed = legacy != nil
			return out, nil
		}
	}
	if legacy != nil {
		out.Date = *legacy
		out.Source = ContractAdoptionLegacy
		if *legacy == "" {
			out.Source = ContractAdoptionLegacyEmpty
		}
	}
	return out, nil
}

// ContractAdoptionRecorded reports whether the instance has said anything about
// this contract at all, including saying "no date". `pose update` stamps only
// what has never been recorded.
func (p ReviewPolicy) ContractAdoptionRecorded(id string) bool {
	if p.ContractAdoptions != nil {
		if _, ok := p.ContractAdoptions[id]; ok {
			return true
		}
	}
	return p.ContractAdoptedAt(id) != ""
}

// LegacyContractField is the top-level policy key that carried a contract's
// date before the registry, or "" if the contract never had one. A caller that
// needs to tell an absent legacy field from one deliberately set to "" has to
// look at the raw document, because the typed struct renders both as empty.
func LegacyContractField(id string) string {
	for _, contract := range reviewContracts {
		if contract.ID == id {
			return contract.LegacyField
		}
	}
	return ""
}

type scopeCompletionReader func(ScopeRef) (bool, error)

// reviewCompletedBeforeContract is the shared half of every exemption: the
// scope is done, and the review predates the date this instance received the
// contract. The per-contract conditions stay with their own functions.
func reviewCompletedBeforeContract(lifecycleDone scopeCompletionReader, scope ScopeRef, policy ReviewPolicy, contractID, reviewedAt string) bool {
	if !reviewPredatesAdoption(policy.ContractAdoptedAt(contractID), reviewedAt) {
		return false
	}
	done, err := lifecycleDone(scope)
	return err == nil && done
}

// evidenceVocabularyLegacyExempt keeps a completed scope's approval when the
// only thing that changed under it is which class name a criterion asks for.
//
// A criterion's evidence classes are read from the profile as it is today, not
// as it was when the review happened, so reconciling a profile to classes a
// check can actually emit retroactively invalidates every closeout that cited
// the old name. In POSE's own repository that was 54 of them — work that was
// genuinely reviewed, failing because `test` became `unit, integration, e2e`.
//
// This mirrors componentAwareLegacyAttemptExempt exactly, which exists for the
// same reason one contract change earlier. It is dated and opt-in, so it cannot
// silently excuse a review recorded after the reconciliation, and it is bounded
// to scopes already done: an open scope is re-reviewed anyway.
func evidenceVocabularyLegacyExempt(lifecycleDone scopeCompletionReader, scope ScopeRef, policy ReviewPolicy, attempt ReviewAttempt) bool {
	return reviewCompletedBeforeContract(lifecycleDone, scope, policy, "evidence-vocabulary", attempt.ReviewedAt)
}

// explicitJudgmentLegacyExempt waives the plan-digest comparison for a scope
// already done whose review predates criterion kinds. It waives nothing else:
// the criteria, the tools and the independence requirement all still stand, and
// an open scope is re-prepared and re-reviewed as it should be.
func explicitJudgmentLegacyExempt(lifecycleDone scopeCompletionReader, scope ScopeRef, policy ReviewPolicy, attempt ReviewAttempt) bool {
	return reviewCompletedBeforeContract(lifecycleDone, scope, policy, "explicit-judgment", attempt.ReviewedAt)
}

// bundleContractExempt answers the same question as reviewCompletedBeforeContract
// for a scope that has a sealed bundle, from the bundle instead of from the date.
//
// A bundle that names the contracts in force when it was sealed settles this
// permanently: the contract either governed it or did not, and no later edit to
// `contract_adoptions` can change that. The dated rule remains only for a bundle
// sealed before the field existed, and for the legacy attempt path, which has no
// bundle at all (spec pose-bundles-seal-the-contracts-that-govern-them).
func bundleContractExempt(lifecycleDone scopeCompletionReader, scope ScopeRef, policy ReviewPolicy, bundle ReviewBundle, contractID, reviewedAt string) bool {
	governed, stamped := BundleGovernedBy(bundle, contractID)
	if !stamped {
		return reviewCompletedBeforeContract(lifecycleDone, scope, policy, contractID, reviewedAt)
	}
	if governed {
		return false
	}
	// Not governed, and still bounded to a finished scope: an open one is
	// re-reviewed anyway, and a bundle sealed before a contract existed is not a
	// licence to leave work half-reviewed under it.
	done, err := lifecycleDone(scope)
	return err == nil && done
}

// reviewPredatesAdoption reports whether a review was recorded before the
// instance received a contract, given the date it recorded for that contract.
//
// The stamp is a date, not an instant, and it names the day the contract
// arrived. A review recorded at 09:00 on that day happened before the 15:00
// update that delivered it, so the cutoff is the end of the stamped day rather
// than its midnight — a midnight cutoff would fail exactly the same-day work
// the exemption promises to keep.
//
// An absent or unparseable date exempts nothing. The waiver has to be something
// the instance said, never a parsing accident.
func reviewPredatesAdoption(stamped, reviewedAt string) bool {
	if stamped == "" {
		return false
	}
	adopted, err := time.Parse(time.DateOnly, stamped)
	if err != nil {
		return false
	}
	reviewed, err := time.Parse(time.RFC3339, reviewedAt)
	if err != nil {
		return false
	}
	return reviewed.Before(adopted.AddDate(0, 0, 1))
}

func componentAwareLegacyAttemptExempt(lifecycleDone scopeCompletionReader, scope ScopeRef, policy ReviewPolicy, attempt ReviewAttempt) bool {
	// The extra condition is this contract's own: an attempt that already
	// carries a plan digest was recorded under component-aware planning, so it
	// is not legacy however old it is.
	if !policy.ComponentAware || attempt.PlanDigest != "" {
		return false
	}
	return reviewCompletedBeforeContract(lifecycleDone, scope, policy, "component-aware", attempt.ReviewedAt)
}

func (s scopeLifecycle) reviewBundlesLegacyAttemptExempt(scope ScopeRef, policy ReviewPolicy) bool {
	adoptedAt := policy.ContractAdoptedAt("review-bundles")
	if !policy.ReviewBundles || adoptedAt == "" {
		return false
	}
	done, err := s.scopeLifecycleDone(scope)
	if err != nil || !done {
		return false
	}
	adopted, err := time.Parse(time.DateOnly, adoptedAt)
	if err != nil {
		return false
	}
	var createdAt string
	switch scope.Kind {
	case "spec":
		if sp, err := s.spec(scope.Slug); err == nil {
			createdAt = sp.CreatedAt
		}
	case "milestone":
		if rm, err := s.roadmap(scope.Roadmap); err == nil {
			createdAt = rm.CreatedAt
		}
	case "roadmap":
		if rm, err := s.roadmap(scope.Slug); err == nil {
			createdAt = rm.CreatedAt
		}
	}
	if createdAt == "" {
		return false
	}
	created, err := time.Parse(time.DateOnly, createdAt)
	if err != nil {
		return false
	}
	return created.Before(adopted)
}

const retainedCompletedReviewWarning = "completed scope retains its approved sealed review bundle attestation"

// retainedCompletedReview returns the most recently attested sealed bundle of a
// completed scope when its latest attestation still stands for it, or nil.
//
// A closed scope keeps the approval it was closed with. Its bundle stops
// matching a freshly prepared one for reasons that say nothing about the
// reviewed work: the closeout commit extends the scope's change set, so the
// next validation run seals evidence under a new provenance digest, and every
// check added to the validation matrix adds evidence the old bundle never saw.
// Both happen after every ordinary closeout. `review-check` has always applied
// this rule; `review verify` and federated acceptance, which read the scope
// through VerifyReviewBundle, did not, so a consumer saw every upstream scope
// as unreviewed after the next routine validation (spec
// review-verify-retains-completed-scopes).
//
// It also keeps an approval recorded before this engine began requiring a
// passed criterion to cite sealed evidence of a demanded class. The approval
// was not made less considered by a rule that did not exist when it was given;
// what it needs is a superseding attestation, which an operator can record
// when the work is next touched.
func retainedCompletedReview(readHistory func(scope ScopeRef, ref string, policy ReviewPolicy) (*ReviewBundle, *ReviewAttestation, []SourceLoss, []string), scope ScopeRef, ref string, policy ReviewPolicy) (*ReviewBundle, *ReviewAttestation) {
	bundle, att, _, _ := readHistory(scope, ref, policy)
	return bundle, att
}

// retainedCompletedReviewWithHistory is retainedCompletedReview and the attestation
// records of the bundle it would retain that could not be read. An approval is not
// retained over a history with a hole: the record that was lost may be a rejection
// made after it (spec pose-source-coverage-integrity), so the lost records are returned
// for the caller to report and no approval is. Nor is one retained over a child that no
// longer stands: those children are returned the same way, and a replaced bundle's
// approval is not retained, though its negative review counts (spec
// pose-review-approval-follows-children R2, R5).
func (s reviewStanding) retainedCompletedReviewWithHistory(scope ScopeRef, ref string, policy ReviewPolicy) (*ReviewBundle, *ReviewAttestation, []SourceLoss, []string) {
	bundlesRead, err := s.readBundles(ref)
	if err != nil {
		return nil, nil, []SourceLoss{{Producer: "review-bundles", Artifact: ".pose/reviews", Kind: LossReadError, Detail: err.Error()}}, nil
	}
	bundles := reviewBundleLineage(bundlesRead.Bundles)
	replaced := replacedReviewBundles(bundles)
	// A bundle of this scope that could not be read may hold a review made after any
	// approval below it: nothing is retained over it. (The bundle of the current inputs
	// is verified separately and does not come through here.)
	if lost := bundlesRead.Coverage.LossesFor(ref); len(lost) > 0 {
		return nil, nil, lost, nil
	}
	for i := range bundles {
		read, attErr := s.readAttestations(bundles[i].BundleID)
		attestations := read.Attestations
		if attErr != nil {
			// A bundle whose attestations cannot be loaded may hold a rejection made
			// after any approval below it: no approval is retained over it.
			return nil, nil, []SourceLoss{{Producer: "review-attestations", Artifact: bundles[i].BundleID, Scope: ref, AttributedBy: "bundle", Kind: LossInvalid, Detail: attErr.Error()}}, nil
		}
		if lost := read.Coverage.LossesFor(bundles[i].BundleID); len(lost) > 0 {
			return nil, nil, lost, nil
		}
		if len(attestations) == 0 {
			continue
		}
		att := attestations[len(attestations)-1]
		waiveEvidence := bundleContractExempt(s.scopeLifecycleDone, scope, policy, bundles[i], "evidence-vocabulary", att.AttestedAt)
		if !replaced[bundles[i].BundleID] && len(s.validate(bundles[i], att, waiveEvidence)) == 0 {
			bundle := bundles[i]
			if blockers := s.reviewChildBlockers(bundle.Payload.Children); len(blockers) > 0 {
				return nil, nil, nil, blockers
			}
			return &bundle, &att, nil, nil
		}
		// A later review that rejected the work or requested changes is not
		// overridden by an older approval. A later approval that no longer
		// validates — typically against an evidence rule introduced after it —
		// is not a verdict against the work, so an older standing approval
		// still counts, as it always did.
		if att.Decision == "rejected" || att.Decision == "changes-requested" {
			return nil, nil, nil, nil
		}
	}
	return nil, nil, nil, nil
}

type reviewHistory interface {
	ListReviewAttestations(bundleID string) ([]ReviewAttestation, error)
	ListReviewBundles(scope string) ([]ReviewBundle, error)
}

// latestNegativeReview returns the newest attested bundle of a scope when its
// latest attestation rejected the work or requested changes, or nil.
func latestNegativeReview(s reviewHistory, ref string) (*ReviewBundle, *ReviewAttestation) {
	bundles, err := s.ListReviewBundles(ref)
	if err != nil {
		return nil, nil
	}
	replaced := replacedReviewBundles(bundles)
	bundles = reviewBundleLineage(bundles)
	for i := range bundles {
		attestations, attErr := s.ListReviewAttestations(bundles[i].BundleID)
		if attErr != nil || len(attestations) == 0 {
			continue
		}
		att := attestations[len(attestations)-1]
		if att.Decision != "rejected" && att.Decision != "changes-requested" {
			if replaced[bundles[i].BundleID] {
				continue
			}
			return nil, nil
		}
		bundle := bundles[i]
		return &bundle, &att
	}
	return nil, nil
}

func (s scopeLifecycle) scopeLifecycleDone(scope ScopeRef) (bool, error) {
	switch scope.Kind {
	case "spec":
		sp, err := s.spec(scope.Slug)
		if err != nil {
			return false, err
		}
		return sp.Status == "done", nil
	case "milestone":
		rm, err := s.roadmap(scope.Roadmap)
		if err != nil {
			return false, err
		}
		for _, milestone := range rm.Milestones {
			if milestone.ID == scope.Milestone {
				for _, raw := range milestone.Specs {
					slug, external := s.canonicalMember(raw)
					if external {
						if !externalMemberDone(s.resolver, s.project, raw) {
							return false, nil
						}
						continue
					}
					sp, specErr := s.spec(slug)
					if specErr != nil {
						return false, specErr
					}
					if sp.Status != "done" {
						return false, nil
					}
				}
				return true, nil
			}
		}
		return false, fmt.Errorf("pose: milestone %s/%s not found", scope.Roadmap, scope.Milestone)
	case "roadmap":
		rm, err := s.roadmap(scope.Slug)
		if err != nil {
			return false, err
		}
		return rm.Status == "done", nil
	default:
		return false, nil
	}
}

func (s closeoutMembers) reviewRequiredForScope(scope ScopeRef, policy ReviewPolicy) (bool, error) {
	if !policy.Enabled {
		return false, nil
	}
	if policy.RequireReviewForLegacyDoneScopes || policy.AdoptedAt == "" {
		return true, nil
	}
	adoptedAt, err := time.Parse(time.DateOnly, policy.AdoptedAt)
	if err != nil {
		return true, nil
	}

	var createdAt, status string
	switch scope.Kind {
	case "spec":
		sp, err := s.spec(scope.Slug)
		if err != nil {
			return false, err
		}
		createdAt, status = sp.CreatedAt, sp.Status
	case "milestone":
		rm, err := s.roadmap(scope.Roadmap)
		if err != nil {
			return false, err
		}
		createdAt, status = rm.CreatedAt, rm.Status
	case "roadmap":
		rm, err := s.roadmap(scope.Slug)
		if err != nil {
			return false, err
		}
		createdAt, status = rm.CreatedAt, rm.Status
	}
	if status != "done" {
		return true, nil
	}
	created, err := time.Parse(time.DateOnly, createdAt)
	if err != nil {
		return true, nil
	}
	return !created.Before(adoptedAt), nil
}

func validateReviewEvidenceRef(files Files, root, ref string) error {
	parts := strings.SplitN(strings.TrimSpace(ref), ":", 2)
	if len(parts) != 2 || !slugPattern.MatchString(parts[0]) || strings.TrimSpace(parts[1]) == "" {
		return fmt.Errorf("invalid review evidence ref %q", ref)
	}
	if parts[0] != "report" {
		return nil
	}
	rel := filepath.Clean(filepath.FromSlash(parts[1]))
	if !filepath.IsLocal(rel) {
		return fmt.Errorf("review evidence path escapes project root: %q", ref)
	}
	// A layout-2 instance compares in the layout-1 vocabulary recorded refs
	// speak (spec pose-instance-path-resolver); a layout-1 instance compares
	// the name as written, so a layout-2-shaped namespace stays distinct
	// there (batch round 26, Round9ReportIdentity).
	name, reports := filepath.ToSlash(rel), ".pose/reports/"
	if InstanceLayoutVersion(root) >= LayoutVersion2 {
		name, reports = LayoutV1Path(name), LayoutV1Path(InstanceRel(root, "reports/"))
	}
	if !strings.HasPrefix(name, reports) {
		rel = filepath.Join(filepath.FromSlash(InstanceRel(root, "reports")), rel)
	}
	path := filepath.Join(root, rel)
	if err := validateProjectPathIn(files, root, rel); err != nil {
		return fmt.Errorf("review evidence path escapes project root: %q: %w", ref, err)
	}
	if _, err := files.Stat(path); err != nil {
		return fmt.Errorf("review evidence does not resolve: %q", ref)
	}
	return nil
}

func (s Store) GetCloseoutState(ref string) (CloseoutState, error) {
	return withGovernanceReviewReadView(s, "closeout", func(store Store) (CloseoutState, error) {
		return store.getCloseoutState(ref, true)
	}, func(state *CloseoutState, metadata *ReadViewMetadata, audit governanceReadViewAudit) {
		applyCloseoutReadView(state, metadata, ref, audit)
	})
}

func (s Store) getCloseoutState(ref string, includeFederated bool) (CloseoutState, error) {
	s = s.reviewOperation()
	scope, err := ParseScopeRef(ref)
	if err != nil {
		return CloseoutState{}, err
	}
	review, err := s.ReviewCheck(ref)
	if err != nil {
		return CloseoutState{}, err
	}
	state := CloseoutState{SchemaVersion: ReviewSchemaVersion, Scope: ref, ScopeDigest: review.ScopeDigest, Review: review, LifecycleDone: true, Blockers: append([]string{}, review.Blockers...)}
	state.VerificationBasis = "applicable-review-contract"
	if review.BundleID != "" {
		state.VerificationBasis = "sealed-review-contract"
	}
	if !review.Required {
		state.VerificationBasis = "review-not-required-under-applicable-policy"
		state.Limitations = []string{"Review is not required under the applicable policy/cutoff; this does not establish a historical execution receipt."}
	}
	var diagnostics []Diagnostic
	for _, blocker := range review.Blockers {
		diagnostics = append(diagnostics, OpaqueDiagnostic("review-blocker", DiagnosticCloseout, blocker))
	}
	block := func(d Diagnostic) {
		diagnostics = append(diagnostics, d)
		state.Blockers = append(state.Blockers, d.Message)
	}
	childStore := s
	// includeFederated=false already suppresses recursive acceptance. Keep the
	// authorized binding: clearing it makes a child borrow its parent's active
	// read view under a different Store context.
	switch scope.Kind {
	case "spec":
		sp, err := Specs(s).Get(scope.Slug)
		if err != nil {
			return state, err
		}
		state.LifecycleDone = sp.Status == "done"
		// A question the current bundle's adjudication says does not hold
		// blocks the closeout as it fails the lint (spec
		// pose-delegated-verdict-destinations R1; review round 1, B05).
		for _, message := range adjudicationBlockers(Verdicts(s).SpecAdjudications, scope.Slug) {
			block(OpaqueDiagnostic(AdjudicationDoesNotHoldCode, DiagnosticCloseout, message))
		}
		if _, findings, historyErr := Amendments(s).InspectAmendmentHistory(*sp); historyErr != nil {
			block(OpaqueDiagnostic("amendment-history-invalid", DiagnosticCloseout, "amendment history: "+historyErr.Error()))
			state.Limitations = append(state.Limitations, "Amendment history could not be verified; inspect and repair it explicitly.")
		} else {
			for _, finding := range findings {
				block(OpaqueDiagnostic("amendment-history-invalid", DiagnosticCloseout, "amendment history: "+finding))
			}
		}
	case "milestone":
		rm, err := Roadmaps(s).Get(scope.Roadmap)
		if err != nil {
			return state, err
		}
		closeoutAdopted, adoptErr := closeoutReviewPolicyAdopted(s.Root, s.fsys())
		closeoutAdopted = closeoutAdopted || adoptErr != nil
		var found bool
		for _, milestone := range rm.Milestones {
			if milestone.ID != scope.Milestone {
				continue
			}
			found = true
			for _, raw := range milestone.Specs {
				slug, external, unresolved := AggregateFor(s).CloseoutMemberTarget(raw)
				if unresolved != "" {
					block(NewDiagnostic("closeout-review-unknown", unresolved, raw))
					continue
				}
				if external {
					if s.FederatedResolver == nil {
						block(NewDiagnostic("external-member-unaccepted", "external member "+raw+" needs federated acceptance", raw))
					}
					continue
				}
				child, err := childStore.getCloseoutState("spec:"+slug, false)
				if err != nil {
					return state, err
				}
				state.Children = append(state.Children, child)
				// A roadmap may declare why a terminal member owes this milestone
				// nothing, under the legacy rule only: under an adopted closeout
				// review policy a child that is not terminal always blocks
				// (review round 12, N38).
				if !child.Terminal && !(review.Approved && !closeoutAdopted && scopeLifecycleFor(s).declaredUnreviewed(scope) != "") {
					block(NewDiagnostic("child-scope-open", "child "+child.Scope+" is not closed", child.Scope))
				}
			}
			// An exempt milestone has no review of its own to judge its exit
			// gate: an approved member review must have judged it as it reads
			// now, or the close is blocked; the review stays dispensed. This
			// holds for one member too: a done spec sealed before the gate
			// existed never gains it (review round 6, N21).
			if decision := review.CloseoutReview; decision != nil && !decision.Required && strings.TrimSpace(milestone.ExitGate) != "" && !review.Approved && !reviewHistoryReaderFor(s).exitGateJudgedByMember(rm.Slug, milestone, state.Children) {
				block(NewDiagnostic("milestone-exit-gate-unjudged", "the exit gate of "+ref+" is judged by no approved review: seal and review the member that carries it (the only member, or the last one once every other member is closed), or review the milestone itself (`pose review bundle "+ref+" --seal`)", ref))
			}
			break
		}
		if !found {
			return state, fmt.Errorf("pose: milestone %s/%s not found", scope.Roadmap, scope.Milestone)
		}
	case "roadmap":
		rm, err := Roadmaps(s).Get(scope.Slug)
		if err != nil {
			return state, err
		}
		state.LifecycleDone = rm.Status == "done"
		for _, milestone := range rm.Milestones {
			child, err := childStore.getCloseoutState("milestone:"+rm.Slug+"/"+milestone.ID, false)
			if err != nil {
				return state, err
			}
			state.Children = append(state.Children, child)
			if !child.Terminal {
				block(NewDiagnostic("child-scope-open", "child "+child.Scope+" is not closed", child.Scope))
			}
		}
	}
	if includeFederated && s.FederatedResolver != nil && (scope.Kind == "roadmap" || scope.Kind == "milestone") {
		var acceptance FederatedRoadmapAcceptanceReport
		var err error
		if scope.Kind == "milestone" {
			acceptance, err = AcceptanceFor(s).FederatedMilestoneAcceptance(s.FederatedProjectID, scope.Roadmap, scope.Milestone, *s.FederatedResolver)
		} else {
			acceptance, err = AcceptanceFor(s).FederatedRoadmapAcceptance(s.FederatedProjectID, scope.Slug, *s.FederatedResolver)
		}
		if err != nil {
			return state, err
		}
		state.FederatedAcceptance = &acceptance
		if !acceptance.Ready {
			for _, blocker := range acceptance.Blockers {
				block(OpaqueDiagnostic("federated-acceptance-blocker", DiagnosticCloseout, blocker))
			}
		}
	}
	if includeFederated && s.FederatedResolver != nil && scope.Kind == "spec" {
		acceptance, applies, err := AcceptanceFor(s).FederatedSpecAcceptance(s.FederatedProjectID, scope.Slug, *s.FederatedResolver)
		if err != nil {
			return state, err
		}
		if applies {
			state.FederatedAcceptance = &acceptance
			if !acceptance.Ready {
				for _, blocker := range acceptance.Blockers {
					block(OpaqueDiagnostic("federated-acceptance-blocker", DiagnosticCloseout, blocker))
				}
			}
		}
	}
	closeOwed := false
	if scope.Kind == "milestone" || scope.Kind == "roadmap" {
		if policy, policyErr := ReviewSettingsFor(s).GetReviewPolicy(); policyErr == nil && policy.CloseoutReviewAdopted() {
			receipt, receiptErr := Receipts(s).ReadCloseoutReceipt(ref)
			if receiptErr != nil {
				block(OpaqueDiagnostic("closeout-receipt-invalid", DiagnosticCloseout, receiptErr.Error()))
			}
			state.CloseoutReceipt = receipt
			if decision := review.CloseoutReview; decision != nil && receipt == nil && receiptErr == nil {
				// Terminal members make the scope eligible, never closed: the
				// explicit close publishes the receipt that makes it terminal.
				closeOwed = true
				for _, diagnostic := range decision.Diagnostics {
					block(NewDiagnostic("closeout-review-unknown", diagnostic, ref))
				}
			}
			if review.CloseoutReview == nil && receipt == nil && scope.Kind == "roadmap" && state.LifecycleDone && review.Required && !review.Approved {
				diagnostics = append(diagnostics, NewDiagnostic("closeout-receipt-incomplete", "roadmap "+scope.Slug+" is done with neither an approved review nor a closeout receipt; `pose close "+ref+"` verifies its inputs again and publishes the receipt", ref))
			}
		}
	}
	state.CloseRequired = closeOwed
	if scope.Kind == "roadmap" && state.CloseoutReceipt != nil {
		// A receipt stands for its cut criteria only while they still hold:
		// the shared terminal path checks them, as the roadmap gate does.
		for _, blocker := range roadmapCriteriaBlockers(s.Root, s.fsys(), DeliveryFor(s).GetDeliveryIntegrity, scope.Slug) {
			block(NewDiagnostic("closeout-receipt-gate-failed", blocker, ref))
		}
	}
	// An exemption under the adopted policy leaves the review no blockers to
	// remove; only the legacy path strips review-only messages, by text.
	if !review.Required && review.CloseoutReview == nil {
		state.Blockers = removeReviewOnlyBlockers(state.Blockers)
		kept := diagnostics[:0]
		for _, d := range diagnostics {
			if len(removeReviewOnlyBlockers([]string{d.Message})) == 1 {
				kept = append(kept, d)
			}
		}
		diagnostics = kept
	}
	if review.Required && !review.Approved {
		diagnostics = append(diagnostics, NewDiagnostic("review-not-approved", "review of "+ref+" is not approved", ref))
	}
	if !state.LifecycleDone && scope.Kind != "milestone" {
		block(NewDiagnostic("lifecycle-not-done", "lifecycle status is not done", ref))
	}
	// Governed effects (spec pose-governed-effect-enforcement): under the
	// adopted capability, an unsatisfied action request restricting closeout
	// keeps the scope from being terminal, so close refuses through every
	// surface that asks this function.
	if scope.Kind == "spec" {
		if adopted, adoptErr := ReviewSettingsFor(s).AgencyReadinessAdopted(); adoptErr == nil && adopted {
			restrictions, restrictErr := s.GovernedEffectRestrictions(PhaseCloseout, []string{scope.Slug})
			if restrictErr != nil {
				return state, restrictErr
			}
			for _, o := range restrictions {
				block(governedEffectDiagnostic(o, PhaseCloseout, ref))
			}
		}
	}
	state.Blockers = uniqueSorted(state.Blockers)

	selected := reviewcap.Selection{Ref: ref, Kind: scope.Kind, Slug: scope.Slug, Roadmap: scope.Roadmap,
		Blocked: len(state.Blockers) > 0, Required: review.Required, Approved: review.Approved,
		LifecycleDone: state.LifecycleDone, CloseRequired: closeOwed,
		HasChildren: len(state.Children) > 0, FederatedBlocked: state.FederatedAcceptance != nil && !state.FederatedAcceptance.Ready}
	for _, child := range state.Children {
		if !child.Terminal {
			selected.ChildPending = true
			selected.ChildScope = child.Scope
			selected.ChildAction = child.NextAction
			break
		}
	}
	// Human text follows encounter order. Typed refs follow sorted diagnostics.
	selected.Request, selected.RequestPending = pendingCloseoutRequest(diagnostics)
	SortDiagnostics(diagnostics)
	state.Diagnostics = dedupeDiagnostics(diagnostics)
	selected.StepRequest, selected.StepPending = pendingCloseoutRequest(state.Diagnostics)
	verdict := reviewcap.Decide(selected)
	state.Terminal = verdict.Terminal
	state.NextAction = verdict.Action
	state.NextStep = &Diagnostic{Domain: DiagnosticCloseout, Code: verdict.Code, Refs: verdict.Refs, Message: verdict.Action}
	return state, nil
}

func pendingCloseoutRequest(items []Diagnostic) (string, bool) {
	for _, d := range items {
		if d.Code == "action-request-pending" && len(d.Refs) > 1 {
			return d.Refs[1], true
		}
	}
	return "", false
}

func dedupeDiagnostics(items []Diagnostic) []Diagnostic {
	seen := map[string]bool{}
	out := make([]Diagnostic, 0, len(items))
	for _, d := range items {
		key := d.Code + "|" + strings.Join(d.Refs, ",") + "|" + d.Message
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, d)
	}
	return out
}

// GetCloseoutStateWithFederatedAcceptance adds the current cross-project
// roadmap snapshot to roadmap and milestone closeout. The caller supplies the
// already-authorized resolver so the Store never widens its own project scope.
func (s Store) GetCloseoutStateWithFederatedAcceptance(ref, projectID string, resolver ArtifactResolver) (CloseoutState, error) {
	s.FederatedProjectID = projectID
	s.FederatedResolver = &resolver
	return s.GetCloseoutState(ref)
}

// milestoneMember reads a milestone member. An unqualified member, or one
// qualified with this store's own project, is a local spec slug. A member of
// another project is external: local closeout cannot read it, and only
// federated acceptance, with its source proof, may judge it. Callers without
// a federated resolver must fail closed on an external member.
func milestoneMember(projectID string, raw string) (string, bool) {
	ref, err := ParseArtifactRef(raw)
	if err == nil && ref.Project == "" && ref.Kind == "spec" && ref.Milestone == "" {
		// `spec:<slug>` and `<slug>` name the same local member.
		return ref.Slug, false
	}
	if err != nil || ref.Project == "" {
		return raw, false
	}
	if projectID != "" && ref.Project == projectID && ref.Kind == "spec" {
		return ref.Slug, false
	}
	return "", true
}

// externalMemberDone reports an external member done only when an
// authorized federated resolver resolves it to a done spec.
func externalMemberDone(resolver *ArtifactResolver, projectID string, raw string) bool {
	if resolver == nil {
		return false
	}
	resolved := resolver.Resolve(projectID, raw)
	return resolved.Resolved && resolved.Status == "done"
}

func removeReviewOnlyBlockers(blockers []string) []string {
	out := blockers[:0]
	for _, blocker := range blockers {
		if strings.Contains(blocker, "review") || strings.Contains(blocker, "criterion") || strings.Contains(blocker, "finding") {
			continue
		}
		out = append(out, blocker)
	}
	return out
}

type reviewStanding struct {
	readAttestations    func(bundleID string) (ReviewAttestationsRead, error)
	readBundles         func(scope string) (ReviewBundlesRead, error)
	childReviewStanding func(ref string, parentDone bool) string
	scopeLifecycleDone  func(scope ScopeRef) (bool, error)
	validate            attestationValidator
}

func reviewStandingFor(s Store) reviewStanding {
	return reviewStanding{
		readAttestations:    ReviewArchiveFor(s).ReadReviewAttestations,
		readBundles:         ReviewArchiveFor(s).ReadReviewBundles,
		childReviewStanding: verificationFor(s).childReviewStanding,
		scopeLifecycleDone:  scopeLifecycleFor(s).scopeLifecycleDone,
		validate:            attestationChecksFor(s).validateBundleAttestationWith,
	}
}

// Use the same canonical membership for local status and external acceptance.
type scopeLifecycle struct {
	closeoutMembers
	project  string
	resolver *ArtifactResolver
	list     func(string, string) ([]Spec, error)
}

func scopeLifecycleFor(s Store) scopeLifecycle {
	return scopeLifecycle{
		closeoutMembers: closeoutMembersFor(s),
		project:         s.FederatedProjectID,
		resolver:        s.FederatedResolver,
		list:            Specs(s).List,
	}
}

type evaluationAssurance struct {
	describeReviewAssurance func(ReviewBundle, *ReviewAttestation) ReviewAssurance
	loadBundle              func(string) (ReviewBundle, error)
	listReviewAttestations  func(string) ([]ReviewAttestation, error)
	getReviewPolicy         func() (ReviewPolicy, error)
}

func evaluationAssuranceFor(s Store) evaluationAssurance {
	return evaluationAssurance{
		describeReviewAssurance: s.DescribeReviewAssurance,
		loadBundle:              Evidence(s).LoadReviewBundle,
		listReviewAttestations:  ReviewArchiveFor(s).ListReviewAttestations,
		getReviewPolicy:         ReviewSettingsFor(s).GetReviewPolicy,
	}
}
