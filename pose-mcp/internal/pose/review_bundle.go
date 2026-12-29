package pose

// Review bundles provide the fixed review subject described by
// ADR 2026-08-13-sealed-review-bundles-and-attestations. A bundle hashes only
// governed semantic inputs. Its attestation is a separate immutable artifact,
// so recording approval and applying closeout cannot invalidate that approval.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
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
func (s BundlePreparation) PrepareReviewBundle(ref string) (ReviewBundle, error) {
	return prepareReviewBundle(s.inputs, ref, false)
}

// prepareReviewBundle with legacyMilestoneManifest reproduces bundles sealed
// before milestone scopes had their own federated manifest, when a milestone
// sealed the acceptance of its whole roadmap. It exists only so those sealed
// bundles keep their semantics; new bundles never use it.
func prepareReviewBundle(readInputs reviewInputsReader, ref string, legacyMilestoneManifest bool) (ReviewBundle, error) {
	in, err := readInputs(ref, legacyMilestoneManifest)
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

	scopeProjection, excluded, err := scopeEvidenceFor(s).reviewBundleScopeProjection(scope)
	if err != nil {
		return reviewInputs{}, err
	}
	bundle.Payload.Scope = scopeProjection
	bundle.ExcludedInputs = excluded

	graph, graphErr := DeliveryFor(s).GetDeliveryIntegrity("")
	if graphErr != nil {
		bundle.Blockers = append(bundle.Blockers, "delivery integrity is unavailable: run pose index")
	} else {
		var subjectExcluded []ReviewBundleInput
		bundle.Payload.Subject, subjectExcluded, bundle.Blockers, err = s.reviewBundleSubject(scope, bundle.Payload.Plan.Components, graph, bundle.Blockers)
		if err != nil {
			return reviewInputs{}, err
		}
		bundle.ExcludedInputs = append(bundle.ExcludedInputs, subjectExcluded...)
		bundle.Payload.Evidence = scopeEvidenceFor(s).reviewBundleEvidence(scope, graph, bundle.Payload.Subject, bundle.Payload.Plan)
		for i := range bundle.Payload.Evidence {
			bundle.Payload.Evidence[i].SubjectObservation = ReviewEvidenceObservationForSubject(bundle.Payload.Subject, bundle.Payload.Evidence[i])
		}
		// Without a change set no evidence can be attributed: that blocker already
		// names the cause, and a second one would send the operator to re-validate.
		if !reportsMissingChangeSet(bundle.Blockers) && scopeEvidenceFor(s).evidenceFallsShort(scope, bundle.Payload.Evidence) && reviewScopeRequiresValidationEvidence(scope, bundle.Payload.Plan, graph) {
			bundle.Blockers = append(bundle.Blockers, noValidationEvidenceBlocker)
		}
		bundle.Warnings = append(bundle.Warnings, staleEvidenceWarnings(bundle.Payload.Subject, bundle.Payload.Evidence)...)
		bundle.RangeObservations = reviewBundleRangeObservations(s.Root, s.fsys(), bundle.Payload.Subject.ChangeSets, graph)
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

	bundle.Payload.ConsumedInputs = reviewBundleConsumedInputs(s.Root, s.fsys(), plan)
	bundle.Payload.GoverningContracts = governingContractsAtSeal()
	readScope := closeoutMembersFor(s).reviewScopeSpecs
	if adopted, err := ReviewSettingsFor(s).CausalityCloseoutAdopted(); err == nil && adopted && reviewScopeCreatedBefore(readScope, scope, causalityCloseoutCutoff(ReviewSettingsFor(s).GetReviewPolicy)) {
		bundle.Warnings = append(bundle.Warnings, "causality closeout not stamped: every spec in "+scope.String()+" was created before causality_closeout_adopted_at "+causalityCloseoutCutoff(ReviewSettingsFor(s).GetReviewPolicy))
	} else if err == nil && adopted {
		// Stamped only on adoption, so no bundle is held to it retroactively.
		bundle.Payload.GoverningContracts = uniqueSorted(append(bundle.Payload.GoverningContracts, CausalityCloseoutContract))
		bundle.Payload.Plan.Band = plan.Band
		bundle.Payload.Basis = reviewScopeBasis(s.fsys(), readScope, scope)
	}
	if s.FederatedResolver != nil && (scope.Kind == "roadmap" || scope.Kind == "milestone") {
		var report FederatedRoadmapAcceptanceReport
		var err error
		if scope.Kind == "milestone" && !legacyMilestoneManifest {
			report, err = AcceptanceFor(s).FederatedMilestoneAcceptance(s.FederatedProjectID, scope.Roadmap, scope.Milestone, *s.FederatedResolver)
		} else if scope.Kind == "milestone" {
			report, err = AcceptanceFor(s).FederatedRoadmapAcceptance(s.FederatedProjectID, scope.Roadmap, *s.FederatedResolver)
		} else {
			report, err = AcceptanceFor(s).FederatedRoadmapAcceptance(s.FederatedProjectID, scope.Slug, *s.FederatedResolver)
		}
		if err != nil {
			return reviewInputs{}, err
		}
		bundle.Payload.FederatedManifest = &report.Manifest
	}
	if s.FederatedResolver != nil && scope.Kind == "spec" {
		report, applies, err := AcceptanceFor(s).FederatedSpecAcceptance(s.FederatedProjectID, scope.Slug, *s.FederatedResolver)
		if err != nil {
			return reviewInputs{}, err
		}
		if applies {
			bundle.Payload.FederatedManifest = &report.Manifest
		}
	}
	if policy, _, policyErr := loadReviewPolicy(s.Root, s.fsys()); policyErr == nil {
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

func (s scopeEvidence) reviewBundleScopeProjection(scope ScopeRef) (ReviewBundleScope, []ReviewBundleInput, error) {
	projection := ReviewBundleScope{Ref: scope.String(), Kind: scope.Kind, Slug: scope.Slug, Roadmap: scope.Roadmap, Milestone: scope.Milestone, Sections: []ReviewBundleInput{}}
	excluded := []ReviewBundleInput{}
	switch scope.Kind {
	case "spec":
		sp, err := s.spec(scope.Slug)
		if err != nil {
			return projection, nil, err
		}
		projection.DependsOn = append([]string{}, sp.DependsOn...)
		if err := s.validateRemediationLineage(*sp); err != nil {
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
		lifecyclePath, err := filepath.Rel(s.root, sp.Path)
		if err != nil {
			return projection, nil, err
		}
		excluded = append(excluded, ReviewBundleInput{Kind: "lifecycle", Path: filepath.ToSlash(lifecyclePath), Reason: "status and completed_at do not define the reviewed semantic subject"})
	case "milestone":
		rm, err := s.roadmap(scope.Roadmap)
		if err != nil {
			return projection, nil, err
		}
		content := normalizeBundleText(roadmapMilestoneSection(rm.Body, scope.Milestone))
		if content == "" {
			return projection, nil, fmt.Errorf("pose: milestone %s/%s not found", scope.Roadmap, scope.Milestone)
		}
		projection.Sections = append(projection.Sections, ReviewBundleInput{Kind: "milestone", Path: scope.Milestone, Digest: digestText(content), Reason: "governed milestone exit and cut criteria"})
	case "roadmap":
		rm, err := s.roadmap(scope.Slug)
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
	allowedSpecs, err := closeoutMembersFor(s).reviewBundleScopeSpecs(scope)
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
	matrix, matrixErr := reviewMaterialFor(s).reviewMatrixLocation(sets)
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
	if len(sets) == 0 && scopeLifecycleFor(s).milestoneOnlyExternal(scope) {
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
	newestHead := newestResolvedHead(s.Root, s.fsys(), sets)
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
				status = reviewReaderFor(s).reviewTreeSnapshot()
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
				} else if digest, err := reviewMaterialFor(s).reviewBundleFileDigest(path, set, graph, observers[path]); err != nil {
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
	var checkout *checkoutObservation
	if v := s.reviewView; v != nil && v.checkout != nil && v.boundTo(s) {
		checkout = v.checkout
	}
	subject.CheckoutHead = checkoutHeadInView(s.Root, subject.Head, scope, components, checkout)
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
func reviewBundleRangeObservations(projectRoot string, sourceFS Files, ids []string, graph DeliveryIntegrityGraph) []ReviewBundleRangeObservation {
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
			count, err := gitRevListCountIn(sourceFS, projectRoot, "review", set.ResolvedBase, set.ResolvedHead)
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
				observation.UnattributedSpecs, observation.UntrailedCommits = rangeUnattributedOwners(sourceFS, projectRoot, set)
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
	out, err := engineEffects().Output(gitCommand("-C", root, "rev-list", "--count", ChangeSetRange(base, head), "--"))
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

func (s closeoutMembers) reviewBundleScopeSpecs(scope ScopeRef) (map[string]bool, error) {
	result := map[string]bool{}
	switch scope.Kind {
	case "spec":
		result[scope.Slug] = true
	case "milestone":
		rm, err := s.roadmap(scope.Roadmap)
		if err != nil {
			return nil, err
		}
		for _, milestone := range rm.Milestones {
			if milestone.ID == scope.Milestone {
				for _, raw := range milestone.Specs {
					// The member as closeout counts it: a transferred one at its
					// canonical destination (review round 8, N29).
					if slug, external, unresolved := s.target(raw); unresolved == "" && !external {
						result[slug] = true
					}
				}
				return result, nil
			}
		}
		return nil, fmt.Errorf("pose: milestone %s/%s not found", scope.Roadmap, scope.Milestone)
	case "roadmap":
		rm, err := s.roadmap(scope.Slug)
		if err != nil {
			return nil, err
		}
		for _, milestone := range rm.Milestones {
			for _, raw := range milestone.Specs {
				if slug, external, unresolved := s.target(raw); unresolved == "" && !external {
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
func (s reviewMaterial) reviewBundleFileDigest(rel string, set ChangeSet, graph DeliveryIntegrityGraph, owners []string) (string, error) {
	if reviewBundleClaudeSkillAlias(rel) {
		return reviewBundleClaudeSkillDigest(s.root, s.files, rel)
	}
	if err := ValidateArtifactPathIn(s.files, s.root, rel, false); err != nil {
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
	target := ResolveInstanceRef(s.root, filepath.ToSlash(clean))
	// A pending changelog fragment is archived by a release, and only the
	// release archival ledger proves the archive is its owner's and is
	// committed: the journal's record of the same move never stands in for
	// it (batch round 14 of pose-instance-relocation-journal,
	// release-witness-skipped).
	pendingFragment := strings.HasPrefix(LayoutV1Path(filepath.ToSlash(clean)), pendingFragmentDir)
	pendingPath := filepath.ToSlash(clean)
	if !pendingFragment {
		moved, rerr := s.resolve(filepath.ToSlash(clean))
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
	raw, err := s.files.ReadFile(filepath.Join(s.root, filepath.FromSlash(target)))
	if os.IsNotExist(err) && pendingFragment {
		// Archival changes the physical location, not the attributed subject
		// path. The existing ledger supplies the owning spec and frozen bytes;
		// both witnesses must also belong to the selected committed head.
		ledger := newArchivalLedger(LoadArchivedFragmentsIn(s.files, s.root), func(path string) bool {
			return reviewBundleCommittedArchive(s.root, s.files, path)
		})
		pending := pendingPath
		var notes []string
		resolved := false
		for _, owner := range reviewBundleFragmentOwners(s.root, s.files, set, graph, pending) {
			if witness, note, ok := ledger.resolve(owner, pending, ""); ok {
				raw, err = s.files.ReadFile(filepath.Join(s.root, filepath.FromSlash(ResolveInstanceRef(s.root, witness.Archived))))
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
			if why := removalWitnessStale(s.root, s.files, filepath.ToSlash(clean), graph, owners); why != "" {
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
func removalWitnessStale(projectRoot string, sourceFS Files, path string, graph DeliveryIntegrityGraph, owners []string) string {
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
			if why := removalCommitStale(projectRoot, sourceFS, path, commit); why != "" {
				return why
			}
		}
	}
	return ""
}

func removalCommitStale(projectRoot string, sourceFS Files, path, commit string) string {
	files := sourceFS
	producer := governanceProducerFromFiles(files, "review")
	_, err := captureGovernanceGit(files, projectRoot, producer, "merge-base", "--is-ancestor", commit, "HEAD")
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return "its deleting commit " + commit + " is not on HEAD"
	}
	if err != nil {
		return "its deleting commit " + commit + " cannot be read: " + err.Error()
	}
	out, err := captureGovernanceGit(files, projectRoot, producer, "--literal-pathspecs", "rev-list", "--full-history", commit+"..HEAD", "--", path)
	if err != nil {
		return "the history after its deleting commit " + commit + " cannot be read: " + err.Error()
	}
	for _, later := range strings.Fields(string(out)) {
		touched, why := touchesAfterDeletion(projectRoot, files, producer, path, commit, later)
		if why != "" {
			return why
		}
		if touched {
			return "commit " + later + " touches it after its deleting commit " + commit
		}
	}
	// An empty answer proves nothing about history a shallow clone lacks.
	shallow, err := captureGovernanceGit(files, projectRoot, producer, "rev-parse", "--is-shallow-repository")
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
func touchesAfterDeletion(projectRoot string, files Files, producer, path, commit, later string) (bool, string) {
	parents, err := captureGovernanceGit(files, projectRoot, producer, "rev-parse", later+"^@")
	if err != nil {
		return false, "the history after its deleting commit " + commit + " cannot be read: " + err.Error()
	}
	entry := func(rev string) (string, error) {
		out, err := captureGovernanceGit(files, projectRoot, producer, "--literal-pathspecs", "ls-tree", "-z", rev, "--", path)
		return string(out), err
	}
	here, err := entry(later)
	if err != nil {
		return false, "the history after its deleting commit " + commit + " cannot be read: " + err.Error()
	}
	for _, parent := range strings.Fields(string(parents)) {
		if parent != commit {
			_, err := captureGovernanceGit(files, projectRoot, producer, "merge-base", "--is-ancestor", commit, parent)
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

func reviewBundleFragmentOwners(projectRoot string, sourceFS Files, set ChangeSet, graph DeliveryIntegrityGraph, pending string) []string {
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
			if commits[commit] && reviewBundleCommitChangedPath(projectRoot, sourceFS, commit, pending) {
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

func reviewBundleCommitChangedPath(projectRoot string, sourceFS Files, commit, path string) bool {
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
	paths, ok := commitChangedPathsGovernedIn(sourceFS, projectRoot, "review", commit)
	return ok && paths[path]
}

func reviewBundleCommittedArchive(projectRoot string, sourceFS Files, rel string) bool {
	files := sourceFS
	producer := governanceProducerFromFiles(files, "review")
	path := filepath.Join(projectRoot, filepath.FromSlash(rel))
	resolved, err := files.EvalSymlinks(path)
	if err != nil {
		return false
	}
	inside, err := filepath.Rel(projectRoot, resolved)
	if err != nil || inside == ".." || strings.HasPrefix(inside, ".."+string(os.PathSeparator)) {
		return false
	}
	if dirty, _ := reviewBundleWorkingTreeChangeIn(files, projectRoot, rel); dirty {
		return false
	}
	// HEAD keeps the archive where the instance's layout does (spec
	// pose-instance-path-resolver).
	committed, err := captureGovernanceGit(files, projectRoot, producer, "show", "HEAD:"+ResolveInstanceRef(projectRoot, rel))
	if err != nil {
		if hasGitMetadataIn(files, projectRoot) {
			markGovernanceReadUnknownForProject(files, projectRoot, "", producer, "archived review input could not be checked against HEAD")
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

func (s scopeEvidence) reviewBundleEvidence(scope ScopeRef, graph DeliveryIntegrityGraph, subject ReviewBundleSubject, plan ReviewBundlePlan) []ReviewBundleEvidence {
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
		if spec, err := s.spec(scope.Slug); err == nil {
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
		graph.ChangeSets = withCurrentMaterial(s.root, graph.ChangeSets)
		sets = withCurrentMaterial(s.root, sets)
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
		if design, err := AssessDesignDeltaIn(s.files, s.root, subject, scope.String(), DesignDeltaOptions{}); err == nil && len(design.InputDigest) > len("sha256:")+16 {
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
func (s scopeEvidence) evidenceFallsShort(scope ScopeRef, evidence []ReviewBundleEvidence) bool {
	if scope.Kind == "spec" {
		if sp, err := s.spec(scope.Slug); err == nil && sp.Status == "done" {
			return len(evidence) == 0
		}
	}
	return !holdsValidationResult(evidence)
}

func reviewScopeRequiresValidationEvidence(scope ScopeRef, plan ReviewBundlePlan, graph DeliveryIntegrityGraph) bool {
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
func (s scopeLifecycle) milestoneOnlyExternal(scope ScopeRef) bool {
	if scope.Kind != "milestone" || s.resolver == nil {
		return false
	}
	rm, err := s.roadmap(scope.Roadmap)
	if err != nil {
		return false
	}
	for _, milestone := range rm.Milestones {
		if milestone.ID != scope.Milestone {
			continue
		}
		for _, raw := range milestone.Specs {
			if _, external, unresolved := s.target(raw); unresolved != "" || !external {
				return false
			}
		}
		return len(milestone.Specs) > 0
	}
	return false
}

func (s closeoutMembers) reviewBundleChildRefs(scope ScopeRef) ([]string, error) {
	refs := []string{}
	if scope.Kind == "milestone" {
		rm, err := s.roadmap(scope.Roadmap)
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
					slug, external, unresolved := s.target(raw)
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
		rm, err := s.roadmap(scope.Slug)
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
	refs, err := closeoutMembersFor(s).reviewBundleChildRefs(scope)
	if err != nil {
		return nil, nil, err
	}
	s = s.reviewOperation()
	parentDone, _ := scopeLifecycleFor(s).scopeLifecycleDone(scope)
	children, blockers := []ReviewBundleChild{}, []string{}
	for _, ref := range refs {
		if verification, err := verificationFor(s).verifyReviewBundle(ref); err == nil && verification.inherited {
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
		sealed, err := Bundles(s).CurrentReviewBundle(ref)
		if err != nil {
			return nil, nil, err
		}
		if sealed == nil {
			retained, why := verificationFor(s).retainedChildReviewBundle(ref)
			if retained == nil {
				blockers = append(blockers, "child "+ref+" has no sealed review bundle"+why)
				continue
			}
			sealed = retained
		} else if why := verificationFor(s).childReviewStanding(ref, parentDone); why != "" {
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
func (s bundleVerification) retainedChildReviewBundle(ref string) (*ReviewBundle, string) {
	verification, err := s.verifyReviewBundle(ref)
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
func (s bundleVerification) childReviewStanding(ref string, parentDone bool) string {
	verification, err := s.verifyReviewBundle(ref)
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
func (s reviewStanding) reviewChildBlockers(children []ReviewBundleChild) []string {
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

func reviewBundleConsumedInputs(projectRoot string, sourceFS Files, plan ReviewPlan) []ReviewBundleInput {
	planDigest, _ := reviewBundlePlanDigest(plan)
	inputs := []ReviewBundleInput{
		{Kind: "review-plan", Path: plan.BaseProfile, Digest: planDigest, Reason: "effective component-aware plan contract"},
		{Kind: "tool-catalog", Path: "native-review-tools@1", Digest: planDigest, Reason: "closed resolved native tool contract"},
		{Kind: "schema", Path: "review-bundle@1", Digest: digestText("review-bundle-schema-v1\nreview-attestation-schema-v1\nreview-attestation-envelope-schema-v1"), Reason: "canonical bundle and attestation schema identity"},
	}
	for _, rel := range []string{InstanceRel(projectRoot, "policy/review.json"), InstanceRel(projectRoot, "indexes/validation-matrix.json")} {
		if raw, err := sourceFS.ReadFile(filepath.Join(projectRoot, filepath.FromSlash(rel))); err == nil {
			inputs = append(inputs, ReviewBundleInput{Kind: "governed-config", Path: rel, Digest: digestBytes(raw), Reason: "consumed review policy or validation contract"})
		}
	}
	for _, profile := range plan.SelectedProfiles {
		raw, err := sourceFS.ReadFile(filepath.Join(projectRoot, filepath.FromSlash(profile.Source)))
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
		rel := InstanceRel(projectRoot, "rules/") + rule + ".md"
		if raw, err := sourceFS.ReadFile(filepath.Join(projectRoot, filepath.FromSlash(rel))); err == nil {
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

func reviewBundlesDir(projectRoot string) string { return InstancePath(projectRoot, "review-bundles") }
func reviewAttestationsDir(projectRoot string) string {
	return InstancePath(projectRoot, "review-attestations")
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

type reviewInputsReader func(ref string, legacyMilestoneManifest bool) (reviewInputs, error)

type scopeEvidence struct {
	root                       string
	files                      Files
	roadmap                    func(string) (*Roadmap, error)
	validateRemediationLineage func(Spec) error

	questions func(ReviewBundleScope) ([]AdjudicationQuestion, error)
	spec      func(string) (*Spec, error)
}

func scopeEvidenceFor(s Store) scopeEvidence {
	return scopeEvidence{
		root: s.Root, files: s.fsys(), roadmap: Roadmaps(s).Get, validateRemediationLineage: s.ValidateRemediationLineage,
		spec: Specs(s).Get, questions: Verdicts(s).AdjudicationQuestions}
}
