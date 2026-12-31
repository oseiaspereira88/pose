package pose

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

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
func (s AttestationWriter) AutoAttestReviewBundle(bundleID, reviewer string, apply bool, now time.Time) (ReviewAttestation, error) {
	return autoAttestReviewBundle(s, bundleID, reviewer, apply, now)
}

type attestationWriter interface {
	PrepareReviewAttestation(bundleID, reviewer string, now time.Time) (ReviewAttestationPreparation, error)
	RecordReviewAttestation(att ReviewAttestation, now time.Time) (ReviewAttestation, error)
}

func autoAttestReviewBundle(s attestationWriter, bundleID, reviewer string, apply bool, now time.Time) (ReviewAttestation, error) {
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
func (s AttestationWriter) PrepareReviewAttestation(bundleID, reviewer string, now time.Time) (ReviewAttestationPreparation, error) {
	att, pending, err := s.preparation.prepareReviewAttestation(bundleID, reviewer, now)
	if err != nil {
		return ReviewAttestationPreparation{}, err
	}
	return ReviewAttestationPreparation{Attestation: att, Pending: pending, Complete: len(pending) == 0}, nil
}

func (s reviewPreparation) prepareReviewAttestation(bundleID, reviewer string, now time.Time) (ReviewAttestation, []ReviewAttestationPendency, error) {
	bundle, err := s.loadBundle(bundleID)
	if err != nil {
		return ReviewAttestation{}, nil, err
	}
	if reviewer == "" {
		reviewer = "agent:auto-attest"
	}
	scope, _ := ParseScopeRef(bundle.Payload.Scope.Ref)
	graph, _ := s.integrity("")
	requiresEvidence := reviewScopeRequiresValidationEvidence(scope, bundle.Payload.Plan, graph)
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
func (s AttestationWriter) RecordReviewAttestation(att ReviewAttestation, now time.Time) (ReviewAttestation, error) {
	var result ReviewAttestation
	err := s.guard("review.attestation.record", att, func(guarded AttestationWriter) error {
		var err error
		result, err = guarded.recordReviewAttestation(att, now, false)
		return err
	})
	return result, err
}

func (s AttestationWriter) recordReviewAttestation(att ReviewAttestation, now time.Time, signed bool) (ReviewAttestation, error) {
	bundle, err := s.evidence.LoadReviewBundle(att.BundleID)
	if err != nil {
		return ReviewAttestation{}, err
	}
	policy, _, err := loadReviewPolicy(s.evidence.root, s.evidence.files)
	if err != nil {
		return ReviewAttestation{}, err
	}
	if policy.RequireSignedAttestations && !signed {
		return ReviewAttestation{}, fmt.Errorf("pose: review policy requires a trusted signed attestation envelope")
	}
	att, err = completeReviewAttestation(bundle, withRunReviewerLevel(s.verifyProof, att), now)
	if err != nil {
		return ReviewAttestation{}, err
	}
	// The approval preflight runs here, in the one writer every channel shares,
	// before anything is written: an approval the verifier would reject is
	// refused, not recorded and rejected later (spec
	// pose-review-approval-domain-preflight).
	if blockers := s.preparation.reviewApprovalAdmissionBlockers(bundle, att, now); len(blockers) > 0 {
		return ReviewAttestation{}, &ReviewApprovalRefusal{BundleID: bundle.BundleID, Blockers: blockers}
	}
	// The attestation is kept where its bundle is (spec
	// pose-evidence-ledgers-keyed-by-scope R1).
	attDirRel := legacyInstancePath("review-attestations")
	if keyed, ok, err := s.evidence.keyedBundleRel(bundle.BundleID); err != nil {
		return ReviewAttestation{}, err
	} else if ok {
		attDirRel = path.Join(keyed.Rel, keyedAttestationsSubdir)
	}
	att.Path = path.Join(attDirRel, att.AttestationID+".json")
	dir, err := ensureReviewArtifactDirIn(s.evidence.files, s.evidence.root, attDirRel, true)
	if err != nil {
		return ReviewAttestation{}, err
	}
	path := filepath.Join(dir, att.AttestationID+".json")
	if existing, loadErr := s.evidence.LoadReviewAttestation(att.AttestationID); loadErr == nil {
		existingRaw, _ := json.Marshal(existing)
		candidateRaw, _ := json.Marshal(att)
		if bytes.Equal(existingRaw, candidateRaw) {
			return existing, confirmReviewArtifact(s.evidence.files, s.evidence.root, existing.Path)
		}
		return ReviewAttestation{}, fmt.Errorf("pose: review attestation identity collision for %s", att.AttestationID)
	}
	raw, err := json.MarshalIndent(att, "", "  ")
	if err != nil {
		return ReviewAttestation{}, err
	}
	var inputs proofInputs
	// An unsigned negative audit can explicitly report an unproved run.
	// It cannot grant approval or recover a signed conclusion.
	negative := att.Decision == "changes-requested" || att.Decision == "rejected"
	if att.Run != nil && (signed || !negative || att.Run.ReviewerLevel != "unproved") {
		run, err := s.loadRun(att.Run.RunID)
		if err != nil {
			return ReviewAttestation{}, err
		}
		if err := inputs.pinRun(s.evidence, run, att.Run.ProofID); err != nil {
			return ReviewAttestation{}, err
		}
	}
	sealed := filepath.Join(s.evidence.root, filepath.FromSlash(bundle.Path))
	proof, err := readBoundedRegularIn(s.evidence.files, sealed, maxReviewBundleBytes)
	if err != nil {
		return ReviewAttestation{}, err
	}
	if err := inputs.pin(s.evidence.files, sealed, proof); err != nil {
		return ReviewAttestation{}, err
	}
	current, err := s.evidence.LoadReviewBundle(bundle.BundleID)
	if err != nil || current.BundleDigest != bundle.BundleDigest {
		return ReviewAttestation{}, ErrInstanceFileChanged
	}
	if err := writeImmutableJSONIn(s.evidence.files, path, append(raw, '\n'), inputs...); err != nil {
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
	emitActivity(s.recordActivity, settingapi.ActivityReviewDecided, activitySpecOf(bundle.Payload.Scope.Ref), payload, att.AttestationID)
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
func (s AttestationWriter) SignableReviewAttestation(att ReviewAttestation, now time.Time) (ReviewAttestation, []byte, error) {
	bundle, err := s.evidence.LoadReviewBundle(att.BundleID)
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
	att = withRunReviewerLevel(s.verifyProof, att)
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
func (s AttestationWriter) RecordReviewAttestationEnvelope(envelope ReviewAttestationEnvelope, apply bool) (ReviewAttestation, error) {
	if !apply {
		return s.VerifyReviewAttestationEnvelope(envelope)
	}
	var result ReviewAttestation
	err := s.guard("review.attestation.envelope", envelope.Attestation, func(guarded AttestationWriter) error {
		attestation, err := guarded.VerifyReviewAttestationEnvelope(envelope)
		if err != nil {
			return err
		}
		result, err = guarded.recordReviewAttestation(attestation, reviewClock(guarded.reviewTime), true)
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
func (s reviewPreparation) reviewApprovalAdmissionBlockers(bundle ReviewBundle, att ReviewAttestation, now time.Time) []string {
	if !reviewDecisionApproves(att.Decision) {
		// Whatever the decision, no attestation names a limit the bundle
		// did not seal (spec pose-review-declared-limits-residuals R6).
		return unsealedLimitBlockers(bundle, att)
	}
	blockers := validateBundleAttestation(s.validatorAt(now), bundle, att)
	blockers = append(blockers, reviewNewOperationTimeBlockers(att, now)...)
	current, err := s.currentReviewBundle(bundle.Payload.Scope.Ref)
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
func (s AttestationWriter) PreflightReviewAttestation(att ReviewAttestation, now time.Time) []string {
	if !reviewDecisionApproves(att.Decision) {
		// A preview and the write agree for any decision: a within-limit
		// finding of an unsealed limit is refused by both (spec
		// pose-review-declared-limits-residuals, review round 1, N3).
		bundle, err := s.evidence.LoadReviewBundle(att.BundleID)
		if err != nil {
			return nil
		}
		return unsealedLimitBlockers(bundle, att)
	}
	bundle, err := s.evidence.LoadReviewBundle(att.BundleID)
	if err != nil {
		return []string{strings.TrimPrefix(err.Error(), "pose: ")}
	}
	att.Path = ""
	completed, err := completeReviewAttestation(bundle, withRunReviewerLevel(s.verifyProof, att), now)
	if err != nil {
		return []string{strings.TrimPrefix(err.Error(), "pose: ")}
	}
	return s.preparation.reviewApprovalAdmissionBlockers(bundle, completed, now)
}

// VerifyReviewAttestationEnvelope verifies an optional provider-neutral
// Ed25519 envelope. Trust is pinned as <issuer>#sha256:<public-key-digest> in
// review policy; a self-declared issuer or public key is never trusted alone.
func (s AttestationWriter) VerifyReviewAttestationEnvelope(envelope ReviewAttestationEnvelope) (ReviewAttestation, error) {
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
	policy, _, err := loadReviewPolicy(s.evidence.root, s.evidence.files)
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
	bundle, err := s.evidence.LoadReviewBundle(attestation.BundleID)
	if err != nil {
		return ReviewAttestation{}, err
	}
	if attestation.BundleDigest != bundle.BundleDigest {
		return ReviewAttestation{}, fmt.Errorf("pose: signed attestation does not bind the exact bundle")
	}
	attestation.Envelope = &ReviewAttestationSignature{Issuer: envelope.Issuer, Subject: envelope.Subject, Algorithm: envelope.Algorithm, PublicKey: envelope.PublicKey, Signature: envelope.Signature}
	return attestation, nil
}

func (s AttestationWriter) ImportReviewAttestationEnvelope(rel string, apply bool) (ReviewAttestation, error) {
	readEnvelope := func(store AttestationWriter) (ReviewAttestationEnvelope, error) {
		if err := ValidateArtifactPathIn(store.evidence.files, store.evidence.root, rel, false); err != nil {
			return ReviewAttestationEnvelope{}, fmt.Errorf("pose: invalid attestation envelope path: %w", err)
		}
		clean, _ := validateArtifactPathSyntax(rel)
		var envelope ReviewAttestationEnvelope
		if err := strictJSONFileIn(store.evidence.files, filepath.Join(store.evidence.root, clean), &envelope); err != nil {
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
	lockedProjects, err := s.projects(preflight.Attestation)
	if err != nil {
		return ReviewAttestation{}, err
	}
	var result ReviewAttestation
	err = s.guardImport("review.attestation.import", governanceProjectIDs(lockedProjects), func(guarded AttestationWriter) error {
		freshEnvelope, err := readEnvelope(guarded)
		if err != nil {
			return err
		}
		observedProjects, err := guarded.projects(freshEnvelope.Attestation)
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
		result, err = guarded.recordReviewAttestation(attestation, reviewClock(guarded.reviewTime), true)
		return err
	})
	return result, err
}

func (s EvidenceLedger) LoadReviewAttestation(id string) (ReviewAttestation, error) {
	if !strings.HasPrefix(id, "rva-") || len(id) != 20 {
		return ReviewAttestation{}, fmt.Errorf("pose: invalid review attestation id %q", id)
	}
	dir, err := ensureReviewArtifactDirIn(s.files, s.root, legacyInstancePath("review-attestations"), false)
	if err == nil {
		if _, statErr := s.files.Lstat(filepath.Join(dir, id+".json")); !os.IsNotExist(statErr) {
			return s.loadReviewAttestationFile(id, filepath.Join(dir, id+".json"), legacyInstancePath("review-attestations", id+".json"))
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
func (s EvidenceLedger) findKeyedAttestation(id string) (*keyedRecordPlace, error) {
	index, err := s.keyedAttestations()
	if err != nil {
		return nil, err
	}
	rel, ok := index[id]
	if !ok {
		return nil, nil
	}
	return &keyedRecordPlace{file: filepath.Join(s.root, filepath.FromSlash(rel)), rel: rel}, nil
}

// keyedAttestations maps each keyed attestation's id to its path; an id kept
// by two bundles maps to the first path in order, as a reader by bundle
// reports the other.
func (s EvidenceLedger) keyedAttestations() (map[string]string, error) {
	index, _, err := keyedMemo(s, "keyed-evidence-attestations\x00"+filepath.Clean(s.root), func() (map[string]string, error) {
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
		budget := s.budget
		for _, rel := range rels {
			dir := path.Join(rel, keyedAttestationsSubdir)
			entries, err := s.files.ReadDir(filepath.Join(s.root, filepath.FromSlash(dir)))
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
func (s EvidenceLedger) loadReviewAttestationFile(id, file, rel string) (ReviewAttestation, error) {
	var att ReviewAttestation
	path := file
	if err := strictJSONFileIn(s.files, path, &att); err != nil {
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

func (s ReviewArchive) ListReviewAttestations(bundleID string) ([]ReviewAttestation, error) {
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
func (s ReviewArchive) ReadReviewAttestations(bundleID string) (ReviewAttestationsRead, error) {
	if _, err := s.prepare(); err != nil {
		return ReviewAttestationsRead{}, err
	}
	read, _, err := memoizedLedgerRead(s.evidence.files, "review-attestations\x00"+filepath.Clean(s.evidence.root)+"\x00"+bundleID, func() (ReviewAttestationsRead, error) {
		return s.readReviewAttestations(bundleID)
	})
	if err != nil {
		return ReviewAttestationsRead{}, err
	}
	return deepCopyValue(read), nil
}

// readReviewAttestations reads the store's review attestations, those of
// bundleID when it is set, with the coverage of what could not be read.
func (s ReviewArchive) readReviewAttestations(bundleID string) (ReviewAttestationsRead, error) {
	coverage := SourceCoverage{Losses: []SourceLoss{}}
	result := []ReviewAttestation{}
	if err := s.readLegacyReviewAttestations(bundleID, &result, &coverage); err != nil {
		return ReviewAttestationsRead{}, err
	}
	if err := s.evidence.readKeyedReviewAttestations(bundleID, &result, &coverage); err != nil {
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
func (s EvidenceLedger) readKeyedReviewAttestations(bundleID string, result *[]ReviewAttestation, coverage *SourceCoverage) error {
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
		dir, err := ensureReviewArtifactDirIn(s.files, s.root, rel, false)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		entries, err := s.files.ReadDir(dir)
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
func (s ReviewArchive) readLegacyReviewAttestations(bundleID string, result *[]ReviewAttestation, coverage *SourceCoverage) error {
	dir, err := ensureReviewArtifactDirIn(s.evidence.files, s.evidence.root, legacyInstancePath("review-attestations"), false)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if bundleID != "" {
		index, err := s.evidence.selectLegacyAttestations(dir)
		if err != nil {
			return err
		}
		for _, loss := range index.losses {
			coverage.Add(loss)
		}
		for _, id := range index.ids[bundleID] {
			att, err := s.evidence.LoadReviewAttestation(id)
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
	entries, err := s.evidence.files.ReadDir(dir)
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
		rel := legacyInstancePath("review-attestations", entry.Name())
		att, loadErr := s.evidence.LoadReviewAttestation(id)
		if loadErr != nil {
			loss := SourceLoss{Producer: "review-attestations", Artifact: rel, Kind: LossParseError, Detail: loadErr.Error()}
			if raw, readErr := s.evidence.files.ReadFile(filepath.Join(dir, entry.Name())); readErr == nil {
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
func withRunReviewerLevel(verifyProof func(string, string) (ReviewRunAssurance, error), att ReviewAttestation) ReviewAttestation {
	if att.Run == nil || att.Run.ReviewerLevel != "" || att.SchemaVersion == ReviewBundleSchemaVersion {
		return att
	}
	run := *att.Run
	run.ReviewerLevel = "unproved"
	if assurance, err := verifyProof(att.Run.RunID, att.Run.ProofID); err == nil && att.Run.ProofID != "" {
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

type reviewPreparation struct {
	loadAttestation     func(string) (ReviewAttestation, error)
	loadBundle          func(string) (ReviewBundle, error)
	integrity           deliveryIntegrityReader
	validatorAt         func(time.Time) attestationValidator
	currentReviewBundle func(scope string) (*ReviewBundle, error)
}

func reviewPreparationFor(s ProjectRead) reviewPreparation {
	return reviewPreparationInWalk(s, proofWalk{})
}

func reviewPreparationInWalk(s ProjectRead, walk proofWalk) reviewPreparation {
	return reviewPreparation{
		loadAttestation: Evidence(s).LoadReviewAttestation,
		loadBundle:      Evidence(s).LoadReviewBundle,
		integrity:       DeliveryFor(s).GetDeliveryIntegrity,
		validatorAt: func(at time.Time) attestationValidator {
			return attestationChecksInWalk(atReviewTime(s, at), proofWalk{diagnostic: walk.diagnostic}).validateBundleAttestationWith
		},
		currentReviewBundle: bundlesInWalk(s, walk).CurrentReviewBundle,
	}
}
