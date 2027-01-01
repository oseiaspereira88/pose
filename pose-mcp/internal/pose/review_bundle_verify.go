package pose

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	jsoncheck "github.com/harne8/pose-mcp/internal/core/jsoncheck"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

func (s BundleVerifier) VerifyReviewBundle(scope string) (ReviewBundleVerification, error) {
	return s.begin(nil).verify(scope)
}

func (s verificationReport) verify(scope string) (ReviewBundleVerification, error) {
	// One allowance for the whole operation (batch round 20, ledger-read-budget N1/N2).
	verification, err := s.check(scope)
	if err == nil && verification.Bundle != nil {
		assurance := s.assurance(*verification.Bundle, verification.Attestation)
		verification.Assurance = &assurance
	}
	if err == nil {
		verification.DelegatedRuns, verification.DelegatedHistoryLosses = s.attempts.reviewRunSummaries(scope)
	}
	if err == nil && verification.Bundle != nil {
		if round, rerr := s.round(*verification.Bundle); rerr != nil {
			verification.DelegatedHistoryLosses = append(verification.DelegatedHistoryLosses, "the round cannot be derived: "+rerr.Error())
		} else {
			verification.Round = round.Number
			policy, _, _, _ := (DelegationSettings{Root: s.root}).LoadDelegationPolicy()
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
func (s bundleVerification) verifyReviewBundle(scope string) (ReviewBundleVerification, error) {
	op := s.begin()
	state := op.state
	key := fmt.Sprintf("%s\x00%t\x00%s", s.root, s.federated, scope)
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
	verification, err := op.verify(scope)
	state.children[key] = childVerificationResult{verification, err}
	return verification, err
}

// proportionalReviewVerification is the verification of a scope, and of a milestone that
// owes no review of its own: one made of a single closed, approved spec, or one a roadmap
// declares. Every reader of an approval comes through here, so they give one answer (ADR
// a-milestone-of-one-member-is-that-member). A negative review recorded on it stands.
func (s receiptReader) proportionalReviewVerification(scope string) (ReviewBundleVerification, error) {
	verification, err := s.verify(scope)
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
	if adopted, err := closeoutReviewPolicyAdopted(s.root, s.files); err != nil || !adopted || s.closeoutScopeHistorical(ref) || milestoneClosedBeforeAdoption(s.approvedBeforeAdoption, ref) || s.receiptStandsFor(scope) {
		return verification, nil
	}
	verification.State = "ready-to-close"
	verification.NextAction = "apply the guarded lifecycle transition for " + scope + " (`pose close " + scope + "` publishes its closeout receipt)"
	return verification, nil
}

func (s proportionalVerification) proportionalReviewVerificationOf(scope string) (ReviewBundleVerification, error) {
	own, err := s.compute(scope)
	if err != nil || own.Approved {
		return own, err
	}
	ref, parseErr := ParseScopeRef(scope)
	if parseErr != nil || (ref.Kind != "milestone" && ref.Kind != "roadmap") {
		return own, nil
	}
	policy, err := s.settings.GetReviewPolicy()
	if err != nil {
		return own, nil
	}
	if milestoneReviewRefused(s.archive, s.records, scope) {
		return own, nil
	}
	// An adopted closeout review policy is the only rule for an open scope:
	// legacy inheritance and declared exemptions cannot weaken `always`, and
	// the policy's own exemption reads the same gate as reviewCheck. A roadmap
	// closed before adoption keeps the legacy reading below.
	adopted := policy.CloseoutReviewAdopted() && !s.policy.closeoutScopeHistorical(ref)
	if adopted {
		decision, exempt, gateErr := s.policy.closeoutReviewGate(scope, policy)
		if gateErr != nil || decision == nil || !exempt || !decision.Known {
			return own, nil
		}
		if s.resolver != nil {
			var acceptance FederatedRoadmapAcceptanceReport
			var err error
			if ref.Kind == "milestone" {
				acceptance, err = s.milestone(s.project, ref.Roadmap, ref.Milestone, *s.resolver)
			} else {
				acceptance, err = s.roadmap(s.project, ref.Slug, *s.resolver)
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
		children, childErr := s.members.reviewBundleChildRefs(ref)
		if childErr != nil {
			verification.Blockers = append(verification.Blockers, childErr.Error())
		}
		for _, child := range children {
			standing, err := s.child(child)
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
		if len(verification.Blockers) == 0 && s.receiptStands(scope) {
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
	if s.resolver != nil {
		acceptance, err := s.milestone(s.project, ref.Roadmap, ref.Milestone, *s.resolver)
		if err != nil || !acceptance.Ready {
			return own, nil
		}
	}
	if member, ok := s.members.soleMemberOf(ref); ok {
		child, err := s.child("spec:" + member)
		if err == nil && child.State == "closed" && child.Fresh && child.Approved {
			return ReviewBundleVerification{
				Scope: scope, State: "closed", Bundle: child.Bundle, Attestation: child.Attestation, Fresh: true, Approved: true,
				NextAction: "none", Warnings: []string{"the approval of " + scope + " is inherited from spec:" + member + ", its only member"},
				ApprovalOrigin: "inherited:spec:" + member, inherited: true,
			}, nil
		}
	}
	if reason := s.lifecycle.declaredUnreviewed(ref); reason != "" {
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
func milestoneReviewRefused(s reviewHistory, records ReviewRecords, scope string) bool {
	if bundle, _ := latestNegativeReview(s, scope); bundle != nil {
		return true
	}
	attempts, err := records.ReadReviewAttempts(scope)
	if err != nil || !attempts.Coverage.CompleteFor(scope) {
		return true
	}
	if len(attempts.Attempts) == 0 {
		return false
	}
	latest := attempts.Attempts[len(attempts.Attempts)-1]
	return latest.Decision == "rejected" || latest.Decision == "changes-requested"
}

// supersededInputsBlocker says the sealed bundles are of other inputs; a seal answers it.
const supersededInputsBlocker = "current semantic inputs are not represented by a sealed bundle"

func (s bundleChecks) computeReviewVerification(scope string) (ReviewBundleVerification, error) {
	policy, err := s.settings.GetReviewPolicy()
	if err != nil {
		return ReviewBundleVerification{}, err
	}
	scopeRef, scopeErr := ParseScopeRef(scope)
	if scopeErr != nil {
		return ReviewBundleVerification{}, scopeErr
	}

	bundlesRead, err := s.archive.ReadReviewBundles(scope)
	if err != nil {
		return ReviewBundleVerification{}, err
	}
	bundles := bundlesRead.Bundles

	if (policy.SchemaVersion < ReviewPolicySchemaVersion || !policy.ReviewBundles) && len(bundles) == 0 {
		eval, evalErr := s.check(scope)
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
			done, doneErr := s.lifecycle.scopeLifecycleDone(scopeRef)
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

	prepared, err := s.inputs(scope, false)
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
	current, err := matchReviewInputs(s.resolver, s.inputs, scope, prepared.Payload, prepared.digest, bundles)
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
			if attempts, listErr := s.archive.ListReviewAttestations(previous.BundleID); listErr == nil && len(attempts) > 0 {
				for _, finding := range attempts[len(attempts)-1].Findings {
					delta.ChangedFindings = append(delta.ChangedFindings, finding.ID)
				}
				delta.ChangedFindings = uniqueSorted(delta.ChangedFindings)
			}
			verification.Delta = &delta
			if done, doneErr := s.lifecycle.scopeLifecycleDone(scopeRef); doneErr == nil && done {
				// Only routine drift is retained. A changed federated manifest —
				// revoked trust, a moved or unauthorized source — bears on the
				// review's authority, so it stales a closed scope as it always did.
				bundle, att, retainLost, childBlockers := s.standing.retainedCompletedReviewWithHistory(scopeRef, scope, policy)
				if len(retainLost) > 0 {
					verification.Blockers = append(verification.Blockers, "the approval cannot be retained: the attestation history of its bundle is incomplete, so the latest readable attestation is not known to be the current one: "+(SourceCoverage{Losses: retainLost}).Describe("")+"; restore or remove the unreadable record")
				}
				if len(childBlockers) > 0 {
					verification.State = "superseded"
					verification.Blockers = uniqueSorted(append(verification.Blockers, childBlockers...))
					verification.NextAction = "restore the review of the children of " + scope
					return verification, nil
				}
				if bundle != nil && !s.manifest.retainedApprovalStands(bundle, prepared.Payload.FederatedManifest) {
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
			if done, doneErr := s.lifecycle.scopeLifecycleDone(scopeRef); doneErr == nil && !done && len(prepared.Blockers) == 0 {
				bundle, att, lost, children := s.standing.retainedCompletedReviewWithHistory(scopeRef, scope, policy)
				// Why the approval was not carried is kept, bounded: an
				// unreadable approval input is told from a scope change
				// (batch round 28, Carry2Diagnosis).
				why := ""
				// The carry is judged only once the earlier refusals do not
				// apply, and says its own reason (batch round 32, Reason6).
				carried, carryWhy := true, ""
				if len(lost) == 0 && len(children) == 0 && bundle != nil && att != nil && carryableDecision(*bundle, *att) {
					carried, carryWhy = s.approval.approvalCarriesHereWhy(*bundle, prepared, reviewedCheckoutOf(s.runs.ReadReviewRuns, *bundle, att))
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
				case !s.manifest.retainedApprovalStands(bundle, prepared.Payload.FederatedManifest):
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
			verification.Blockers = append(verification.Blockers, supersededInputsBlocker)
		}
		verification.NextAction = "seal the current review bundle for " + scope
		verification.Blockers = uniqueSorted(verification.Blockers)
		return verification, nil
	}
	verification.Bundle = current
	verification.Warnings = uniqueSorted(append(verification.Warnings, staleEvidenceWarnings(current.Payload.Subject, current.Payload.Evidence)...))
	verification.Fresh = true
	verification.State = "ready-for-review"
	attestationsRead, err := s.archive.ReadReviewAttestations(current.BundleID)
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
	verification.Blockers = append(verification.Blockers, validateBundleAttestation(s.validate, *current, att)...)
	if len(attestationHistory) > 0 {
		verification.Blockers = append(verification.Blockers, "attestation history for bundle "+current.BundleID+" is incomplete, so the latest readable attestation is not known to be the current one: "+(SourceCoverage{Losses: attestationHistory}).Describe("")+"; restore or remove the unreadable record")
	}

	if len(verification.Blockers) == 0 {
		verification.Approved = true
		scopeRef, scopeErr := ParseScopeRef(scope)
		done, doneErr := false, scopeErr
		if scopeErr == nil {
			done, doneErr = s.lifecycle.scopeLifecycleDone(scopeRef)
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
func validateBundleAttestation(validate attestationValidator, bundle ReviewBundle, att ReviewAttestation) []string {
	return validate(bundle, att, false)
}

func (s attestationChecks) validateBundleAttestationWith(bundle ReviewBundle, att ReviewAttestation, skipEvidenceSupport bool) []string {
	s = s.begin()
	authority := s.authority
	blockers := []string{}
	policy, _, policyErr := loadReviewPolicy(s.root, s.files)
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
		if err := authority.verifyStoredReviewAttestationSignature(att); err != nil {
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
		blockers = append(blockers, authority.runBackedReviewBlockers(bundle, att)...)
	} else if delegatedRunProofApplies(policy.DelegatedReview, bundle.Payload.Plan, att.Reviewer) {
		blockers = append(blockers, "delegated-review requires a signed run reference; reviewer prefix does not prove independence")
	} else {
		switch bundle.Payload.SealedGates().IdentityAssurance {
		case ReviewIdentityAssuranceVerified:
			blockers = append(blockers, authority.verifiedAuthorityBlockers(bundle, att)...)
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
func (s attestationChecks) attestationContentBlockers(bundle ReviewBundle, att ReviewAttestation, skipEvidenceSupport bool) []string {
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
		blockers = append(blockers, reviewStructuralCausalityBlockers(s.root, s.files, s.members.reviewScopeSpecs, bundle.Payload.Scope.Ref, bundle.Payload.Plan.Structure, required, att.Criteria)...)
	}
	if closeoutGoverned, _ := BundleGovernedBy(bundle, CausalityCloseoutContract); closeoutGoverned {
		blockers = append(blockers, reviewCausalityCloseoutBlockers(s.files, s.members.reviewScopeSpecs, bundle.Payload.Scope.Ref, bundle.Payload.Plan.Structure, bundle.Payload.Plan.Band, required, att.Criteria)...)
	}
	// Validation evidence can be required by implementation components even
	// when no delivery target is declared. A target-gated tool must use the
	// sealed declaration, not the broader evidence requirement.
	hasDeliveryTarget := len(bundle.Payload.Scope.Deliveries) > 0
	if bundle.Payload.Scope.Kind != "spec" {
		toolScope, _ := ParseScopeRef(bundle.Payload.Scope.Ref)
		toolGraph, _ := s.integrity("")
		hasDeliveryTarget = reviewScopeRequiresValidationEvidence(toolScope, bundle.Payload.Plan, toolGraph)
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
	reuseBlockers, _ := s.reuse().evaluateReviewReuse(bundle, att, bundle.Payload.SealedGates().AllowCriterionReuse)
	blockers = append(blockers, reuseBlockers...)
	sealedEvidence := map[string]ReviewBundleEvidence{}
	for _, ev := range bundle.Payload.Evidence {
		sealedEvidence[ev.EvidenceClass+":"+ev.ID] = ev
	}
	if skipEvidenceSupport {
		sealedEvidence = nil
	}
	toolWarnings, toolBlockers := evaluateReviewToolCoverageIn(s.files, s.root, bundle.Payload.Plan.Tools, att.Tools, sealedEvidence, hasDeliveryTarget)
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

func (s attestationAuthority) verifyStoredReviewAttestationSignature(att ReviewAttestation) error {
	if att.Envelope == nil {
		// Recorded before signing was required, and sealed unchanged into a
		// trusted legacy ledger (spec pose-signed-legacy-attestation-ledger).
		if legacyLedgerCovers(s.root, s.files, att) {
			return nil
		}
		if coverage := s.legacyCoverage(); !coverage.Complete() {
			// Not trusted, and not for want of a ledger: one could not be used.
			return fmt.Errorf("signed attestation proof is required by review policy; a legacy ledger that may cover it could not be used: %s", coverage.Describe(""))
		}
		return fmt.Errorf("signed attestation proof is required by review policy")
	}
	proof := *att.Envelope
	unsigned := att
	unsigned.Path = ""
	unsigned.Envelope = nil
	_, err := s.verifyEnvelope(ReviewAttestationEnvelope{SchemaVersion: ReviewBundleSchemaVersion, Issuer: proof.Issuer, Subject: proof.Subject, Algorithm: proof.Algorithm, PublicKey: proof.PublicKey, Signature: proof.Signature, Attestation: unsigned})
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
				if input.Path == legacyInstancePath("rules", rule+".md") {
					inputs = append(inputs, input)
				}
			}
		}
		if input.Kind == "review-profile" {
			for _, profile := range criterion.Profiles {
				if input.Path == legacyInstancePath("review-profiles", strings.Split(profile, "@")[0]+".json") {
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
func (s attestationAuthority) verifiedAuthorityBlockers(bundle ReviewBundle, att ReviewAttestation) []string {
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
	policy, _, policyErr := loadReviewPolicy(s.root, s.files)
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
func (s manifestReader) retainedApprovalStands(bundle *ReviewBundle, current *FederatedRoadmapManifest) bool {
	if !s.sealedDeclarationHolds(bundle) {
		return false
	}
	return s.resolver == nil || s.federatedManifestStands(bundle.Payload.FederatedManifest, current)
}

// sealedDeclarationHolds reports that a bundle of a roadmap sealed the reason the roadmap
// gives now for unreviewed milestones: an approval is no authority for an exception its
// reviewer never read.
func (s closeoutMembers) sealedDeclarationHolds(bundle *ReviewBundle) bool {
	if bundle.Payload.Scope.Kind != "roadmap" {
		return true
	}
	rm, err := s.roadmap(bundle.Payload.Scope.Slug)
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
func newestResolvedHead(projectRoot string, sourceFS Files, sets []ChangeSet) string {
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
	files := sourceFS
	producer := governanceProducerFromFiles(files, "review")
	out, err := captureGovernanceGit(files, projectRoot, producer, append([]string{"rev-list", "--topo-order", "-n", "1"}, heads...)...)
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
func (s manifestReader) federatedManifestStands(sealed, current *FederatedRoadmapManifest) bool {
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
func (s manifestReader) milestoneManifestWithItsRoadmapDependencies(sealed *FederatedRoadmapManifest) *FederatedRoadmapManifest {
	if sealed == nil || sealed.Coordinator.Kind != "milestone" || s.resolver == nil {
		return nil
	}
	rm, err := s.roadmap(sealed.Coordinator.Slug)
	if err != nil || len(rm.DependsOn) == 0 {
		return nil
	}
	report, err := s.accept(s.project, rm.Slug, sealed.Coordinator.Milestone, *s.resolver, true)
	if err != nil {
		return nil
	}
	return &report.Manifest
}

func (s manifestReader) manifestStandsOver(sealed, current *FederatedRoadmapManifest) bool {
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
			if !externalDependencyStands(*then, now, current.Blockers) || !externalCommitmentUnchanged(s.files, s.resolver, *then, now) {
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
func externalCommitmentUnchanged(sourceFS Files, resolver *ArtifactResolver, then, now FederatedDependency) bool {
	if now.Identity.Kind != "spec" || resolver == nil || resolver.Roots == nil || !isGitRevision(then.SourceRevision) || !isGitRevision(now.SourceRevision) {
		return false
	}
	source, err := resolver.Roots.StoreFor(now.Identity.Project)
	if err != nil {
		return false
	}
	spec, err := Specs(source).Get(now.Identity.Slug)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(source.Root, spec.Path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	rel = filepath.ToSlash(rel)
	files := sourceFS
	// read returns a path's bytes at a revision, whether the path is there,
	// and whether Git answered.
	read := func(revision, path string) ([]byte, bool, bool) {
		if _, err := captureFederatedGit(files, source.Root, "cat-file", "-e", revision+":"+path); err != nil {
			return nil, false, true
		}
		raw, err := captureFederatedGit(files, source.Root, "show", revision+":"+path)
		return raw, true, err == nil
	}
	if info, err := FilesOrNative(source.FS).Stat(spec.Path); err == nil && info.IsDir() {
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
func (s manifestReader) sameRoadmapApartFromLifecycle(identity ArtifactRef, from, to string) bool {
	if identity.Kind != "roadmap" && identity.Kind != "milestone" {
		return false
	}
	rm, err := s.roadmap(identity.Slug)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(s.root, rm.Path)
	if err != nil {
		return false
	}
	rel = filepath.ToSlash(rel)
	files := s.files
	producer := governanceProducerFromFiles(files, "review")
	git := func(root string, args ...string) (string, error) {
		raw, err := captureGovernanceGit(files, root, producer, args...)
		return string(raw), err
	}
	read := func(revision string) ([]byte, error) {
		if !isGitRevision(revision) {
			return nil, fmt.Errorf("invalid roadmap revision")
		}
		layout, err := treeLayoutVersionWith(git, s.root, revision)
		if err != nil {
			return nil, err
		}
		return captureGovernanceGit(files, s.root, producer, "show", revision+":"+SpellInLayout(rel, layout))
	}
	then, err := read(from)
	if err != nil {
		if hasGitMetadataIn(files, s.root) {
			markGovernanceReadUnknownForProject(files, s.root, "", producer, "the earlier roadmap revision could not be read from Git")
		}
		return false
	}
	now, err := read(to)
	if err != nil {
		if hasGitMetadataIn(files, s.root) {
			markGovernanceReadUnknownForProject(files, s.root, "", producer, "the later roadmap revision could not be read from Git")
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
func foldJSONKey(key string) string { return jsoncheck.FoldKey(key) }

// Only the distributed directory-alias shape is supported. Hash the link's
// own bytes, never read through a client alias to arbitrary filesystem content.
func reviewBundleClaudeSkillAlias(path string) bool {
	const prefix = ".claude/skills/"
	name := strings.TrimPrefix(path, prefix)
	return name != path && name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\")
}

func reviewBundleClaudeSkillDigest(projectRoot string, sourceFS Files, rel string) (string, error) {
	fail := func() (string, error) {
		return "", fmt.Errorf("review subject skill alias %s must link directly to its canonical project skill through real directories", rel)
	}
	files := sourceFS
	name := strings.TrimPrefix(rel, ".claude/skills/")
	for _, parent := range []string{".claude", ".claude/skills", ".agents", ".agents/skills", ".agents/skills/" + name} {
		info, err := files.Lstat(filepath.Join(projectRoot, filepath.FromSlash(parent)))
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fail()
		}
	}
	target, err := files.Readlink(filepath.Join(projectRoot, filepath.FromSlash(rel)))
	if err != nil || target != "../../.agents/skills/"+name {
		return fail()
	}
	info, err := files.Lstat(filepath.Join(projectRoot, ".agents", "skills", name, "SKILL.md"))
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
	return checkoutHeadInView(root, head, scope, components, nil)
}

func readCheckoutCommit(root string) string {
	out, err := engineEffects().Output(gitCommand("-C", root, "rev-parse", "--verify", "-q", "HEAD^{commit}"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func checkoutHeadInView(root, head string, scope ScopeRef, components []ReviewPlanComponent, observed *checkoutObservation) string {
	if head == "" || !hasGitMetadata(root) {
		return ""
	}
	current := observed.commit(root)
	if current == "" || current == head {
		return ""
	}
	if _, ok := checkoutHeadChangesObserved(context.Background(), root, head, current, scope, components, observed); !ok {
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
	return checkoutHeadChangesObserved(ctx, root, head, checkout, scope, components, nil)
}

func checkoutHeadChangesObserved(ctx context.Context, root, head, checkout string, scope ScopeRef, components []ReviewPlanComponent, observed *checkoutObservation) ([]string, bool) {
	layout := InstanceLayoutVersion(root)
	raw, ok := observed.diff(checkoutPair{root, head, checkout}, func() (string, bool) {
		if engineEffects().Run(gitCommandContext(ctx, "-C", root, "merge-base", "--is-ancestor", head, checkout)) != nil {
			return "", false
		}
		// Configuration never hides a changed gitlink (review round 2, N7).
		raw, err := engineEffects().Output(gitCommandContext(ctx, "-C", root, "-c", "diff.relative=false", "-c", "diff.ignoreSubmodules=none", "diff", "--raw", "-z", "--no-renames", "--no-abbrev", "--ignore-submodules=none", head, checkout, "--"))
		if err != nil {
			return "", false
		}
		return string(raw), true
	})
	if !ok {
		return nil, false
	}
	fields := strings.Split(raw, "\x00")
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
func approvedChangeSetCommits(readIntegrity deliveryIntegrityReader, approved ReviewBundle) map[string]bool {
	out := map[string]bool{}
	graph, err := readIntegrity("")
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
func approvalCarriesHere(explain func(approved, prepared ReviewBundle, reviewed string) (bool, string), approved, prepared ReviewBundle, reviewed string) bool {
	ok, _ := explain(approved, prepared, reviewed)
	return ok
}

// approvalCarriesHereWhy is approvalCarriesHere with why a carry is
// declined: a history that cannot be read or is shallow, an anchor that
// does not hold, and a commit of the scope itself or without another
// spec's trailer are each said as such, not all as the scope's movement
// (batch round 32, Reason6).
func (s approvalEvidence) approvalCarriesHereWhy(approved, prepared ReviewBundle, reviewed string) (bool, string) {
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
	spec, err := s.spec(ref.Slug)
	if err != nil || (spec.Status != "in-progress" && spec.Status != "in_progress") {
		return false, "only a spec in progress carries an approval"
	}
	// Every other spec a trailer may name, so a trailer counts only when it
	// names a valid spec that exists (Carry2Trailer).
	known := map[string]bool{}
	if specs, err := s.list("", ""); err == nil {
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
		return CaptureGovernanceRawHistoryGitContextIn(s.files, ctx, s.root, "approval-carry-over", approvalCarryHistoryMaxBytes, append([]string{"--literal-pathspecs"}, args...)...)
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
		csHead, why := approvedChangeSetHead(git, approvedChangeSetCommits(s.integrity, approved))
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
		if why := unboundAnchorAmbiguity(git, ref.Slug, head, carryWalkPaths(approved, prepared), known, approvedChangeSetCommits(s.integrity, approved)); why != "" {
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
	if mismatch := liveCheckoutDiffersFromHead(s.files, s.root, strings.TrimSpace(string(current)), prepared.Payload.Subject.Entries); mismatch != "" {
		return false, "the checkout differs from HEAD at " + boundedCarryReason(mismatch)
	}
	// The consumed inputs are held to the live regular-file check the
	// ordinary verification makes: a rule replaced by a link to identical
	// bytes keeps its digest and must not carry (batch round 37, approval
	// Inputs11).
	for _, input := range prepared.Payload.ConsumedInputs {
		switch input.Kind {
		case "governed-config", "review-profile", "rule":
			if err := verifyDispatchInput(s.root, input.Path, input.Digest, false); err != nil {
				return false, "a consumed input is not the regular file reviewed: " + boundedCarryReason(err.Error())
			}
		}
	}
	return true, ""
}

// reviewedCheckoutOf is the batch-head checkout the run behind att reviewed,
// or "" when att names no run of bundle that checked one out.
func reviewedCheckoutOf(readRuns reviewRunsReader, bundle ReviewBundle, att *ReviewAttestation) string {
	if att == nil || att.Run == nil || att.Run.RunID == "" {
		return ""
	}
	runs, _, err := readRuns(bundle.BundleID)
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
func (s approvalEvidence) approvalAnchorPrecedesRecord(git func(...string) ([]byte, error), bundleID, head string) bool {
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

type attestationValidator func(bundle ReviewBundle, att ReviewAttestation, skipEvidenceSupport bool) []string

type manifestReader struct {
	root    string
	roadmap func(string) (*Roadmap, error)

	resolver               *ArtifactResolver
	files                  Files
	project                string
	accept                 func(string, string, string, ArtifactResolver, bool) (FederatedRoadmapAcceptanceReport, error)
	sealedDeclarationHolds func(bundle *ReviewBundle) bool
}

func manifestReaderInWalk(s ProjectRead, walk proofWalk) manifestReader {
	return manifestReader{
		root: s.Root, roadmap: Roadmaps(s.Root, s.FS).Get,

		resolver: s.Federation.Resolver,
		files:    FilesOrNative(s.FS),
		project:  s.Federation.ProjectID, accept: acceptanceInWalk(s, walk).milestoneAcceptance,
		sealedDeclarationHolds: closeoutMembersInWalk(s, walk).sealedDeclarationHolds,
	}
}

type approvalEvidence struct {
	root           string
	files          Files
	spec           func(string) (*Spec, error)
	list           func(string, string) ([]Spec, error)
	integrity      deliveryIntegrityReader
	keyedBundleRel func(string) (keyedBundle, bool, error)
}

func approvalEvidenceFor(s ProjectRead) approvalEvidence {
	specs := Specs(s)
	return approvalEvidence{
		root: s.Root, files: FilesOrNative(s.FS),
		spec: specs.Get, list: specs.List,
		integrity:      DeliveryFor(s).GetDeliveryIntegrity,
		keyedBundleRel: Evidence(s).keyedBundleRel,
	}
}
