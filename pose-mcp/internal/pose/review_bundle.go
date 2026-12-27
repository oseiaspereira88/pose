package pose

// Review bundles provide the fixed review subject described by
// ADR 2026-08-13-sealed-review-bundles-and-attestations. A bundle hashes only
// governed semantic inputs. Its attestation is a separate immutable artifact,
// so recording approval and applying closeout cannot invalidate that approval.

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const ReviewBundleSchemaVersion = 1

// ReviewAttestationSchemaVersion is the schema new review attestations are
// written in. Version 2 states, in a run-backed attestation's run
// reference, the reviewer level its run proved, signed with the rest;
// version 1 records, which never state it, are still read (batch round 31,
// N807).
const ReviewAttestationSchemaVersion = 2
const maxReviewBundleBytes = 4 << 20

type ReviewBundleInput struct {
	Kind   string `json:"kind"`
	Path   string `json:"path,omitempty"`
	Digest string `json:"digest,omitempty"`
	Reason string `json:"reason"`
}

type ReviewBundleScope struct {
	Ref        string              `json:"ref"`
	Kind       string              `json:"kind"`
	Slug       string              `json:"slug,omitempty"`
	Roadmap    string              `json:"roadmap,omitempty"`
	Milestone  string              `json:"milestone,omitempty"`
	DependsOn  []string            `json:"depends_on,omitempty"`
	Remediates []string            `json:"remediates,omitempty"`
	Supersedes string              `json:"supersedes,omitempty"`
	Components []string            `json:"components,omitempty"`
	Deliveries []string            `json:"deliveries,omitempty"`
	Sections   []ReviewBundleInput `json:"sections"`
}

type ReviewBundleSubjectEntry struct {
	Action  string `json:"action"`
	Path    string `json:"path,omitempty"`
	OldPath string `json:"old_path,omitempty"`
	NewPath string `json:"new_path,omitempty"`
	Class   string `json:"class"`
	Digest  string `json:"digest,omitempty"`
	Reason  string `json:"reason"`
}

// ReviewBundleRangeObservation records what a change set's commit range spans,
// as distinct from what it attributes.
//
// A change set resolved from trailers takes its paths from the commits that
// carry the trailer, which is exact. Its Base and Head, however, describe a
// range, and that range spans whatever else was committed in between. Reading
// Base..Head as "the changes of this spec" is therefore wrong whenever work on
// two specs interleaved, and nothing said so.
type ReviewBundleRangeObservation struct {
	ChangeSet string `json:"change_set"`
	// State is `clean`, `contaminated` or `unknown`. Unknown is not clean: it
	// means the range could not be counted here, and saying so is the point.
	State               string `json:"state"`
	AttributedCommits   int    `json:"attributed_commits"`
	RangeCommits        int    `json:"range_commits,omitempty"`
	UnattributedCommits int    `json:"unattributed_commits,omitempty"`
	// UnattributedSpecs names the specs whose POSE-Spec trailer is on a
	// commit the range spans but this change set does not attribute, and
	// UntrailedCommits counts those that carry no trailer at all, so the
	// reviewer knows whose work the range also holds.
	UnattributedSpecs []string `json:"unattributed_specs,omitempty"`
	UntrailedCommits  int      `json:"untrailed_commits,omitempty"`
	Reason            string   `json:"reason,omitempty"`
}

type ReviewBundleSubject struct {
	ChangeSets []string `json:"change_sets"`
	Base       string   `json:"base,omitempty"`
	Head       string   `json:"head,omitempty"`
	// CheckoutHead is the commit the sealed checkout is made at when it
	// differs from Head: the sealing head, when its tree differs from Head's
	// only in derived administrative records, such as the index that
	// records the validation the bundle is reviewed against (spec
	// pose-review-subject-includes-its-index R1).
	CheckoutHead string `json:"checkout_head,omitempty"`
	// ImplementationDigest identifies the implementation content alone: the
	// attributed change sets, the range they resolve to and the ordered
	// manifest of entries. It is computed from the subject and nothing else.
	//
	// The bundle digest covers this, the plan and the evidence. Anything that
	// observes the implementation — a structural assessment, a receipt, a cache
	// key — anchors here instead, so the graph stays a DAG:
	// implementation -> assessment -> plan -> bundle -> attestation. An
	// assessment that keyed on the bundle containing it would be defining
	// itself in terms of its own output.
	ImplementationDigest string                     `json:"implementation_digest,omitempty"`
	PatchDigest          string                     `json:"patch_digest"`
	TreeDigest           string                     `json:"tree_digest"`
	Entries              []ReviewBundleSubjectEntry `json:"entries"`
	// Attribution narrows each path to what this scope's own commits changed
	// (see ReviewBundlePathAttribution). It is not implementation identity, so
	// the implementation, patch and tree digests leave it out; it is sealed with
	// the rest of the payload. Absent on bundles sealed before it existed, and
	// whenever Git could not answer: the structural assessment then compares
	// Base and Head.
	Attribution []ReviewBundlePathAttribution `json:"attribution,omitempty"`
}

type ReviewBundlePlan struct {
	DelegatedRunProofRequired bool     `json:"delegated_run_proof_required,omitempty"`
	Limitations               []string `json:"limitations,omitempty"`
	// AcceptedLimits seals the residual limits the scope's spec declares, so
	// the brief and the conclusion read them from the bundle (spec
	// pose-review-declared-threat-model). Omitted when none, so every other
	// bundle keeps its digest.
	AcceptedLimits []ReviewAcceptedLimit `json:"accepted_limits,omitempty"`
	// JudgedFollowUps seals the open follow-ups of the scope's spec that say
	// why they wait, for the brief (spec
	// pose-review-brief-lists-judged-follow-ups R1). Omitted when none, so
	// every other bundle keeps its digest.
	JudgedFollowUps []ReviewJudgedFollowUp `json:"judged_follow_ups,omitempty"`
	// ReviewerFloor seals the plan's floor for a delegated agent review
	// (spec pose-reviewer-independence-levels R1).
	ReviewerFloor string                `json:"reviewer_floor,omitempty"`
	PlanDigest    string                `json:"plan_digest"`
	Independence  string                `json:"independence"`
	Components    []ReviewPlanComponent `json:"components"`
	Criteria      []ReviewPlanCriterion `json:"criteria"`
	Tools         []ReviewPlanTool      `json:"tools"`
	// SelectedProfiles records which components each profile was selected for.
	// A criterion names the profiles it came from, and without this mapping the
	// sealed subject cannot say which components that criterion answers for —
	// so evidence could only be matched by reference and class, never by where
	// it came from. Re-reading it from the current policy at verification time
	// would judge an immutable bundle by today's selection, which is the whole
	// thing sealing exists to prevent.
	SelectedProfiles []ReviewPlanProfile `json:"selected_profiles,omitempty"`
	// CloseoutReview seals the closeout-review@1 decision an aggregate scope
	// was reviewed under (spec pose-closeout-review-policy-by-cost-benefit).
	// Nil on every bundle sealed before adoption, which is how such a bundle
	// proves a closure from before the policy.
	CloseoutReview *CloseoutReviewDecision `json:"closeout_review,omitempty"`
	// Structure seals the material structural facts the plan observed, so the
	// mapping obligation is fixed at seal time. Recomputing it at verification
	// would let a later detector improvement retroactively block an approved
	// review; sealing it means a changed observation changes the plan digest and
	// the review goes stale, which is the mechanism this engine already has for
	// "the thing you approved is not the thing in front of me". Everything in it
	// is content-derived, so it carries no provider ref into bundle identity.
	Structure *ReviewPlanStructure `json:"structure,omitempty"`
	// Band is sealed only under the causality-closeout contract, which raises
	// obligations for elevated and critical plans; omitted otherwise so every
	// other bundle keeps its digest.
	Band string `json:"band,omitempty"`
}

type ReviewBundleEvidence struct {
	ID            string `json:"id"`
	Module        string `json:"module,omitempty"`
	Check         string `json:"check"`
	EvidenceClass string `json:"evidence_class"`
	Outcome       string `json:"outcome"`
	// SubjectDigest is the semantic implementation identity observed by a
	// derived producer that is not itself a commit-based validation. It keeps
	// the observation current across provider-ref/derived-only movement while
	// still binding the evidence to the sealed subject content.
	SubjectDigest string `json:"subject_digest,omitempty"`
	// SubjectObservation is `observed`, `carried-forward` or `unknown`, and is
	// sealed rather than inferred later. A result that names no commit is
	// unknown, never current: an absent fingerprint is a gap in what we know,
	// and reading it as agreement is how a check that never saw this change
	// comes to stand for it.
	SubjectObservation string `json:"subject_observation,omitempty"`
	GitHead            string `json:"git_head,omitempty"`
	ProvenanceDigest   string `json:"provenance_digest,omitempty"`
	Report             string `json:"report,omitempty"`
}

// ReviewEvidenceObservation classifies one sealed result against the subject
// head it is sealed beside.
func ReviewEvidenceObservation(subjectHead string, evidence ReviewBundleEvidence) string {
	if evidence.GitHead == "" || subjectHead == "" {
		return "unknown"
	}
	if evidence.GitHead == subjectHead {
		return "observed"
	}
	return "carried-forward"
}

// ReviewEvidenceObservationForSubject prefers the semantic subject identity
// for derived evidence and retains the commit-based compatibility path for
// ordinary validation results.
func ReviewEvidenceObservationForSubject(subject ReviewBundleSubject, evidence ReviewBundleEvidence) string {
	if evidence.SubjectDigest != "" {
		if subject.ImplementationDigest == "" {
			return "unknown"
		}
		if evidence.SubjectDigest == subject.ImplementationDigest {
			return "observed"
		}
		return "carried-forward"
	}
	return ReviewEvidenceObservation(subject.Head, evidence)
}

type ReviewBundleChild struct {
	Scope        string `json:"scope"`
	BundleID     string `json:"bundle_id"`
	BundleDigest string `json:"bundle_digest"`
}

type ReviewBundlePayload struct {
	Scope    ReviewBundleScope      `json:"scope"`
	Subject  ReviewBundleSubject    `json:"subject"`
	Plan     ReviewBundlePlan       `json:"plan"`
	Evidence []ReviewBundleEvidence `json:"evidence"`
	// GoverningContracts are the governance contracts in force when this bundle
	// was sealed, so verification judges it by the rules that existed then
	// rather than by an editable date in today's policy
	// (spec pose-bundles-seal-the-contracts-that-govern-them).
	//
	// A bundle sealed before this field existed carries none, and is read by the
	// dated rule it was always read by. That is the only thing the dates are
	// for now.
	GoverningContracts []string                  `json:"governing_contracts,omitempty"`
	FederatedManifest  *FederatedRoadmapManifest `json:"federated_manifest,omitempty"`
	// Basis seals the contract-node digest of each spec in scope, only under
	// the causality-closeout contract: a material R/A/D change makes the
	// review stale (spec pose-abm-causality-attestation).
	Basis map[string]string `json:"basis,omitempty"`
	// Gates are the two closeout settings that depend on policy, frozen at seal
	// time for the same reason the contracts are: read live, a flag flipped
	// today would approve a closeout recorded years ago
	// (spec pose-bundle-findings-take-the-contract-the-legacy-path-had).
	// A pointer, not a value: `omitempty` does nothing for a struct, so a value
	// here serialised as `"gates":{}` in every payload and changed the digest of
	// every bundle already sealed. Nil means the bundle predates the field; a
	// pointer to an empty struct means it was sealed with the defaults, and the
	// two are different facts.
	Gates          *ReviewBundleGates  `json:"gates,omitempty"`
	Children       []ReviewBundleChild `json:"children,omitempty"`
	ConsumedInputs []ReviewBundleInput `json:"consumed_inputs"`
	// Implementation is who produced the subject, as the sealing session
	// declared or was detected to be (spec pose-delegation-routing R1). It is
	// sealed, so it cannot be edited after the fact, but it is not content: a
	// preparation never carries it, and a sealed bundle matches a preparation
	// when they are equal apart from it (see sealedBundleMatches). Nil means the
	// bundle predates the field and its implementation is read from the policy
	// (R4).
	Implementation *ReviewBundleImplementation `json:"implementation,omitempty"`
}

// ReviewBundleGates are the policy-dependent parts of the closeout contract.
// The rest of it — a finding needing a severity, an action, a disposition the
// engine knows, and an accepted risk needing an owner, a rationale and a review
// date — is not configuration and is not sealed.
type ReviewBundleGates struct {
	AllowApprovedWithReservations bool     `json:"allow_approved_with_reservations,omitempty"`
	AcceptedRiskSeverities        []string `json:"accepted_risk_severities,omitempty"`
	// AllowCriterionReuse is sealed for the same reason: reuse carries a prior
	// disposition into this attestation, and whether that was permitted is a
	// property of the review, not of the policy as it stands today
	// (spec pose-reuse-is-sealed-signing-stays-live).
	AllowCriterionReuse bool `json:"allow_criterion_reuse,omitempty"`
	// IdentityAssurance is sealed for the same reason as the rest: whether this
	// review had to prove the reviewer's identity, or could declare it, is a
	// property of the review and not of the policy as it stands today.
	IdentityAssurance string `json:"identity_assurance,omitempty"`
}

// SealedGates returns the gates sealed into the bundle, or the conservative
// defaults when it predates the field: reservations refused, no risk severity
// accepted, no criterion reuse. That is exactly what this path enforced before
// the gates existed, so no bundle already sealed changes verdict.
//
// Identity assurance is the one gate whose conservative default is the weaker
// value. A bundle sealed before the field existed was reviewed under an engine
// where a prefix was the only identity there was; reading its absence as
// `verified` would retroactively claim a proof that was never asked for, and
// fail every review already recorded.
func (p ReviewBundlePayload) SealedGates() ReviewBundleGates {
	if p.Gates == nil {
		return ReviewBundleGates{IdentityAssurance: ReviewIdentityAssuranceDeclared}
	}
	gates := *p.Gates
	if gates.IdentityAssurance == "" {
		gates.IdentityAssurance = ReviewIdentityAssuranceDeclared
	}
	return gates
}

// BundleGovernedBy reports whether the contract governed this bundle, and
// whether the bundle says so at all. An unstamped bundle answers `false, false`
// and its caller falls back to the dated reading.
func BundleGovernedBy(bundle ReviewBundle, contractID string) (governed, stamped bool) {
	if len(bundle.Payload.GoverningContracts) == 0 {
		return false, false
	}
	for _, id := range bundle.Payload.GoverningContracts {
		if id == contractID {
			return true, true
		}
	}
	return false, true
}

// governingContractsAtSeal is every contract this engine knows. A bundle sealed
// now is held to all of them; one sealed by an engine that did not know a
// contract never lists it, and is never retroactively held to it. That is the
// property the adoption date could not have, because a date can be edited after
// the fact and this cannot.
func governingContractsAtSeal() []string {
	ids := []string{}
	for _, contract := range ReviewContracts() {
		ids = append(ids, contract.ID)
	}
	sort.Strings(ids)
	return ids
}

type ReviewBundle struct {
	SchemaVersion  int                 `json:"schema_version"`
	BundleID       string              `json:"bundle_id"`
	BundleDigest   string              `json:"bundle_digest"`
	State          string              `json:"state"`
	SealedAt       string              `json:"sealed_at,omitempty"`
	Payload        ReviewBundlePayload `json:"payload"`
	ExcludedInputs []ReviewBundleInput `json:"excluded_inputs,omitempty"`
	// RangeObservations sit outside the payload, so outside the digest.
	//
	// They describe the repository around the change — how many commits the
	// attributed range spans — and that moves whenever anything else is
	// committed or reindexed. Sealing it would make an unrelated commit stale a
	// review of content that did not move, which is the invalidation rule this
	// contract exists to keep narrow. They are diagnostics, recomputed on every
	// preparation, like the warnings beside them.
	RangeObservations []ReviewBundleRangeObservation `json:"range_observations,omitempty"`
	Warnings          []string                       `json:"warnings,omitempty"`
	Blockers          []string                       `json:"blockers,omitempty"`
	Path              string                         `json:"path,omitempty"`
}

type ReviewAttestationReuse struct {
	Mode            string `json:"mode,omitempty"`
	Criterion       string `json:"criterion"`
	FromAttestation string `json:"from_attestation"`
	InputDigest     string `json:"input_digest"`
}

type ReviewAttestationSignature struct {
	Issuer    string `json:"issuer"`
	Subject   string `json:"subject"`
	Algorithm string `json:"algorithm"`
	PublicKey string `json:"public_key"`
	Signature string `json:"signature"`
}

// ReviewAuthorityClaim is what an authorized issuer asserts about who reviewed,
// bound to the exact bundle they reviewed.
//
// The engine does not learn who anyone is from this. It verifies that an issuer
// it trusts, holding the grant for the role being claimed, signed a statement
// binding these principals and executions to this bundle — and that the
// statement is current and addressed to this project. Whether the issuer told
// the truth is the issuer's authority, not POSE's inference, and that boundary
// is the honest one: the alternative is a local engine claiming to know
// something no local evidence can show.
type ReviewAuthorityClaim struct {
	SchemaVersion int    `json:"schema_version"`
	Project       string `json:"project"`
	BundleDigest  string `json:"bundle_digest"`
	// Principal and Role describe the reviewer. Role is `agent` or `human`.
	Principal string `json:"principal"`
	Role      string `json:"role"`
	// ReviewExecution and ImplementationExecution are the two runs the
	// separation is about; ImplementationPrincipal is who produced the change.
	ReviewExecution         string `json:"review_execution"`
	ImplementationPrincipal string `json:"implementation_principal"`
	ImplementationExecution string `json:"implementation_execution"`
	Issuer                  string `json:"issuer"`
	IssuedAt                string `json:"issued_at"`
	ExpiresAt               string `json:"expires_at,omitempty"`
	// Audience is the project this claim was issued for. A claim replayed from
	// another project names that project here and stops being satisfied.
	Audience string `json:"audience"`
}

type ReviewAttestation struct {
	Run           *ReviewRunReference     `json:"run,omitempty"`
	SchemaVersion int                     `json:"schema_version"`
	AttestationID string                  `json:"attestation_id"`
	BundleID      string                  `json:"bundle_id"`
	BundleDigest  string                  `json:"bundle_digest"`
	Reviewer      string                  `json:"reviewer"`
	Decision      string                  `json:"decision"`
	Limitations   []string                `json:"limitations,omitempty"`
	Criteria      []ReviewCriterion       `json:"criteria"`
	Tools         []ReviewToolDisposition `json:"tools,omitempty"`
	EvidenceRefs  []string                `json:"evidence_refs,omitempty"`
	Findings      []ReviewFinding         `json:"findings"`
	Authority     *ReviewAuthorityClaim   `json:"authority,omitempty"`
	// Attribution separates who prepared, concluded, confirmed and applied
	// the review (spec pose-review-attribution-roles). Absent on every record
	// written before it, which renders as legacy-undifferentiated.
	Attribution *ReviewAttribution          `json:"attribution,omitempty"`
	ReusedFrom  []ReviewAttestationReuse    `json:"reused_from,omitempty"`
	Supersedes  string                      `json:"supersedes,omitempty"`
	Envelope    *ReviewAttestationSignature `json:"envelope,omitempty"`
	AttestedAt  string                      `json:"attested_at"`
	Path        string                      `json:"path,omitempty"`
}

type ReviewAttestationEnvelope struct {
	SchemaVersion int               `json:"schema_version"`
	Issuer        string            `json:"issuer"`
	Subject       string            `json:"subject"`
	Algorithm     string            `json:"algorithm"`
	PublicKey     string            `json:"public_key"`
	Signature     string            `json:"signature"`
	Attestation   ReviewAttestation `json:"attestation"`
}

// ReviewAttestationPendency is one answer the attestation still owes. It is
// not a disposition: nothing is written for a pending criterion, because the
// whole point is that no value stands in for the answer.
type ReviewAttestationPendency struct {
	Criterion string `json:"criterion"`
	Kind      string `json:"kind"`
	Reason    string `json:"reason"`
	// Code, Source and Condition type the pendency (spec
	// pose-typed-producer-diagnostics): which bundle owes it and what
	// satisfies it.
	Code      string `json:"code,omitempty"`
	Source    string `json:"source,omitempty"`
	Condition string `json:"condition,omitempty"`
}

// ReviewAttestationPreparation is what automation can honestly produce on its
// own: every mechanical criterion answered from sealed evidence, and an
// explicit list of what a reviewer still has to answer.
type ReviewAttestationPreparation struct {
	Attestation ReviewAttestation           `json:"attestation"`
	Pending     []ReviewAttestationPendency `json:"pending,omitempty"`
	Complete    bool                        `json:"complete"`
}

type ReviewBundleDelta struct {
	FromBundle             string   `json:"from_bundle,omitempty"`
	ToBundle               string   `json:"to_bundle"`
	ChangedComponents      []string `json:"changed_components,omitempty"`
	ChangedSections        []string `json:"changed_sections,omitempty"`
	ChangedPaths           []string `json:"changed_paths,omitempty"`
	ChangedCriteria        []string `json:"changed_criteria,omitempty"`
	ChangedEvidence        []string `json:"changed_evidence,omitempty"`
	ChangedEvidenceClasses []string `json:"changed_evidence_classes,omitempty"`
	ChangedFindings        []string `json:"changed_findings,omitempty"`
	ReusableCriteria       []string `json:"reusable_criteria,omitempty"`
	// CriterionReuse explains, per criterion, which material inputs changed
	// (spec pose-material-equivalence-reuse).
	CriterionReuse []CriterionReuseExplanation `json:"criterion_reuse,omitempty"`
}

type ReviewBundleVerification struct {
	// Round is the round of the scope the bundle is in (spec
	// pose-delegated-review-round-protocol R1, R7).
	Round                  int                `json:"round,omitempty"`
	DelegatedRuns          []ReviewRunSummary `json:"delegated_runs,omitempty"`
	DelegatedHistoryLosses []string           `json:"delegated_history_losses,omitempty"`
	Scope                  string             `json:"scope"`
	State                  string             `json:"state"`
	Bundle                 *ReviewBundle      `json:"bundle,omitempty"`
	Attestation            *ReviewAttestation `json:"attestation,omitempty"`
	Delta                  *ReviewBundleDelta `json:"delta,omitempty"`
	Fresh                  bool               `json:"fresh"`
	Approved               bool               `json:"approved"`
	NextAction             string             `json:"next_action"`
	Warnings               []string           `json:"warnings,omitempty"`
	Blockers               []string           `json:"blockers,omitempty"`
	// Assurance discloses what this record proves about its reviewer (spec
	// pose-review-assurance-disclosure).
	Assurance *ReviewAssurance `json:"assurance,omitempty"`
	// currentManifest is the manifest the scope resolves to now, which a retained
	// approval is judged against.
	currentManifest *FederatedRoadmapManifest
	// ApprovalOrigin says where the approval of a milestone with no review of its own
	// comes from: the spec it inherits, or the roadmap that declares it.
	ApprovalOrigin string `json:"approval_origin,omitempty"`
	// inherited marks a milestone that owes no review of its own: Bundle, when there is
	// one, belongs to its spec.
	inherited bool
}

// PrepareReviewBundle resolves a deterministic bundle without writing it.
func (s Store) PrepareReviewBundle(ref string) (ReviewBundle, error) {
	return s.prepareReviewBundle(ref, false)
}

// prepareReviewBundle with legacyMilestoneManifest reproduces bundles sealed
// before milestone scopes had their own federated manifest, when a milestone
// sealed the acceptance of its whole roadmap. It exists only so those sealed
// bundles keep their semantics; new bundles never use it.
func (s Store) prepareReviewBundle(ref string, legacyMilestoneManifest bool) (ReviewBundle, error) {
	in, err := s.currentReviewInputs(ref, legacyMilestoneManifest)
	if err != nil {
		return ReviewBundle{}, err
	}
	return in.preparedBundle(), nil
}

// Verification needs the current governed inputs and live diagnostics. Only
// sealing and explaining drift need a new bundle identity and sorted exclusions.
type reviewInputs struct {
	Payload            ReviewBundlePayload
	ExcludedInputs     []ReviewBundleInput
	RangeObservations  []ReviewBundleRangeObservation
	Warnings, Blockers []string
	digest             string
}

func (in reviewInputs) preparedBundle() ReviewBundle {
	return ReviewBundle{SchemaVersion: ReviewBundleSchemaVersion, State: "prepared", Payload: in.Payload, Warnings: in.Warnings, Blockers: in.Blockers, RangeObservations: in.RangeObservations, ExcludedInputs: sortedBundleInputs(in.ExcludedInputs), BundleDigest: in.digest, BundleID: "rvb-" + strings.TrimPrefix(in.digest, "sha256:")[:16]}
}

func (s Store) currentReviewInputs(ref string, legacyMilestoneManifest bool) (reviewInputs, error) {
	// One index generation for the plan and for the evidence read after it.
	if s.indexPin == nil {
		s = s.PinIndexes()
	}
	scope, err := ParseScopeRef(ref)
	if err != nil {
		return reviewInputs{}, err
	}
	plan, err := s.ReviewPlan(ref)
	if err != nil {
		return reviewInputs{}, err
	}
	bundle := reviewInputs{Warnings: uniqueSorted(append([]string{}, plan.Warnings...)), Blockers: uniqueSorted(append([]string{}, plan.Blockers...))}
	bundlePlanDigest, err := reviewBundlePlanDigest(plan)
	if err != nil {
		return reviewInputs{}, err
	}
	bundle.Payload.Plan = ReviewBundlePlan{DelegatedRunProofRequired: plan.DelegatedRunProofRequired, Limitations: append([]string(nil), plan.Limitations...), PlanDigest: bundlePlanDigest, Independence: plan.Independence, Components: append([]ReviewPlanComponent{}, plan.Components...), Criteria: append([]ReviewPlanCriterion{}, plan.Criteria...), Tools: append([]ReviewPlanTool{}, plan.Tools...), SelectedProfiles: append([]ReviewPlanProfile{}, plan.SelectedProfiles...), Structure: plan.Structure, CloseoutReview: plan.CloseoutReview, AcceptedLimits: append([]ReviewAcceptedLimit(nil), plan.AcceptedLimits...), JudgedFollowUps: append([]ReviewJudgedFollowUp(nil), plan.JudgedFollowUps...), ReviewerFloor: plan.ReviewerFloor}

	scopeProjection, excluded, err := s.reviewBundleScopeProjection(scope)
	if err != nil {
		return reviewInputs{}, err
	}
	bundle.Payload.Scope = scopeProjection
	bundle.ExcludedInputs = excluded

	graph, graphErr := s.GetDeliveryIntegrity("")
	if graphErr != nil {
		bundle.Blockers = append(bundle.Blockers, "delivery integrity is unavailable: run pose index")
	} else {
		var subjectExcluded []ReviewBundleInput
		bundle.Payload.Subject, subjectExcluded, bundle.Blockers, err = s.reviewBundleSubject(scope, bundle.Payload.Plan.Components, graph, bundle.Blockers)
		if err != nil {
			return reviewInputs{}, err
		}
		bundle.ExcludedInputs = append(bundle.ExcludedInputs, subjectExcluded...)
		bundle.Payload.Evidence = s.reviewBundleEvidence(scope, graph, bundle.Payload.Subject, bundle.Payload.Plan)
		for i := range bundle.Payload.Evidence {
			bundle.Payload.Evidence[i].SubjectObservation = ReviewEvidenceObservationForSubject(bundle.Payload.Subject, bundle.Payload.Evidence[i])
		}
		// Without a change set no evidence can be attributed: that blocker already
		// names the cause, and a second one would send the operator to re-validate.
		if !reportsMissingChangeSet(bundle.Blockers) && s.evidenceFallsShort(scope, bundle.Payload.Evidence) && s.reviewScopeRequiresValidationEvidence(scope, bundle.Payload.Plan, graph) {
			bundle.Blockers = append(bundle.Blockers, noValidationEvidenceBlocker)
		}
		bundle.Warnings = append(bundle.Warnings, staleEvidenceWarnings(bundle.Payload.Subject, bundle.Payload.Evidence)...)
		bundle.RangeObservations = s.reviewBundleRangeObservations(bundle.Payload.Subject.ChangeSets, graph)
		bundle.Warnings = append(bundle.Warnings, rangeObservationWarnings(bundle.RangeObservations)...)
	}

	if scope.Kind != "spec" {
		children, childBlockers, childErr := s.reviewBundleChildren(scope)
		if childErr != nil {
			return reviewInputs{}, childErr
		}
		bundle.Payload.Children = children
		bundle.Blockers = append(bundle.Blockers, childBlockers...)
	}

	bundle.Payload.ConsumedInputs = s.reviewBundleConsumedInputs(plan)
	bundle.Payload.GoverningContracts = governingContractsAtSeal()
	if adopted, err := s.CausalityCloseoutAdopted(); err == nil && adopted && s.causalityCloseoutExempts(scope) {
		bundle.Warnings = append(bundle.Warnings, "causality closeout not stamped: every spec in "+scope.String()+" was created before causality_closeout_adopted_at "+s.causalityCloseoutCutoff())
	} else if err == nil && adopted {
		// Stamped only on adoption, so no bundle is held to it retroactively.
		bundle.Payload.GoverningContracts = uniqueSorted(append(bundle.Payload.GoverningContracts, CausalityCloseoutContract))
		bundle.Payload.Plan.Band = plan.Band
		bundle.Payload.Basis = s.reviewScopeBasis(scope)
	}
	if s.FederatedResolver != nil && (scope.Kind == "roadmap" || scope.Kind == "milestone") {
		var report FederatedRoadmapAcceptanceReport
		var err error
		if scope.Kind == "milestone" && !legacyMilestoneManifest {
			report, err = s.FederatedMilestoneAcceptance(s.FederatedProjectID, scope.Roadmap, scope.Milestone, *s.FederatedResolver)
		} else if scope.Kind == "milestone" {
			report, err = s.FederatedRoadmapAcceptance(s.FederatedProjectID, scope.Roadmap, *s.FederatedResolver)
		} else {
			report, err = s.FederatedRoadmapAcceptance(s.FederatedProjectID, scope.Slug, *s.FederatedResolver)
		}
		if err != nil {
			return reviewInputs{}, err
		}
		bundle.Payload.FederatedManifest = &report.Manifest
	}
	if s.FederatedResolver != nil && scope.Kind == "spec" {
		report, applies, err := s.FederatedSpecAcceptance(s.FederatedProjectID, scope.Slug, *s.FederatedResolver)
		if err != nil {
			return reviewInputs{}, err
		}
		if applies {
			bundle.Payload.FederatedManifest = &report.Manifest
		}
	}
	if policy, _, policyErr := s.loadReviewPolicy(); policyErr == nil {
		bundle.Payload.Gates = &ReviewBundleGates{
			AllowApprovedWithReservations: policy.AllowApprovedWithReservations,
			AcceptedRiskSeverities:        append([]string{}, policy.AcceptedRiskSeverities...),
			AllowCriterionReuse:           policy.AllowCriterionReuse,
			IdentityAssurance:             policy.ReviewIdentityAssurance(scope.Kind),
		}
	}
	bundle.Blockers = uniqueSorted(bundle.Blockers)
	bundle.Warnings = uniqueSorted(bundle.Warnings)
	normalizeReviewBundlePayload(&bundle.Payload)
	bundle.digest, err = reviewBundlePayloadDigest(bundle.Payload)
	if err != nil {
		return reviewInputs{}, err
	}
	return bundle, nil
}

func (s Store) reviewBundleScopeProjection(scope ScopeRef) (ReviewBundleScope, []ReviewBundleInput, error) {
	projection := ReviewBundleScope{Ref: scope.String(), Kind: scope.Kind, Slug: scope.Slug, Roadmap: scope.Roadmap, Milestone: scope.Milestone, Sections: []ReviewBundleInput{}}
	excluded := []ReviewBundleInput{}
	switch scope.Kind {
	case "spec":
		sp, err := s.GetSpec(scope.Slug)
		if err != nil {
			return projection, nil, err
		}
		projection.DependsOn = append([]string{}, sp.DependsOn...)
		if err := s.ValidateRemediationLineage(*sp); err != nil {
			return projection, nil, err
		}
		projection.Remediates = append([]string{}, sp.Remediates...)
		sort.Strings(projection.Remediates)
		projection.Supersedes = sp.Supersedes
		projection.Components = append([]string{}, sp.Components...)
		projection.Deliveries = append([]string{}, sp.Delivers...)
		sort.Strings(projection.DependsOn)
		sort.Strings(projection.Components)
		sort.Strings(projection.Deliveries)
		sections := markdownLevelTwoSections(sp.Body)
		for _, name := range []string{"intent", "requirements", "technical plan", "decisions"} {
			body := sections[name]
			if body == "" {
				continue
			}
			projection.Sections = append(projection.Sections, ReviewBundleInput{Kind: "semantic-section", Path: name, Digest: digestText(body), Reason: "governed semantic review input"})
		}
		for _, name := range []string{"tasks", "validation", "final report"} {
			if sections[name] != "" {
				excluded = append(excluded, ReviewBundleInput{Kind: "derived-section", Path: name, Digest: digestText(sections[name]), Reason: "operational closeout content is verified by its own gate"})
			}
		}
		lifecyclePath, err := filepath.Rel(s.Root, sp.Path)
		if err != nil {
			return projection, nil, err
		}
		excluded = append(excluded, ReviewBundleInput{Kind: "lifecycle", Path: filepath.ToSlash(lifecyclePath), Reason: "status and completed_at do not define the reviewed semantic subject"})
	case "milestone":
		rm, err := s.GetRoadmap(scope.Roadmap)
		if err != nil {
			return projection, nil, err
		}
		content := normalizeBundleText(roadmapMilestoneSection(rm.Body, scope.Milestone))
		if content == "" {
			return projection, nil, fmt.Errorf("pose: milestone %s/%s not found", scope.Roadmap, scope.Milestone)
		}
		projection.Sections = append(projection.Sections, ReviewBundleInput{Kind: "milestone", Path: scope.Milestone, Digest: digestText(content), Reason: "governed milestone exit and cut criteria"})
	case "roadmap":
		rm, err := s.GetRoadmap(scope.Slug)
		if err != nil {
			return projection, nil, err
		}
		// Repo-relative by construction, not rm.Path (absolute — Store.Root
		// joined with the roadmap file): an absolute path bakes the sealing
		// machine's checkout location into the sealed bundle's semantic
		// identity, so the exact same content re-sealed from a different
		// checkout path (any other clone, including CI's) computes a
		// different ChangedSections key and reads as "changed" even though
		// nothing changed. Every other scope kind already avoids this
		// (spec uses section names, milestone uses the milestone ID).
		if rm.UnreviewedMilestones != "" {
			projection.Sections = append(projection.Sections, ReviewBundleInput{Kind: unreviewedMilestonesSection, Path: rm.UnreviewedMilestones, Digest: digestText(rm.UnreviewedMilestones), Reason: "the reason its roadmap gives for milestones standing without a review"})
		}
		projection.Sections = append(projection.Sections, ReviewBundleInput{Kind: "roadmap", Path: filepath.ToSlash(filepath.Join(".pose", "roadmaps", scope.Slug+".md")), Digest: digestText(normalizeBundleText(rm.Body)), Reason: "governed roadmap outcomes and ordered membership"})
	}
	return projection, excluded, nil
}

func markdownLevelTwoSections(body string) map[string]string {
	sections := map[string]string{}
	current := ""
	var lines []string
	flush := func() {
		if current != "" {
			sections[current] = normalizeBundleText(strings.Join(lines, "\n"))
		}
		lines = nil
	}
	for _, raw := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "## ") && !strings.HasPrefix(line, "### ") {
			flush()
			title := strings.TrimSpace(strings.TrimPrefix(line, "## "))
			if dot := strings.Index(title, "."); dot >= 0 && dot < 3 {
				title = strings.TrimSpace(title[dot+1:])
			}
			current = strings.ToLower(title)
			continue
		}
		if current != "" {
			lines = append(lines, strings.TrimRight(raw, " \t"))
		}
	}
	flush()
	return sections
}

func (s Store) reviewBundleSubject(scope ScopeRef, components []ReviewPlanComponent, graph DeliveryIntegrityGraph, blockers []string) (ReviewBundleSubject, []ReviewBundleInput, []string, error) {
	if len(components) == 0 {
		if ctx, err := s.resolveReviewPlanContext(scope); err == nil {
			components = ctx.Components
		}
	}
	subject := ReviewBundleSubject{ChangeSets: []string{}, Entries: []ReviewBundleSubjectEntry{}}
	excluded := []ReviewBundleInput{}
	allowedSpecs, err := s.reviewBundleScopeSpecs(scope)
	if err != nil {
		return subject, excluded, blockers, err
	}
	layout := InstanceLayoutVersion(s.Root)
	sets := []ChangeSet{}
	for _, set := range graph.ChangeSets {
		if allowedSpecs[set.Spec] {
			for _, observed := range set.Paths {
				if privateReviewPath(layout, observed.Path) || privateReviewPath(layout, observed.OldPath) || privateReviewPath(layout, observed.NewPath) {
					return subject, excluded, blockers, errReviewPrivate
				}
			}
			sets = append(sets, set)
		}
	}
	matrix, matrixErr := s.reviewMatrixLocation(sets)
	if matrixErr != nil {
		blockers = append(blockers, "review subject validation matrix: "+matrixErr.Error())
	} else if matrix != validationMatrixPath {
		// The graph belongs to the operation and may be reused by other scopes.
		for i, set := range sets {
			copied := false
			for j, p := range set.Paths {
				if p.Path == validationMatrixPath {
					if !copied {
						sets[i].Paths = append([]ObservedPath(nil), set.Paths...)
						copied = true
					}
					sets[i].Paths[j].Path = matrix
				}
			}
		}
	}
	// Every selected spec that observes a path the subject reads — whatever
	// its action, and read before reduction drops a set whose commits
	// another contains: an entry is kept once, but a removal must hold for
	// all of them (SR-R1-02, SR-R2-01, SR-R3-01). The removing spec's own
	// observation asks nothing of it.
	observers := map[string][]string{}
	for _, set := range sets {
		for _, observed := range set.Paths {
			if observed.Action == "removed" {
				continue
			}
			path := observed.Path
			if observed.Action == "renamed" {
				path = observed.NewPath
			}
			observers[path] = append(observers[path], set.Spec)
		}
	}
	sets = reduceReviewBundleChangeSets(sets)
	if len(sets) == 0 && s.milestoneOnlyExternal(scope) {
		// Every member is owned by another project: the implementation is
		// sealed through the federated manifest, with its source proof, and
		// there is no local subject to attribute.
		return subject, excluded, blockers, nil
	}
	if len(sets) == 0 {
		missing := missingChangeSetBlocker + scope.String()
		if scope.Kind == "spec" {
			missing += "; the index holds no commit with `POSE-Spec: " + scope.Slug + "`: add the line to the implementing commit, run `pose index` and confirm with `pose artifact-check --spec " + scope.Slug + "`"
		}
		blockers = append(blockers, missing)
		return subject, excluded, blockers, nil
	}
	sort.Slice(sets, func(i, j int) bool { return sets[i].ID < sets[j].ID })
	seen := map[string]bool{}
	supersededPaths := map[string]bool{}
	for _, set := range sets {
		for _, observed := range set.Paths {
			if observed.Action == "renamed" && observed.OldPath != "" {
				supersededPaths[observed.OldPath] = true
			}
		}
	}
	// Resolve every gitlink up front, in one call. A submodule is a gitlink in
	// the index and a directory in the working tree, so it has no blob to read —
	// and it is not recognisable by path shape, which means asking after the
	// shape rules have already classified it is too late: a submodule under a
	// mapped component or a known prefix is classified as implementation, skips
	// the lookup, and then fails when the digest step tries to read a directory.
	candidatePaths := []string{}
	for _, set := range sets {
		for _, observed := range set.Paths {
			candidatePaths = append(candidatePaths, observed.Path)
			if observed.NewPath != "" {
				candidatePaths = append(candidatePaths, observed.NewPath)
			}
		}
	}
	gitlinks := reviewBundleGitlinksIn(s.fsys(), s.Root, uniqueSorted(candidatePaths))
	// One status of the tree for the whole subject, taken on first need.
	var status *workingTreeSnapshot
	newestHead := s.newestResolvedHead(sets)
	for _, set := range sets {
		subject.ChangeSets = append(subject.ChangeSets, set.ID)
		if subject.Base == "" {
			subject.Base = set.ResolvedBase
		}
		// The head of the subject is the newest head of its change sets, not the head of the
		// one the sort by id happens to put last (spec pose-review-subject-head-is-the-newest).
		subject.Head = set.ResolvedHead
		if newestHead != "" {
			subject.Head = newestHead
		}
		for _, observed := range set.Paths {
			if observed.Action != "renamed" && supersededPaths[observed.Path] {
				excluded = append(excluded, ReviewBundleInput{Kind: "superseded-path", Path: observed.Path, Reason: "a later attributed rename supplies the current review subject identity"})
				continue
			}
			key := observedKey(observed)
			if seen[key] {
				continue
			}
			seen[key] = true
			entry := ReviewBundleSubjectEntry{Action: observed.Action, Path: observed.Path, OldPath: observed.OldPath, NewPath: observed.NewPath}
			path := observed.Path
			if observed.Action == "renamed" {
				path = observed.NewPath
			}
			class, include := reviewBundlePathClass(layout, path, scope, components)
			// Git's answer wins over the path's shape. reviewBundlePathClass stays
			// a pure function of the path; being a gitlink is a fact about the
			// index that no path shape can express.
			gitlinkSHA := gitlinks[path]
			if gitlinkSHA != "" {
				class, include = "submodule", true
			}
			switch {
			case class == "" && observed.Action == "removed":
				// A removal has no content to classify and none to read. The
				// reviewable fact is the deletion itself, and it is in the
				// subject either way — so refusing the whole bundle because the
				// shape rules do not recognise a path that no longer exists
				// costs the reviewer the entire review to tell them nothing.
				entry.Class, include = "removed", true
				entry.Reason = "attributed removal of a path with no governed classification"
			case class == "":
				blockers = append(blockers, "unclassified review subject path "+path)
				entry.Class = "unclassified"
				entry.Reason = "attributed path has no governed review classification"
			case gitlinkSHA != "":
				entry.Class = class
				entry.Reason = "attributed submodule pinned to " + gitlinkSHA
			default:
				entry.Class = class
				entry.Reason = "attributed " + class + " path in the immutable change set"
			}
			if !include {
				excluded = append(excluded, ReviewBundleInput{Kind: class, Path: path, Reason: "attributed path is outside the semantic review subject"})
				continue
			}
			if status == nil {
				status = s.reviewTreeSnapshot()
			}
			if dirty, detail := status.change(path); dirty {
				blockers = append(blockers, "review subject path "+path+" has working-tree-only content"+detail)
			}
			if include && observed.Action != "removed" {
				if gitlinkSHA != "" {
					// The reviewable identity of a submodule is the commit it is
					// pinned to. There is no file to read: the path is a directory
					// in the working tree and a gitlink in the index.
					entry.Digest = digestBytes([]byte(gitlinkSHA))
				} else if digest, err := s.reviewBundleFileDigest(path, set, graph, observers[path]); err != nil {
					blockers = append(blockers, err.Error())
				} else {
					entry.Digest = digest
				}
			}
			subject.Entries = append(subject.Entries, entry)
		}
	}
	sort.Slice(subject.Entries, func(i, j int) bool {
		a, b := subject.Entries[i], subject.Entries[j]
		return a.Action+"\x00"+a.Path+"\x00"+a.OldPath+"\x00"+a.NewPath < b.Action+"\x00"+b.Path+"\x00"+b.OldPath+"\x00"+b.NewPath
	})
	patchRaw, _ := json.Marshal(subject.Entries)
	subject.PatchDigest = digestBytes(patchRaw)
	treeEntries := make([]struct {
		Path, Digest string
	}, 0, len(subject.Entries))
	for _, entry := range subject.Entries {
		path := entry.Path
		if entry.NewPath != "" {
			path = entry.NewPath
		}
		treeEntries = append(treeEntries, struct{ Path, Digest string }{path, entry.Digest})
	}
	treeRaw, _ := json.Marshal(treeEntries)
	subject.TreeDigest = digestBytes(treeRaw)
	subject.ImplementationDigest = reviewImplementationDigest(subject)
	subject.Attribution = reviewBundleAttribution(s.fsys(), s.Root, sets, allowedSpecs, subject.Entries)
	subject.CheckoutHead = administrativeCheckoutHead(s.Root, subject.Head, scope, components)
	return subject, sortedBundleInputs(excluded), blockers, nil
}

// reviewImplementationDigest identifies the implementation content of a subject
// and nothing else.
func reviewImplementationDigest(subject ReviewBundleSubject) string {
	// Content only. Not the change-set ids, not base and head: a squash merge
	// or a rebase gives the same content a different SHA, and an implementation
	// identity that moved with the SHA would call that a different subject. It
	// is the same rule the bundle digest already follows, named once so an
	// observer outside the bundle can anchor on it.
	raw, err := json.Marshal(struct {
		Entries     []ReviewBundleSubjectEntry `json:"entries"`
		PatchDigest string                     `json:"patch_digest"`
		TreeDigest  string                     `json:"tree_digest"`
	}{Entries: subject.Entries, PatchDigest: subject.PatchDigest, TreeDigest: subject.TreeDigest})
	if err != nil {
		return ""
	}
	return digestBytes(raw)
}

// reviewBundleRangeObservations counts, for each attributed change set, how
// many commits its range spans against how many it attributes.
//
// The count needs Git, and Git is not always there — an exported tree, a unit
// fixture. When it cannot be taken the observation is `unknown`, never `clean`,
// because the whole purpose is to stop a range being read as an attribution.
func (s Store) reviewBundleRangeObservations(ids []string, graph DeliveryIntegrityGraph) []ReviewBundleRangeObservation {
	// Resolved from the ids the subject sealed, so the observation always
	// describes the same change sets the review is about.
	byID := map[string]ChangeSet{}
	for _, set := range graph.ChangeSets {
		byID[set.ID] = set
	}
	observations := []ReviewBundleRangeObservation{}
	for _, id := range ids {
		set, ok := byID[id]
		if !ok {
			observations = append(observations, ReviewBundleRangeObservation{ChangeSet: id, State: "unknown", Reason: "the change set is not present in the current integrity graph"})
			continue
		}
		observation := ReviewBundleRangeObservation{
			ChangeSet:         set.ID,
			AttributedCommits: len(set.Commits),
		}
		switch {
		case set.ResolvedBase == "" || set.ResolvedHead == "":
			observation.State = "unknown"
			observation.Reason = "the change set resolves no immutable range to count against"
		default:
			count, err := gitRevListCountIn(s.fsys(), s.Root, "review", set.ResolvedBase, set.ResolvedHead)
			switch {
			case err != nil:
				observation.State = "unknown"
				observation.Reason = "the range could not be counted in this working tree"
			case len(set.Commits) == 0:
				observation.State = "unknown"
				observation.Reason = "the change set attributes no commit to compare the range with"
			case count > len(set.Commits):
				observation.State = "contaminated"
				observation.RangeCommits = count
				observation.UnattributedCommits = count - len(set.Commits)
				observation.UnattributedSpecs, observation.UntrailedCommits = rangeUnattributedOwners(s.fsys(), s.Root, set)
				observation.Reason = "the range spans commits this change set does not attribute; its paths are attributed, its base..head is not"
			default:
				observation.State = "clean"
				observation.RangeCommits = count
			}
		}
		observations = append(observations, observation)
	}
	sort.Slice(observations, func(i, j int) bool { return observations[i].ChangeSet < observations[j].ChangeSet })
	return observations
}

// rangeUnattributedOwners reads the trailers of the commits set's range spans
// but does not attribute. It reports nothing when Git cannot answer: the
// counts above already say the range is contaminated.
func rangeUnattributedOwners(files Files, root string, set ChangeSet) ([]string, int) {
	attributed := map[string]bool{}
	for _, commit := range set.Commits {
		attributed[commit] = true
	}
	var out bytes.Buffer
	producer := governanceProducerFromFiles(files, "review")
	raw, err := captureGovernanceGit(files, root, producer, "log", "--no-color", "--no-renames", "--format=%x01%H%n%B%x02", "--name-only", ChangeSetRange(set.ResolvedBase, set.ResolvedHead), "--")
	if err != nil || len(raw) > reviewAttributionMaxBytes {
		return nil, 0
	}
	out.Write(raw)
	specs := []string{}
	untrailed := 0
	for _, chunk := range strings.Split(out.String(), "\x01") {
		end := strings.Index(chunk, "\x02")
		newline := strings.Index(chunk, "\n")
		if end < 0 || newline < 0 || newline > end {
			continue
		}
		sha := strings.TrimSpace(chunk[:newline])
		if attributed[sha] {
			continue
		}
		// An index commit that touches only the index set is no change of
		// any spec, and no untrailed one either (ADR
		// 2026-12-15-an-index-commit-carries-pose-index-not-a-spec); its
		// generation is checked by pose check.
		if generations, specToo := IndexCommitTrailers(chunk[newline+1 : end]); len(generations) > 0 && !specToo {
			indexOnly := true
			for _, p := range strings.Split(chunk[end+1:], "\n") {
				if p = strings.TrimSpace(p); p != "" && !IsIndexCommitPath(root, p) {
					indexOnly = false
				}
			}
			if indexOnly {
				continue
			}
		}
		owned := false
		for _, line := range strings.Split(chunk[newline+1:end], "\n") {
			if spec, ok := strings.CutPrefix(strings.TrimSpace(line), "POSE-Spec:"); ok && strings.TrimSpace(spec) != "" {
				owned = true
				if strings.TrimSpace(spec) != set.Spec {
					specs = append(specs, strings.TrimSpace(spec))
				}
			}
		}
		if !owned {
			untrailed++
		}
	}
	return uniqueSorted(specs), untrailed
}

func gitRevListCount(root, base, head string) (int, error) {
	out, err := gitCommand("-C", root, "rev-list", "--count", ChangeSetRange(base, head), "--").Output()
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(out)))
}

func gitRevListCountIn(files Files, root, producer, base, head string) (int, error) {
	producer = governanceProducerFromFiles(files, producer)
	out, err := captureGovernanceGit(files, root, producer, "rev-list", "--count", ChangeSetRange(base, head), "--")
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(out)))
}

func reduceReviewBundleChangeSets(sets []ChangeSet) []ChangeSet {
	result := make([]ChangeSet, 0, len(sets))
	for i, candidate := range sets {
		candidateCommits := map[string]bool{}
		for _, commit := range candidate.Commits {
			candidateCommits[commit] = true
		}
		subsumed := false
		if len(candidateCommits) > 0 {
			for j, other := range sets {
				if i == j || len(other.Commits) <= len(candidate.Commits) {
					continue
				}
				containsAll := true
				otherCommits := map[string]bool{}
				for _, commit := range other.Commits {
					otherCommits[commit] = true
				}
				for commit := range candidateCommits {
					if !otherCommits[commit] {
						containsAll = false
						break
					}
				}
				if containsAll {
					subsumed = true
					break
				}
			}
		}
		if !subsumed {
			result = append(result, candidate)
		}
	}
	return result
}

func (s Store) reviewBundleScopeSpecs(scope ScopeRef) (map[string]bool, error) {
	result := map[string]bool{}
	switch scope.Kind {
	case "spec":
		result[scope.Slug] = true
	case "milestone":
		rm, err := s.GetRoadmap(scope.Roadmap)
		if err != nil {
			return nil, err
		}
		for _, milestone := range rm.Milestones {
			if milestone.ID == scope.Milestone {
				for _, raw := range milestone.Specs {
					// The member as closeout counts it: a transferred one at its
					// canonical destination (review round 8, N29).
					if slug, external, unresolved := s.CloseoutMemberTarget(raw); unresolved == "" && !external {
						result[slug] = true
					}
				}
				return result, nil
			}
		}
		return nil, fmt.Errorf("pose: milestone %s/%s not found", scope.Roadmap, scope.Milestone)
	case "roadmap":
		rm, err := s.GetRoadmap(scope.Slug)
		if err != nil {
			return nil, err
		}
		for _, milestone := range rm.Milestones {
			for _, raw := range milestone.Specs {
				if slug, external, unresolved := s.CloseoutMemberTarget(raw); unresolved == "" && !external {
					result[slug] = true
				}
			}
		}
	}
	return result, nil
}

// reviewBundleGitlinks maps each of the given paths that is a gitlink to the
// commit it is pinned to. Git records a submodule in the index with mode 160000
// and the commit id in place of a blob id, so that pointer is the only content a
// submodule has to review. Resolved in one call over the candidate set rather
// than one call per path, and bounded by the subject's own size.
func reviewBundleGitlinksIn(files Files, root string, paths []string) map[string]string {
	links := map[string]string{}
	if len(paths) == 0 {
		return links
	}
	args := append([]string{"ls-files", "--stage", "--"}, paths...)
	producer := governanceProducerFromFiles(files, "review")
	out, err := captureGovernanceGit(files, root, producer, args...)
	if err != nil {
		if hasGitMetadataIn(FilesOrNative(files), root) {
			markGovernanceReadUnknownForProject(files, root, "", producer, "Git index entries could not be read while classifying review inputs")
		}
		// Unit fixtures and exported source trees may not have Git metadata. A
		// path that cannot be resolved keeps its shape-based class and fails
		// closed downstream if it has no readable content.
		return links
	}
	for _, line := range strings.Split(string(out), "\n") {
		tab := strings.IndexByte(line, '\t')
		if tab < 0 {
			continue
		}
		fields := strings.Fields(line[:tab])
		if len(fields) < 2 || fields[0] != "160000" {
			continue
		}
		links[filepath.ToSlash(line[tab+1:])] = fields[1]
	}
	return links
}

// reviewBundleGitlinks reads the filesystem directly; reviewBundleGitlinksIn reads the operation's files.
func reviewBundleGitlinks(root string, paths []string) map[string]string {
	return reviewBundleGitlinksIn(NativeFiles(), root, paths)
}

func reviewBundleWorkingTreeChangeIn(files Files, root, path string) (bool, string) {
	entries, err := readGitStatusGovernedIn(files, root, "review", path)
	if errors.Is(err, ErrGitUnavailable) {
		// Unit fixtures and exported source trees may not have Git metadata. The
		// immutable change-set gate remains authoritative there.
		return false, ""
	}
	if err != nil {
		// A status that could not be read does not say the path is unchanged.
		return true, " (git status unknown: " + err.Error() + ")"
	}
	if len(entries) == 0 {
		return false, ""
	}
	return true, statusDetail(strings.TrimSpace(entries[0].XY))
}

// reviewBundleWorkingTreeChange reads the filesystem directly; reviewBundleWorkingTreeChangeIn reads the operation's files.
func reviewBundleWorkingTreeChange(root, path string) (bool, string) {
	return reviewBundleWorkingTreeChangeIn(NativeFiles(), root, path)
}

// reviewBundleFileDigest reads rel for set; owners are the specs of every
// selected change set that observes the path, all of which an absent path's
// removal must supersede.
func (s Store) reviewBundleFileDigest(rel string, set ChangeSet, graph DeliveryIntegrityGraph, owners []string) (string, error) {
	if reviewBundleClaudeSkillAlias(rel) {
		return s.reviewBundleClaudeSkillDigest(rel)
	}
	if err := ValidateArtifactPathIn(s.fsys(), s.Root, rel, false); err != nil {
		return "", fmt.Errorf("review subject path %s is invalid: %w", rel, err)
	}
	clean, _ := validateArtifactPathSyntax(rel)
	// The subject keeps the path history recorded; its content is read
	// where the instance's layout keeps it now (spec
	// pose-instance-path-resolver).
	// The order is the ADR's: the recorded path, then the relocation
	// journal, whose conflict and digest checks a moved path must pass, then
	// the layout spelling; a mapped file never bypasses the journal (batch
	// review round 3, journal-precedence).
	target := ResolveInstanceRef(s.Root, filepath.ToSlash(clean))
	// A pending changelog fragment is archived by a release, and only the
	// release archival ledger proves the archive is its owner's and is
	// committed: the journal's record of the same move never stands in for
	// it (batch round 14 of pose-instance-relocation-journal,
	// release-witness-skipped).
	pendingFragment := strings.HasPrefix(LayoutV1Path(filepath.ToSlash(clean)), pendingFragmentDir)
	pendingPath := filepath.ToSlash(clean)
	if !pendingFragment {
		moved, rerr := s.ResolveRelocatedPath(filepath.ToSlash(clean))
		var inheritedMissing *InheritedDestinationMissing
		switch {
		case rerr == nil:
			target = moved
		case errors.As(rerr, &inheritedMissing) && strings.HasPrefix(LayoutV1Path(inheritedMissing.To), pendingFragmentDir):
			// A fragment that moved with its directory and was archived
			// later is the release ledger's to resolve, at the path the
			// move gave it (batch round 16 of pose-instance-layout-migrator,
			// N14).
			target, pendingFragment, pendingPath = inheritedMissing.To, true, LayoutV1Path(inheritedMissing.To)
		case !errors.Is(rerr, fs.ErrNotExist):
			return "", fmt.Errorf("review subject path %s was relocated, and the move cannot be followed: %w", rel, rerr)
		}
	}
	raw, err := s.fsys().ReadFile(filepath.Join(s.Root, filepath.FromSlash(target)))
	if os.IsNotExist(err) && pendingFragment {
		// Archival changes the physical location, not the attributed subject
		// path. The existing ledger supplies the owning spec and frozen bytes;
		// both witnesses must also belong to the selected committed head.
		ledger := newArchivalLedger(LoadArchivedFragmentsIn(s.fsys(), s.Root), func(path string) bool {
			return s.reviewBundleCommittedArchive(path)
		})
		pending := pendingPath
		var notes []string
		resolved := false
		for _, owner := range s.reviewBundleFragmentOwners(set, graph, pending) {
			if witness, note, ok := ledger.resolve(owner, pending, ""); ok {
				raw, err = s.fsys().ReadFile(filepath.Join(s.Root, filepath.FromSlash(ResolveInstanceRef(s.Root, witness.Archived))))
				resolved = true
				break
			} else {
				notes = append(notes, note)
			}
		}
		if !resolved {
			return "", fmt.Errorf("review subject path %s has no committed release archival: %s", rel, strings.Join(uniqueSorted(notes), "; "))
		}
	}
	if os.IsNotExist(err) {
		// A later spec's observed removal is the path's reviewable identity
		// for the specs it supersedes, as the delivery graph already accepts
		// it (spec pose-review-subject-later-removal R1–R2).
		if witness, ok := reviewBundleRemovalWitness(graph, filepath.ToSlash(clean), owners); ok {
			if why := s.removalWitnessStale(filepath.ToSlash(clean), graph, owners); why != "" {
				return "", fmt.Errorf("review subject path %s reads as a later removal that no longer holds: %s; run pose index", rel, why)
			}
			return digestBytes([]byte(witness)), nil
		}
	}
	if err != nil {
		return "", fmt.Errorf("review subject path %s cannot be read: %w", rel, err)
	}
	return digestBytes(bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))), nil
}

// A squash can attribute the same path to multiple specs. The owning release
// witness can name one of those specs, but a dependency or matching filename
// alone is not proof: require a shared attributed commit and observed path.
// reviewBundleRemovalWitness is the identity of a path a later spec removed:
// for each of owners, the removing spec and the deleting commit the delivery
// graph accepted for that very spec, never another's (SR-R1-01). It is false
// unless every owner has such a removal by a spec other than itself
// (SR-R1-02).
func reviewBundleRemovalWitness(graph DeliveryIntegrityGraph, path string, owners []string) (string, bool) {
	var lines []string
	for _, owner := range uniqueSorted(owners) {
		found := ""
		for _, removal := range graph.Removals {
			if removal.Path == path && removal.Spec != owner && removal.Supersedes[owner] != "" {
				found = "removed-by " + removal.Spec + " " + removal.Supersedes[owner]
				break
			}
		}
		if owner == "" || found == "" {
			return "", false
		}
		lines = append(lines, found)
	}
	if len(lines) == 0 {
		return "", false
	}
	return strings.Join(uniqueSorted(lines), "\n"), true
}

// removalWitnessStale says why path's removal for owners no longer holds in
// raw history, or nothing when it does: its deleting commit must be on HEAD,
// with no commit after it touching the path. The graph that accepted the
// removal is not bound to Git, so this is asked at the moment the witness
// counts (spec pose-removal-witness-freshness R1-R2, D1).
func (s Store) removalWitnessStale(path string, graph DeliveryIntegrityGraph, owners []string) string {
	checked := map[string]bool{}
	for _, removal := range graph.Removals {
		if removal.Path != path {
			continue
		}
		for _, owner := range owners {
			commit := removal.Supersedes[owner]
			if commit == "" || checked[commit] {
				continue
			}
			checked[commit] = true
			if why := s.removalCommitStale(path, commit); why != "" {
				return why
			}
		}
	}
	return ""
}

func (s Store) removalCommitStale(path, commit string) string {
	files := s.fsys()
	producer := governanceProducerFromFiles(files, "review")
	_, err := captureGovernanceGit(files, s.Root, producer, "merge-base", "--is-ancestor", commit, "HEAD")
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return "its deleting commit " + commit + " is not on HEAD"
	}
	if err != nil {
		return "its deleting commit " + commit + " cannot be read: " + err.Error()
	}
	out, err := captureGovernanceGit(files, s.Root, producer, "--literal-pathspecs", "rev-list", "--full-history", commit+"..HEAD", "--", path)
	if err != nil {
		return "the history after its deleting commit " + commit + " cannot be read: " + err.Error()
	}
	for _, later := range strings.Fields(string(out)) {
		touched, why := s.touchesAfterDeletion(files, producer, path, commit, later)
		if why != "" {
			return why
		}
		if touched {
			return "commit " + later + " touches it after its deleting commit " + commit
		}
	}
	// An empty answer proves nothing about history a shallow clone lacks.
	shallow, err := captureGovernanceGit(files, s.Root, producer, "rev-parse", "--is-shallow-repository")
	if err != nil {
		return "the history after its deleting commit " + commit + " cannot be read: " + err.Error()
	}
	if strings.TrimSpace(string(shallow)) != "false" {
		return "this clone is shallow, so the history after its deleting commit " + commit + " is incomplete"
	}
	return ""
}

// touchesAfterDeletion says whether later changes path against a parent
// that already holds the deletion. A side whose history predates the
// deletion, as a review batch branch cut before it, differs from a merge
// that keeps the deletion without touching it again (batch round 40,
// relocation-journal seal).
func (s Store) touchesAfterDeletion(files Files, producer, path, commit, later string) (bool, string) {
	parents, err := captureGovernanceGit(files, s.Root, producer, "rev-parse", later+"^@")
	if err != nil {
		return false, "the history after its deleting commit " + commit + " cannot be read: " + err.Error()
	}
	entry := func(rev string) (string, error) {
		out, err := captureGovernanceGit(files, s.Root, producer, "--literal-pathspecs", "ls-tree", "-z", rev, "--", path)
		return string(out), err
	}
	here, err := entry(later)
	if err != nil {
		return false, "the history after its deleting commit " + commit + " cannot be read: " + err.Error()
	}
	for _, parent := range strings.Fields(string(parents)) {
		if parent != commit {
			_, err := captureGovernanceGit(files, s.Root, producer, "merge-base", "--is-ancestor", commit, parent)
			var exit *exec.ExitError
			if errors.As(err, &exit) && exit.ExitCode() == 1 {
				continue
			}
			if err != nil {
				return false, "the history after its deleting commit " + commit + " cannot be read: " + err.Error()
			}
		}
		there, err := entry(parent)
		if err != nil {
			return false, "the history after its deleting commit " + commit + " cannot be read: " + err.Error()
		}
		if there != here {
			return true, ""
		}
	}
	return false, ""
}

func (s Store) reviewBundleFragmentOwners(set ChangeSet, graph DeliveryIntegrityGraph, pending string) []string {
	owners := []string{set.Spec}
	commits := map[string]bool{}
	for _, commit := range set.Commits {
		if commit != "" {
			commits[commit] = true
		}
	}
	for _, other := range graph.ChangeSets {
		if other.Spec == "" || other.Spec == set.Spec {
			continue
		}
		shared := false
		for _, commit := range other.Commits {
			if commits[commit] && s.reviewBundleCommitChangedPath(commit, pending) {
				shared = true
				break
			}
		}
		if !shared {
			continue
		}
		for _, observed := range other.Paths {
			if observed.Path == pending && (observed.Action == "created" || observed.Action == "modified") {
				owners = append(owners, other.Spec)
				break
			}
		}
	}
	return uniqueSorted(owners)
}

func (s Store) reviewBundleCommitChangedPath(commit, path string) bool {
	// Attribution uses full object IDs. Never resolve a mutable ref or an
	// option supplied through a stale/malformed integrity graph.
	if len(commit) != 40 && len(commit) != 64 {
		return false
	}
	for _, c := range commit {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	paths, ok := commitChangedPathsGovernedIn(s.fsys(), s.Root, "review", commit)
	return ok && paths[path]
}

func (s Store) reviewBundleCommittedArchive(rel string) bool {
	files := s.fsys()
	producer := governanceProducerFromFiles(files, "review")
	path := filepath.Join(s.Root, filepath.FromSlash(rel))
	resolved, err := files.EvalSymlinks(path)
	if err != nil {
		return false
	}
	inside, err := filepath.Rel(s.Root, resolved)
	if err != nil || inside == ".." || strings.HasPrefix(inside, ".."+string(os.PathSeparator)) {
		return false
	}
	if dirty, _ := reviewBundleWorkingTreeChangeIn(files, s.Root, rel); dirty {
		return false
	}
	// HEAD keeps the archive where the instance's layout does (spec
	// pose-instance-path-resolver).
	committed, err := captureGovernanceGit(files, s.Root, producer, "show", "HEAD:"+ResolveInstanceRef(s.Root, rel))
	if err != nil {
		if hasGitMetadataIn(files, s.Root) {
			markGovernanceReadUnknownForProject(files, s.Root, "", producer, "archived review input could not be checked against HEAD")
		}
		return false
	}
	raw, err := files.ReadFile(path)
	return err == nil && bytes.Equal(raw, committed)
}

// staleEvidenceWarnings names evidence that ran against a commit other than the
// head this bundle approves.
//
// A warning, not a blocker. `deliveryEvidenceCurrent` already decides what
// counts as current, and it accepts a result whose provenance digest matches the
// graph or whose scope is closed — legitimately, since re-running every check to
// re-seal a finished spec would be theatre. What it does not do is say so, and a
// reviewer reading a sealed bundle cannot tell a result produced against this
// subject from one carried forward.
//
// That distinction is the whole question an attestation answers, so it belongs
// where the reviewer sees it rather than inferred from two commit hashes nobody
// compares.
func staleEvidenceWarnings(subject ReviewBundleSubject, evidence []ReviewBundleEvidence) []string {
	carried := []string{}
	unknown := []string{}
	for _, ev := range evidence {
		switch ReviewEvidenceObservationForSubject(subject, ev) {
		case "carried-forward":
			carried = append(carried, ev.EvidenceClass+":"+ev.ID)
		case "unknown":
			unknown = append(unknown, ev.EvidenceClass+":"+ev.ID)
		}
	}
	warnings := []string{}
	if len(carried) > 0 {
		sort.Strings(carried)
		warnings = append(warnings, "sealed evidence ran against a commit other than the subject head "+shortCommit(subject.Head)+
			"; it is current by provenance, not by having observed this change: "+strings.Join(carried, ", "))
	}
	// The third state, which used to be silently folded into the first two. A
	// result carrying no commit says nothing about which content it observed,
	// and a reviewer reading a clean bundle had no way to tell that apart from
	// a result that did observe this change.
	if len(unknown) > 0 {
		sort.Strings(unknown)
		warnings = append(warnings, "sealed evidence names no commit, so which content it observed is unknown rather than current: "+strings.Join(unknown, ", "))
	}
	return warnings
}

// rangeObservationWarnings reports a change set whose range spans commits it
// does not attribute, so nobody reads base..head as this scope's work.
func rangeObservationWarnings(observations []ReviewBundleRangeObservation) []string {
	warnings := []string{}
	for _, observation := range observations {
		switch observation.State {
		case "contaminated":
			owners := ""
			if len(observation.UnattributedSpecs) > 0 {
				owners = "; they carry trailers of " + strings.Join(observation.UnattributedSpecs, ", ")
			}
			if observation.UntrailedCommits > 0 {
				owners += fmt.Sprintf("; %d carry no POSE-Spec trailer", observation.UntrailedCommits)
			}
			warnings = append(warnings, fmt.Sprintf("change set %s attributes %d commit(s) but its range spans %d; %d commit(s) in base..head belong to other work%s, so the range is provenance and the attributed paths are the subject",
				observation.ChangeSet, observation.AttributedCommits, observation.RangeCommits, observation.UnattributedCommits, owners))
		case "unknown":
			warnings = append(warnings, fmt.Sprintf("change set %s could not have its range counted: %s", observation.ChangeSet, observation.Reason))
		}
	}
	return warnings
}

func shortCommit(commit string) string {
	if len(commit) > 12 {
		return commit[:12]
	}
	return commit
}

func (s Store) reviewBundleEvidence(scope ScopeRef, graph DeliveryIntegrityGraph, subject ReviewBundleSubject, plan ReviewBundlePlan) []ReviewBundleEvidence {
	modules := map[string]bool{}
	for _, target := range graph.Deliveries {
		if scope.Kind == "spec" && target.Spec == scope.Slug {
			modules[target.Module] = true
		}
	}
	// A per-component validate tool answers for its module. When the targets
	// live elsewhere, sealing only their modules would leave the plan demanding
	// a disposition that no sealed evidence can support, so the modules those
	// tools name are sealed too. With no target at all every module already is.
	if len(modules) > 0 {
		for _, tool := range plan.Tools {
			if tool.ID == "validate" && tool.Component != "" {
				modules[tool.Component] = true
			}
		}
	}
	status := ""
	if scope.Kind == "spec" {
		if spec, err := s.GetSpec(scope.Slug); err == nil {
			status = spec.Status
		}
	}
	sets := []ChangeSet{}
	for _, set := range graph.ChangeSets {
		if scope.Kind == "spec" && set.Spec == scope.Slug {
			sets = append(sets, set)
		}
	}
	// Evidence is judged against the material as it is now, not as the persisted
	// index last saw it.
	if scope.Kind == "spec" {
		graph.ChangeSets = withCurrentMaterial(s.Root, graph.ChangeSets)
		sets = withCurrentMaterial(s.Root, sets)
	}
	result := []ReviewBundleEvidence{}
	for _, evidence := range graph.ValidationResults {
		if evidence.Outcome != "pass" || evidence.Severity != "required" {
			continue
		}
		if len(modules) > 0 {
			matched := false
			for targetMod := range modules {
				if moduleMatchesTarget(evidence.Module, targetMod) {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		if scope.Kind == "spec" && !deliveryEvidenceCurrent(evidence, scope.Slug, status, graph, sets) {
			continue
		}
		result = append(result, ReviewBundleEvidence{ID: evidence.ID, Module: evidence.Module, Check: evidence.Check, EvidenceClass: evidence.EvidenceClass, Outcome: evidence.Outcome, GitHead: evidence.GitHead, ProvenanceDigest: evidence.ProvenanceDigest, Report: evidence.Report})
	}
	if scope.Kind == "spec" && subject.ImplementationDigest != "" {
		if design, err := AssessDesignDeltaIn(s.fsys(), s.Root, subject, scope.String(), DesignDeltaOptions{}); err == nil && len(design.InputDigest) > len("sha256:")+16 {
			id := "design-" + strings.TrimPrefix(design.InputDigest, "sha256:")[:16]
			result = append(result, ReviewBundleEvidence{
				ID: id, Check: "assess-design", EvidenceClass: "structure", Outcome: "pass",
				SubjectDigest: subject.ImplementationDigest, ProvenanceDigest: design.InputDigest,
				Report: "derived:design-delta/" + strings.TrimPrefix(design.InputDigest, "sha256:"),
			})
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

// holdsValidationResult reports evidence of a run. What the engine derives from the
// subject answers structural criteria and says nothing of whether anything ran.
func holdsValidationResult(evidence []ReviewBundleEvidence) bool {
	for _, ev := range evidence {
		if !derivedDesignEvidence(ev) {
			return true
		}
	}
	return false
}

// derivedDesignEvidence recognizes what reviewBundleEvidence appends for the design
// delta. Check, class, module and the path of a report are all the operator's to give
// a validation result, so it reads the one thing a run does not have: an id and a
// report computed from the entry's own provenance digest.
func derivedDesignEvidence(ev ReviewBundleEvidence) bool {
	input := strings.TrimPrefix(ev.ProvenanceDigest, "sha256:")
	return len(input) >= 16 && ev.Check == "assess-design" && ev.ID == "design-"+input[:16] && ev.Report == "derived:design-delta/"+input
}

// evidenceFallsShort is the gate over a prepared bundle. Verification prepares a done
// spec again, so that spec answers only for evidence being absent, and an approval
// over derived evidence stays; a new seal of it is refused by sealReviewBundle.
func (s Store) evidenceFallsShort(scope ScopeRef, evidence []ReviewBundleEvidence) bool {
	if scope.Kind == "spec" {
		if sp, err := s.GetSpec(scope.Slug); err == nil && sp.Status == "done" {
			return len(evidence) == 0
		}
	}
	return !holdsValidationResult(evidence)
}

func (s Store) reviewScopeRequiresValidationEvidence(scope ScopeRef, plan ReviewBundlePlan, graph DeliveryIntegrityGraph) bool {
	switch scope.Kind {
	case "spec":
		for _, target := range graph.Deliveries {
			if target.Spec == scope.Slug {
				return true
			}
		}
		if len(plan.Components) > 0 {
			return true
		}
		for _, tool := range plan.Tools {
			if tool.ID == "validate" && tool.Requiredness == "required" && !containsFold(tool.Preconditions, "delivery-target-declared") {
				return true
			}
		}
		return false
	case "milestone", "roadmap":
		return len(graph.Deliveries) > 0
	default:
		return true
	}
}

const unreviewedMilestonesSection = "unreviewed-milestones"

const noValidationEvidenceBlocker = "no passed structured validation evidence is attributed to the review scope"

const missingChangeSetBlocker = "no immutable attributed change set exists for "

func reportsMissingChangeSet(blockers []string) bool {
	for _, blocker := range blockers {
		if strings.HasPrefix(blocker, missingChangeSetBlocker) {
			return true
		}
	}
	return false
}

// milestoneOnlyExternal reports a milestone whose members all belong to other
// projects, judged by a configured federated resolver.
func (s Store) milestoneOnlyExternal(scope ScopeRef) bool {
	if scope.Kind != "milestone" || s.FederatedResolver == nil {
		return false
	}
	rm, err := s.GetRoadmap(scope.Roadmap)
	if err != nil {
		return false
	}
	for _, milestone := range rm.Milestones {
		if milestone.ID != scope.Milestone {
			continue
		}
		for _, raw := range milestone.Specs {
			if _, external, unresolved := s.CloseoutMemberTarget(raw); unresolved != "" || !external {
				return false
			}
		}
		return len(milestone.Specs) > 0
	}
	return false
}

func (s Store) reviewBundleChildRefs(scope ScopeRef) ([]string, error) {
	refs := []string{}
	if scope.Kind == "milestone" {
		rm, err := s.GetRoadmap(scope.Roadmap)
		if err != nil {
			return nil, err
		}
		for _, milestone := range rm.Milestones {
			if milestone.ID == scope.Milestone {
				for _, raw := range milestone.Specs {
					// External members are sealed through the federated
					// manifest, not as local child bundles; a member a
					// transfer moved is the destination it resolves to,
					// never the redirect stub (review round 8, N29).
					slug, external, unresolved := s.CloseoutMemberTarget(raw)
					if unresolved != "" {
						return nil, fmt.Errorf("pose: %s", unresolved)
					}
					if !external {
						refs = append(refs, "spec:"+slug)
					}
				}
			}
		}
	} else if scope.Kind == "roadmap" {
		rm, err := s.GetRoadmap(scope.Slug)
		if err != nil {
			return nil, err
		}
		for _, milestone := range rm.Milestones {
			refs = append(refs, "milestone:"+rm.Slug+"/"+milestone.ID)
		}
	}
	return refs, nil
}

func (s Store) reviewBundleChildren(scope ScopeRef) ([]ReviewBundleChild, []string, error) {
	refs, err := s.reviewBundleChildRefs(scope)
	if err != nil {
		return nil, nil, err
	}
	s = s.reviewOperation()
	parentDone, _ := s.scopeLifecycleDone(scope)
	children, blockers := []ReviewBundleChild{}, []string{}
	for _, ref := range refs {
		if verification, err := s.verifyReviewBundle(ref); err == nil && verification.inherited {
			// An inherited or exempt child stands only while it is approved:
			// one whose member fell is a live obligation of this scope, never
			// skipped (review round 10, N36).
			if !verification.Approved {
				reason := verification.State
				if len(verification.Blockers) > 0 {
					reason += ": " + strings.Join(verification.Blockers, "; ")
				}
				blockers = append(blockers, "child "+ref+" does not stand: "+reason)
				continue
			}
			// A declared milestone has no bundle to seal over: the reason is in the
			// roadmap, which this bundle seals.
			if verification.Bundle != nil {
				children = append(children, ReviewBundleChild{Scope: ref, BundleID: verification.Bundle.BundleID, BundleDigest: verification.Bundle.BundleDigest})
			}
			continue
		}
		sealed, err := s.CurrentReviewBundle(ref)
		if err != nil {
			return nil, nil, err
		}
		if sealed == nil {
			retained, why := s.retainedChildReviewBundle(ref)
			if retained == nil {
				blockers = append(blockers, "child "+ref+" has no sealed review bundle"+why)
				continue
			}
			sealed = retained
		} else if why := s.childReviewStanding(ref, parentDone); why != "" {
			blockers = append(blockers, reviewChildPrefix+ref+" does not stand: "+why)
		}
		children = append(children, ReviewBundleChild{Scope: ref, BundleID: sealed.BundleID, BundleDigest: sealed.BundleDigest})
	}
	return children, blockers, nil
}

// retainedChildReviewBundle is the approved review a done child keeps after
// later commits changed what is prepared for it: the bundle the child's own
// verification retains, with every condition that verification applies —
// lost attestation history, a later negative review, a changed federated
// manifest — or nil and why not (spec pose-review-subject-later-removal R3).
func (s Store) retainedChildReviewBundle(ref string) (*ReviewBundle, string) {
	verification, err := s.reviewOperation().verifyReviewBundle(ref)
	if err != nil {
		return nil, ": its review could not be verified: " + err.Error()
	}
	if verification.State != "closed" || !verification.Fresh || !verification.Approved || verification.Bundle == nil {
		if len(verification.Blockers) > 0 {
			return nil, ": " + strings.Join(uniqueSorted(verification.Blockers), "; ")
		}
		return nil, ""
	}
	return verification.Bundle, ""
}

// reviewChildPrefix opens every blocker that names a child of the scope.
const reviewChildPrefix = "child "

// childReviewStanding says why a child's review no longer stands under its
// parent, or nothing when it does: the child's own verification decides, so
// every way a review stops standing counts (spec
// pose-review-approval-follows-children R1-R3, D1).
func (s Store) childReviewStanding(ref string, parentDone bool) string {
	verification, err := s.reviewOperation().verifyReviewBundle(ref)
	if err != nil {
		return "its review could not be verified: " + err.Error()
	}
	if !verification.Fresh || !verification.Approved {
		if len(verification.Blockers) > 0 {
			return strings.Join(uniqueSorted(verification.Blockers), "; ")
		}
		return "its review is " + verification.State
	}
	if parentDone && verification.State != "closed" {
		return "it is not closed: " + verification.State
	}
	return ""
}

// reviewChildBlockers are the children a retained bundle integrated that no
// longer stand. Only a done scope retains, so its children must be closed.
func (s Store) reviewChildBlockers(children []ReviewBundleChild) []string {
	blockers := []string{}
	for _, child := range children {
		if why := s.childReviewStanding(child.Scope, true); why != "" {
			blockers = append(blockers, reviewChildPrefix+child.Scope+" does not stand: "+why)
		}
	}
	return blockers
}

func blockedByAChild(blockers []string) bool {
	for _, blocker := range blockers {
		if strings.HasPrefix(blocker, reviewChildPrefix) {
			return true
		}
	}
	return false
}

func (s Store) reviewBundleConsumedInputs(plan ReviewPlan) []ReviewBundleInput {
	planDigest, _ := reviewBundlePlanDigest(plan)
	inputs := []ReviewBundleInput{
		{Kind: "review-plan", Path: plan.BaseProfile, Digest: planDigest, Reason: "effective component-aware plan contract"},
		{Kind: "tool-catalog", Path: "native-review-tools@1", Digest: planDigest, Reason: "closed resolved native tool contract"},
		{Kind: "schema", Path: "review-bundle@1", Digest: digestText("review-bundle-schema-v1\nreview-attestation-schema-v1\nreview-attestation-envelope-schema-v1"), Reason: "canonical bundle and attestation schema identity"},
	}
	for _, rel := range []string{InstanceRel(s.Root, "policy/review.json"), InstanceRel(s.Root, "indexes/validation-matrix.json")} {
		if raw, err := s.fsys().ReadFile(filepath.Join(s.Root, filepath.FromSlash(rel))); err == nil {
			inputs = append(inputs, ReviewBundleInput{Kind: "governed-config", Path: rel, Digest: digestBytes(raw), Reason: "consumed review policy or validation contract"})
		}
	}
	for _, profile := range plan.SelectedProfiles {
		raw, err := s.fsys().ReadFile(filepath.Join(s.Root, filepath.FromSlash(profile.Source)))
		if err == nil {
			inputs = append(inputs, ReviewBundleInput{Kind: "review-profile", Path: profile.Source, Digest: digestBytes(raw), Reason: "selected by effective review plan"})
		}
	}
	rules := map[string]bool{}
	for _, criterion := range plan.Criteria {
		for _, rule := range criterion.Rules {
			rules[rule] = true
		}
	}
	for rule := range rules {
		rel := InstanceRel(s.Root, "rules/") + rule + ".md"
		if raw, err := s.fsys().ReadFile(filepath.Join(s.Root, filepath.FromSlash(rel))); err == nil {
			inputs = append(inputs, ReviewBundleInput{Kind: "rule", Path: rel, Digest: digestBytes(raw), Reason: "selected by effective review criterion"})
		}
	}
	return sortedBundleInputs(inputs)
}

func reviewBundlePlanDigest(plan ReviewPlan) (string, error) {
	contract := struct {
		SchemaVersion             int                   `json:"schema_version"`
		PolicySchemaVersion       int                   `json:"policy_schema_version"`
		BaseProfile               string                `json:"base_profile"`
		Independence              string                `json:"independence"`
		Components                []ReviewPlanComponent `json:"components"`
		SelectedProfiles          []ReviewPlanProfile   `json:"selected_profiles"`
		Criteria                  []ReviewPlanCriterion `json:"criteria"`
		Tools                     []ReviewPlanTool      `json:"tools"`
		Limitations               []string              `json:"limitations,omitempty"`
		DelegatedRunProofRequired bool                  `json:"delegated_run_proof_required,omitempty"`
		// The sealed limits enter the bundle's plan digest too; omitted when
		// none, so every other bundle keeps its digest (review round 6, N1).
		AcceptedLimits  []ReviewAcceptedLimit  `json:"accepted_limits,omitempty"`
		JudgedFollowUps []ReviewJudgedFollowUp `json:"judged_follow_ups,omitempty"`
		ReviewerFloor   string                 `json:"reviewer_floor,omitempty"`
	}{plan.SchemaVersion, plan.PolicySchemaVersion, plan.BaseProfile, plan.Independence, append([]ReviewPlanComponent{}, plan.Components...), append([]ReviewPlanProfile{}, plan.SelectedProfiles...), append([]ReviewPlanCriterion{}, plan.Criteria...), append([]ReviewPlanTool{}, plan.Tools...), plan.Limitations, plan.DelegatedRunProofRequired, plan.AcceptedLimits, plan.JudgedFollowUps, plan.ReviewerFloor}
	return digestJSON(contract)
}

func normalizeReviewBundlePayload(payload *ReviewBundlePayload) {
	sort.Slice(payload.Scope.Sections, func(i, j int) bool { return payload.Scope.Sections[i].Path < payload.Scope.Sections[j].Path })
	sort.Slice(payload.Plan.Components, func(i, j int) bool { return payload.Plan.Components[i].ID < payload.Plan.Components[j].ID })
	sort.Slice(payload.Plan.Criteria, func(i, j int) bool { return payload.Plan.Criteria[i].ID < payload.Plan.Criteria[j].ID })
	sort.Slice(payload.Plan.Tools, func(i, j int) bool {
		return reviewToolKey(payload.Plan.Tools[i].ID, payload.Plan.Tools[i].Component) < reviewToolKey(payload.Plan.Tools[j].ID, payload.Plan.Tools[j].Component)
	})
	payload.ConsumedInputs = sortedBundleInputs(payload.ConsumedInputs)
}

func reviewBundlePayloadDigest(payload ReviewBundlePayload) (string, error) {
	canonical := payload
	// Change-set IDs and Git refs remain exported for audit/debugging but are
	// advisory provenance. Stable subject identity is the classified patch and
	// tree manifest, so provider ref movement or a derived-only follow-up commit
	// cannot change the bundle identity.
	canonical.Subject.ChangeSets = nil
	canonical.Subject.Base = ""
	canonical.Subject.Head = ""
	// The checkout head is a ref like the head: a derived-only follow-up
	// commit moving it changes no content (spec
	// pose-review-subject-includes-its-index).
	canonical.Subject.CheckoutHead = ""
	// The observation is derived from the head just cleared above, so sealing
	// it would smuggle that ref back into the identity: a provider ref moving,
	// or a derived-only follow-up commit, would flip a result from observed to
	// carried-forward and stale a review of content that did not move. It stays
	// in the written bundle for the reader, as advisory provenance, exactly
	// like the refs it is computed from.
	//
	// Copied first: `canonical := payload` shares the slice backing array, so
	// clearing in place would erase the state on the bundle the caller is
	// holding, not on the copy being hashed.
	canonical.Evidence = append([]ReviewBundleEvidence{}, canonical.Evidence...)
	for i := range canonical.Evidence {
		canonical.Evidence[i].SubjectObservation = ""
	}
	return digestJSON(canonical)
}

func sortedBundleInputs(values []ReviewBundleInput) []ReviewBundleInput {
	result := append([]ReviewBundleInput{}, values...)
	sort.Slice(result, func(i, j int) bool {
		return result[i].Kind+"\x00"+result[i].Path+"\x00"+result[i].Digest < result[j].Kind+"\x00"+result[j].Path+"\x00"+result[j].Digest
	})
	return result
}

func normalizeBundleText(value string) string {
	lines := strings.Split(strings.ReplaceAll(value, "\r\n", "\n"), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t")
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func digestText(value string) string { return digestBytes([]byte(normalizeBundleText(value))) }
func digestBytes(value []byte) string {
	sum := sha256.Sum256(value)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func (s Store) reviewBundlesDir() string { return InstancePath(s.Root, "review-bundles") }
func (s Store) reviewAttestationsDir() string {
	return InstancePath(s.Root, "review-attestations")
}

func ensureReviewArtifactDirIn(files Files, root, rel string, create bool) (string, error) {
	rel = ResolveInstanceRef(root, rel) // spec pose-instance-path-resolver
	clean, err := validateArtifactPathSyntax(rel)
	if err != nil {
		return "", err
	}
	current := root
	for _, part := range strings.Split(filepath.Clean(clean), string(os.PathSeparator)) {
		current = filepath.Join(current, part)
		info, statErr := files.Lstat(current)
		if os.IsNotExist(statErr) && create {
			if mkdirErr := files.Mkdir(current, 0o755); mkdirErr != nil && !os.IsExist(mkdirErr) {
				return "", mkdirErr
			}
			info, statErr = files.Lstat(current)
		}
		if statErr != nil {
			return "", statErr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			relPath, _ := filepath.Rel(root, current)
			return "", fmt.Errorf("pose: refusing to follow review artifact symlink at %s", filepath.ToSlash(relPath))
		}
		if !info.IsDir() {
			return "", fmt.Errorf("pose: review artifact path is not a directory: %s", filepath.ToSlash(rel))
		}
	}
	return current, nil
}

// ensureReviewArtifactDir reads the filesystem directly; ensureReviewArtifactDirIn reads the operation's files.
func ensureReviewArtifactDir(root, rel string, create bool) (string, error) {
	if strings.HasPrefix(rel, reviewPrivateDir+"/") {
		return privateReviewSubdir(root, rel, create)
	}
	rel = ResolveInstanceRef(root, rel) // spec pose-instance-path-resolver
	return ensureReviewArtifactDirIn(NativeFiles(), root, rel, create)
}

// SealReviewBundle writes a prepared, unblocked bundle atomically. Replaying
// the same payload is idempotent.
func (s Store) SealReviewBundle(ref string, now time.Time) (ReviewBundle, error) {
	return s.SealReviewBundleLead(ref, "", now)
}

// SealReviewBundleLead seals with the implementation identity lead declares,
// or the one detected from the sealing session when lead is empty (spec
// pose-delegation-routing R1–R3). Sealing content that a sealed bundle of the
// scope already holds returns that bundle, which keeps the identity it was
// sealed with: a reviewer resealing to close out never becomes the
// implementation. Only a declared lead that names another identity seals anew.
func (s Store) SealReviewBundleLead(ref, lead string, now time.Time) (ReviewBundle, error) {
	var result ReviewBundle
	err := s.withReviewBundleWriteGuard("review.bundle.seal", ref, func(guarded Store, _ ReviewBundle) error {
		var err error
		result, err = guarded.sealReviewBundleLead(ref, lead, now)
		return err
	})
	return result, err
}

func (s Store) sealReviewBundleLead(ref, lead string, now time.Time) (ReviewBundle, error) {
	identity, warning, err := s.SealingIdentity(lead)
	if err != nil {
		return ReviewBundle{}, err
	}
	if identity.Vendor == ImplementationUnknown {
		warning = joinWarnings(warning, "the seal records an unknown implementation vendor: no agent session was detected; seal from the implementing session or declare it with --lead")
	} else if identity.ExecutionDigest == "" {
		warning = joinWarnings(warning, "the seal names no implementation execution (no "+identity.Vendor+" session reference in the environment), so a review that must prove a different actor cannot be attested against it")
	}
	return s.sealReviewBundle(ref, &identity, lead != "", warning, now)
}

// sealReviewBundle seals ref recording identity; declared reseals content a
// bundle already holds when that bundle records another identity. A nil
// identity seals the way bundles were sealed before they recorded one, which
// only the tests of the legacy reading need.
// sealReviewBundle seals ref and records the seal as an activity event
// (spec pose-activity-events-journal R2).
func (s Store) sealReviewBundle(ref string, identity *ReviewBundleImplementation, declared bool, warning string, now time.Time) (ReviewBundle, error) {
	bundle, err := s.sealReviewBundleOnce(ref, identity, declared, warning, now)
	if err == nil {
		s.emitActivityAt(ActivityBundleSealed, activitySpecOf(bundle.Payload.Scope.Ref), bundle.Payload.Subject.Head, map[string]string{"bundle": bundle.BundleID, "scope": bundle.Payload.Scope.Ref}, bundle.BundleID)
	}
	return bundle, err
}

// GoverningSealedReviewBundle is the sealed bundle that governs the content
// of a prepared one, the bundle a seal would hand back, or nil when none
// does (batch round 31, N801).
func (s Store) GoverningSealedReviewBundle(prepared ReviewBundle) (*ReviewBundle, error) {
	sealed, err := s.ListReviewBundles(prepared.Payload.Scope.Ref)
	if err != nil {
		return nil, err
	}
	return governingSealedBundle(sealed, prepared), nil
}

func (s Store) sealReviewBundleOnce(ref string, identity *ReviewBundleImplementation, declared bool, warning string, now time.Time) (ReviewBundle, error) {
	bundle, err := s.PrepareReviewBundle(ref)
	if err != nil {
		return ReviewBundle{}, err
	}
	if len(bundle.Blockers) > 0 {
		return bundle, fmt.Errorf("pose: review bundle is not sealable: %s", strings.Join(bundle.Blockers, "; "))
	}
	sealed, err := s.ListReviewBundles(bundle.Payload.Scope.Ref)
	if err != nil {
		return ReviewBundle{}, err
	}
	// Content a sealed bundle already holds keeps the bundle that governs it,
	// unless a declared identity names another: then the new seal replaces
	// that bundle's identity by name, so it governs whatever the seal instants
	// say, and a historical identity declared again is a new seal, never the
	// historical bundle handed back (spec pose-delegation-routing D3).
	if governing := governingSealedBundle(sealed, bundle); governing != nil {
		if !declared || identity == nil || governing.Payload.Implementation != nil && sameImplementation(*governing.Payload.Implementation, *identity) {
			return *governing, nil
		}
		replaced := *identity
		replaced.Replaces = governing.BundleID
		identity = &replaced
	}
	if blockers := s.sealReadinessBlockers(bundle); len(blockers) > 0 {
		return bundle, fmt.Errorf("pose: review bundle is not sealable: %s", strings.Join(blockers, "; "))
	}
	// A bundle already sealed reads as it was; a new seal holds a validation result,
	// whatever the lifecycle of the scope says.
	if !holdsValidationResult(bundle.Payload.Evidence) {
		scope, err := ParseScopeRef(bundle.Payload.Scope.Ref)
		if err != nil {
			return ReviewBundle{}, err
		}
		graph, err := s.GetDeliveryIntegrity("")
		if err != nil {
			return ReviewBundle{}, err
		}
		if s.reviewScopeRequiresValidationEvidence(scope, bundle.Payload.Plan, graph) {
			return bundle, fmt.Errorf("pose: review bundle is not sealable: %s", noValidationEvidenceBlocker)
		}
	}
	if identity != nil {
		bundle.Payload.Implementation = identity
		digest, err := reviewBundlePayloadDigest(bundle.Payload)
		if err != nil {
			return ReviewBundle{}, err
		}
		bundle.BundleDigest = digest
		bundle.BundleID = "rvb-" + strings.TrimPrefix(digest, "sha256:")[:16]
	}
	if warning != "" {
		bundle.Warnings = uniqueSorted(append(bundle.Warnings, warning))
	}
	bundle.State = "sealed"
	bundle.SealedAt = now.UTC().Truncate(time.Second).Format(time.RFC3339)
	bundle.Path = filepath.ToSlash(filepath.Join(".pose", "review-bundles", bundle.BundleID+".json"))
	bundleDirRel, bundleFile := filepath.ToSlash(filepath.Join(".pose", "review-bundles")), bundle.BundleID+".json"
	if s.writesKeyedEvidence() {
		// A new bundle starts its keyed directory (spec
		// pose-evidence-ledgers-keyed-by-scope R1).
		keyedRel, err := EvidenceBundleRel(bundle.Payload.Scope.Ref, bundle.BundleID)
		if err != nil {
			return ReviewBundle{}, err
		}
		bundleDirRel, bundleFile = keyedRel, keyedBundleFile
		bundle.Path = path.Join(keyedRel, keyedBundleFile)
	}
	dir, err := ensureReviewArtifactDirIn(s.fsys(), s.Root, bundleDirRel, true)
	if err != nil {
		return ReviewBundle{}, err
	}
	path := filepath.Join(dir, bundleFile)
	if existing, readErr := s.LoadReviewBundle(bundle.BundleID); readErr == nil {
		if existing.BundleDigest != bundle.BundleDigest {
			return ReviewBundle{}, fmt.Errorf("pose: review bundle identity collision for %s", bundle.BundleID)
		}
		return existing, nil
	}
	raw, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		return ReviewBundle{}, err
	}
	raw = append(raw, '\n')
	if err := writeImmutableJSONIn(s.fsys(), path, raw); err != nil {
		var durability *PublishDurabilityError
		if errors.As(err, &durability) {
			// The publisher reports this error only after the immutable name is
			// visible. Return the committed identity with the error so operation
			// receipts can distinguish it from a failed publication.
			return bundle, err
		}
		return ReviewBundle{}, err
	}
	return bundle, nil
}

func joinWarnings(a, b string) string {
	if a == "" {
		return b
	}
	return a + "; " + b
}

// sealedBundleMatches reports whether sealed holds the content prepared
// holds: equal digests once prepared carries the implementation sealed
// recorded, which a preparation never has (spec pose-delegation-routing D3).
func sealedBundleMatches(sealed, prepared ReviewBundle) bool {
	return matchesReviewInputs(sealed, prepared.Payload, prepared.BundleDigest)
}
func matchesReviewInputs(sealed ReviewBundle, current ReviewBundlePayload, currentDigest string) bool {
	if sealed.Payload.Implementation == nil || current.Implementation != nil {
		return sealed.BundleDigest == currentDigest
	}
	payload := current
	payload.Implementation = sealed.Payload.Implementation
	digest, err := reviewBundlePayloadDigest(payload)
	return err == nil && digest == sealed.BundleDigest
}

// governingSealedBundle is the sealed bundle that governs prepared's content:
// among the bundles holding it, the newest whose identity no other of them
// replaced. Bundles are in seal order.
func governingSealedBundle(bundles []ReviewBundle, prepared ReviewBundle) *ReviewBundle {
	return governingReviewInputs(bundles, prepared.Payload, prepared.BundleDigest)
}
func governingReviewInputs(bundles []ReviewBundle, current ReviewBundlePayload, digest string) *ReviewBundle {
	matching := []ReviewBundle{}
	for i := range bundles {
		if matchesReviewInputs(bundles[i], current, digest) {
			matching = append(matching, bundles[i])
		}
	}
	if len(matching) == 0 {
		return nil
	}
	bundle := reviewBundleLineage(matching)[0]
	return &bundle
}

// replacementHolds says whether successor really replaced predecessor's
// identity: the same content, under another identity. A sealed `replaces` is
// data and names anything, so an edge between different content counts for no
// selection (spec pose-review-approval-follows-children R4).
func replacementHolds(successor, predecessor ReviewBundle) bool {
	payload := predecessor.Payload
	payload.Implementation = successor.Payload.Implementation
	digest, err := reviewBundlePayloadDigest(payload)
	return err == nil && digest == successor.BundleDigest
}

// reviewBundleReplacements maps each bundle's index to the index of the bundle
// it holds a replacement of.
func reviewBundleReplacements(bundles []ReviewBundle) map[int]int {
	position := make(map[string]int, len(bundles))
	for i := range bundles {
		position[bundles[i].BundleID] = i
	}
	replacements := map[int]int{}
	for i := range bundles {
		impl := bundles[i].Payload.Implementation
		if impl == nil || impl.Replaces == "" {
			continue
		}
		if at, ok := position[impl.Replaces]; ok && at != i && replacementHolds(bundles[i], bundles[at]) {
			replacements[i] = at
		}
	}
	return replacements
}

func replacedReviewBundles(bundles []ReviewBundle) map[string]bool {
	replaced := map[string]bool{}
	for _, at := range reviewBundleReplacements(bundles) {
		replaced[bundles[at].BundleID] = true
	}
	return replaced
}

// reviewBundleLineage orders bundles, given oldest first, newest first by
// lineage: every replacement before what it replaces, and each bundle in the
// newest place of the chain it replaced, since it was sealed after them
// whatever its seal time says. Bundles in a replacement cycle follow newest
// first. Every selection reads this one order, so none can disagree with
// another (spec pose-review-approval-follows-children R4, D3).
func reviewBundleLineage(bundles []ReviewBundle) []ReviewBundle {
	replacements := reviewBundleReplacements(bundles)
	successors := make([]int, len(bundles))
	newest := make([]int, len(bundles))
	for i := range bundles {
		newest[i] = i
		seen := map[int]bool{i: true}
		for at, ok := replacements[i]; ok && !seen[at]; at, ok = replacements[at] {
			seen[at] = true
			newest[i] = max(newest[i], at)
		}
	}
	for _, at := range replacements {
		successors[at]++
	}
	placed := make([]bool, len(bundles))
	ordered := make([]ReviewBundle, 0, len(bundles))
	better := func(a, b int) bool {
		return b < 0 || newest[a] > newest[b] || newest[a] == newest[b] && a > b
	}
	for len(ordered) < len(bundles) {
		next, cycle := -1, -1
		for i := range bundles {
			if placed[i] {
				continue
			}
			if successors[i] == 0 && better(i, next) {
				next = i
			}
			if better(i, cycle) {
				cycle = i
			}
		}
		if next < 0 {
			next = cycle
		}
		placed[next] = true
		ordered = append(ordered, bundles[next])
		if at, ok := replacements[next]; ok && !placed[at] {
			successors[at]--
		}
	}
	return ordered
}

func sameImplementation(a, b ReviewBundleImplementation) bool {
	return a.Vendor == b.Vendor && a.Model == b.Model && a.Source == b.Source && a.Principal == b.Principal
}

// SealingIdentity is the identity a seal records: lead when declared, the
// session's otherwise, with the model from routing.lead_models (R2, R3).
func (s Store) SealingIdentity(lead string) (ReviewBundleImplementation, string, error) {
	var leadModels map[string]string
	if policy, _, found, err := s.LoadDelegationPolicy(); err == nil && found && policy.Routing != nil {
		leadModels = policy.Routing.LeadModels
	}
	return EnvironmentSessionIdentity(lead, leadModels)
}

func writeImmutableJSON(path string, raw []byte) error {
	return writeImmutableJSONIn(NativeFiles(), path, raw)
}

func writeImmutableJSONIn(files Files, path string, raw []byte) error {
	if len(raw) > maxReviewBundleBytes {
		return fmt.Errorf("pose: review artifact exceeds %d bytes", maxReviewBundleBytes)
	}
	if err := files.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := files.Publish(path, raw, 0o644, PublishAuthoritative, PublishExpectation{Mode: ExpectAbsent}); err != nil {
		if errors.Is(err, ErrPublishConflict) {
			return fmt.Errorf("pose: immutable review artifact already exists: %s", filepath.Base(path))
		}
		return err
	}
	return nil
}

func strictJSONFileIn(files Files, path string, target any) error {
	file, err := files.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maxReviewBundleBytes+1))
	if err != nil {
		return err
	}
	if len(raw) > maxReviewBundleBytes {
		return fmt.Errorf("review artifact exceeds %d bytes", maxReviewBundleBytes)
	}
	if err := rejectDuplicateJSONKeysAndControls(raw); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return fmt.Errorf("trailing JSON content")
		}
		return fmt.Errorf("trailing JSON content: %w", err)
	}
	return nil
}

// strictJSONFile reads the filesystem directly; strictJSONFileIn reads the operation's files.
func strictJSONFile(path string, target any) error {
	return strictJSONFileIn(NativeFiles(), path, target)
}

func rejectDuplicateJSONKeysAndControls(raw []byte) error {
	return rejectDuplicateJSONKeys(raw, true, false)
}

// rejectDuplicateJSONKeys refuses a JSON document with a duplicate object
// field or trailing content; with controls it also refuses control
// characters in strings and keys. With fold, two keys that differ only in
// case are duplicates too, because encoding/json matches a field
// case-insensitively and the later one would silently replace the first.
func rejectDuplicateJSONKeys(raw []byte, controls, fold bool) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var walk func() error
	checkText := func(value string) error {
		if !controls {
			return nil
		}
		for _, r := range value {
			if r < 0x20 || r == 0x7f {
				return fmt.Errorf("JSON string contains a control character")
			}
		}
		return nil
	}
	walk = func() error {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		switch value := token.(type) {
		case json.Delim:
			switch value {
			case '{':
				seen := map[string]bool{}
				for decoder.More() {
					keyToken, err := decoder.Token()
					if err != nil {
						return err
					}
					key, ok := keyToken.(string)
					if !ok {
						return fmt.Errorf("JSON object key must be a string")
					}
					if err := checkText(key); err != nil {
						return err
					}
					name := key
					if fold {
						name = foldJSONKey(key)
					}
					if seen[name] {
						return fmt.Errorf("duplicate JSON field %q", key)
					}
					seen[name] = true
					if err := walk(); err != nil {
						return err
					}
				}
				end, err := decoder.Token()
				if err != nil || end != json.Delim('}') {
					return fmt.Errorf("malformed JSON object")
				}
			case '[':
				for decoder.More() {
					if err := walk(); err != nil {
						return err
					}
				}
				end, err := decoder.Token()
				if err != nil || end != json.Delim(']') {
					return fmt.Errorf("malformed JSON array")
				}
			default:
				return fmt.Errorf("unexpected JSON delimiter %q", value)
			}
		case string:
			return checkText(value)
		}
		return nil
	}
	if err := walk(); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		if err == nil {
			return fmt.Errorf("trailing JSON content")
		}
		return fmt.Errorf("trailing JSON content: %w", err)
	}
	return nil
}

func (s Store) LoadReviewBundle(id string) (ReviewBundle, error) {
	if !strings.HasPrefix(id, "rvb-") || len(id) != 20 {
		return ReviewBundle{}, fmt.Errorf("pose: invalid review bundle id %q", id)
	}
	// A keyed bundle is read in its directory, and must belong to the scope
	// the directory names (spec pose-evidence-ledgers-keyed-by-scope R1, R3).
	if keyed, ok, err := s.keyedBundleRel(id); err != nil {
		return ReviewBundle{}, err
	} else if ok {
		return s.loadKeyedReviewBundle(keyed)
	}
	dir, err := ensureReviewArtifactDirIn(s.fsys(), s.Root, filepath.ToSlash(filepath.Join(".pose", "review-bundles")), false)
	if err != nil {
		return ReviewBundle{}, err
	}
	return s.loadReviewBundleFile(id, filepath.Join(dir, id+".json"), filepath.ToSlash(filepath.Join(".pose", "review-bundles", id+".json")))
}

// loadKeyedReviewBundle reads the bundle of a keyed directory.
func (s Store) loadKeyedReviewBundle(keyed keyedBundle) (ReviewBundle, error) {
	dir, err := ensureReviewArtifactDirIn(s.fsys(), s.Root, keyed.Rel, false)
	if err != nil {
		return ReviewBundle{}, err
	}
	bundle, err := s.loadReviewBundleFile(keyed.ID, filepath.Join(dir, keyedBundleFile), path.Join(keyed.Rel, keyedBundleFile))
	if err != nil {
		return ReviewBundle{}, err
	}
	if bundle.Payload.Scope.Ref != keyed.Scope {
		return ReviewBundle{}, &misplacedEvidenceError{Record: keyed.ID, KeptUnder: keyed.Scope, BelongsTo: bundle.Payload.Scope.Ref}
	}
	return bundle, nil
}

// misplacedEvidenceError: a keyed record is in the directory of another
// scope or bundle than its own (spec pose-evidence-ledgers-keyed-by-scope R3).
type misplacedEvidenceError struct{ Record, KeptUnder, BelongsTo string }

func (e *misplacedEvidenceError) Error() string {
	return fmt.Sprintf("pose: review record %s is kept under %s but belongs to %s", e.Record, e.KeptUnder, e.BelongsTo)
}

// loadReviewBundleFile reads and verifies the bundle id at file, recorded as rel.
func (s Store) loadReviewBundleFile(id, file, rel string) (ReviewBundle, error) {
	path := file
	var bundle ReviewBundle
	if err := strictJSONFileIn(s.fsys(), path, &bundle); err != nil {
		return ReviewBundle{}, fmt.Errorf("pose: reading review bundle %s: %w", id, err)
	}
	if bundle.SchemaVersion != ReviewBundleSchemaVersion || bundle.BundleID != id || bundle.State != "sealed" {
		return ReviewBundle{}, fmt.Errorf("pose: malformed review bundle %s", id)
	}
	digest, err := reviewBundlePayloadDigest(bundle.Payload)
	if err != nil || digest != bundle.BundleDigest || id != "rvb-"+strings.TrimPrefix(digest, "sha256:")[:16] {
		return ReviewBundle{}, fmt.Errorf("pose: review bundle %s digest mismatch", id)
	}
	if impl := bundle.Payload.Implementation; impl != nil {
		if err := validateBundleImplementation(*impl); err != nil {
			return ReviewBundle{}, fmt.Errorf("pose: review bundle %s: %w", id, err)
		}
	}
	// The order of bundles is by the instant they were sealed: a bundle without a valid one
	// has no known place in the history, and is not read as the oldest.
	if _, ok := reviewInstant(bundle.SealedAt); !ok {
		return ReviewBundle{}, fmt.Errorf("pose: review bundle %s has no valid sealed_at", id)
	}
	bundle.Path = rel
	return bundle, nil
}

func (s Store) ListReviewBundles(scope string) ([]ReviewBundle, error) {
	read, err := s.ReadReviewBundles(scope)
	return read.Bundles, err
}

// ReviewBundlesRead is the sealed bundles a read found and the records it could not
// read (spec pose-source-coverage-integrity). A bundle that is lost is not absent.
type ReviewBundlesRead struct {
	Bundles  []ReviewBundle
	Coverage SourceCoverage
}

// attributeLoss names, from the readable prefix of a record that could not be read
// whole, the scope or bundle it belongs to: the string at one structural path, once.
// A prefix that never reaches it, reaches it twice or crosses an array attributes
// nothing, and the loss then concerns any scope.
func attributeLoss(loss SourceLoss, raw []byte, path ...string) SourceLoss {
	if value, found, ambiguous := sniffJSONString(raw, path...); found && !ambiguous && value != "" {
		loss.Scope, loss.AttributedBy = value, "header"
	}
	return loss
}

// ReadReviewBundles lists sealed bundles and reports the records it could not read. A
// record that does not parse is attributed to the scope its readable prefix names; one
// that names none is unattributed, and may be a bundle of any scope.
func (s Store) ReadReviewBundles(scope string) (ReviewBundlesRead, error) {
	var err error
	s, err = s.prepareReviewOperationRead()
	if err != nil {
		return ReviewBundlesRead{}, err
	}
	coverage := SourceCoverage{Losses: []SourceLoss{}}
	bundles := []ReviewBundle{}
	if err := s.readLegacyReviewBundles(scope, &bundles, &coverage); err != nil {
		return ReviewBundlesRead{}, err
	}
	if err := s.readKeyedReviewBundles(scope, &bundles, &coverage); err != nil {
		return ReviewBundlesRead{}, err
	}
	s.sortReviewBundles(bundles)
	coverage.Normalize()
	return ReviewBundlesRead{Bundles: bundles, Coverage: coverage}, nil
}

// readKeyedReviewBundles adds the keyed bundles of scope, or every keyed
// bundle when scope is empty. A scope read lists only the scope's directory;
// a bundle kept under a scope it does not belong to is a loss, never the
// other scope's (spec pose-evidence-ledgers-keyed-by-scope R2, R3).
func (s Store) readKeyedReviewBundles(scope string, bundles *[]ReviewBundle, coverage *SourceCoverage) error {
	var keyed []keyedBundle
	if scope == "" {
		index, err := s.keyedEvidence()
		if err != nil {
			return err
		}
		for _, loss := range index.Losses {
			coverage.Add(loss)
		}
		for _, b := range index.Bundles {
			keyed = append(keyed, b)
		}
		sort.Slice(keyed, func(i, j int) bool { return keyed[i].Rel < keyed[j].Rel })
	} else {
		if _, err := ParseScopeRef(scope); err != nil {
			// A scope no keyed directory can name has no keyed bundles.
			return nil
		}
		list, losses, err := s.keyedBundlesOf(scope)
		if err != nil {
			if s.reviewView != nil {
				s.reviewView.observeDirectoryError(s, err)
			}
			return err
		}
		for _, loss := range losses {
			coverage.Add(loss)
		}
		keyed = list
	}
	for _, b := range keyed {
		bundle, err := s.loadKeyedReviewBundle(b)
		if err != nil {
			loss := SourceLoss{Producer: "review-bundles", Artifact: path.Join(b.Rel, keyedBundleFile), Kind: LossInvalid, Detail: err.Error()}
			var misplaced *misplacedEvidenceError
			if scope != "" && !errors.As(err, &misplaced) {
				// The scope's own directory holds what cannot be read: its
				// history is not known (as for a legacy bundle naming it).
				return err
			}
			coverage.Add(loss)
			continue
		}
		*bundles = append(*bundles, bundle)
	}
	return nil
}

// readLegacyReviewBundles adds the bundles of the ledger directory of
// before, as every reader did before the keyed layout.
func (s Store) readLegacyReviewBundles(scope string, bundles *[]ReviewBundle, coverage *SourceCoverage) error {
	dir, err := ensureReviewArtifactDirIn(s.fsys(), s.Root, filepath.ToSlash(filepath.Join(".pose", "review-bundles")), false)
	if err != nil && scope != "" && s.reviewView != nil {
		s.reviewView.observeDirectoryError(s, err)
	}
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	entries, err := s.fsys().ReadDir(dir)
	if err != nil && scope != "" && s.reviewView != nil {
		s.reviewView.observeDirectoryError(s, err)
	}
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var headers map[string]reviewHeaderObservation
	if scope != "" {
		headers, err = s.reviewBundleHeaders(dir, entries)
		if err != nil {
			return err
		}
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		rel := filepath.ToSlash(filepath.Join(".pose", "review-bundles", entry.Name()))
		if scope != "" {
			var observation reviewHeaderObservation
			if headers != nil {
				observation = headers[entry.Name()]
			} else {
				observation = readReviewBundleHeader(s.fsys(), dir, entry.Name())
			}
			if observation.loss != nil {
				coverage.Add(*observation.loss)
				continue
			}
			if observation.owner != scope {
				continue
			}
		}
		bundle, loadErr := s.LoadReviewBundle(id)
		if loadErr != nil {
			if scope != "" {
				return loadErr
			}
			loss := SourceLoss{Producer: "review-bundles", Artifact: rel, Kind: LossParseError, Detail: loadErr.Error()}
			if raw, readErr := s.fsys().ReadFile(filepath.Join(dir, entry.Name())); readErr == nil {
				if futureSchema(raw) {
					// Well-formed JSON of a format this engine does not read.
					loss.Kind, loss.Detail = LossUnsupported, "the record has a schema_version this engine does not read"
				}
				loss = attributeLoss(loss, raw, "payload", "scope", "ref")
			} else {
				loss.Kind, loss.Detail = LossReadError, readErr.Error()
			}
			coverage.Add(loss)
			continue
		}
		if scope == "" || bundle.Payload.Scope.Ref == scope {
			*bundles = append(*bundles, bundle)
		}
	}
	return nil
}

// sortReviewBundles puts bundles in the seal order every selection starts from.
func (s Store) sortReviewBundles(bundles []ReviewBundle) {
	sort.Slice(bundles, func(i, j int) bool {
		return reviewInstantLess(bundles[i].SealedAt, bundles[i].BundleID, bundles[j].SealedAt, bundles[j].BundleID)
	})
	s.orderTiedBundlesNegativeLast(bundles)
}

// orderTiedBundlesNegativeLast settles bundles sealed in the same instant. Seal times have a
// resolution of a second and the identifier is a hash, so which of them is newer cannot be told:
// the one whose latest attestation rejects the work or requests changes is placed last, where a
// reader takes the current word, so an approval of a sibling cannot be kept over it.
func (s Store) orderTiedBundlesNegativeLast(bundles []ReviewBundle) {
	for start := 0; start < len(bundles); {
		end := start + 1
		first, firstOK := reviewInstant(bundles[start].SealedAt)
		for end < len(bundles) {
			next, ok := reviewInstant(bundles[end].SealedAt)
			if !firstOK || !ok || !first.Equal(next) {
				break
			}
			end++
		}
		if end-start > 1 {
			negative := map[string]bool{}
			for _, bundle := range bundles[start:end] {
				read, err := s.ReadReviewAttestations(bundle.BundleID)
				if err != nil || len(read.Coverage.LossesFor(bundle.BundleID)) > 0 {
					// A history that cannot be read may hold a rejection: it is placed where a
					// rejection would be, so that nothing is retained over it.
					negative[bundle.BundleID] = true
					continue
				}
				if len(read.Attestations) > 0 {
					decision := read.Attestations[len(read.Attestations)-1].Decision
					negative[bundle.BundleID] = decision == "rejected" || decision == "changes-requested"
				}
			}
			group := bundles[start:end]
			sort.SliceStable(group, func(i, j int) bool { return !negative[group[i].BundleID] && negative[group[j].BundleID] })
		}
		start = end
	}
}

func (s Store) CurrentReviewBundle(scope string) (*ReviewBundle, error) {
	prepared, err := s.PrepareReviewBundle(scope)
	if err != nil {
		return nil, err
	}
	bundles, err := s.ListReviewBundles(scope)
	if err != nil {
		return nil, err
	}
	return s.matchSealedReviewBundle(scope, prepared, bundles)
}

// matchSealedReviewBundle returns the newest sealed bundle whose digest equals
// the prepared one. A milestone bundle sealed with its roadmap as federated
// coordinator is matched against the legacy preparation instead, so it stays
// fresh exactly while that sealed roadmap-wide snapshot is unchanged. That
// snapshot contains every edge of the milestone's own manifest, so revocation
// or a source change still stales it.
func (s Store) matchSealedReviewBundle(scope string, prepared ReviewBundle, bundles []ReviewBundle) (*ReviewBundle, error) {
	return s.matchReviewInputs(scope, prepared.Payload, prepared.BundleDigest, bundles)
}
func (s Store) matchReviewInputs(scope string, payload ReviewBundlePayload, digest string, bundles []ReviewBundle) (*ReviewBundle, error) {
	if governing := governingReviewInputs(bundles, payload, digest); governing != nil {
		return governing, nil
	}
	if payload.Scope.Kind != "milestone" || s.FederatedResolver == nil {
		return nil, nil
	}
	coordinated := []ReviewBundle{}
	for i := range bundles {
		if manifest := bundles[i].Payload.FederatedManifest; manifest != nil && manifest.Coordinator.Kind == "roadmap" {
			coordinated = append(coordinated, bundles[i])
		}
	}
	if len(coordinated) == 0 {
		return nil, nil
	}
	legacy, err := s.currentReviewInputs(scope, true)
	if err != nil {
		return nil, err
	}
	return governingReviewInputs(coordinated, legacy.Payload, legacy.digest), nil
}

// AutoAttestReviewBundle prepares an attestation from the bundle's validated
// evidence and plan dispositions, and records it only when nothing is left for
// a reviewer to answer.
//
// It used to record an `approved` decision for every required criterion,
// including the ones no check reports on. In POSE's own history that produced
// 458 of 470 attestations in which every criterion cites the same single
// evidence reference and no criterion carries a conclusion — `roadmap-outcome`
// has six criteria and not one evidence class, so a roadmap closeout was
// approved in full by whichever result happened to be first in the bundle. The
// collection half of that was always useful and is kept; the approval half is
// what this stops doing (spec pose-abm-review-soundness).
func (s Store) AutoAttestReviewBundle(bundleID, reviewer string, apply bool, now time.Time) (ReviewAttestation, error) {
	return s.autoAttestReviewBundle(bundleID, reviewer, apply, now)
}

func (s Store) autoAttestReviewBundle(bundleID, reviewer string, apply bool, now time.Time) (ReviewAttestation, error) {
	prepared, err := s.PrepareReviewAttestation(bundleID, reviewer, now)
	if err != nil {
		return ReviewAttestation{}, err
	}
	if !prepared.Complete {
		if !apply {
			return prepared.Attestation, nil
		}
		return ReviewAttestation{}, fmt.Errorf("pose: %s", ReviewPendencySummary(bundleID, prepared.Pending))
	}
	if !apply {
		return prepared.Attestation, nil
	}
	return s.RecordReviewAttestation(prepared.Attestation, now)
}

// ReviewPendencySummary renders the pendencies as one actionable line: what is
// unanswered, why, and the command that answers it.
func ReviewPendencySummary(bundleID string, pending []ReviewAttestationPendency) string {
	ids := make([]string, 0, len(pending))
	for _, item := range pending {
		ids = append(ids, item.Criterion)
	}
	sort.Strings(ids)
	return fmt.Sprintf("bundle %s has %d criteria awaiting a reviewer's judgment (%s); record them with `pose review attest --criterion ID|passed|<evidence>|<conclusion>` (or `not-applicable`, or `finding`), because no collected evidence answers them", bundleID, len(pending), strings.Join(ids, ", "))
}

// PrepareReviewAttestation answers every criterion automation may answer and
// reports the rest as pendencies. It never writes.
func (s Store) PrepareReviewAttestation(bundleID, reviewer string, now time.Time) (ReviewAttestationPreparation, error) {
	att, pending, err := s.prepareReviewAttestation(bundleID, reviewer, now)
	if err != nil {
		return ReviewAttestationPreparation{}, err
	}
	return ReviewAttestationPreparation{Attestation: att, Pending: pending, Complete: len(pending) == 0}, nil
}

func (s Store) prepareReviewAttestation(bundleID, reviewer string, now time.Time) (ReviewAttestation, []ReviewAttestationPendency, error) {
	bundle, err := s.LoadReviewBundle(bundleID)
	if err != nil {
		return ReviewAttestation{}, nil, err
	}
	if reviewer == "" {
		reviewer = "agent:auto-attest"
	}
	scope, _ := ParseScopeRef(bundle.Payload.Scope.Ref)
	graph, _ := s.GetDeliveryIntegrity("")
	requiresEvidence := s.reviewScopeRequiresValidationEvidence(scope, bundle.Payload.Plan, graph)
	if !holdsValidationResult(bundle.Payload.Evidence) && requiresEvidence {
		return ReviewAttestation{}, nil, fmt.Errorf("pose: bundle %s has no passed structured validation evidence", bundleID)
	}
	evidenceRefs := make([]string, 0, len(bundle.Payload.Evidence))
	byClass := map[string][]string{}
	evidenceModule := map[string]string{}
	for _, ev := range bundle.Payload.Evidence {
		ref := ev.EvidenceClass + ":" + ev.ID
		evidenceRefs = append(evidenceRefs, ref)
		byClass[ev.EvidenceClass] = append(byClass[ev.EvidenceClass], ref)
		evidenceModule[ref] = ev.Module
	}
	// Pick evidence that answers for the component being asked about. Taking the
	// first of a class was fine while nothing compared modules; now that the
	// validator does, it would make this command record an immutable
	// attestation the engine itself rejects — and `--apply` reports success
	// before verification ever runs.
	pickScoped := func(classes []string, components []string) string {
		for _, class := range classes {
			for _, ref := range byClass[class] {
				if len(components) == 0 {
					return ref
				}
				for _, component := range components {
					if moduleMatchesTarget(evidenceModule[ref], component) {
						return ref
					}
				}
			}
		}
		return ""
	}
	sort.Strings(evidenceRefs)

	judgmentGoverned, _ := BundleGovernedBy(bundle, "explicit-judgment")
	pending := []ReviewAttestationPendency{}
	criteria := make([]ReviewCriterion, 0, len(bundle.Payload.Plan.Criteria))
	for _, criterion := range bundle.Payload.Plan.Criteria {
		if !criterion.Required {
			continue
		}
		if judgmentGoverned && ReviewCriterionKind(criterion) == ReviewCriterionKindJudgment {
			// The criterion no check reports on. Collecting evidence for it is
			// still useful and still happens — it is sealed in the bundle and
			// the reviewer cites it. What stops here is answering on the
			// reviewer's behalf.
			reason := "no registered check reports on this criterion"
			if len(criterion.EvidenceClasses) > 0 {
				reason = "the profile asks a reviewer to conclude, even though evidence of class " + strings.Join(criterion.EvidenceClasses, "|") + " exists"
			}
			pending = append(pending, ReviewAttestationPendency{Criterion: criterion.ID, Kind: ReviewCriterionKindJudgment, Reason: reason,
				Code: "judgment-unanswered", Source: bundleID, Condition: DiagnosticCatalog["judgment-unanswered"].Condition})
			continue
		}
		critEvidence := pickScoped(criterion.EvidenceClasses, reviewCriterionComponents(bundle.Payload.Plan, criterion))
		if critEvidence == "" && len(criterion.EvidenceClasses) == 0 && len(bundle.Payload.Evidence) > 0 {
			// A criterion that asks for no particular class is satisfied by any
			// sealed evidence. Citing the first is weak, but it is real and in
			// the bundle, which is the property that was missing.
			first := bundle.Payload.Evidence[0]
			critEvidence = first.EvidenceClass + ":" + first.ID
		}
		if critEvidence == "" {
			// This used to invent a reference — `<class>:auto-attest`, or the
			// first unrelated ref in the bundle, or `docs:auto-attest`. The
			// invented ref pointed at nothing, and nothing downstream checked
			// it, so the command recorded a passed criterion that no evidence
			// supported.
			//
			// Where the scope is expected to carry validation evidence, the
			// honest answer is to refuse: the check exists and was not run, and
			// a reviewer must run it or disposition the criterion themselves
			// with a reason. Where it is not — a documentation-only spec with no
			// delivery target, the case the same distinction already exempts
			// above — the criterion is recorded not-applicable, naming what is
			// missing. Either way the absence is visible instead of dressed as
			// a pass.
			if requiresEvidence {
				if len(criterion.EvidenceClasses) > 0 {
					return ReviewAttestation{}, nil, fmt.Errorf("pose: criterion %s requires evidence class %s and bundle %s seals none; run the check, or record the criterion as not-applicable with a rationale using `pose review attest`", criterion.ID, strings.Join(criterion.EvidenceClasses, "|"), bundleID)
				}
				return ReviewAttestation{}, nil, fmt.Errorf("pose: criterion %s has no evidence in bundle %s; run a check, or record the criterion as not-applicable with a rationale using `pose review attest`", criterion.ID, bundleID)
			}
			rationale := "the scope carries no delivery target, so no validation evidence is collected for it"
			if len(criterion.EvidenceClasses) > 0 {
				rationale = "the scope carries no delivery target, so no evidence of class " + strings.Join(criterion.EvidenceClasses, "|") + " is collected for it"
			}
			criteria = append(criteria, ReviewCriterion{
				ID:          criterion.ID,
				Disposition: "not-applicable",
				Rationale:   rationale,
			})
			continue
		}
		evidenceRefs = append(evidenceRefs, critEvidence)
		criteria = append(criteria, ReviewCriterion{
			ID:          criterion.ID,
			Disposition: "passed",
			Evidence:    critEvidence,
		})
	}
	evidenceRefs = uniqueSorted(evidenceRefs)

	tools := make([]ReviewToolDisposition, 0, len(bundle.Payload.Plan.Tools))
	for _, tool := range bundle.Payload.Plan.Tools {
		disposition := ReviewToolDisposition{
			ID:        tool.ID,
			Component: tool.Component,
		}
		if containsFold(tool.Preconditions, "review-complete") {
			disposition.Disposition = "deferred"
			disposition.Rationale = "post-review gate"
		} else if tool.ProducerCoverage == "none" {
			// A fact the engine computed from the matrix, not a judgment: this
			// component declares that it runs no check, so nothing can produce
			// what the tool asks for. Preparing it here is what keeps the
			// reviewer from having to cite another component's result.
			disposition.Disposition = "not-used"
			disposition.Rationale = "the validation matrix declares this component runs no check, so no producer can emit evidence of class " + strings.Join(tool.EvidenceClasses, "|")
		} else if tool.Requiredness == "recommended" {
			disposition.Disposition = "not-used"
			disposition.Rationale = "not used during automated attestation"
		} else {
			toolEv := ""
			toolComponents := []string{}
			if tool.Component != "" {
				toolComponents = append(toolComponents, tool.Component)
			}
			toolEv = pickScoped(tool.EvidenceClasses, toolComponents)
			if toolEv == "" && len(tool.EvidenceClasses) == 0 {
				// A tool that declares no evidence class does not report a
				// validation result at all — `artifact-check` and `review-check`
				// are POSE commands, and what supports their disposition is that
				// the command ran. Naming the tool is a real reference to that;
				// reaching for an unrelated sealed result, as this used to, said
				// nothing about whether the tool ran.
				toolEv = "check:" + tool.ID
			}
			if toolEv == "" {
				// The same invention the criteria path stopped doing one spec
				// ago, on the other half of the attestation: `validation:auto-
				// attest`, `<class>:auto-attest`, `docs:auto-attest` — none of
				// them pointing at anything, and nothing downstream checking.
				// The distinction between a judged review and a stamped one
				// does not survive one half of it being fabricated.
				if requiresEvidence {
					if len(tool.EvidenceClasses) > 0 {
						return ReviewAttestation{}, nil, fmt.Errorf("pose: review tool %s requires evidence class %s and bundle %s seals none; run the tool, or record its disposition with `pose review attest --tool`", tool.ID, strings.Join(tool.EvidenceClasses, "|"), bundleID)
					}
					return ReviewAttestation{}, nil, fmt.Errorf("pose: review tool %s has no evidence in bundle %s; run the tool, or record its disposition with `pose review attest --tool`", tool.ID, bundleID)
				}
				// `deferred`, not `not-used`: a required tool recorded not-used
				// is a blocker whatever the reason, while a deferral is the
				// disposition the engine already accepts for a tool whose
				// precondition this scope cannot meet.
				disposition.Disposition = "deferred"
				disposition.Rationale = "the scope carries no delivery target, so no evidence this tool reports is collected for it"
				tools = append(tools, disposition)
				continue
			}
			disposition.Disposition = "passed"
			disposition.Evidence = toolEv
		}
		tools = append(tools, disposition)
	}

	decision := "approved"
	if len(pending) > 0 {
		// A preparation that still owes answers is not an approval waiting to
		// be written. Naming the decision `changes-requested` keeps the object
		// honest if anything persists it anyway: the verifier refuses it, which
		// is the correct outcome for a review nobody finished.
		decision = "changes-requested"
	}
	att := ReviewAttestation{
		BundleID:     bundle.BundleID,
		BundleDigest: bundle.BundleDigest,
		Reviewer:     reviewer,
		Decision:     decision,
		Criteria:     criteria,
		Tools:        tools,
		EvidenceRefs: evidenceRefs,
		Findings:     []ReviewFinding{},
	}
	sort.Slice(pending, func(i, j int) bool { return pending[i].Criterion < pending[j].Criterion })
	return att, pending, nil
}

// RecordReviewAttestation appends an immutable decision for one sealed bundle.
func (s Store) RecordReviewAttestation(att ReviewAttestation, now time.Time) (ReviewAttestation, error) {
	var result ReviewAttestation
	err := s.withReviewAttestationWriteGuard("review.attestation.record", att, func(guarded Store) error {
		var err error
		result, err = guarded.recordReviewAttestation(att, now, false)
		return err
	})
	return result, err
}

func (s Store) recordReviewAttestation(att ReviewAttestation, now time.Time, signed bool) (ReviewAttestation, error) {
	bundle, err := s.LoadReviewBundle(att.BundleID)
	if err != nil {
		return ReviewAttestation{}, err
	}
	policy, _, err := s.loadReviewPolicy()
	if err != nil {
		return ReviewAttestation{}, err
	}
	if policy.RequireSignedAttestations && !signed {
		return ReviewAttestation{}, fmt.Errorf("pose: review policy requires a trusted signed attestation envelope")
	}
	att, err = completeReviewAttestation(bundle, s.withRunReviewerLevel(att), now)
	if err != nil {
		return ReviewAttestation{}, err
	}
	// The approval preflight runs here, in the one writer every channel shares,
	// before anything is written: an approval the verifier would reject is
	// refused, not recorded and rejected later (spec
	// pose-review-approval-domain-preflight).
	if blockers := s.reviewApprovalAdmissionBlockers(bundle, att, now); len(blockers) > 0 {
		return ReviewAttestation{}, &ReviewApprovalRefusal{BundleID: bundle.BundleID, Blockers: blockers}
	}
	// The attestation is kept where its bundle is (spec
	// pose-evidence-ledgers-keyed-by-scope R1).
	attDirRel := filepath.ToSlash(filepath.Join(".pose", "review-attestations"))
	if keyed, ok, err := s.keyedBundleRel(bundle.BundleID); err != nil {
		return ReviewAttestation{}, err
	} else if ok {
		attDirRel = path.Join(keyed.Rel, keyedAttestationsSubdir)
	}
	att.Path = path.Join(attDirRel, att.AttestationID+".json")
	dir, err := ensureReviewArtifactDirIn(s.fsys(), s.Root, attDirRel, true)
	if err != nil {
		return ReviewAttestation{}, err
	}
	path := filepath.Join(dir, att.AttestationID+".json")
	if existing, loadErr := s.LoadReviewAttestation(att.AttestationID); loadErr == nil {
		existingRaw, _ := json.Marshal(existing)
		candidateRaw, _ := json.Marshal(att)
		if bytes.Equal(existingRaw, candidateRaw) {
			return existing, nil
		}
		return ReviewAttestation{}, fmt.Errorf("pose: review attestation identity collision for %s", att.AttestationID)
	}
	raw, err := json.MarshalIndent(att, "", "  ")
	if err != nil {
		return ReviewAttestation{}, err
	}
	if err := writeImmutableJSONIn(s.fsys(), path, append(raw, '\n')); err != nil {
		var durability *PublishDurabilityError
		if errors.As(err, &durability) {
			return att, err
		}
		return ReviewAttestation{}, err
	}
	// The recorded decision is the review's authoritative outcome, an
	// activity event of its own (pose-activity-events-journal R2; batch
	// round 19, J10).
	payload := map[string]string{"decision": att.Decision, "bundle": att.BundleID, "scope": bundle.Payload.Scope.Ref}
	if att.Run != nil {
		payload["run"] = att.Run.RunID
	}
	s.emitActivity(ActivityReviewDecided, activitySpecOf(bundle.Payload.Scope.Ref), payload, att.AttestationID)
	return att, nil
}

// completeReviewAttestation fills and checks what recording sets: the bundle
// binding, schema, attested time and content-derived id. Recording and the MCP
// preview share it, so an issuer that signs a previewed attestation signs the
// bytes that will be recorded (spec pose-mcp-review-attest-signed-only).
func completeReviewAttestation(bundle ReviewBundle, att ReviewAttestation, now time.Time) (ReviewAttestation, error) {
	if att.Limitations == nil {
		att.Limitations = append([]string(nil), bundle.Payload.Plan.Limitations...)
	}
	if strings.Join(att.Limitations, "\x00") != strings.Join(bundle.Payload.Plan.Limitations, "\x00") {
		return ReviewAttestation{}, fmt.Errorf("pose: attestation must retain the sealed review limitations")
	}
	if att.BundleDigest == "" {
		att.BundleDigest = bundle.BundleDigest
	}
	if att.BundleDigest != bundle.BundleDigest {
		return ReviewAttestation{}, fmt.Errorf("pose: attestation bundle digest mismatch")
	}
	if att.Reviewer == "" || strings.ContainsAny(att.Reviewer, "\r\n") || (!strings.HasPrefix(att.Reviewer, "agent:") && !strings.HasPrefix(att.Reviewer, "human:")) {
		return ReviewAttestation{}, fmt.Errorf("pose: invalid reviewer execution identity")
	}
	if att.Decision != "approved" && att.Decision != "approved-with-reservations" && att.Decision != "changes-requested" && att.Decision != "rejected" {
		return ReviewAttestation{}, fmt.Errorf("pose: invalid review decision %q", att.Decision)
	}
	if err := ValidateReviewAttribution(att); err != nil {
		return ReviewAttestation{}, err
	}
	// An attestation built by this engine is written at schema 2; one that
	// arrives already at schema 1 (bytes an issuer signed in that version)
	// keeps it, since its signature covers it, and states no level.
	if att.SchemaVersion != ReviewBundleSchemaVersion {
		att.SchemaVersion = ReviewAttestationSchemaVersion
	}
	if err := checkAttestationReviewerLevel(att); err != nil {
		return ReviewAttestation{}, err
	}
	if att.AttestedAt == "" {
		att.AttestedAt = now.UTC().Truncate(time.Second).Format(time.RFC3339)
	} else if _, err := time.Parse(time.RFC3339, att.AttestedAt); err != nil {
		return ReviewAttestation{}, fmt.Errorf("pose: attested_at must be RFC3339")
	}
	att.BundleID = bundle.BundleID
	att.BundleDigest = bundle.BundleDigest
	expectedAttestationID := reviewAttestationID(att)
	if att.AttestationID == "" {
		att.AttestationID = expectedAttestationID
	} else if att.AttestationID != expectedAttestationID {
		return ReviewAttestation{}, fmt.Errorf("pose: attestation id does not match its content digest")
	}
	if !strings.HasPrefix(att.AttestationID, "rva-") || len(att.AttestationID) != 20 {
		return ReviewAttestation{}, fmt.Errorf("pose: invalid attestation id")
	}
	return att, nil
}

// SignableReviewAttestation completes a draft attestation for its sealed bundle
// as recording would, including the confirmation digest when the draft names a
// confirming principal, and returns it with the canonical bytes a trusted
// issuer signs into a ReviewAttestationEnvelope. It records nothing.
func (s Store) SignableReviewAttestation(att ReviewAttestation, now time.Time) (ReviewAttestation, []byte, error) {
	bundle, err := s.LoadReviewBundle(att.BundleID)
	if err != nil {
		return ReviewAttestation{}, nil, err
	}
	if att.BundleDigest == "" {
		att.BundleDigest = bundle.BundleDigest
	}
	if a := att.Attribution; a != nil && a.ConfirmedBy != "" && a.ConfirmationDigest == "" {
		bound := *a
		bound.ConfirmationDigest = ReviewConfirmationDigest(att)
		att.Attribution = &bound
	}
	att.Path, att.Envelope = "", nil
	att = s.withRunReviewerLevel(att)
	completed, err := completeReviewAttestation(bundle, att, now)
	if err != nil {
		return ReviewAttestation{}, nil, err
	}
	canonical, err := json.Marshal(completed)
	if err != nil {
		return ReviewAttestation{}, nil, err
	}
	return completed, canonical, nil
}

// RecordReviewAttestationEnvelope verifies a trusted issuer's envelope and,
// with apply, records the attestation it carries: the path both
// `pose review attest --envelope` and the MCP tool take.
func (s Store) RecordReviewAttestationEnvelope(envelope ReviewAttestationEnvelope, apply bool) (ReviewAttestation, error) {
	if !apply {
		return s.VerifyReviewAttestationEnvelope(envelope)
	}
	var result ReviewAttestation
	err := s.withReviewAttestationWriteGuard("review.attestation.envelope", envelope.Attestation, func(guarded Store) error {
		attestation, err := guarded.VerifyReviewAttestationEnvelope(envelope)
		if err != nil {
			return err
		}
		result, err = guarded.recordReviewAttestation(attestation, guarded.reviewClock(), true)
		return err
	})
	return result, err
}

// ErrReviewApprovalRefused classifies a ReviewApprovalRefusal for errors.Is.
var ErrReviewApprovalRefused = errors.New("pose: review approval refused before persistence")

// ReviewApprovalRefusal is the typed result of the domain approval preflight:
// every reason the verifier would reject the approval, returned before any
// artifact of the attempt is written. Every channel — Store, CLI, signed
// import and MCP — receives this same value.
type ReviewApprovalRefusal struct {
	BundleID string   `json:"bundle_id"`
	Blockers []string `json:"blockers"`
}

func (e *ReviewApprovalRefusal) Error() string {
	return "pose: verify would reject this attestation for bundle " + e.BundleID + ", so nothing was written: " + strings.Join(e.Blockers, "; ")
}

func (e *ReviewApprovalRefusal) Unwrap() error { return ErrReviewApprovalRefused }

func reviewDecisionApproves(decision string) bool {
	return decision == "approved" || decision == "approved-with-reservations"
}

// reviewApprovalAdmissionBlockers is the semantic admission of a new approving
// attestation, completed as it will be recorded. It reuses the verifier itself
// over the bundle's sealed gates and the deliberately live signing and trust
// requirements, adds the time admissibility of a new operation, and requires
// the bundle to still be the current sealed subject of its scope, so the
// approval of a stale preview or of a superseded bundle is not written.
//
// A non-approving decision is an audit record the verifier rejects for
// closeout by definition, so its criteria are not held to the approval bar;
// its channel's authentication still applies in the writer.
func (s Store) reviewApprovalAdmissionBlockers(bundle ReviewBundle, att ReviewAttestation, now time.Time) []string {
	if !reviewDecisionApproves(att.Decision) {
		// Whatever the decision, no attestation names a limit the bundle
		// did not seal (spec pose-review-declared-limits-residuals R6).
		return unsealedLimitBlockers(bundle, att)
	}
	blockers := s.atReviewTime(now).validateBundleAttestation(bundle, att)
	blockers = append(blockers, reviewNewOperationTimeBlockers(att, now)...)
	current, err := s.CurrentReviewBundle(bundle.Payload.Scope.Ref)
	switch {
	case err != nil:
		blockers = append(blockers, "the current review subject of "+bundle.Payload.Scope.Ref+" cannot be established: "+strings.TrimPrefix(err.Error(), "pose: "))
	case current == nil:
		blockers = append(blockers, "bundle "+bundle.BundleID+" no longer represents the current semantic inputs of "+bundle.Payload.Scope.Ref+"; seal the current bundle and review it")
	case current.BundleID != bundle.BundleID:
		blockers = append(blockers, "bundle "+bundle.BundleID+" is superseded by "+current.BundleID+"; review the current bundle")
	}
	return uniqueSorted(blockers)
}

// PreflightReviewAttestation returns the reasons the domain writer would
// refuse an attestation, without writing anything: for an approving one the
// whole admission, for any other its within-limit findings. It completes the
// attestation exactly as recording would and runs the same admission, so a
// preview and the write cannot disagree (specs
// pose-attest-refuses-what-verify-rejects, pose-review-approval-domain-preflight).
func (s Store) PreflightReviewAttestation(att ReviewAttestation, now time.Time) []string {
	if !reviewDecisionApproves(att.Decision) {
		// A preview and the write agree for any decision: a within-limit
		// finding of an unsealed limit is refused by both (spec
		// pose-review-declared-limits-residuals, review round 1, N3).
		bundle, err := s.LoadReviewBundle(att.BundleID)
		if err != nil {
			return nil
		}
		return unsealedLimitBlockers(bundle, att)
	}
	bundle, err := s.LoadReviewBundle(att.BundleID)
	if err != nil {
		return []string{strings.TrimPrefix(err.Error(), "pose: ")}
	}
	att.Path = ""
	completed, err := completeReviewAttestation(bundle, s.withRunReviewerLevel(att), now)
	if err != nil {
		return []string{strings.TrimPrefix(err.Error(), "pose: ")}
	}
	return s.reviewApprovalAdmissionBlockers(bundle, completed, now)
}

// VerifyReviewAttestationEnvelope verifies an optional provider-neutral
// Ed25519 envelope. Trust is pinned as <issuer>#sha256:<public-key-digest> in
// review policy; a self-declared issuer or public key is never trusted alone.
func (s Store) VerifyReviewAttestationEnvelope(envelope ReviewAttestationEnvelope) (ReviewAttestation, error) {
	if envelope.SchemaVersion != ReviewBundleSchemaVersion || envelope.Algorithm != "ed25519" {
		return ReviewAttestation{}, fmt.Errorf("pose: unsupported review attestation envelope")
	}
	if envelope.Subject != envelope.Attestation.BundleID || envelope.Issuer == "" || strings.ContainsAny(envelope.Issuer, "\r\n") {
		return ReviewAttestation{}, fmt.Errorf("pose: review attestation envelope subject or issuer mismatch")
	}
	publicKey, err := DecodeCanonicalBase64(base64.StdEncoding, envelope.PublicKey)
	if err != nil || len(publicKey) != ed25519.PublicKeySize {
		return ReviewAttestation{}, fmt.Errorf("pose: invalid Ed25519 public key")
	}
	signature, err := DecodeCanonicalBase64(base64.StdEncoding, envelope.Signature)
	if err != nil || len(signature) != ed25519.SignatureSize {
		return ReviewAttestation{}, fmt.Errorf("pose: invalid Ed25519 signature")
	}
	policy, _, err := s.loadReviewPolicy()
	if err != nil {
		return ReviewAttestation{}, err
	}
	pin := envelope.Issuer + "#" + digestBytes(publicKey)
	trusted := false
	for _, candidate := range policy.TrustedAttestationIssuers {
		if candidate == pin {
			trusted = true
			break
		}
	}
	if !trusted {
		return ReviewAttestation{}, fmt.Errorf("pose: untrusted review attestation issuer or public key")
	}
	attestation := envelope.Attestation
	attestation.Path = ""
	attestation.Envelope = nil
	raw, err := json.Marshal(attestation)
	if err != nil || !ed25519.Verify(ed25519.PublicKey(publicKey), raw, signature) {
		return ReviewAttestation{}, fmt.Errorf("pose: review attestation signature verification failed")
	}
	bundle, err := s.LoadReviewBundle(attestation.BundleID)
	if err != nil {
		return ReviewAttestation{}, err
	}
	if attestation.BundleDigest != bundle.BundleDigest {
		return ReviewAttestation{}, fmt.Errorf("pose: signed attestation does not bind the exact bundle")
	}
	attestation.Envelope = &ReviewAttestationSignature{Issuer: envelope.Issuer, Subject: envelope.Subject, Algorithm: envelope.Algorithm, PublicKey: envelope.PublicKey, Signature: envelope.Signature}
	return attestation, nil
}

func (s Store) ImportReviewAttestationEnvelope(rel string, apply bool) (ReviewAttestation, error) {
	readEnvelope := func(store Store) (ReviewAttestationEnvelope, error) {
		if err := ValidateArtifactPathIn(store.fsys(), store.Root, rel, false); err != nil {
			return ReviewAttestationEnvelope{}, fmt.Errorf("pose: invalid attestation envelope path: %w", err)
		}
		clean, _ := validateArtifactPathSyntax(rel)
		var envelope ReviewAttestationEnvelope
		if err := strictJSONFileIn(store.fsys(), filepath.Join(store.Root, clean), &envelope); err != nil {
			return ReviewAttestationEnvelope{}, fmt.Errorf("pose: reading review attestation envelope: %w", err)
		}
		return envelope, nil
	}
	if !apply {
		envelope, err := readEnvelope(s)
		if err != nil {
			return ReviewAttestation{}, err
		}
		return s.RecordReviewAttestationEnvelope(envelope, false)
	}
	preflight, err := readEnvelope(s)
	if err != nil {
		return ReviewAttestation{}, err
	}
	lockedProjects, err := s.reviewAttestationProjectSet(preflight.Attestation)
	if err != nil {
		return ReviewAttestation{}, err
	}
	var result ReviewAttestation
	err = s.withExplicitGovernanceWriteGuard("review.attestation.import", governanceProjectIDs(lockedProjects), func(guarded Store) error {
		freshEnvelope, err := readEnvelope(guarded)
		if err != nil {
			return err
		}
		observedProjects, err := guarded.reviewAttestationProjectSet(freshEnvelope.Attestation)
		if err != nil {
			return err
		}
		if err := requireSameGovernanceProjectSet("review.attestation.import", lockedProjects, observedProjects); err != nil {
			return err
		}
		attestation, err := guarded.VerifyReviewAttestationEnvelope(freshEnvelope)
		if err != nil {
			return err
		}
		result, err = guarded.recordReviewAttestation(attestation, guarded.reviewClock(), true)
		return err
	})
	return result, err
}

func (s Store) LoadReviewAttestation(id string) (ReviewAttestation, error) {
	if !strings.HasPrefix(id, "rva-") || len(id) != 20 {
		return ReviewAttestation{}, fmt.Errorf("pose: invalid review attestation id %q", id)
	}
	dir, err := ensureReviewArtifactDirIn(s.fsys(), s.Root, filepath.ToSlash(filepath.Join(".pose", "review-attestations")), false)
	if err == nil {
		if _, statErr := s.fsys().Lstat(filepath.Join(dir, id+".json")); !os.IsNotExist(statErr) {
			return s.loadReviewAttestationFile(id, filepath.Join(dir, id+".json"), filepath.ToSlash(filepath.Join(".pose", "review-attestations", id+".json")))
		}
	} else if !os.IsNotExist(err) {
		return ReviewAttestation{}, err
	}
	// A keyed attestation is in the attestations directory of its bundle
	// (spec pose-evidence-ledgers-keyed-by-scope R1).
	if keyed, err := s.findKeyedAttestation(id); err != nil {
		return ReviewAttestation{}, err
	} else if keyed != nil {
		return s.loadReviewAttestationFile(id, keyed.file, keyed.rel)
	}
	return ReviewAttestation{}, fmt.Errorf("pose: reading review attestation %s: %w", id, fs.ErrNotExist)
}

type keyedRecordPlace struct{ file, rel string }

// findKeyedAttestation finds id among the keyed bundles' attestations,
// through the index of every keyed attestation, built once per operation:
// a lookup never probes every bundle's directory.
func (s Store) findKeyedAttestation(id string) (*keyedRecordPlace, error) {
	index, err := s.keyedAttestations()
	if err != nil {
		return nil, err
	}
	rel, ok := index[id]
	if !ok {
		return nil, nil
	}
	return &keyedRecordPlace{file: filepath.Join(s.Root, filepath.FromSlash(rel)), rel: rel}, nil
}

// keyedAttestations maps each keyed attestation's id to its path; an id kept
// by two bundles maps to the first path in order, as a reader by bundle
// reports the other.
func (s Store) keyedAttestations() (map[string]string, error) {
	index, _, err := keyedMemo(s, "keyed-evidence-attestations\x00"+filepath.Clean(s.Root), func() (map[string]string, error) {
		bundles, err := s.keyedEvidence()
		if err != nil {
			return nil, err
		}
		rels := make([]string, 0, len(bundles.Bundles))
		for _, b := range bundles.Bundles {
			rels = append(rels, b.Rel)
		}
		sort.Strings(rels)
		out := map[string]string{}
		budget := selectionBudget(s)
		for _, rel := range rels {
			dir := path.Join(rel, keyedAttestationsSubdir)
			entries, err := s.fsys().ReadDir(filepath.Join(s.Root, filepath.FromSlash(dir)))
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return nil, err
			}
			for _, e := range entries {
				id, ok := strings.CutSuffix(e.Name(), ".json")
				if !ok || !validReviewAttestationID(id) {
					continue
				}
				if !budget.take(1, 0, len(dir)+1+len(e.Name())+len(id)) {
					return nil, errLedgerSelectionLimit
				}
				if _, taken := out[id]; !taken {
					out[id] = path.Join(dir, e.Name())
				}
			}
		}
		return out, nil
	})
	return index, err
}

// loadReviewAttestationFile reads and verifies attestation id at file,
// recorded as rel.
func (s Store) loadReviewAttestationFile(id, file, rel string) (ReviewAttestation, error) {
	var att ReviewAttestation
	path := file
	if err := strictJSONFileIn(s.fsys(), path, &att); err != nil {
		return ReviewAttestation{}, fmt.Errorf("pose: reading review attestation %s: %w", id, err)
	}
	if (att.SchemaVersion != ReviewBundleSchemaVersion && att.SchemaVersion != ReviewAttestationSchemaVersion) || att.AttestationID != id || checkAttestationReviewerLevel(att) != nil {
		return ReviewAttestation{}, fmt.Errorf("pose: malformed review attestation %s", id)
	}
	if reviewAttestationID(att) != id {
		return ReviewAttestation{}, fmt.Errorf("pose: review attestation %s content digest mismatch", id)
	}
	if _, ok := reviewInstant(att.AttestedAt); !ok {
		return ReviewAttestation{}, fmt.Errorf("pose: review attestation %s has no valid attested_at", id)
	}
	att.Path = rel
	return att, nil
}

func (s Store) ListReviewAttestations(bundleID string) ([]ReviewAttestation, error) {
	read, err := s.ReadReviewAttestations(bundleID)
	return read.Attestations, err
}

// ReviewAttestationsRead is the attestations a read found and the records it could not
// read. An attestation that is lost may be the later one, a rejection among them: the
// last attestation read is the current one only if nothing that concerns the bundle
// was lost.
type ReviewAttestationsRead struct {
	Attestations []ReviewAttestation
	Coverage     SourceCoverage
}

// ReadReviewAttestations lists attestations and reports the records it could not read,
// attributed to the bundle their readable prefix names. With a bundle, a record that
// names another bundle is not a loss for this one; one that names none is, because it may
// be a rejection of this bundle.
func (s Store) ReadReviewAttestations(bundleID string) (ReviewAttestationsRead, error) {
	if _, err := s.prepareReviewOperationRead(); err != nil {
		return ReviewAttestationsRead{}, err
	}
	read, _, err := memoizedLedgerRead(s.fsys(), "review-attestations\x00"+filepath.Clean(s.Root)+"\x00"+bundleID, func() (ReviewAttestationsRead, error) {
		return s.readReviewAttestations(bundleID)
	})
	if err != nil {
		return ReviewAttestationsRead{}, err
	}
	return deepCopyValue(read), nil
}

// readReviewAttestations reads the store's review attestations, those of
// bundleID when it is set, with the coverage of what could not be read.
func (s Store) readReviewAttestations(bundleID string) (ReviewAttestationsRead, error) {
	coverage := SourceCoverage{Losses: []SourceLoss{}}
	result := []ReviewAttestation{}
	if err := s.readLegacyReviewAttestations(bundleID, &result, &coverage); err != nil {
		return ReviewAttestationsRead{}, err
	}
	if err := s.readKeyedReviewAttestations(bundleID, &result, &coverage); err != nil {
		return ReviewAttestationsRead{}, err
	}
	sort.Slice(result, func(i, j int) bool {
		// By instant: "04:02-08:00" is later than "12:01Z", whatever the text says.
		return attestationLess(result[i], result[j])
	})
	coverage.Normalize()
	return ReviewAttestationsRead{Attestations: result, Coverage: coverage}, nil
}

// readKeyedReviewAttestations adds the attestations kept with bundleID, or
// with every keyed bundle when it is empty. A record that names another
// bundle than the directory it is in is a loss (spec
// pose-evidence-ledgers-keyed-by-scope R3).
func (s Store) readKeyedReviewAttestations(bundleID string, result *[]ReviewAttestation, coverage *SourceCoverage) error {
	var keyed []keyedBundle
	if bundleID == "" {
		index, err := s.keyedEvidence()
		if err != nil {
			return err
		}
		for _, b := range index.Bundles {
			keyed = append(keyed, b)
		}
		sort.Slice(keyed, func(i, j int) bool { return keyed[i].Rel < keyed[j].Rel })
	} else if b, ok, err := s.keyedBundleRel(bundleID); err != nil {
		return err
	} else if ok {
		keyed = []keyedBundle{b}
	}
	for _, b := range keyed {
		rel := path.Join(b.Rel, keyedAttestationsSubdir)
		dir, err := ensureReviewArtifactDirIn(s.fsys(), s.Root, rel, false)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		entries, err := s.fsys().ReadDir(dir)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		for _, entry := range entries {
			name := entry.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			id := strings.TrimSuffix(name, ".json")
			artifact := path.Join(rel, name)
			if entry.IsDir() || !strings.HasSuffix(name, ".json") || !validReviewAttestationID(id) {
				coverage.Add(SourceLoss{Producer: "review-attestations", Artifact: artifact, Kind: LossInvalid, Detail: "the entry is not an attestation record"})
				continue
			}
			att, err := s.loadReviewAttestationFile(id, filepath.Join(dir, name), artifact)
			if err != nil {
				if bundleID != "" {
					return err
				}
				coverage.Add(SourceLoss{Producer: "review-attestations", Artifact: artifact, Kind: LossParseError, Detail: err.Error()})
				continue
			}
			if att.BundleID != b.ID {
				coverage.Add(SourceLoss{Producer: "review-attestations", Artifact: artifact, Kind: LossInvalid, Detail: "the attestation names bundle " + att.BundleID + ", not the bundle it is kept with"})
				continue
			}
			*result = append(*result, att)
		}
	}
	return nil
}

// readLegacyReviewAttestations adds the attestations of the ledger
// directory of before, as every reader did before the keyed layout.
func (s Store) readLegacyReviewAttestations(bundleID string, result *[]ReviewAttestation, coverage *SourceCoverage) error {
	dir, err := ensureReviewArtifactDirIn(s.fsys(), s.Root, filepath.ToSlash(filepath.Join(".pose", "review-attestations")), false)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if bundleID != "" {
		index, err := selectLegacyAttestations(s, dir)
		if err != nil {
			return err
		}
		for _, loss := range index.losses {
			coverage.Add(loss)
		}
		for _, id := range index.ids[bundleID] {
			att, err := s.LoadReviewAttestation(id)
			if err != nil {
				return err
			}
			if att.BundleID != bundleID {
				return errors.New("pose: review attestation owner changed during selection")
			}
			*result = append(*result, att)
		}
		return nil
	}
	// A global audit verifies even records whose header names no owner.
	entries, err := s.fsys().ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		rel := filepath.ToSlash(filepath.Join(".pose", "review-attestations", entry.Name()))
		att, loadErr := s.LoadReviewAttestation(id)
		if loadErr != nil {
			loss := SourceLoss{Producer: "review-attestations", Artifact: rel, Kind: LossParseError, Detail: loadErr.Error()}
			if raw, readErr := s.fsys().ReadFile(filepath.Join(dir, entry.Name())); readErr == nil {
				if futureSchemaAbove(raw, ReviewAttestationSchemaVersion) {
					loss.Kind, loss.Detail = LossUnsupported, "the record has a schema_version this engine does not read"
				}
				loss = attributeLoss(loss, raw, "bundle_id")
			} else {
				loss.Kind, loss.Detail = LossReadError, readErr.Error()
			}
			coverage.Add(loss)
			continue
		}
		*result = append(*result, att)
	}
	return nil
}

// withRunReviewerLevel states, in a run-backed attestation that does not
// yet, the reviewer level its run's proof establishes; a proof that does not
// verify states "unproved", which run-backed verification then refuses on
// the proof itself (batch round 31, N807). A schema 1 attestation is left
// as its issuer signed it.
func (s Store) withRunReviewerLevel(att ReviewAttestation) ReviewAttestation {
	if att.Run == nil || att.Run.ReviewerLevel != "" || att.SchemaVersion == ReviewBundleSchemaVersion {
		return att
	}
	run := *att.Run
	run.ReviewerLevel = "unproved"
	if assurance, err := s.VerifyReviewRunProofForReading(att.Run.RunID, att.Run.ProofID); err == nil && att.Run.ProofID != "" {
		run.ReviewerLevel = RunReviewerLevel(assurance)
	}
	att.Run = &run
	return att
}

// checkAttestationReviewerLevel holds an attestation to its schema's rule on
// the reviewer level: a version-2 run-backed attestation states a level, the
// one its run proved or "unproved"; a version-1 record states none.
func checkAttestationReviewerLevel(att ReviewAttestation) error {
	level := ""
	if att.Run != nil {
		level = att.Run.ReviewerLevel
	}
	if att.SchemaVersion < ReviewAttestationSchemaVersion {
		if level != "" {
			return fmt.Errorf("pose: a schema %d review attestation states no reviewer level", att.SchemaVersion)
		}
		return nil
	}
	if att.Run != nil && !ValidReviewerLevel(level) && level != "unproved" {
		return fmt.Errorf("pose: a run-backed review attestation states the reviewer level its run proved")
	}
	return nil
}

// futureSchema reports well-formed JSON whose schema_version is one this engine does not read.
func futureSchema(raw []byte) bool {
	return futureSchemaAbove(raw, ReviewBundleSchemaVersion)
}

// futureSchemaAbove reports well-formed JSON whose schema_version is above
// newest.
func futureSchemaAbove(raw []byte, newest int) bool {
	var header struct {
		SchemaVersion int `json:"schema_version"`
	}
	if json.Unmarshal(raw, &header) != nil {
		return false
	}
	return header.SchemaVersion > newest
}

func (s Store) VerifyReviewBundle(scope string) (ReviewBundleVerification, error) {
	// One allowance for the whole operation (batch round 20, ledger-read-budget N1/N2).
	s = s.WithReviewInventory()
	s = s.reviewOperation()
	verification, err := s.verifyReviewBundle(scope)
	if err == nil && verification.Bundle != nil {
		assurance := s.DescribeReviewAssurance(*verification.Bundle, verification.Attestation)
		verification.Assurance = &assurance
	}
	if err == nil {
		verification.DelegatedRuns, verification.DelegatedHistoryLosses = s.reviewRunSummaries(scope)
	}
	if err == nil && verification.Bundle != nil {
		if round, rerr := s.ReviewRoundOf(*verification.Bundle); rerr != nil {
			verification.DelegatedHistoryLosses = append(verification.DelegatedHistoryLosses, "the round cannot be derived: "+rerr.Error())
		} else {
			verification.Round = round.Number
			policy, _, _, _ := s.LoadDelegationPolicy()
			if threshold := policy.Routing.RoundThresholdOf(); round.Number >= threshold {
				verification.Warnings = append(verification.Warnings, fmt.Sprintf("%s is in review round %d, at or past the round threshold %d: the rounds are not converging; consider a different agent or a human adjudication", scope, round.Number, threshold))
			}
		}
	}
	return verification, err
}

// verifyReviewBundle verifies scope once per operation of the same project and
// resolver, and refuses a scope already being verified: sealed children are
// data, and a cycle among them must end in a named refusal (spec
// pose-review-approval-follows-children R6).
func (s Store) verifyReviewBundle(scope string) (ReviewBundleVerification, error) {
	s = s.reviewOperation()
	state := s.reviewReuse
	key := fmt.Sprintf("%s\x00%t\x00%s", s.Root, s.FederatedResolver != nil, scope)
	if result, ok := state.children[key]; ok {
		return result.verification, result.err
	}
	if state.verifying[key] {
		return ReviewBundleVerification{}, fmt.Errorf("pose: the sealed children of %s form a cycle", scope)
	}
	state.verifying[key] = true
	defer delete(state.verifying, key)
	if s.onReviewVerify != nil {
		s.onReviewVerify(scope)
	}
	verification, err := s.proportionalReviewVerification(scope)
	state.children[key] = childVerificationResult{verification, err}
	return verification, err
}

// proportionalReviewVerification is the verification of a scope, and of a milestone that
// owes no review of its own: one made of a single closed, approved spec, or one a roadmap
// declares. Every reader of an approval comes through here, so they give one answer (ADR
// a-milestone-of-one-member-is-that-member). A negative review recorded on it stands.
func (s Store) proportionalReviewVerification(scope string) (ReviewBundleVerification, error) {
	verification, err := s.proportionalReviewVerificationOf(scope)
	if err != nil || !verification.Approved || verification.State != "closed" {
		return verification, err
	}
	// Under an adopted closeout review policy an aggregate scope is closed
	// only by its explicit close: an approval, its own, inherited or an
	// exemption, leaves it ready to close until its receipt stands. A scope
	// closed before adoption keeps its sealed reading (review round 9, N31).
	ref, parseErr := ParseScopeRef(scope)
	if parseErr != nil || ref.Kind != "milestone" && ref.Kind != "roadmap" {
		return verification, nil
	}
	if adopted, err := s.closeoutReviewPolicyAdopted(); err != nil || !adopted || s.closeoutScopeHistorical(ref) || s.milestoneClosedBeforeAdoption(ref) || s.receiptStandsFor(scope) {
		return verification, nil
	}
	verification.State = "ready-to-close"
	verification.NextAction = "apply the guarded lifecycle transition for " + scope + " (`pose close " + scope + "` publishes its closeout receipt)"
	return verification, nil
}

func (s Store) proportionalReviewVerificationOf(scope string) (ReviewBundleVerification, error) {
	own, err := s.computeReviewVerification(scope)
	if err != nil || own.Approved {
		return own, err
	}
	ref, parseErr := ParseScopeRef(scope)
	if parseErr != nil || (ref.Kind != "milestone" && ref.Kind != "roadmap") {
		return own, nil
	}
	policy, err := s.GetReviewPolicy()
	if err != nil {
		return own, nil
	}
	if s.milestoneReviewRefused(scope) {
		return own, nil
	}
	// An adopted closeout review policy is the only rule for an open scope:
	// legacy inheritance and declared exemptions cannot weaken `always`, and
	// the policy's own exemption reads the same gate as reviewCheck. A roadmap
	// closed before adoption keeps the legacy reading below.
	adopted := policy.CloseoutReviewAdopted() && !s.closeoutScopeHistorical(ref)
	if adopted {
		decision, exempt, gateErr := s.closeoutReviewGate(scope, policy)
		if gateErr != nil || decision == nil || !exempt || !decision.Known {
			return own, nil
		}
		if s.FederatedResolver != nil {
			var acceptance FederatedRoadmapAcceptanceReport
			var err error
			if ref.Kind == "milestone" {
				acceptance, err = s.FederatedMilestoneAcceptance(s.FederatedProjectID, ref.Roadmap, ref.Milestone, *s.FederatedResolver)
			} else {
				acceptance, err = s.FederatedRoadmapAcceptance(s.FederatedProjectID, ref.Slug, *s.FederatedResolver)
			}
			if err != nil || !acceptance.Ready {
				return own, nil
			}
		}
		// The exemption satisfies the review, not the close: the scope is
		// closed only by its explicit close, whose receipt must stand, and a
		// roadmap only over closed milestones. The full terminal verifier
		// is closeout's (review round 8, N30).
		verification := ReviewBundleVerification{
			Scope: scope, State: "ready-to-close", Fresh: true, Approved: true,
			NextAction:     "apply the guarded lifecycle transition for " + scope + " (`pose close " + scope + "` publishes its closeout receipt)",
			Warnings:       []string{closeoutExemptionWarning(scope, *decision)},
			ApprovalOrigin: closeoutApprovalOrigin(*decision), inherited: true,
		}
		// Each child must still stand, as an approved review requires of
		// its children: a milestone's local members by their review, a
		// roadmap's milestones by their own verification, which is closed
		// only once their receipt stands. Neither recurses into this scope
		// (review round 9, N32).
		children, childErr := s.reviewBundleChildRefs(ref)
		if childErr != nil {
			verification.Blockers = append(verification.Blockers, childErr.Error())
		}
		for _, child := range children {
			standing, err := s.verifyReviewBundle(child)
			switch {
			case err != nil:
				verification.Blockers = append(verification.Blockers, "child "+child+" cannot be verified: "+err.Error())
			case standing.State != "closed" || !standing.Approved || !standing.Fresh:
				verification.Blockers = append(verification.Blockers, "child "+child+" does not stand: "+standing.State)
			}
		}
		if len(verification.Blockers) > 0 {
			verification.State, verification.Approved = "needs-review", false
			verification.NextAction = "restore or close the children of " + scope + " first: " + strings.Join(verification.Blockers, "; ")
		}
		if len(verification.Blockers) == 0 && s.receiptStandsFor(scope) {
			verification.State, verification.NextAction = "closed", "scope is closed by its closeout receipt"
		}
		return verification, nil
	}
	// A policy without bundles answers through its review attempts alone, and has no
	// bundle of the spec to stand on. An adopted exemption is projected above
	// whether bundles are enabled or not (review round 10, N34).
	if !policy.ReviewBundles {
		return own, nil
	}
	if ref.Kind != "milestone" {
		return own, nil
	}
	// Edges still bind: a milestone inherits a review, not the acceptance of what it
	// depends on, and revoked trust or an open predecessor leaves it where it was.
	if s.FederatedResolver != nil {
		acceptance, err := s.FederatedMilestoneAcceptance(s.FederatedProjectID, ref.Roadmap, ref.Milestone, *s.FederatedResolver)
		if err != nil || !acceptance.Ready {
			return own, nil
		}
	}
	if member, ok := s.soleMemberOf(ref); ok {
		child, err := s.verifyReviewBundle("spec:" + member)
		if err == nil && child.State == "closed" && child.Fresh && child.Approved {
			return ReviewBundleVerification{
				Scope: scope, State: "closed", Bundle: child.Bundle, Attestation: child.Attestation, Fresh: true, Approved: true,
				NextAction: "none", Warnings: []string{"the approval of " + scope + " is inherited from spec:" + member + ", its only member"},
				ApprovalOrigin: "inherited:spec:" + member, inherited: true,
			}, nil
		}
	}
	if reason := s.declaredUnreviewed(ref); reason != "" {
		return ReviewBundleVerification{
			Scope: scope, State: "closed", Fresh: true, Approved: true, NextAction: "none",
			Warnings:       []string{scope + " stands without a review, as its roadmap declares: " + reason},
			ApprovalOrigin: "declared:roadmap:" + ref.Roadmap, inherited: true,
		}, nil
	}
	return own, nil
}

// milestoneReviewRefused reports a refusal recorded on the milestone itself, in a bundle
// or in a legacy attempt.
func (s Store) milestoneReviewRefused(scope string) bool {
	if bundle, _ := s.latestNegativeReview(scope); bundle != nil {
		return true
	}
	attempts, err := s.ReadReviewAttempts(scope)
	if err != nil || !attempts.Coverage.CompleteFor(scope) {
		return true
	}
	if len(attempts.Attempts) == 0 {
		return false
	}
	latest := attempts.Attempts[len(attempts.Attempts)-1]
	return latest.Decision == "rejected" || latest.Decision == "changes-requested"
}

func (s Store) computeReviewVerification(scope string) (ReviewBundleVerification, error) {
	policy, err := s.GetReviewPolicy()
	if err != nil {
		return ReviewBundleVerification{}, err
	}
	scopeRef, scopeErr := ParseScopeRef(scope)
	if scopeErr != nil {
		return ReviewBundleVerification{}, scopeErr
	}

	bundlesRead, err := s.ReadReviewBundles(scope)
	if err != nil {
		return ReviewBundleVerification{}, err
	}
	bundles := bundlesRead.Bundles

	if (policy.SchemaVersion < ReviewPolicySchemaVersion || !policy.ReviewBundles) && len(bundles) == 0 {
		eval, evalErr := s.ReviewCheck(scope)
		if evalErr != nil {
			return ReviewBundleVerification{}, evalErr
		}
		verification := ReviewBundleVerification{
			Scope:    scope,
			State:    "needs-review",
			Fresh:    eval.Fresh,
			Approved: eval.Approved,
			Warnings: append([]string{}, eval.Warnings...),
			Blockers: append([]string{}, eval.Blockers...),
		}
		if eval.Current != nil {
			verification.NextAction = "record fresh review for " + scope
			if eval.Current.Decision == "changes-requested" || eval.Current.Decision == "rejected" {
				verification.State = eval.Current.Decision
			} else if !eval.Fresh {
				verification.State = "superseded"
			}
		} else {
			verification.NextAction = "record review for " + scope
		}
		if eval.Approved && eval.Fresh {
			done, doneErr := s.scopeLifecycleDone(scopeRef)
			if doneErr == nil && done {
				verification.State = "closed"
				verification.NextAction = "scope is closed with an approved review"
			} else {
				verification.State = "ready-to-close"
				verification.NextAction = "apply the guarded lifecycle transition for " + scope
			}
		}
		verification.Blockers = uniqueSorted(verification.Blockers)
		verification.Warnings = uniqueSorted(verification.Warnings)
		return verification, nil
	}

	prepared, err := s.currentReviewInputs(scope, false)
	if err != nil {
		return ReviewBundleVerification{}, err
	}
	verification := ReviewBundleVerification{Scope: scope, State: "needs-validation", Fresh: false, Approved: false, Warnings: append([]string{}, prepared.Warnings...), Blockers: append([]string{}, prepared.Blockers...), currentManifest: prepared.Payload.FederatedManifest}
	if bundleLosses := bundlesRead.Coverage.LossesFor(scope); len(bundleLosses) > 0 {
		// A sealed bundle that could not be read may belong to this scope: the history
		// below is the readable part of it.
		verification.Warnings = append(verification.Warnings, "sealed bundle history is incomplete: "+(SourceCoverage{Losses: bundleLosses}).Describe("")+"; a record that could not be read may belong to this scope")
	}
	if len(prepared.Blockers) == 0 {
		verification.State = "ready-to-seal"
	}
	current, err := s.matchReviewInputs(scope, prepared.Payload, prepared.digest, bundles)
	if err != nil {
		return ReviewBundleVerification{}, err
	}
	if current == nil {
		if len(bundles) > 0 {
			prepared := prepared.preparedBundle()
			previous := reviewBundleLineage(bundles)[0]
			delta := ReviewBundleDiff(previous, prepared)
			// The per-criterion explanation is computed only where a person
			// reads it; analytics over many bundles use the plain diff.
			delta.CriterionReuse = ExplainCriterionReuse(previous, prepared)
			if attempts, listErr := s.ListReviewAttestations(previous.BundleID); listErr == nil && len(attempts) > 0 {
				for _, finding := range attempts[len(attempts)-1].Findings {
					delta.ChangedFindings = append(delta.ChangedFindings, finding.ID)
				}
				delta.ChangedFindings = uniqueSorted(delta.ChangedFindings)
			}
			verification.Delta = &delta
			if done, doneErr := s.scopeLifecycleDone(scopeRef); doneErr == nil && done {
				// Only routine drift is retained. A changed federated manifest —
				// revoked trust, a moved or unauthorized source — bears on the
				// review's authority, so it stales a closed scope as it always did.
				bundle, att, retainLost, childBlockers := s.retainedCompletedReviewWithHistory(scopeRef, scope, policy)
				if len(retainLost) > 0 {
					verification.Blockers = append(verification.Blockers, "the approval cannot be retained: the attestation history of its bundle is incomplete, so the latest readable attestation is not known to be the current one: "+(SourceCoverage{Losses: retainLost}).Describe("")+"; restore or remove the unreadable record")
				}
				if len(childBlockers) > 0 {
					verification.State = "superseded"
					verification.Blockers = uniqueSorted(append(verification.Blockers, childBlockers...))
					verification.NextAction = "restore the review of the children of " + scope
					return verification, nil
				}
				if bundle != nil && !s.retainedApprovalStands(bundle, prepared.Payload.FederatedManifest) {
					verification.Blockers = append(verification.Blockers, retainedManifestChanged(bundle, scope))
				} else if bundle != nil {
					verification.Bundle, verification.Attestation = bundle, att
					verification.Warnings = append(verification.Warnings, staleEvidenceWarnings(bundle.Payload.Subject, bundle.Payload.Evidence)...)
					verification.Fresh, verification.Approved = true, true
					verification.State = "closed"
					verification.NextAction = "scope is closed with its retained approved bundle attestation"
					verification.Blockers = []string{}
					verification.Warnings = uniqueSorted(append(verification.Warnings, retainedCompletedReviewWarning))
					return verification, nil
				}
			}
			// An approval of a scope in progress is carried when only what
			// other scopes changed moved: the scope's own commits, its
			// semantic sections, plan and change sets are what was approved
			// (spec pose-review-approval-carries-over-other-scopes-changes R1).
			if done, doneErr := s.scopeLifecycleDone(scopeRef); doneErr == nil && !done && len(prepared.Blockers) == 0 {
				bundle, att, lost, children := s.retainedCompletedReviewWithHistory(scopeRef, scope, policy)
				// Why the approval was not carried is kept, bounded: an
				// unreadable approval input is told from a scope change
				// (batch round 28, Carry2Diagnosis).
				why := ""
				// The carry is judged only once the earlier refusals do not
				// apply, and says its own reason (batch round 32, Reason6).
				carried, carryWhy := true, ""
				if len(lost) == 0 && len(children) == 0 && bundle != nil && att != nil && carryableDecision(*bundle, *att) {
					carried, carryWhy = s.approvalCarriesHereWhy(*bundle, prepared, s.reviewedCheckoutOf(*bundle, att))
				}
				switch {
				case len(lost) > 0:
					parts := make([]string, 0, len(lost))
					for _, l := range lost {
						parts = append(parts, strings.TrimSpace(l.Producer+" "+l.Artifact+": "+l.Detail))
					}
					why = "the approval history could not be read: " + boundedCarryReason(strings.Join(parts, "; "))
				case len(children) > 0:
					why = "child scopes block it: " + boundedCarryReason(strings.Join(children, "; "))
				case bundle == nil || att == nil:
					why = "no approved earlier bundle with its attestation was found"
				// A gate-permitted approval with reservations is an approval
				// here too, as the attestation gate admits it (batch round
				// 30, C47).
				case !carryableDecision(*bundle, *att):
					why = "the latest attestation of bundle " + bundle.BundleID + " is " + att.Decision
				case !carried:
					why = carryWhy
				case !s.retainedApprovalStands(bundle, prepared.Payload.FederatedManifest):
					why = "the approval of bundle " + bundle.BundleID + " no longer stands"
				}
				if why == "" {
					verification.Bundle, verification.Attestation = bundle, att
					verification.Fresh, verification.Approved = true, true
					verification.State = "ready-to-close"
					verification.NextAction = "apply the guarded lifecycle transition for " + scope
					verification.Blockers = []string{}
					verification.Warnings = uniqueSorted(append(verification.Warnings, "approval of bundle "+bundle.BundleID+" carried: only changes outside this scope's own commits moved since it was sealed"))
					return verification, nil
				}
				verification.Warnings = uniqueSorted(append(verification.Warnings, "approval not carried: "+why))
			}
			verification.State = "superseded"
			verification.Blockers = append(verification.Blockers, "current semantic inputs are not represented by a sealed bundle")
		}
		verification.NextAction = "seal the current review bundle for " + scope
		verification.Blockers = uniqueSorted(verification.Blockers)
		return verification, nil
	}
	verification.Bundle = current
	verification.Warnings = uniqueSorted(append(verification.Warnings, staleEvidenceWarnings(current.Payload.Subject, current.Payload.Evidence)...))
	verification.Fresh = true
	verification.State = "ready-for-review"
	attestationsRead, err := s.ReadReviewAttestations(current.BundleID)
	if err != nil {
		return verification, err
	}
	attestations := attestationsRead.Attestations
	// A record that could not be read may be a later attestation, a rejection among
	// them: an earlier approval is not taken as the current one while that is open.
	// A record that names another bundle, or another scope, does not concern this one.
	attestationHistory := attestationsRead.Coverage.LossesFor(current.BundleID)
	if len(attestations) == 0 {
		if len(attestationHistory) > 0 {
			verification.Blockers = append(verification.Blockers, "no readable attestation exists for bundle "+current.BundleID+", and the attestation history is incomplete: "+(SourceCoverage{Losses: attestationHistory}).Describe(""))
		} else {
			verification.Blockers = append(verification.Blockers, "sealed review bundle has no attestation")
		}
		verification.NextAction = "review and attest bundle " + current.BundleID
		verification.Blockers = uniqueSorted(verification.Blockers)
		return verification, nil
	}
	att := attestations[len(attestations)-1]
	verification.Attestation = &att
	verification.Blockers = append(verification.Blockers, s.validateBundleAttestation(*current, att)...)
	if len(attestationHistory) > 0 {
		verification.Blockers = append(verification.Blockers, "attestation history for bundle "+current.BundleID+" is incomplete, so the latest readable attestation is not known to be the current one: "+(SourceCoverage{Losses: attestationHistory}).Describe("")+"; restore or remove the unreadable record")
	}

	if len(verification.Blockers) == 0 {
		verification.Approved = true
		scopeRef, scopeErr := ParseScopeRef(scope)
		done, doneErr := false, scopeErr
		if scopeErr == nil {
			done, doneErr = s.scopeLifecycleDone(scopeRef)
		}
		if doneErr == nil && done {
			verification.State = "closed"
			verification.NextAction = "scope is closed with a fresh bundle attestation"
		} else {
			verification.State = "ready-to-close"
			verification.NextAction = "apply the guarded lifecycle transition for " + scope
		}
	} else if att.Decision == "changes-requested" || att.Decision == "rejected" {
		verification.State = "changes-requested"
		verification.NextAction = "remediate findings and seal a superseding bundle"
	} else if blockedByAChild(prepared.Blockers) {
		verification.NextAction = "restore the review of the children of " + scope
	} else {
		verification.NextAction = "replace the invalid attestation for " + current.BundleID
	}
	verification.Blockers = uniqueSorted(verification.Blockers)
	return verification, nil
}

// validateBundleAttestation reports why an attestation does not stand for its
// bundle. skipEvidenceSupport waives only the checks introduced by
// pose-attestation-evidence-must-be-in-the-bundle, for a completed scope whose
// approval predates them; everything else still applies. See
// evidenceVocabularyLegacyExempt for why that exemption exists and its bounds.
func (s Store) validateBundleAttestation(bundle ReviewBundle, att ReviewAttestation) []string {
	return s.validateBundleAttestationWith(bundle, att, false)
}

func (s Store) validateBundleAttestationWith(bundle ReviewBundle, att ReviewAttestation, skipEvidenceSupport bool) []string {
	s = s.reviewOperation()
	blockers := []string{}
	policy, _, policyErr := s.loadReviewPolicy()
	if policyErr != nil {
		blockers = append(blockers, policyErr.Error())
	}
	if strings.Join(att.Limitations, "\x00") != strings.Join(bundle.Payload.Plan.Limitations, "\x00") {
		blockers = append(blockers, "attestation does not retain the sealed review limitations")
	}
	if att.BundleDigest != bundle.BundleDigest || att.BundleID != bundle.BundleID {
		blockers = append(blockers, "attestation does not reference the exact sealed bundle")
	}
	// The one gate that stays live, deliberately. Everything else a bundle is
	// judged by is sealed with it, because a setting flipped today must not
	// re-judge a review recorded years ago. Signing is the opposite case: a
	// project that starts requiring signed attestations is raising a bar, and a
	// bundle sealed before that must not be permanently exempt from it — the
	// exemption would be exactly the work an attacker or a hurry would want
	// (spec pose-reuse-is-sealed-signing-stays-live).
	// Verified authority checks the signature in the shared proof path below,
	// also used by disclosure. Declared records retain their signing gate.
	if bundle.Payload.SealedGates().IdentityAssurance != ReviewIdentityAssuranceVerified && (policy.RequireSignedAttestations || att.Envelope != nil) {
		if err := s.verifyStoredReviewAttestationSignature(att); err != nil {
			blockers = append(blockers, err.Error())
		}
	}
	if _, err := time.Parse(time.RFC3339, att.AttestedAt); err != nil {
		blockers = append(blockers, "attested_at must be RFC3339")
	}
	if !strings.HasPrefix(att.Reviewer, "agent:") && !strings.HasPrefix(att.Reviewer, "human:") {
		blockers = append(blockers, "reviewer execution identity is malformed")
	}
	if err := ValidateReviewAttribution(att); err != nil {
		blockers = append(blockers, strings.TrimPrefix(err.Error(), "pose: "))
	}
	// Two axes, kept apart. Independence says what separation the review
	// requires; assurance says whether the reviewer's identity is read from the
	// string they wrote or from an authority an authorized issuer signed.
	//
	// Under `declared` this is the prefix check it always was, and the warning
	// beside it stops the enum being read as proof: `agent:independent-anything`
	// satisfies `different-actor`, and `human:` satisfies `mandatory-human`,
	// because nothing here compares a principal, a session or a grant
	// (spec pose-abm-review-authority).
	if att.Run != nil {
		blockers = append(blockers, s.runBackedReviewBlockers(bundle, att)...)
	} else if delegatedRunProofApplies(policy.DelegatedReview, bundle.Payload.Plan, att.Reviewer) {
		blockers = append(blockers, "delegated-review requires a signed run reference; reviewer prefix does not prove independence")
	} else {
		switch bundle.Payload.SealedGates().IdentityAssurance {
		case ReviewIdentityAssuranceVerified:
			blockers = append(blockers, s.verifiedAuthorityBlockers(bundle, att)...)
		default:
			switch bundle.Payload.Plan.Independence {
			case "different-actor":
				if !strings.HasPrefix(att.Reviewer, "agent:independent-") && !strings.HasPrefix(att.Reviewer, "human:") {
					blockers = append(blockers, "review policy requires a different-actor reviewer identity; under declared assurance that is read from the reviewer prefix, not authenticated")
				}
			case "mandatory-human":
				if !strings.HasPrefix(att.Reviewer, "human:") {
					blockers = append(blockers, "review policy requires human approval")
				}
			}
		}
	}
	return append(blockers, s.attestationContentBlockers(bundle, att, skipEvidenceSupport)...)
}

// attestationContentBlockers judges what an attestation says about its bundle,
// apart from who signed it: criteria, mappings, findings, evidence and tools.
// It is the part a reviewer's draft can be checked against before the run
// ends (spec pose-review-readiness-before-seal R3).
func (s Store) attestationContentBlockers(bundle ReviewBundle, att ReviewAttestation, skipEvidenceSupport bool) []string {
	blockers := []string{}
	required := map[string]ReviewPlanCriterion{}
	for _, criterion := range bundle.Payload.Plan.Criteria {
		if criterion.Required {
			required[criterion.ID] = criterion
		}
	}
	// The findings this attestation records, so a criterion disposed as
	// `finding` can be checked against them. The CLI parser already refused a
	// criterion naming a finding it does not record; the Store did not, so any
	// other caller — a Store client, a signed import, a reuse — could approve a
	// criterion that explicitly did not pass while filing nothing. A signature
	// authenticates bytes; it does not repair a reference to something that
	// does not exist (spec pose-abm-review-soundness).
	recordedFindings := map[string]bool{}
	for _, finding := range att.Findings {
		recordedFindings[finding.ID] = true
	}
	sealedClasses := map[string]bool{}
	for _, ev := range bundle.Payload.Evidence {
		sealedClasses[ev.EvidenceClass] = true
	}
	judgmentGoverned, _ := BundleGovernedBy(bundle, "explicit-judgment")
	if structuralGoverned, _ := BundleGovernedBy(bundle, "structural-causality"); structuralGoverned {
		blockers = append(blockers, s.reviewStructuralCausalityBlockers(bundle.Payload.Scope.Ref, bundle.Payload.Plan.Structure, required, att.Criteria)...)
	}
	if closeoutGoverned, _ := BundleGovernedBy(bundle, CausalityCloseoutContract); closeoutGoverned {
		blockers = append(blockers, s.reviewCausalityCloseoutBlockers(bundle.Payload.Scope.Ref, bundle.Payload.Plan.Structure, bundle.Payload.Plan.Band, required, att.Criteria)...)
	}
	// Validation evidence can be required by implementation components even
	// when no delivery target is declared. A target-gated tool must use the
	// sealed declaration, not the broader evidence requirement.
	hasDeliveryTarget := len(bundle.Payload.Scope.Deliveries) > 0
	if bundle.Payload.Scope.Kind != "spec" {
		toolScope, _ := ParseScopeRef(bundle.Payload.Scope.Ref)
		toolGraph, _ := s.GetDeliveryIntegrity("")
		hasDeliveryTarget = s.reviewScopeRequiresValidationEvidence(toolScope, bundle.Payload.Plan, toolGraph)
	}
	seen := map[string]bool{}
	notApplicable := 0
	for _, criterion := range att.Criteria {
		if seen[criterion.ID] {
			blockers = append(blockers, "duplicate criterion "+criterion.ID)
		}
		seen[criterion.ID] = true
		planned, known := required[criterion.ID]
		if !known {
			blockers = append(blockers, "unknown criterion "+criterion.ID)
		}
		if criterion.Disposition != "passed" && criterion.Disposition != "not-applicable" && criterion.Disposition != "finding" {
			blockers = append(blockers, "criterion "+criterion.ID+" has invalid disposition")
		}
		if criterion.Disposition == "not-applicable" {
			notApplicable++
			if criterion.Rationale == "" {
				blockers = append(blockers, "criterion "+criterion.ID+" lacks not-applicable rationale")
			}
			// Inapplicability and absence are different states, and only one of
			// them is an answer. A criterion that asks for a class the bundle
			// actually seals is applicable by construction: dispensing with it
			// would be reading missing judgment as missing relevance.
			//
			// Gated, unlike the finding-reference rule beside it. That one is
			// referential integrity — a criterion naming a finding nobody filed
			// is incomplete under any policy, and no stored record does it. This
			// one is a stricter judgment default, and 12 of the 499 attestations
			// in the two repositories would fail it. Holding a review to a rule
			// that did not exist when it was given is what the sealed-contract
			// mechanism exists to prevent.
			if known && judgmentGoverned {
				for _, class := range planned.EvidenceClasses {
					if sealedClasses[class] {
						blockers = append(blockers, "criterion "+criterion.ID+" is not-applicable while the bundle seals evidence of class "+class+"; missing judgment is a pendency, not inapplicability")
						break
					}
				}
			}
		}
		if criterion.Disposition == "finding" {
			if criterion.Evidence == "" {
				blockers = append(blockers, "criterion "+criterion.ID+" is disposed as a finding and names none")
			} else if !recordedFindings[criterion.Evidence] {
				blockers = append(blockers, "criterion "+criterion.ID+" names finding "+criterion.Evidence+", which this attestation does not record")
			}
		}
		if criterion.Disposition == "passed" {
			if !skipEvidenceSupport {
				blockers = append(blockers, reviewCriterionEvidenceBlockers(bundle, planned, criterion)...)
			}
			// A judged criterion passes on a conclusion, not on a reference.
			// Gated on the contract the bundle sealed, so the 470 attestations
			// recorded before it keep their verdict and stay readable: this
			// raises the bar for reviews taken under the contract, and never
			// re-judges one taken before it existed.
			if judgmentGoverned && known && ReviewCriterionKind(planned) == ReviewCriterionKindJudgment && strings.TrimSpace(criterion.Rationale) == "" {
				blockers = append(blockers, "criterion "+criterion.ID+" is a judgment criterion passed with no conclusion; record what was examined and what it concluded")
			}
		}
	}
	for id := range required {
		if !seen[id] {
			blockers = append(blockers, "missing criterion "+id)
		}
	}
	// Every criterion dispensed with is not a review of anything. The engine
	// cannot judge whether one dispensation is honest, but it can refuse the
	// degenerate case, where the attestation states that nothing the plan asked
	// about applies to the change it approves.
	//
	// Bounded to a scope that carries a delivery target, because the other case
	// is already modelled and already honest: a documentation-only spec collects
	// no validation evidence by design, and recording every criterion
	// not-applicable — naming what is missing — is the answer the engine itself
	// prepares for it. Refusing that would break the distinction this contract
	// depends on rather than reinforce it.
	if judgmentGoverned && hasDeliveryTarget && len(required) > 0 && notApplicable == len(required) && len(att.Criteria) == len(required) {
		blockers = append(blockers, "every required criterion is not-applicable; a scope where the whole plan is inapplicable is not reviewed by it")
	}
	reuseBlockers, _ := s.evaluateReviewReuse(bundle, att, bundle.Payload.SealedGates().AllowCriterionReuse)
	blockers = append(blockers, reuseBlockers...)
	sealedEvidence := map[string]ReviewBundleEvidence{}
	for _, ev := range bundle.Payload.Evidence {
		sealedEvidence[ev.EvidenceClass+":"+ev.ID] = ev
	}
	if skipEvidenceSupport {
		sealedEvidence = nil
	}
	toolWarnings, toolBlockers := evaluateReviewToolCoverageIn(s.fsys(), s.Root, bundle.Payload.Plan.Tools, att.Tools, sealedEvidence, hasDeliveryTarget)
	_ = toolWarnings
	blockers = append(blockers, toolBlockers...)
	if governed, _ := BundleGovernedBy(bundle, "validate-sealed-result"); governed && sealedEvidence != nil {
		blockers = append(blockers, classlessValidateBlockers(bundle.Payload.Plan.Tools, att.Tools, sealedEvidence)...)
	}
	blockers = append(blockers, reviewFindingDecisionBlockers(bundle, att)...)
	return blockers
}

// The same finding and decision gate protects fresh and reused approvals.
func reviewFindingDecisionBlockers(bundle ReviewBundle, att ReviewAttestation) []string {
	blockers := []string{}
	// The finding contract, which this path did not have. It accepted a
	// `critical` risk with no owner, no rationale and no review date; a
	// disposition the engine does not know; and a finding with neither severity
	// nor action — all three with no blocker at all, while the legacy attempt
	// path refused every one of them. A project that adopted review bundles
	// silently lost the gate (spec
	// pose-bundle-findings-take-the-contract-the-legacy-path-had).
	//
	// Only the accepted-risk severities and the reservations flag come from the
	// sealed gates. The rest is not configuration: a finding without a severity
	// is incomplete under any policy.
	allowedRisk := map[string]bool{}
	for _, severity := range bundle.Payload.SealedGates().AcceptedRiskSeverities {
		allowedRisk[severity] = true
	}
	seenFindings := map[string]bool{}
	for _, finding := range att.Findings {
		if seenFindings[finding.ID] {
			blockers = append(blockers, "duplicate finding "+finding.ID)
		}
		seenFindings[finding.ID] = true
		if finding.Severity == "" || finding.Action == "" {
			blockers = append(blockers, "finding "+finding.ID+" lacks severity or action")
		}
		switch finding.Disposition {
		case "resolved":
		case "accepted-risk", "wont-fix":
			// Leaving a finding unresolved accepts its risk regardless of the
			// disposition's spelling. Use the policy frozen into this bundle.
			if !allowedRisk[finding.Severity] || finding.Owner == "" || finding.Rationale == "" || finding.ReviewBy == "" {
				blockers = append(blockers, "finding "+finding.ID+" has unapproved or incomplete accepted risk")
			}
		case "within-limit":
			// Inside a limit the spec declared and the bundle sealed, whatever
			// its severity; a limit the bundle did not seal accepts nothing
			// (spec pose-review-declared-threat-model R3).
			if !sealedAcceptedLimit(bundle, finding.Limit) {
				blockers = append(blockers, "finding "+finding.ID+" names accepted limit "+firstNonempty(finding.Limit, "(none)")+", which this bundle did not seal")
			} else if strings.TrimSpace(finding.Rationale) == "" {
				blockers = append(blockers, "finding "+finding.ID+" is within limit "+finding.Limit+" without saying why")
			}
		case "open", "changes-requested":
			blockers = append(blockers, "finding "+finding.ID+" is "+finding.Disposition)
		default:
			blockers = append(blockers, "finding "+finding.ID+" has invalid disposition")
		}
	}
	if att.Decision != "approved" && !(att.Decision == "approved-with-reservations" && bundle.Payload.SealedGates().AllowApprovedWithReservations) {
		blockers = append(blockers, "review decision does not permit closeout: "+att.Decision)
	}
	return blockers
}

func (s Store) verifyStoredReviewAttestationSignature(att ReviewAttestation) error {
	if att.Envelope == nil {
		// Recorded before signing was required, and sealed unchanged into a
		// trusted legacy ledger (spec pose-signed-legacy-attestation-ledger).
		if s.legacyLedgerCovers(att) {
			return nil
		}
		if coverage := s.LegacyLedgerCoverage(); !coverage.Complete() {
			// Not trusted, and not for want of a ledger: one could not be used.
			return fmt.Errorf("signed attestation proof is required by review policy; a legacy ledger that may cover it could not be used: %s", coverage.Describe(""))
		}
		return fmt.Errorf("signed attestation proof is required by review policy")
	}
	proof := *att.Envelope
	unsigned := att
	unsigned.Path = ""
	unsigned.Envelope = nil
	_, err := s.VerifyReviewAttestationEnvelope(ReviewAttestationEnvelope{SchemaVersion: ReviewBundleSchemaVersion, Issuer: proof.Issuer, Subject: proof.Subject, Algorithm: proof.Algorithm, PublicKey: proof.PublicKey, Signature: proof.Signature, Attestation: unsigned})
	return err
}

// reviewCriterionEvidenceBlockers checks that a criterion recorded as passed is
// supported by evidence the sealed bundle actually contains, of a class the
// criterion asks for.
//
// Nothing checked this before. A `passed` disposition could cite evidence
// absent from the bundle, evidence of the wrong class, or nothing at all, and
// the attestation verified — which is how three closeouts in an adopting
// repository were approved against a bundle carrying zero evidence, and how a
// criterion requiring `integration` passed on a `go vet` result. An attestation
// that cannot be checked against its own subject is a signature on an empty
// page.
//
// Only `passed` is constrained. `not-applicable` already requires a rationale,
// which is the reviewer's judgement standing in for evidence, and `finding`
// records a problem rather than a clearance.
func reviewCriterionEvidenceBlockers(bundle ReviewBundle, planned ReviewPlanCriterion, attested ReviewCriterion) []string {
	if attested.Evidence == "" {
		return []string{"criterion " + attested.ID + " is passed with no evidence"}
	}
	sealed := map[string]ReviewBundleEvidence{}
	for _, ev := range bundle.Payload.Evidence {
		sealed[ev.EvidenceClass+":"+ev.ID] = ev
	}
	evidence, ok := sealed[attested.Evidence]
	if !ok {
		return []string{"criterion " + attested.ID + " cites evidence absent from the sealed bundle: " + attested.Evidence}
	}
	if len(planned.EvidenceClasses) > 0 {
		matched := false
		for _, want := range planned.EvidenceClasses {
			if want == evidence.EvidenceClass {
				matched = true
				break
			}
		}
		if !matched {
			return []string{"criterion " + attested.ID + " requires evidence class " + strings.Join(planned.EvidenceClasses, "|") + " but cites " + evidence.EvidenceClass + ": " + attested.Evidence}
		}
	}
	// Only a criterion that demands a class is scoped. Without one the plan made
	// no claim about what the evidence shows, so narrowing it by module would
	// invent a constraint the plan never stated — and auto-attest deliberately
	// takes any sealed evidence for such a criterion, so scoping it here would
	// make the engine reject its own output. The spec said this in its
	// non-goals and the first implementation did it anyway.
	if len(planned.EvidenceClasses) == 0 {
		return nil
	}
	if components := reviewCriterionComponents(bundle.Payload.Plan, planned); len(components) > 0 {
		for _, component := range components {
			if moduleMatchesTarget(evidence.Module, component) {
				return nil
			}
		}
		return []string{"criterion " + attested.ID + " is scoped to " + strings.Join(components, "|") + " but cites evidence from " + evidenceModuleLabel(evidence) + ": " + attested.Evidence}
	}
	return nil
}

// reviewCriterionComponents resolves the components a criterion answers for, or
// nil when it answers for all of them.
//
// A criterion comes from one or more profiles, and the plan records which
// components each profile was selected for. An overlay matched specific
// components; a base profile carries none and governs every one. So a criterion
// governed by any base profile has no component constraint, and one governed
// only by overlays is constrained to what they matched.
//
// Without this, evidence was matched by reference and class alone: a backend
// criterion could be satisfied by a frontend sibling's integration result, in a
// bundle that seals both. The reference was real, the class was demanded, and
// the result said nothing about the component the criterion is about.
func reviewCriterionComponents(plan ReviewBundlePlan, criterion ReviewPlanCriterion) []string {
	selected := map[string][]string{}
	for _, profile := range plan.SelectedProfiles {
		selected[profile.Ref] = profile.Components
	}
	components := []string{}
	for _, ref := range criterion.Profiles {
		scoped, known := selected[ref]
		if !known {
			// A profile the plan does not record cannot be scoped, and guessing
			// would narrow a criterion on no evidence.
			return nil
		}
		if len(scoped) == 0 {
			return nil
		}
		components = append(components, scoped...)
	}
	return uniqueSorted(components)
}

func evidenceModuleLabel(evidence ReviewBundleEvidence) string {
	if evidence.Module == "" {
		return "the repository root"
	}
	return evidence.Module
}

func reviewCriterionInputContract(bundle ReviewBundle, criterion ReviewPlanCriterion) criterionInputContract {
	evidence := []ReviewBundleEvidence{}
	classes := map[string]bool{}
	for _, class := range criterion.EvidenceClasses {
		classes[class] = true
	}
	for _, item := range bundle.Payload.Evidence {
		if classes[item.EvidenceClass] {
			evidence = append(evidence, item)
		}
	}
	inputs := []ReviewBundleInput{}
	for _, input := range bundle.Payload.ConsumedInputs {
		if input.Kind == "schema" || input.Kind == "governed-config" {
			inputs = append(inputs, input)
			continue
		}
		if (input.Kind == "review-plan" || input.Kind == "tool-catalog") && reviewCriterionSubjectSensitive(criterion) {
			inputs = append(inputs, input)
			continue
		}
		if input.Kind == "rule" {
			for _, rule := range criterion.Rules {
				if input.Path == ".pose/rules/"+rule+".md" {
					inputs = append(inputs, input)
				}
			}
		}
		if input.Kind == "review-profile" {
			for _, profile := range criterion.Profiles {
				if input.Path == ".pose/review-profiles/"+strings.Split(profile, "@")[0]+".json" {
					inputs = append(inputs, input)
				}
			}
		}
	}
	subjectSensitive := reviewCriterionSubjectSensitive(criterion)
	relevantTools := []ReviewPlanTool{}
	for _, tool := range bundle.Payload.Plan.Tools {
		for _, criterionID := range tool.Criteria {
			if criterionID == criterion.ID {
				relevantTools = append(relevantTools, tool)
				break
			}
		}
	}
	contract := criterionInputContract{Criterion: criterion, Independence: bundle.Payload.Plan.Independence, Evidence: evidence, Inputs: sortedBundleInputs(inputs), Tools: relevantTools}
	if subjectSensitive {
		contract.Scope = append([]ReviewBundleInput{}, bundle.Payload.Scope.Sections...)
		contract.Subject = append([]ReviewBundleSubjectEntry{}, bundle.Payload.Subject.Entries...)
		contract.PatchDigest = bundle.Payload.Subject.PatchDigest
		contract.TreeDigest = bundle.Payload.Subject.TreeDigest
	} else {
		contract.Scope = append([]ReviewBundleInput{}, bundle.Payload.Scope.Sections...)
		for _, entry := range bundle.Payload.Subject.Entries {
			// `removed` is the one class whose category is unknown: the path
			// carries no governed classification and there is no content left to
			// read, so it cannot be shown to be irrelevant to this criterion the
			// way an unrelated implementation file can. Omitting it would leave
			// the digest unchanged when a superseding bundle adds the deletion,
			// and a passed criterion would be reused over a subject it never saw.
			if entry.Class == "documentation" || entry.Class == "governance" || entry.Class == "removed" {
				contract.Subject = append(contract.Subject, entry)
			}
		}
	}
	return contract
}

// criterionInputContract is everything a criterion's answer depends on. Its
// digest decides reuse; its fields explain it (spec
// pose-material-equivalence-reuse).
type criterionInputContract struct {
	Criterion    ReviewPlanCriterion        `json:"criterion"`
	Independence string                     `json:"independence"`
	Scope        []ReviewBundleInput        `json:"scope,omitempty"`
	Subject      []ReviewBundleSubjectEntry `json:"subject,omitempty"`
	PatchDigest  string                     `json:"patch_digest,omitempty"`
	TreeDigest   string                     `json:"tree_digest,omitempty"`
	Evidence     []ReviewBundleEvidence     `json:"evidence,omitempty"`
	Inputs       []ReviewBundleInput        `json:"inputs"`
	Tools        []ReviewPlanTool           `json:"tools,omitempty"`
}

func reviewCriterionInputDigest(bundle ReviewBundle, criterion ReviewPlanCriterion) string {
	digest, _ := digestJSON(reviewCriterionInputContract(bundle, criterion))
	return digest
}

func reviewAttestationID(att ReviewAttestation) string {
	identity := att
	identity.AttestationID = ""
	identity.Path = ""
	identity.Envelope = nil
	digest, _ := digestJSON(identity)
	return "rva-" + strings.TrimPrefix(digest, "sha256:")[:16]
}

func reviewCriterionSubjectSensitive(criterion ReviewPlanCriterion) bool {
	if len(criterion.EvidenceClasses) > 0 || len(criterion.Rules) == 0 {
		return true
	}
	for _, rule := range criterion.Rules {
		if rule != "documentation-style" && rule != "knowledge-governance" {
			return true
		}
	}
	return false
}

func ReviewBundleDiff(from, to ReviewBundle) ReviewBundleDelta {
	delta := ReviewBundleDelta{FromBundle: from.BundleID, ToBundle: to.BundleID}
	fromComponents := map[string]string{}
	toComponents := map[string]string{}
	for _, component := range from.Payload.Plan.Components {
		raw, _ := json.Marshal(component)
		fromComponents[component.ID] = digestBytes(raw)
	}
	for _, component := range to.Payload.Plan.Components {
		raw, _ := json.Marshal(component)
		toComponents[component.ID] = digestBytes(raw)
	}
	delta.ChangedComponents = changedReviewBundleKeys(fromComponents, toComponents)
	fromSections := map[string]string{}
	toSections := map[string]string{}
	for _, input := range from.Payload.Scope.Sections {
		fromSections[input.Path] = input.Digest
	}
	for _, input := range to.Payload.Scope.Sections {
		toSections[input.Path] = input.Digest
	}
	delta.ChangedSections = changedReviewBundleKeys(fromSections, toSections)
	fromPaths := map[string]string{}
	toPaths := map[string]string{}
	pathNames := map[string]string{}
	for _, entry := range from.Payload.Subject.Entries {
		key := entry.Action + "\x00" + entry.Path + "\x00" + entry.NewPath
		fromPaths[key] = entry.Digest
		pathNames[key] = reviewBundleEntryPath(entry)
	}
	for _, entry := range to.Payload.Subject.Entries {
		key := entry.Action + "\x00" + entry.Path + "\x00" + entry.NewPath
		toPaths[key] = entry.Digest
		pathNames[key] = reviewBundleEntryPath(entry)
	}
	for _, key := range changedReviewBundleKeys(fromPaths, toPaths) {
		delta.ChangedPaths = append(delta.ChangedPaths, pathNames[key])
	}
	fromCriteria := map[string]string{}
	toCriteria := map[string]string{}
	for _, criterion := range from.Payload.Plan.Criteria {
		fromCriteria[criterion.ID] = reviewCriterionInputDigest(from, criterion)
	}
	for _, criterion := range to.Payload.Plan.Criteria {
		toCriteria[criterion.ID] = reviewCriterionInputDigest(to, criterion)
		if fromCriteria[criterion.ID] == toCriteria[criterion.ID] {
			delta.ReusableCriteria = append(delta.ReusableCriteria, criterion.ID)
		}
	}
	delta.ChangedCriteria = changedReviewBundleKeys(fromCriteria, toCriteria)
	fromEvidence := map[string]string{}
	toEvidence := map[string]string{}
	evidenceClasses := map[string][]string{}
	for _, evidence := range from.Payload.Evidence {
		raw, _ := json.Marshal(evidence)
		fromEvidence[evidence.ID] = digestBytes(raw)
		evidenceClasses[evidence.ID] = append(evidenceClasses[evidence.ID], evidence.EvidenceClass)
	}
	for _, evidence := range to.Payload.Evidence {
		raw, _ := json.Marshal(evidence)
		toEvidence[evidence.ID] = digestBytes(raw)
		evidenceClasses[evidence.ID] = append(evidenceClasses[evidence.ID], evidence.EvidenceClass)
	}
	delta.ChangedEvidence = changedReviewBundleKeys(fromEvidence, toEvidence)
	for _, id := range delta.ChangedEvidence {
		delta.ChangedEvidenceClasses = append(delta.ChangedEvidenceClasses, evidenceClasses[id]...)
	}
	delta.ChangedComponents = uniqueSorted(delta.ChangedComponents)
	delta.ChangedSections = uniqueSorted(delta.ChangedSections)
	delta.ChangedPaths = uniqueSorted(delta.ChangedPaths)
	delta.ChangedCriteria = uniqueSorted(delta.ChangedCriteria)
	delta.ChangedEvidence = uniqueSorted(delta.ChangedEvidence)
	delta.ChangedEvidenceClasses = uniqueSorted(delta.ChangedEvidenceClasses)
	delta.ReusableCriteria = uniqueSorted(delta.ReusableCriteria)
	return delta
}

func changedReviewBundleKeys(from, to map[string]string) []string {
	keys := map[string]bool{}
	for key, value := range from {
		if to[key] != value {
			keys[key] = true
		}
	}
	for key, value := range to {
		if from[key] != value {
			keys[key] = true
		}
	}
	result := make([]string, 0, len(keys))
	for key := range keys {
		result = append(result, key)
	}
	return uniqueSorted(result)
}

func reviewBundleEntryPath(entry ReviewBundleSubjectEntry) string {
	if entry.NewPath != "" {
		return entry.NewPath
	}
	return entry.Path
}

// verifiedAuthorityBlockers holds an attestation to a signed authority claim
// instead of to the string the reviewer wrote.
//
// What it proves is bounded and worth stating exactly: that an issuer this
// repository pinned, holding the grant for the role being claimed, signed a
// statement binding these principals and executions to this bundle, addressed
// to this project, still current. It does not prove the issuer told the truth,
// and it does not prove two principals think differently. Independence of
// execution and identity is what the contract can carry; cognitive
// independence is not, and the engine must not be read as claiming it.
func (s Store) verifiedAuthorityBlockers(bundle ReviewBundle, att ReviewAttestation) []string {
	blockers := []string{}
	// Claim fields are declarations until their signed bytes and bundle binding
	// are authenticated. Keep this proof check shared with assurance disclosure
	// (spec pose-review-disclosure-requires-proof), apart from approval semantics.
	if att.BundleID != bundle.BundleID || att.BundleDigest != bundle.BundleDigest {
		blockers = append(blockers, "attestation does not reference the exact sealed bundle")
	}
	if err := s.verifyStoredReviewAttestationSignature(att); err != nil {
		blockers = append(blockers, err.Error())
	}
	claim := att.Authority
	if claim == nil {
		return append(blockers, "review policy requires verified identity assurance and the attestation carries no authority claim; a reviewer prefix is a declaration, not a proof")
	}
	if att.Envelope == nil {
		return append(blockers, "an authority claim is only as good as its signature and this attestation carries none")
	}
	policy, _, policyErr := s.loadReviewPolicy()
	if policyErr != nil {
		return append(blockers, policyErr.Error())
	}
	if claim.SchemaVersion != ReviewBundleSchemaVersion {
		blockers = append(blockers, fmt.Sprintf("the authority claim has unsupported schema version %d", claim.SchemaVersion))
	}
	if claim.BundleDigest != bundle.BundleDigest {
		blockers = append(blockers, "the authority claim binds a different bundle than the one attested")
	}
	if claim.Issuer != att.Envelope.Issuer {
		blockers = append(blockers, "the authority claim names an issuer other than the one that signed the attestation")
	}
	if claim.Principal == "" || claim.Principal != att.Reviewer {
		blockers = append(blockers, "the authority claim principal does not match the attestation reviewer")
	}
	// Replay from another project names that project here. An instance that
	// requires verified authority and does not say who it is cannot check that,
	// so the configuration is the blocker rather than the claim.
	switch {
	case policy.AuthorityAudience == "":
		blockers = append(blockers, "review policy requires verified identity assurance but declares no authority_audience, so a claim issued for any project would satisfy it")
	default:
		if claim.Audience == "" {
			blockers = append(blockers, "the authority claim names no audience, so it is satisfied by any project that replays it")
		} else if claim.Audience != policy.AuthorityAudience {
			blockers = append(blockers, "the authority claim is addressed to "+claim.Audience+" and this project answers to "+policy.AuthorityAudience)
		}
		if claim.Project == "" {
			blockers = append(blockers, "the authority claim names no project")
		} else if claim.Project != policy.AuthorityProject {
			blockers = append(blockers, "the authority claim names project "+claim.Project+" and this project is "+policy.AuthorityProject)
		}
	}
	blockers = append(blockers, s.reviewAuthorityTime(att).HistoricalBlockers...)
	if claim.ReviewExecution == "" {
		blockers = append(blockers, "the authority claim must name the reviewing execution")
	}
	switch claim.Role {
	case "agent":
		if !strings.HasPrefix(claim.Principal, "agent:") {
			blockers = append(blockers, "an agent authority claim must name an agent principal")
		}
	case "human":
		if !strings.HasPrefix(claim.Principal, "human:") {
			blockers = append(blockers, "a human authority claim must name a human principal")
		}
		// Signing an attestation and vouching for a person being a person are
		// different authorities, so asserting a human role needs its own grant.
		if !reviewIssuerHoldsGrant(policy.HumanAuthorityIssuers, att.Envelope.Issuer, att.Envelope.PublicKey) {
			blockers = append(blockers, "issuer "+att.Envelope.Issuer+" is trusted to sign attestations but is not authorised to assert a human principal")
		}
	default:
		blockers = append(blockers, "the authority claim names an unknown role "+claim.Role)
	}
	// The three values are ordered, and the checks have to be ordered with them.
	//
	// `mandatory-human` used to assert only the role, so the strongest value in
	// the enum verified *less* separation than the one below it: the same human
	// principal could implement and review in one run and satisfy it, while
	// `different-actor` refused exactly that. Under `declared` the inconsistency
	// was moot, since nothing was verified either way. Under `verified` it was a
	// hole, because there the engine does claim to have checked separation
	// (spec pose-abm-review-authority).
	//
	// The lowest value asks for a separate execution, not for the same actor:
	// a review by another principal, in another run, is more separation, and
	// refusing it made the floor stricter than `different-actor` for exactly
	// the delegated reviews the roadmap delegated-review makes standard
	// (spec pose-same-actor-level-admits-a-different-actor).
	switch bundle.Payload.Plan.Independence {
	case "same-actor-separate-execution":
		if claim.ImplementationPrincipal == "" || claim.ImplementationExecution == "" {
			blockers = append(blockers, "review policy requires the implementation principal and execution in the authority claim")
		} else if claim.ReviewExecution == claim.ImplementationExecution {
			blockers = append(blockers, "review policy requires a separate execution and the claim names the implementation's own run")
		}
	case "different-actor", "mandatory-human":
		if claim.ImplementationPrincipal == "" || claim.ImplementationExecution == "" {
			blockers = append(blockers, "review policy requires a different actor and the claim does not say who implemented")
		} else if att.Run != nil && claim.Role == "agent" && bundle.Payload.Plan.Independence == "different-actor" {
			if _, err := s.verifyRunReviewReference(bundle, att); err != nil {
				blockers = append(blockers, err.Error())
			}
		} else if claim.Principal == claim.ImplementationPrincipal {
			blockers = append(blockers, "review policy requires a different actor and the same principal implemented and reviewed")
		} else if claim.ReviewExecution == claim.ImplementationExecution {
			blockers = append(blockers, "review policy requires a separate review execution and the claim names the implementation's own run")
		}
		if bundle.Payload.Plan.Independence == "mandatory-human" && claim.Role != "human" {
			blockers = append(blockers, "review policy requires human approval and the claim asserts role "+claim.Role)
		}
	}
	return blockers
}

// reviewIssuerHoldsGrant compares against the same `<issuer>#sha256:<digest>`
// pin form the attestation trust list uses, so a grant follows the key rather
// than the name: rotating a key revokes the grant until the new pin is added.
func reviewIssuerHoldsGrant(grants []string, issuer, publicKey string) bool {
	raw, err := DecodeCanonicalBase64(base64.StdEncoding, publicKey)
	if err != nil {
		return false
	}
	pin := issuer + "#" + digestBytes(raw)
	for _, grant := range grants {
		if grant == pin {
			return true
		}
	}
	return false
}

// sameFederatedManifest reports whether two sealed federated manifests record
// the same trust, sources and acceptance, including both being absent.
func sameFederatedManifest(a, b *FederatedRoadmapManifest) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	left, errA := json.Marshal(a)
	right, errB := json.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(left, right)
}

// retainedApprovalStands reports whether a bundle retained for a closed scope holds
// against the manifest the scope resolves to now. It is the one judgment of that, so
// that `review verify` and closeout give the same answer (spec
// pose-closeout-judges-the-manifest R1, R2). Without a resolver no manifest can be
// judged.
func (s Store) retainedApprovalStands(bundle *ReviewBundle, current *FederatedRoadmapManifest) bool {
	if !s.sealedDeclarationHolds(bundle) {
		return false
	}
	return s.FederatedResolver == nil || s.federatedManifestStands(bundle.Payload.FederatedManifest, current)
}

// sealedDeclarationHolds reports that a bundle of a roadmap sealed the reason the roadmap
// gives now for unreviewed milestones: an approval is no authority for an exception its
// reviewer never read.
func (s Store) sealedDeclarationHolds(bundle *ReviewBundle) bool {
	if bundle.Payload.Scope.Kind != "roadmap" {
		return true
	}
	rm, err := s.GetRoadmap(bundle.Payload.Scope.Slug)
	if err != nil {
		return false
	}
	sealed := ""
	for _, section := range bundle.Payload.Scope.Sections {
		if section.Kind == unreviewedMilestonesSection {
			sealed = section.Path
		}
	}
	return sealed == rm.UnreviewedMilestones
}

// newestResolvedHead is, of the heads of the change sets, the one no other descends from (the
// first commit of the topological order of their histories, which lists a descendant before its
// ancestors, so it does not depend on timestamps); empty when
// there are fewer than two distinct heads (nothing to choose) or Git cannot order them, in which
// case the caller keeps the head of the last set.
func (s Store) newestResolvedHead(sets []ChangeSet) string {
	var heads []string
	seen := map[string]bool{}
	for _, set := range sets {
		if set.ResolvedHead != "" && !seen[set.ResolvedHead] {
			seen[set.ResolvedHead] = true
			heads = append(heads, set.ResolvedHead)
		}
	}
	if len(heads) < 2 {
		return ""
	}
	files := s.fsys()
	producer := governanceProducerFromFiles(files, "review")
	out, err := captureGovernanceGit(files, s.Root, producer, append([]string{"rev-list", "--topo-order", "-n", "1"}, heads...)...)
	if err != nil {
		return ""
	}
	if first, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n"); governanceFullObjectID.MatchString(first) {
		return first
	}
	return ""
}

func retainedManifestChanged(bundle *ReviewBundle, scope string) string {
	return "the approval of bundle " + bundle.BundleID + " is not retained: the federated manifest of " + scope + " changed in a way that bears on its authority"
}

// federatedManifestStands reports whether a closed scope's sealed manifest still
// holds against the current one. It is sameFederatedManifest, less the one thing a
// guarded close itself changes: the lifecycle of a roadmap of this project, and the
// not-done blocker of a dependency that reached done. Anything not proved to be that
// is a difference (spec pose-roadmap-close-keeps-its-approvals R1-R3).
func (s Store) federatedManifestStands(sealed, current *FederatedRoadmapManifest) bool {
	if s.manifestStandsOver(sealed, current) {
		return true
	}
	wider := s.milestoneManifestWithItsRoadmapDependencies(sealed)
	return wider != nil && s.manifestStandsOver(sealed, wider)
}

// milestoneManifestWithItsRoadmapDependencies is the manifest a milestone sealed
// before the depends_on of its roadmap stopped binding it (ADR
// a-milestone-answers-to-its-own-edges) would hold now. The edge moved by rule, so
// it is judged where it was sealed, for as long as the roadmap still declares it.
func (s Store) milestoneManifestWithItsRoadmapDependencies(sealed *FederatedRoadmapManifest) *FederatedRoadmapManifest {
	if sealed == nil || sealed.Coordinator.Kind != "milestone" || s.FederatedResolver == nil {
		return nil
	}
	rm, err := s.GetRoadmap(sealed.Coordinator.Slug)
	if err != nil || len(rm.DependsOn) == 0 {
		return nil
	}
	report, err := s.milestoneAcceptance(s.FederatedProjectID, rm.Slug, sealed.Coordinator.Milestone, *s.FederatedResolver, true)
	if err != nil {
		return nil
	}
	return &report.Manifest
}

func (s Store) manifestStandsOver(sealed, current *FederatedRoadmapManifest) bool {
	if sameFederatedManifest(sealed, current) {
		return true
	}
	if sealed == nil || current == nil || len(sealed.Dependencies) != len(current.Dependencies) {
		return false
	}
	was := *sealed
	if was.CoordinatorRevision != current.CoordinatorRevision {
		if !s.sameRoadmapApartFromLifecycle(was.Coordinator, was.CoordinatorRevision, current.CoordinatorRevision) {
			return false
		}
		was.CoordinatorRevision = current.CoordinatorRevision
	}
	was.Dependencies = append([]FederatedDependency{}, sealed.Dependencies...)
	met := map[string]bool{}
	pinMoved := false
	for i := range was.Dependencies {
		then, now := &was.Dependencies[i], current.Dependencies[i]
		if then.SourceRevision == now.SourceRevision && then.SourceDigest == now.SourceDigest && then.Status == now.Status {
			continue
		}
		// A dependency of another project is accepted at the revision the
		// trust pin names, so moving the pin moves every such dependency. It
		// stands when it is still the commitment the reviewer accepted: the
		// same artifact and relationship, done, with the same plan and
		// governing contracts, and accepted by the current manifest with no
		// blocker naming it, which already requires current trust and a
		// current approved review of it (spec
		// pose-closed-scope-stands-over-a-moved-federated-pin).
		if now.Identity.Project != was.Coordinator.Project {
			if !externalDependencyStands(*then, now, current.Blockers) || !s.externalCommitmentUnchanged(*then, now) {
				return false
			}
			*then = now
			pinMoved = true
			continue
		}
		if then.Status != now.Status && now.Status != "done" {
			return false
		}
		if !s.sameRoadmapApartFromLifecycle(now.Identity, then.SourceRevision, now.SourceRevision) {
			return false
		}
		if then.Status != now.Status {
			met[now.Ref+":not-done"] = true
		}
		then.SourceRevision, then.SourceDigest, then.Status = now.SourceRevision, now.SourceDigest, now.Status
	}
	blockers := []string{}
	for _, blocker := range sealed.Blockers {
		if !met[blocker] {
			blockers = append(blockers, blocker)
		}
	}
	if pinMoved {
		// The trust policy holds the pins; a moved pin changes its digest.
		// Every dependency of another project was judged above under the
		// current policy, so its digest follows them.
		was.TrustPolicyDigest = current.TrustPolicyDigest
	}
	was.Blockers, was.Ready, was.Digest = blockers, current.Ready, current.Digest
	return sameFederatedManifest(&was, current)
}

// externalCommitmentUnchanged reads a spec dependency of another project at
// the sealed and the current revision, in that project's repository, and
// reports whether everything before its Final Report is the same: intent,
// requirements, plan, decisions and validation. Only the Final Report, where
// follow-ups are disposed, may differ. A plan digest covers the review
// procedure, not the requirements, so it cannot prove this (review round 1,
// F1). Anything that cannot be read is a change.
func (s Store) externalCommitmentUnchanged(then, now FederatedDependency) bool {
	if now.Identity.Kind != "spec" || s.FederatedResolver == nil || s.FederatedResolver.Roots == nil || !isGitRevision(then.SourceRevision) || !isGitRevision(now.SourceRevision) {
		return false
	}
	source, err := s.FederatedResolver.Roots.StoreFor(now.Identity.Project)
	if err != nil {
		return false
	}
	spec, err := source.GetSpec(now.Identity.Slug)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(source.Root, spec.Path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	rel = filepath.ToSlash(rel)
	files := s.fsys()
	// read returns a path's bytes at a revision, whether the path is there,
	// and whether Git answered.
	read := func(revision, path string) ([]byte, bool, bool) {
		if _, err := captureFederatedGit(files, source.Root, "cat-file", "-e", revision+":"+path); err != nil {
			return nil, false, true
		}
		raw, err := captureFederatedGit(files, source.Root, "show", revision+":"+path)
		return raw, true, err == nil
	}
	if info, err := source.fsys().Stat(spec.Path); err == nil && info.IsDir() {
		// A section-split spec: every section but the Final Report is its
		// commitment, read file by file (review round 2, N3).
		for _, name := range splitSpecSectionFiles {
			if name == "final-report.md" {
				continue
			}
			path := rel + "/" + name
			before, presentBefore, okBefore := read(then.SourceRevision, path)
			after, presentAfter, okAfter := read(now.SourceRevision, path)
			if !okBefore || !okAfter || presentBefore != presentAfter || !bytes.Equal(before, after) {
				return false
			}
		}
		return true
	}
	before, present, ok := read(then.SourceRevision, rel)
	if !present || !ok {
		return false
	}
	after, present, ok := read(now.SourceRevision, rel)
	if !present || !ok {
		return false
	}
	return bytes.Equal(specCommitment(before), specCommitment(after))
}

// specFinalReportTitle names a spec's Final Report heading, in either locale.
var specFinalReportTitle = regexp.MustCompile(`(?i)^(?:\d+\.\s+)?(?:final report|relat[óo]rio final)$`)

// specCommitment is a spec's text before its Final Report, or the whole text
// when it has none. The section is found in the document's CommonMark
// structure, so a heading shown in a code block is not a section, and a
// heading with CRLF line ends is one (review round 2, N1, N2).
func specCommitment(raw []byte) []byte {
	doc := goldmark.New().Parser().Parse(text.NewReader(raw))
	for node := doc.FirstChild(); node != nil; node = node.NextSibling() {
		heading, ok := node.(*ast.Heading)
		if !ok || heading.Level != 2 || heading.Lines().Len() == 0 {
			continue
		}
		title := strings.TrimSpace(string(heading.Lines().Value(raw)))
		if !specFinalReportTitle.MatchString(title) {
			continue
		}
		start := heading.Lines().At(0).Start
		return raw[:bytes.LastIndexByte(raw[:start], '\n')+1]
	}
	return raw
}

// externalDependencyStands reports whether a dependency of another project,
// accepted at a moved pin, is still the commitment a closed scope's reviewer
// accepted. Its revision, content, evidence and review may have moved with
// the pin; its identity, relationship, resolution, done status, plan and
// governing contracts may not, and the current manifest names no blocker of
// it.
func externalDependencyStands(then, now FederatedDependency, currentBlockers []string) bool {
	if then.Ref != now.Ref || then.Identity != now.Identity || then.Relationship != now.Relationship || !slices.Equal(then.Relationships, now.Relationships) {
		return false
	}
	if then.ResolutionState != "resolved" || now.ResolutionState != "resolved" || then.Status != "done" || now.Status != "done" {
		return false
	}
	if then.PlanDigest == "" || then.PlanDigest != now.PlanDigest || !slices.Equal(then.GoverningContracts, now.GoverningContracts) {
		return false
	}
	if now.ReviewBundleID == "" || now.ReviewBundleDigest == "" {
		return false
	}
	for _, blocker := range currentBlockers {
		if blocker == now.Ref || strings.HasPrefix(blocker, now.Ref+":") {
			return false
		}
	}
	return true
}

// sameRoadmapApartFromLifecycle reports whether a roadmap's committed file holds
// the same between two revisions, but for its transition to done.
func (s Store) sameRoadmapApartFromLifecycle(identity ArtifactRef, from, to string) bool {
	if identity.Kind != "roadmap" && identity.Kind != "milestone" {
		return false
	}
	rm, err := s.GetRoadmap(identity.Slug)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(s.Root, rm.Path)
	if err != nil {
		return false
	}
	rel = filepath.ToSlash(rel)
	files := s.fsys()
	producer := governanceProducerFromFiles(files, "review")
	then, err := captureGovernanceGit(files, s.Root, producer, "show", from+":"+rel)
	if err != nil {
		if hasGitMetadataIn(files, s.Root) {
			markGovernanceReadUnknownForProject(files, s.Root, "", producer, "the earlier roadmap revision could not be read from Git")
		}
		return false
	}
	now, err := captureGovernanceGit(files, s.Root, producer, "show", to+":"+rel)
	if err != nil {
		if hasGitMetadataIn(files, s.Root) {
			markGovernanceReadUnknownForProject(files, s.Root, "", producer, "the later roadmap revision could not be read from Git")
		}
		return false
	}
	return bytes.Equal(then, now) || roadmapClosedBetween(string(then), string(now))
}

// roadmapClosedBetween reports whether now is then and the bytes the guarded close
// of a roadmap writes, on a roadmap that was not done, and no others.
func roadmapClosedBetween(then, now string) bool {
	before, bodyBefore := SplitFrontmatter(then)
	after, bodyAfter := SplitFrontmatter(now)
	return before["status"] != "done" && after["status"] == "done" && bodyBefore == bodyAfter && ReplaceFrontmatterValue(then, "status", "done") == now
}

// foldJSONKey maps a key to one representative of its case-folding class,
// the classes encoding/json treats as the same field.
func foldJSONKey(key string) string {
	var b strings.Builder
	for _, r := range key {
		least := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			if f < least {
				least = f
			}
		}
		b.WriteRune(least)
	}
	return b.String()
}

// Only the distributed directory-alias shape is supported. Hash the link's
// own bytes, never read through a client alias to arbitrary filesystem content.
func reviewBundleClaudeSkillAlias(path string) bool {
	const prefix = ".claude/skills/"
	name := strings.TrimPrefix(path, prefix)
	return name != path && name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\")
}

func (s Store) reviewBundleClaudeSkillDigest(rel string) (string, error) {
	fail := func() (string, error) {
		return "", fmt.Errorf("review subject skill alias %s must link directly to its canonical project skill through real directories", rel)
	}
	files := s.fsys()
	name := strings.TrimPrefix(rel, ".claude/skills/")
	for _, parent := range []string{".claude", ".claude/skills", ".agents", ".agents/skills", ".agents/skills/" + name} {
		info, err := files.Lstat(filepath.Join(s.Root, filepath.FromSlash(parent)))
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fail()
		}
	}
	target, err := files.Readlink(filepath.Join(s.Root, filepath.FromSlash(rel)))
	if err != nil || target != "../../.agents/skills/"+name {
		return fail()
	}
	info, err := files.Lstat(filepath.Join(s.Root, ".agents", "skills", name, "SKILL.md"))
	if err != nil || !info.Mode().IsRegular() {
		return fail()
	}
	return digestBytes([]byte(target)), nil
}

// unsealedLimitBlockers refuses a within-limit finding whose limit the bundle
// did not seal.
func unsealedLimitBlockers(bundle ReviewBundle, att ReviewAttestation) []string {
	var blockers []string
	for _, f := range att.Findings {
		if f.Disposition == "within-limit" && !sealedAcceptedLimit(bundle, f.Limit) {
			blockers = append(blockers, "finding "+f.ID+" is within-limit of "+quoteLedgerText(f.Limit)+", which bundle "+bundle.BundleID+" did not seal")
		}
	}
	return blockers
}

// CheckoutCommit is the commit the sealed checkout of b is made at: its
// checkout head when it recorded one, its subject head otherwise.
func (b ReviewBundle) CheckoutCommit() string {
	if b.Payload.Subject.CheckoutHead != "" {
		return b.Payload.Subject.CheckoutHead
	}
	return b.Payload.Subject.Head
}

// administrativeCheckoutHead returns the repository's HEAD when it descends
// from head and every entry changed between them is a derived record, and ""
// otherwise (spec pose-review-subject-includes-its-index R1, R3).
func administrativeCheckoutHead(root, head string, scope ScopeRef, components []ReviewPlanComponent) string {
	if head == "" || !hasGitMetadata(root) {
		return ""
	}
	out, err := gitCommand("-C", root, "rev-parse", "--verify", "-q", "HEAD^{commit}").Output()
	if err != nil {
		return ""
	}
	current := strings.TrimSpace(string(out))
	if current == "" || current == head {
		return ""
	}
	if _, ok := checkoutHeadChanges(root, head, current, scope, components); !ok {
		return ""
	}
	return current
}

// checkoutHeadChanges returns the paths changed between head and checkout
// when checkout descends from head and every change is a derived record: a
// regular file (no link, no gitlink, on either side; review round 1, N1) at an
// administrative path that the review classifies as derived evidence or a
// derived index, never authored governance such as a review profile or the
// module metadata (N2). ok is false otherwise.
func checkoutHeadChanges(root, head, checkout string, scope ScopeRef, components []ReviewPlanComponent) ([]string, bool) {
	return checkoutHeadChangesContext(context.Background(), root, head, checkout, scope, components)
}
func checkoutHeadChangesContext(ctx context.Context, root, head, checkout string, scope ScopeRef, components []ReviewPlanComponent) ([]string, bool) {
	layout := InstanceLayoutVersion(root)
	if gitCommandContext(ctx, "-C", root, "merge-base", "--is-ancestor", head, checkout).Run() != nil {
		return nil, false
	}
	// Configuration never hides a changed gitlink (review round 2, N7).
	raw, err := gitCommandContext(ctx, "-C", root, "-c", "diff.relative=false", "-c", "diff.ignoreSubmodules=none", "diff", "--raw", "-z", "--no-renames", "--no-abbrev", "--ignore-submodules=none", head, checkout, "--").Output()
	if err != nil {
		return nil, false
	}
	fields := strings.Split(string(raw), "\x00")
	var paths []string
	for i := 0; i+1 < len(fields); i += 2 {
		meta, name := fields[i], fields[i+1]
		if meta == "" {
			break
		}
		parts := strings.Fields(strings.TrimPrefix(meta, ":"))
		if len(parts) < 2 || !regularOrAbsentMode(parts[0]) || !regularOrAbsentMode(parts[1]) {
			return nil, false
		}
		if !isAdministrativePathIn(layout, name) {
			return nil, false
		}
		if class, _ := reviewBundlePathClass(layout, name, scope, components); class != "derived-evidence" && class != "derived-index" {
			return nil, false
		}
		paths = append(paths, name)
	}
	return paths, len(paths) > 0
}

// regularOrAbsentMode reports whether a git mode is a regular file or no
// entry at all.
func regularOrAbsentMode(mode string) bool {
	return mode == "100644" || mode == "100755" || mode == "000000"
}

// classlessValidateBlockers holds a `validate` tool that lists no evidence
// class, answered `passed` with `check:validate`, to a passing sealed result
// of its component: the citation records no command run, so without one the
// approval rests on nothing (spec pose-review-validate-answered-by-sealed-
// results, batch round 15, N1). Bundles sealed before the contract are not
// held to it.
func classlessValidateBlockers(tools []ReviewPlanTool, dispositions []ReviewToolDisposition, sealed map[string]ReviewBundleEvidence) []string {
	var out []string
	for _, tool := range tools {
		if tool.ID != "validate" || len(tool.EvidenceClasses) > 0 {
			continue
		}
		for _, d := range dispositions {
			if d.ID != tool.ID || d.Component != tool.Component || d.Disposition != "passed" || d.Evidence != "check:validate" {
				continue
			}
			found := false
			for _, ev := range sealed {
				if ev.Outcome == "pass" && (tool.Component == "" || moduleMatchesTarget(ev.Module, tool.Component)) {
					found = true
					break
				}
			}
			if !found {
				out = append(out, "review tool "+reviewToolLabel(tool.ID, tool.Component)+" cites check:validate with no passing sealed result of its component")
			}
		}
	}
	return out
}

// approvalCarries tells whether an approved bundle still stands for the
// prepared one of the same scope: the scope's own commits changed the same
// blobs (its attribution), and its semantic projection, plan, change sets and
// basis are the same. What other scopes' commits changed in shared files, the
// tree and the evidence may differ; the prepared bundle's own gates judge the
// evidence (spec pose-review-approval-carries-over-other-scopes-changes R1, R2).
func approvalCarries(approved, prepared ReviewBundle) bool {
	a, p := approved.Payload, prepared.Payload
	if a.Scope.Ref != p.Scope.Ref || len(a.Subject.Attribution) == 0 || len(p.Subject.Attribution) == 0 {
		return false
	}
	same := func(x, y any) bool {
		rx, ex := json.Marshal(x)
		ry, ey := json.Marshal(y)
		return ex == nil && ey == nil && bytes.Equal(rx, ry)
	}
	// The governance that defines the review is independent of the scope's
	// paths: its consumed inputs, sealed gates and governing contracts are
	// the same too (batch round 28, Carry2Inputs).
	// The plan is compared without the content digests of its structure:
	// they move with every commit to the scope's files, another spec's
	// included, and the history walk after this comparison decides whether
	// the scope's own commits moved (spec
	// pose-approval-outlives-other-specs-changes R1).
	return same(a.Subject.Attribution, p.Subject.Attribution) && same(a.Scope, p.Scope) && same(planForCarry(a.Plan), planForCarry(p.Plan)) && same(a.Subject.ChangeSets, p.Subject.ChangeSets) && same(a.Basis, p.Basis) &&
		same(a.ConsumedInputs, p.ConsumedInputs) && same(a.Gates, p.Gates) && same(a.GoverningContracts, p.GoverningContracts)
}

// planForCarry is plan with the content digests of its structure left out.
func planForCarry(plan ReviewBundlePlan) ReviewBundlePlan {
	if plan.Structure != nil {
		structure := *plan.Structure
		structure.InputDigest, structure.SubjectDigest = "", ""
		plan.Structure = &structure
	}
	return plan
}

// carryReasonMaxBytes bounds the reason a refused carry-over reports.
const carryReasonMaxBytes = 512

// boundedCarryReason cuts a refusal reason to carryReasonMaxBytes on a rune
// boundary.
func boundedCarryReason(text string) string {
	if len(text) <= carryReasonMaxBytes {
		return text
	}
	cut := carryReasonMaxBytes
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + "…"
}

// unboundAnchorAmbiguity says why a checkout anchor no run bound is
// ambiguous: the walk starts at the last commit up to it that carries the
// scope's own trailer and touches its paths, and any commit after that one
// touching them without another known spec's trailer, or no such start,
// makes it so (batch round 32 Anchor6, round 33 Anchor7).
// The start must be a commit of the approved change set: a later commit
// carrying the trailer that the index never attributed, such as a revert of
// an untrailed edit made before the record landed, is no start, and the
// anchor is ambiguous (batch round 35, Anchor9).
func unboundAnchorAmbiguity(git func(args ...string) ([]byte, error), slug, head string, paths []string, known, approvedCommits map[string]bool) string {
	// The search is a prefilter: the start is the newest candidate whose
	// trailer names exactly this scope, so "POSE-Spec: beta-extra" is no
	// commit of beta's (batch round 34, Anchor8).
	// The prefilter is the trailer's prefix alone: "POSE-Spec:beta" and
	// "POSE-Spec:  beta" are beta's commits as the index attributes them
	// (batch round 35, Spacing9); the exact parse below decides.
	candidates, err := git(append([]string{"log", "--full-history", "--no-renames", "--fixed-strings", "--grep=POSE-Spec:", "--format=%H%x00%B%x00", head, "--"}, paths...)...)
	if err != nil {
		return "the scope's own history before its checkout could not be read: " + boundedCarryReason(err.Error())
	}
	start := ""
	for _, c := range splitCarryCommitsFull(candidates) {
		if c.names(slug) {
			start = c.hash
			break
		}
	}
	if !isGitRevision(start) {
		return "no commit of this scope touches its paths before the approved checkout; the anchor is ambiguous"
	}
	if !approvedCommits[start] {
		return "commit " + start + " carries this scope's trailer but is not in the approved change set; the anchor is ambiguous"
	}
	between, err := git(append([]string{"log", "--full-history", "--no-renames", "--format=%H%x00%B%x00", start + ".." + head, "--"}, paths...)...)
	if err != nil {
		return "the history between the approved change set and its checkout could not be read: " + boundedCarryReason(err.Error())
	}
	for _, c := range splitCarryCommits(between) {
		if !c.namesAnotherKnown(slug, known) {
			return "the approved checkout follows commit " + c.hash + ", which changed this scope's paths without another spec's trailer; the anchor is ambiguous"
		}
	}
	return ""
}

// approvedChangeSetCommits are the commits of the change sets the approved
// bundle names, as the published index records them; empty when none can be
// read.
func (s Store) approvedChangeSetCommits(approved ReviewBundle) map[string]bool {
	out := map[string]bool{}
	graph, err := s.GetDeliveryIntegrity("")
	if err != nil {
		return out
	}
	ids := map[string]bool{}
	for _, id := range approved.Payload.Subject.ChangeSets {
		ids[id] = true
	}
	for _, set := range graph.ChangeSets {
		if ids[set.ID] {
			for _, c := range set.Commits {
				out[c] = true
			}
		}
	}
	return out
}

// approvedChangeSetHead is the one commit of the approved change sets that
// every other one precedes, or why there is none.
func approvedChangeSetHead(git func(...string) ([]byte, error), commits map[string]bool) (string, string) {
	if len(commits) == 0 {
		return "", "the approved change sets name no commit in the delivery graph"
	}
	head := ""
	for c := range commits {
		if !isGitRevision(c) {
			return "", "the approved change sets name " + c + ", which is not a commit"
		}
		if head == "" {
			head = c
			continue
		}
		if _, err := git("merge-base", "--is-ancestor", head, c); err == nil {
			head = c
		}
	}
	for c := range commits {
		if _, err := git("merge-base", "--is-ancestor", c, head); err != nil {
			return "", "the approved change sets have no single head"
		}
	}
	return head, ""
}

// approvalCarriesHere is approvalCarries, and every commit since the approved
// bundle's head that touched one of the scope's attributed paths names
// another spec and not this one: a commit of the scope itself, attributed or
// not yet indexed, sends it back to review (R2).
//
// reviewed is the checkout the approving run verifiably reviewed, when a
// batch dispatch selected one later than the bundle's head; both walks then
// start there, once it descends from the bundle's anchor and holds the
// reviewed content, so an untrailed edit reverted before the review does
// not block later drift (batch round 31, Batch).
func (s Store) approvalCarriesHere(approved, prepared ReviewBundle, reviewed string) bool {
	ok, _ := s.approvalCarriesHereWhy(approved, prepared, reviewed)
	return ok
}

// approvalCarriesHereWhy is approvalCarriesHere with why a carry is
// declined: a history that cannot be read or is shallow, an anchor that
// does not hold, and a commit of the scope itself or without another
// spec's trailer are each said as such, not all as the scope's movement
// (batch round 32, Reason6).
func (s Store) approvalCarriesHereWhy(approved, prepared ReviewBundle, reviewed string) (bool, string) {
	if !approvalCarries(approved, prepared) {
		return false, "this scope's attribution, sections, plan, change sets or base moved since bundle " + approved.BundleID
	}
	ref, err := ParseScopeRef(approved.Payload.Scope.Ref)
	// The walk starts at the snapshot the review saw: the sealed checkout
	// when it is not the newest change-set head, so a touch already in that
	// snapshot is not taken for drift after it (batch round 28,
	// Carry2Anchor).
	head := approved.Payload.Subject.Head
	if checkout := approved.Payload.Subject.CheckoutHead; isGitRevision(checkout) {
		head = checkout
	}
	if err != nil || ref.Kind != "spec" || !isGitRevision(head) {
		return false, "bundle " + approved.BundleID + " names no spec and commit an approval could be carried from"
	}
	// Only a spec in progress carries an approval (batch round 28,
	// Carry2Status).
	spec, err := s.GetSpec(ref.Slug)
	if err != nil || (spec.Status != "in-progress" && spec.Status != "in_progress") {
		return false, "only a spec in progress carries an approval"
	}
	// Every other spec a trailer may name, so a trailer counts only when it
	// names a valid spec that exists (Carry2Trailer).
	known := map[string]bool{}
	if specs, err := s.ListSpecs("", ""); err == nil {
		for _, sp := range specs {
			known[sp.Slug] = true
		}
	} else {
		return false, "the spec catalogue could not be read: " + boundedCarryReason(err.Error())
	}
	// The history is read through the governed capture, bounded in bytes
	// and time (batch round 27, RC-03).
	ctx, cancel := context.WithTimeout(context.Background(), approvalCarryHistoryTimeout)
	defer cancel()
	git := func(args ...string) ([]byte, error) {
		return CaptureGovernanceRawHistoryGitContextIn(s.fsys(), ctx, s.Root, "approval-carry-over", approvalCarryHistoryMaxBytes, append([]string{"--literal-pathspecs"}, args...)...)
	}
	// The approved head is in HEAD's history, so head..HEAD is every commit
	// since the approval, not a range against an unrelated line (RC-01).
	if _, err := git("merge-base", "--is-ancestor", head, "HEAD"); err != nil {
		return false, "the approved commit is not in HEAD's history, or the history could not be read"
	}
	// A shallow history can answer both reads over an incomplete graph: the
	// carry-over needs the whole history (Carry2Shallow).
	if out, err := git("rev-parse", "--is-shallow-repository"); err != nil || strings.TrimSpace(string(out)) != "false" {
		return false, "the history is shallow or could not be read, and a carry-over needs all of it"
	}
	// The anchor is advisory provenance the bundle digest leaves out, so it
	// is authenticated by the record's own history: it must precede the
	// commit that first landed the approved bundle's record, so a record
	// edited to move its anchor past a later edit still has that edit in
	// the walk; a bundle with no landed record carries nothing (batch round
	// 30, C45).
	if !s.approvalAnchorPrecedesRecord(git, approved.BundleID, head) {
		return false, "the approved anchor does not precede the commit that landed bundle " + approved.BundleID
	}
	// The anchor is also authenticated by content: the snapshot it names
	// holds exactly what the approved bundle reviewed, so an anchor moved
	// onto a commit that carries an untrailed edit, even the record's own
	// first landing, carries nothing (batch round 31, Anchor). A run bound
	// to the checkout it reviewed, such as the batch head over other specs'
	// changes to shared files, is checked at that checkout below instead:
	// the change set's head never held what that run reviewed (spec
	// pose-approval-outlives-other-specs-changes R6).
	boundCheckout := reviewed != "" && reviewed != head && isGitRevision(reviewed)
	if !boundCheckout && !approvalAnchorHoldsReviewedContent(git, approved, head) {
		return false, "the approved anchor does not hold the content bundle " + approved.BundleID + " reviewed"
	}
	// With no run bound, the advisory checkout is not trusted alone: the
	// change set's own head must hold the reviewed bytes too, or a checkout
	// at another spec's later commit to a shared file would vouch for
	// content the scope's head never had (batch round 46, N3).
	//
	// Subject.Head and CheckoutHead are both outside the digest, so the
	// change set's head is resolved from the approved change sets' own
	// commits in the delivery graph, never from either field (batch round
	// 47, Anchor3).
	//
	// A run bound to its checkout proves what it reviewed, whether or not
	// that checkout is the head the walk starts from: only a review with no
	// such proof is held to the change set's head (batch round 48, Bound4).
	if !(reviewed != "" && isGitRevision(reviewed)) {
		csHead, why := approvedChangeSetHead(git, s.approvedChangeSetCommits(approved))
		if why != "" {
			return false, why + "; bundle " + approved.BundleID + "'s approval is not carried without a run bound to the checkout it reviewed"
		}
		if csHead != head && !approvalAnchorHoldsReviewedContent(git, approved, csHead) {
			return false, "the change set's head does not hold the content bundle " + approved.BundleID + " reviewed, and no run bound the checkout it was reviewed at"
		}
	}
	// A checkout anchor no run bound is authenticated by bytes only: an
	// untrailed edit of the scope's paths and its revert before the
	// record landed leave the bytes equal and the anchor past both. Such
	// an anchor is ambiguous, and it carries nothing (batch round 32,
	// Anchor6).
	//
	// The start of that walk is bound independently of the subject's head,
	// which the digest leaves out too: it is the last commit up to the
	// anchor that carries this scope's own trailer and touches its paths. A
	// subject head set to the revert itself no longer skips the walk, and
	// an anchor with no such commit is ambiguous (batch round 33, Anchor7).
	if reviewed == "" {
		if why := unboundAnchorAmbiguity(git, ref.Slug, head, carryWalkPaths(approved, prepared), known, s.approvedChangeSetCommits(approved)); why != "" {
			return false, why
		}
	}
	if boundCheckout {
		if _, err := git("merge-base", "--is-ancestor", head, reviewed); err != nil {
			return false, "the reviewed checkout does not descend from the approved anchor"
		}
		if _, err := git("merge-base", "--is-ancestor", reviewed, "HEAD"); err != nil {
			return false, "the reviewed checkout is not in HEAD's history"
		}
		if !approvalAnchorHoldsReviewedContent(git, approved, reviewed) {
			return false, "the reviewed checkout does not hold the content bundle " + approved.BundleID + " reviewed"
		}
		head = reviewed
	}
	// No commit since the approval belongs to the scope, whatever path it
	// touched: a rename or a path the attribution does not hold is still the
	// scope's change (RC-01).
	all, err := git("log", "--full-history", "--format=%H%x00%B%x00", head+"..HEAD")
	if err != nil {
		return false, "the history since the approval could not be read: " + boundedCarryReason(err.Error())
	}
	for _, c := range splitCarryCommits(all) {
		if c.names(ref.Slug) {
			return false, "commit " + c.hash + " of this scope's own trailer changed it since bundle " + approved.BundleID
		}
	}
	// Every commit since the approval that touched an attributed path, on
	// any line of history (no simplification), names another spec.
	// Every subject path of both bundles is walked, both sides of a rename
	// included: the blob attribution leaves renames out (Carry2Renames).
	paths := carryWalkPaths(approved, prepared)
	touched, err := git(append([]string{"log", "--full-history", "--no-renames", "--format=%H%x00%B%x00", head + "..HEAD", "--"}, paths...)...)
	if err != nil {
		return false, "the history of this scope's paths could not be read: " + boundedCarryReason(err.Error())
	}
	for _, c := range splitCarryCommits(touched) {
		if !c.namesAnotherKnown(ref.Slug, known) {
			return false, "commit " + c.hash + " changed this scope's paths without another spec's trailer"
		}
	}
	// Every carry, with a run or not, holds the prepared files to HEAD's
	// blobs byte for byte: an edit Git does not report (assume-unchanged,
	// skip-worktree) leaves status clean and both logs empty, and would
	// otherwise carry an approval over content nobody reviewed (batch round
	// 32, Local6). HEAD is read through the same capture.
	current, err := git("rev-parse", "--verify", "HEAD^{commit}")
	if err != nil || !isGitRevision(strings.TrimSpace(string(current))) {
		return false, "HEAD could not be read to compare the checkout with it"
	}
	if mismatch := liveCheckoutDiffersFromHead(s.fsys(), s.Root, strings.TrimSpace(string(current)), prepared.Payload.Subject.Entries); mismatch != "" {
		return false, "the checkout differs from HEAD at " + boundedCarryReason(mismatch)
	}
	// The consumed inputs are held to the live regular-file check the
	// ordinary verification makes: a rule replaced by a link to identical
	// bytes keeps its digest and must not carry (batch round 37, approval
	// Inputs11).
	for _, input := range prepared.Payload.ConsumedInputs {
		switch input.Kind {
		case "governed-config", "review-profile", "rule":
			if err := verifyDispatchInput(s.Root, input.Path, input.Digest, false); err != nil {
				return false, "a consumed input is not the regular file reviewed: " + boundedCarryReason(err.Error())
			}
		}
	}
	return true, ""
}

// reviewedCheckoutOf is the batch-head checkout the run behind att reviewed,
// or "" when att names no run of bundle that checked one out.
func (s Store) reviewedCheckoutOf(bundle ReviewBundle, att *ReviewAttestation) string {
	if att == nil || att.Run == nil || att.Run.RunID == "" {
		return ""
	}
	runs, _, err := s.ReadReviewRuns(bundle.BundleID)
	if err != nil {
		return ""
	}
	for _, run := range runs {
		if run.RunID == att.Run.RunID {
			return reviewedCheckoutOfRun(run, bundle)
		}
	}
	return ""
}

// reviewedCheckoutOfRun is the checkout run verifiably reviewed for
// bundle: a batch head it checked out, or the bundle's own checkout commit
// an ordinary run sealed, which binds the anchor as well; without it a
// later administrative checkout head would leave the anchor unbound (batch
// round 34, Checkout8).
func reviewedCheckoutOfRun(run ReviewRun, bundle ReviewBundle) string {
	if run.BundleID != bundle.BundleID || !isGitRevision(run.SealedCommit) {
		return ""
	}
	if run.CheckoutBasis == CheckoutBasisBatchHead || run.SealedCommit == bundle.CheckoutCommit() {
		return run.SealedCommit
	}
	return ""
}

// approvalAnchorHoldsReviewedContent reports whether the tree at head holds
// every subject entry of the approved bundle as it was reviewed: each file
// with its sealed digest, each submodule at its sealed pin, each removed
// path (and a rename's old side) absent. An entry the tree cannot show that
// way, an archived fragment or an aliased skill included, declines the
// carry.
func approvalAnchorHoldsReviewedContent(git func(...string) ([]byte, error), approved ReviewBundle, head string) bool {
	entry := func(rel string) (mode, object string, ok bool) {
		out, err := git("--literal-pathspecs", "ls-tree", "-z", "--full-tree", head, "--", rel)
		if err != nil {
			return "", "", false
		}
		meta, _, found := strings.Cut(strings.TrimSuffix(string(out), "\x00"), "\t")
		fields := strings.Fields(meta)
		if !found || len(fields) < 3 {
			return "", "", true
		}
		return fields[0], fields[2], true
	}
	for _, e := range approved.Payload.Subject.Entries {
		for _, gone := range removedSides(e) {
			if mode, _, ok := entry(gone); !ok || mode != "" {
				return false
			}
		}
		if e.Action == "removed" || e.Digest == "" {
			continue
		}
		rel := reviewBundleEntryPath(e)
		mode, object, ok := entry(rel)
		if !ok || mode == "" {
			return false
		}
		if e.Class == "submodule" {
			if mode != "160000" || digestBytes([]byte(object)) != e.Digest {
				return false
			}
			continue
		}
		raw, err := git("cat-file", "blob", object)
		if err != nil || digestBytes(bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))) != e.Digest {
			return false
		}
	}
	return true
}

// approvalAnchorPrecedesRecord reports whether head is an ancestor of the
// oldest commit in HEAD's history that added the bundle's record.
func (s Store) approvalAnchorPrecedesRecord(git func(...string) ([]byte, error), bundleID, head string) bool {
	if !strings.HasPrefix(bundleID, "rvb-") || len(bundleID) != 20 || strings.ContainsAny(bundleID, "/\\.") {
		return false
	}
	// The record was added once, then moved: by the layout migration and
	// by the keyed migration. Its first addition is the oldest under any
	// spelling it has had, never the commit of a move (spec
	// pose-evidence-ledgers-keyed-by-scope R5).
	spellings := InstanceSpellings("review-bundles/" + bundleID + ".json")
	if keyed, ok, err := s.keyedBundleRel(bundleID); err != nil {
		return false
	} else if ok {
		spellings = append(spellings, path.Join(keyed.Rel, keyedBundleFile))
	}
	out, err := git(append([]string{"--literal-pathspecs", "log", "--full-history", "--diff-filter=A", "--format=%H", "HEAD", "--"}, spellings...)...)
	if err != nil {
		return false
	}
	added := strings.Fields(string(out))
	if len(added) == 0 {
		return false
	}
	_, err = git("merge-base", "--is-ancestor", head, added[len(added)-1])
	return err == nil
}

// carryableDecision is the attestation gate's approval: approved, or
// approved with reservations where the bundle's sealed gates allow it.
func carryableDecision(bundle ReviewBundle, att ReviewAttestation) bool {
	return att.Decision == "approved" || (att.Decision == "approved-with-reservations" && bundle.Payload.SealedGates().AllowApprovedWithReservations)
}

// carryWalkPaths is every subject path of both bundles, both sides of a
// rename included: the blob attribution leaves renames out (Carry2Renames),
// and a rename's source is where an untrailed recreation lands (batch round
// 30, C41 and C42).
func carryWalkPaths(approved, prepared ReviewBundle) []string {
	seen := map[string]bool{}
	paths := []string{}
	add := func(p string) {
		if p != "" && !seen[p] {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	for _, b := range []ReviewBundle{approved, prepared} {
		for _, a := range b.Payload.Subject.Attribution {
			add(a.Path)
		}
		for _, e := range b.Payload.Subject.Entries {
			add(e.Path)
			add(e.OldPath)
			add(e.NewPath)
		}
	}
	return paths
}

// approvalCarryHistoryTimeout and approvalCarryHistoryMaxBytes bound the
// history an approval carry-over reads.
const (
	approvalCarryHistoryTimeout  = 2 * time.Minute
	approvalCarryHistoryMaxBytes = 64 << 20
)

// carryCommit is a commit of a carry-over history read: its trailers.
type carryCommit struct {
	hash  string
	specs []string
}

func splitCarryCommits(out []byte) []carryCommit {
	commits := splitCarryCommitsFull(out)
	for i := range commits {
		if len(commits[i].hash) > 12 {
			commits[i].hash = commits[i].hash[:12]
		}
	}
	return commits
}

// splitCarryCommitsFull is splitCarryCommits with each full commit id, for
// a walk that goes on from the commit it finds.
func splitCarryCommitsFull(out []byte) []carryCommit {
	fields := strings.Split(string(out), "\x00")
	commits := []carryCommit{}
	for i := 0; i+1 < len(fields); i += 2 {
		if strings.TrimSpace(fields[i]) == "" {
			continue
		}
		c := carryCommit{hash: strings.TrimSpace(fields[i])}
		for _, line := range strings.Split(fields[i+1], "\n") {
			if slug, ok := strings.CutPrefix(strings.TrimSpace(line), "POSE-Spec:"); ok && strings.TrimSpace(slug) != "" {
				c.specs = append(c.specs, strings.TrimSpace(slug))
			}
		}
		commits = append(commits, c)
	}
	return commits
}

func (c carryCommit) names(slug string) bool {
	for _, s := range c.specs {
		if s == slug {
			return true
		}
	}
	return false
}

// namesAnotherKnown is a commit that names some other valid spec that
// exists, and not slug.
func (c carryCommit) namesAnotherKnown(slug string, known map[string]bool) bool {
	if c.names(slug) {
		return false
	}
	for _, other := range c.specs {
		if ValidateSlug(other) == nil && known[other] {
			return true
		}
	}
	return false
}

// namesAnother is a commit that names some spec and not slug.
func (c carryCommit) namesAnother(slug string) bool {
	return len(c.specs) > 0 && !c.names(slug)
}
