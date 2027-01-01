package pose

import "github.com/harne8/pose-mcp/internal/delegation"

// Adoption composes the existing signed-run, conclusion and action contracts.
// It does not confer human authority or turn task runs into review evidence.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const ReviewLimitationDelegationDisabled = "delegated-review-disabled"

// DelegatedReviewExecutionRequired includes the protected review of a change
// that disables an adopted baseline; unrelated off-capability work stays off.
func (s DelegationService) DelegatedReviewExecutionRequired(target string) (bool, error) {
	p, err := s.policy()
	if err != nil || p.DelegatedReview {
		return p.DelegatedReview, err
	}
	if strings.HasPrefix(target, "rvb-") {
		bundle, err := s.bundle(target)
		return bundle.Payload.Plan.DelegatedRunProofRequired, err
	}
	bundle, err := s.current(target)
	return bundle != nil && bundle.Payload.Plan.DelegatedRunProofRequired, err
}

func delegatedReviewCatalogEntry() CatalogEntry {
	return CatalogEntry{
		ID: "delegated-review", Summary: "independent review through a verified delegated run", IntroducedIn: "7.4.1",
		Requires: []string{"review-bundles"},
		Effect:   "a completed independent review records its verified conclusion; unavailable agents escalate to a person",
		Prerequisite: func(root string, docs PolicyDocs) string {
			if err := ValidateDelegationPaths(root); err != nil {
				return err.Error()
			}
			policy, _, found, err := (DelegationSettings{Root: root}).LoadDelegationPolicy()
			if err != nil {
				return "delegation policy is invalid: " + err.Error()
			}
			if !found || len(policy.Agents) == 0 {
				return "configure at least one agent in .pose/policy/delegation.json before adopting delegated-review"
			}
			if err := (ReviewSettings{Root: root, FS: docs.FS}).ValidateDelegatedReviewActivation(policy, docs); err != nil {
				return err.Error()
			}
			return ""
		},
		Adopt: func(docs PolicyDocs, date string) []string {
			if enabled, _ := docs.Review["delegated_review"].(bool); enabled {
				return nil
			}
			docs.Review["delegated_review"] = true
			docs.Review["delegated_review_adopted_at"] = date
			return []string{"set delegated_review=true", "set delegated_review_adopted_at=" + date}
		},
		Retire: func(docs PolicyDocs) []string {
			_, floored := docs.Review["reviewer_floor"]
			if value, exists := docs.Review["delegated_review"].(bool); exists && !value && !floored {
				return nil
			}
			docs.Review["delegated_review"] = false
			docs.Review["delegated_review_disabled_at"] = engineEffects().Now().UTC().Format(time.DateOnly)
			changes := []string{"set delegated_review=false", "record delegated_review_disabled_at"}
			// A floor applies only to a delegated review, and the policy
			// refuses one without it: retiring the capability removes the
			// floor too (batch round 30, N702).
			if floored {
				delete(docs.Review, "reviewer_floor")
				changes = append(changes, "remove reviewer_floor")
			}
			return changes
		},
		Adopted: func(docs PolicyDocs) bool { on, _ := docs.Review["delegated_review"].(bool); return on },
	}
}

// ValidateDelegatedReviewActivation validates the actual executor and exact pin,
// not merely the presence of some issuer or a syntactically valid agent map.
func (s ReviewSettings) ValidateDelegatedReviewActivation(policy DelegationPolicy, docs PolicyDocs) error {
	usable := false
	for _, agent := range policy.Agents {
		usable = usable || len(agent.Commands[DelegationAccessRead]) > 0
	}
	if !usable {
		return fmt.Errorf("configure at least one review-capable agent")
	}
	if policy.Provenance == nil || policy.Provenance.Trust != "executor-attested" || policy.ConclusionsIssuer() == "" {
		return fmt.Errorf("configure executor-attested provenance and conclusions.issuer")
	}
	if err := delegation.ValidateDelegationPolicy(policy, ReviewHost()); err != nil {
		return err
	}
	project, found, err := ReadProjectFileIn(FilesOrNative(s.FS), s.Root)
	if err != nil || !found {
		return fmt.Errorf("a declared project identity is required")
	}
	if id, _ := docs.Review["authority_project"].(string); id != project {
		return fmt.Errorf("authority_project must match the declared project")
	}
	if audience, _ := docs.Review["authority_audience"].(string); strings.TrimSpace(audience) == "" {
		return fmt.Errorf("authority_audience is required")
	}
	key, err := LoadIssuerKey(s.Root, policy.ConclusionsIssuer())
	if err != nil {
		return fmt.Errorf("load conclusions issuer %s: %w", policy.ConclusionsIssuer(), err)
	}
	if !containsString(governedStringList(docs.Review["trusted_attestation_issuers"]), key.Pin()) {
		return fmt.Errorf("pin the exact conclusions issuer for attestations before adopting delegated-review")
	}
	return nil
}

func delegationActivation(d PolicyDocs) bool {
	on, _ := d.Review["delegated_review"].(bool)
	var before map[string]any
	_ = json.Unmarshal(d.reviewOriginal, &before)
	wasOn, _ := before["delegated_review"].(bool)
	return on && !wasOn
}

func delegationDecisionChanged(d PolicyDocs) bool {
	var before map[string]any
	_ = json.Unmarshal(d.reviewOriginal, &before)
	old, had := before["delegated_review"]
	current, has := d.Review["delegated_review"]
	return had != has || old != current
}

// publishDelegationActivation serializes cooperative activations, validates the
// configuration at apply, then checks the same bytes after publication. An
// uncooperative filesystem writer cannot be locked out; an observed replacement
// fails closed and disables only our own still-unchanged published decision.
func (d PolicyDocs) publishDelegationActivation(settings ReviewSettings, review []byte) error {
	return d.publishDelegationActivationReading(settings, review, ReadReviewAdapterFile)
}

func (d PolicyDocs) publishDelegationActivationReading(settings ReviewSettings, review []byte, read func(string, int64) ([]byte, error)) error {
	unlock, err := lockPrivateName((DelegationActivity{Root: settings.Root}).DelegationPrivateDir, "adoption-locks", "delegated-review")
	if err != nil {
		return err
	}
	defer unlock()
	if err := ValidateDelegationPaths(settings.Root); err != nil {
		return err
	}
	_, path, found, err := (DelegationSettings{Root: settings.Root}).LoadDelegationPolicy()
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("delegation policy disappeared before activation")
	}
	before, err := read(InstancePath(settings.Root, path), 1<<20)
	if err != nil {
		return err
	}
	// Parse the captured bytes themselves. A prior parsed policy and a later
	// byte snapshot may belong to different uncooperative filesystem writers.
	var policy DelegationPolicy
	if path == delegation.DelegationPolicyPath {
		policy, err = delegation.ParseDelegationPolicy(before, ReviewHost())
	} else {
		var legacy ReviewersPolicy
		legacy, err = delegation.ParseReviewersPolicy(before, ReviewHost())
		if err == nil {
			policy, err = delegation.MigrateReviewersPolicy(legacy)
		}
	}
	if err != nil {
		return err
	}
	if err := settings.ValidateDelegatedReviewActivation(policy, d); err != nil {
		return err
	}
	target := filepath.Join(settings.Root, InstanceRel(settings.Root, "policy/review.json"))
	var unsynced error
	if err := FilesOrNative(settings.FS).Publish(target, review, 0o644, PublishAuthoritative, d.reviewRead); err != nil {
		if !errors.Is(err, ErrPublishUnsynced) {
			return fmt.Errorf("activation publication failed; inspect the current decision before retrying: %w", err)
		}
		unsynced = err
	}
	after, readErr := read(InstancePath(settings.Root, path), 1<<20)
	_, currentPath, currentFound, policyErr := (DelegationSettings{Root: settings.Root}).LoadDelegationPolicy()
	if readErr == nil && bytes.Equal(before, after) && policyErr == nil && currentFound && currentPath == path {
		if unsynced != nil {
			return fmt.Errorf("activation published; inspect its unconfirmed durability before relying on persistence: %w", unsynced)
		}
		return unsynced
	}
	var disabled map[string]any
	if err := json.Unmarshal(review, &disabled); err != nil {
		return err
	}
	disabled["delegated_review"] = false
	raw, err := json.MarshalIndent(disabled, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if err := FilesOrNative(settings.FS).Publish(target, raw, 0o644, PublishAuthoritative, ExpectBytes(review, true)); err != nil {
		if errors.Is(err, ErrPublishUnsynced) {
			// The rollback took effect, but this activation still failed. Do not
			// expose the durability sentinel as a successful activation outcome.
			return fmt.Errorf("delegation policy changed during activation; delegation was left disabled with durability unconfirmed: %v", err)
		}
		return fmt.Errorf("delegation policy changed during activation; decision status is unknown, inspect policy before retrying: %w", err)
	}
	return fmt.Errorf("delegation policy changed during activation; delegation was left disabled; inspect policy before adopting again")
}

// ValidateDelegationPaths rejects links before new trust is provisioned. This
// is a preflight check; arbitrary external filesystem replacement is outside
// the cooperative-writer guarantee and is detected again at activation.
func ValidateDelegationPaths(root string) error {
	for _, rel := range []string{".pose", InstanceRel(root, "policy"), InstanceRel(root, "project.json"), InstanceRel(root, "policy/review.json"), InstanceRel(root, "policy/delegation.json"), InstanceRel(root, "policy/reviewers.json")} {
		info, err := os.Lstat(filepath.Join(root, rel))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing linked governance path %s", rel)
		}
	}
	return nil
}

// EscalateUnavailableDelegation raises the existing maintainer decision without
// opening a run, consuming a slot or silently weakening an adopted contract.
// Preview callers must not call it.
func (s DelegationService) EscalateUnavailableDelegation(target, purpose, reason string, now time.Time) (string, error) {
	return s.EscalateUnavailableDelegationContext(context.Background(), target, purpose, reason, now)
}

// EscalateUnavailableDelegationContext is EscalateUnavailableDelegation that
// publishes nothing once ctx is done: a cancelled dispatch, a review group
// interrupted while a member prepared, records no maintainer request (spec
// pose-review-groups-share-a-session, review round 16).
func (s DelegationService) EscalateUnavailableDelegationContext(ctx context.Context, target, purpose, reason string, now time.Time) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	required, err := s.DelegatedReviewExecutionRequired(target)
	if err != nil || !required {
		return "", err
	}
	m, err := s.PrepareDelegatedReviewMaterial(target, purpose, "", nil)
	if err != nil {
		return "", err
	}
	r, err := s.prepare(ActionRequest{
		Origin: m.Scope, Kind: ActionDelegatedReview, Review: &m,
		Question:    "Obtain the delegated " + purpose + " of " + m.Scope,
		RequestedBy: ActionPrincipal{Principal: "agent:pose-engine"},
		Targets:     []NodeRef{{}}, Effects: []ObligationEffect{{Phase: PhaseCloseout, Mode: EffectBlock}},
	}, now)
	if err != nil {
		return "", err
	}
	if s.needsPerson(m) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		return s.EscalateDelegatedReviewContext(ctx, r, EscalationPersonRequired, "The plan of "+m.Scope+" reserves its review for a person: who reviews it?", "Bundle "+m.BundleID+" requires mandatory-human review; a delegated run cannot satisfy it.", nil, now)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return s.EscalateDelegatedReviewContext(ctx, r, EscalationAgentsUnavailable, "No agent is available for "+purpose+" of "+m.Scope+": how should the review proceed?", strings.TrimSpace(reason), defaultEscalationOptions(), now)
}

// ValidateDelegationAdoptionDate is shared by policy readers, including reads
// of a protected Git baseline. A malformed cutoff never means "not adopted".
func ValidateDelegationAdoptionDate(date string) error {
	if date != "" {
		if _, err := time.Parse(time.DateOnly, date); err != nil {
			return fmt.Errorf("pose: delegated_review_adopted_at must be YYYY-MM-DD")
		}
	}
	return nil
}
