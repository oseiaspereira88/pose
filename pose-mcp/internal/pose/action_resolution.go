package pose

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/harne8/pose-mcp/internal/delegation"
)

// ActionPolicy declares who may resolve requests addressed to a role, and
// what assurance a resolution needs (spec pose-action-request-resolution).
// It lives in .pose/policy/actions.json. Signing pins, the human-authority
// grant and the audience are the review policy's: one trust configuration.
type ActionPolicy struct {
	SchemaVersion int `json:"schema_version"`
	// Roles maps a role to the principals that hold it. A principal ending in
	// `*` matches by prefix (`agent:*`).
	Roles map[string][]string `json:"roles"`
	// IdentityAssurance is `declared` (default) or `verified`. Under
	// verified, a resolution must carry a signed claim from a trusted issuer
	// bound to the request digest; a human role also needs the human
	// authority grant.
	IdentityAssurance string `json:"identity_assurance,omitempty"`
	// Keys maps a principal to the SSH public keys it signs answers with
	// (spec pose-signed-action-answers). An answer signed by one of them is
	// verified without any external issuer.
	Keys map[string][]PrincipalKey `json:"keys,omitempty"`
	// RequirePresence enforces the explicit schema-2 channel scope for human
	// answers. Enabled schema-1 policy requires migration before new answers.
	RequirePresence bool `json:"require_presence,omitempty"`
	// PresenceScope is explicit in schema 2 when presence is required.
	PresenceScope string `json:"presence_scope,omitempty"`
}

// ActionResolution is a requested write to a request's journal.
type ActionResolution struct {
	RequestID        string   `json:"request_id,omitempty"`
	Type             string   `json:"operation,omitempty"` // answered | cancelled | waived | invalidated
	Actor            string   `json:"actor,omitempty"`
	Execution        string   `json:"execution,omitempty"`
	Channel          string   `json:"channel,omitempty"`
	Role             string   `json:"role,omitempty"`
	RequestDigest    string   `json:"request_digest,omitempty"`
	Answer           string   `json:"answer,omitempty"`
	Evidence         []string `json:"evidence,omitempty"`
	Reason           string   `json:"reason,omitempty"`
	PreparedBy       string   `json:"prepared_by,omitempty"`
	AppliedBy        string   `json:"applied_by,omitempty"`
	ConfirmationMode string   `json:"confirmation_mode,omitempty"`
	IdempotencyKey   string   `json:"idempotency_key,omitempty"`
	// ExpectedRevision is the journal length the writer read. A write
	// against an older revision is refused: two answers never both land.
	ExpectedRevision int                   `json:"expected_revision,omitempty"`
	Claim            *ActionAuthorityClaim `json:"claim,omitempty"`
	Envelope         *ActionClaimEnvelope  `json:"envelope,omitempty"`
	// Signature is an armored SSHSIG over AnswerStatement, made by a key
	// registered to Actor.
	Signature       string `json:"signature,omitempty"`
	SuccessorID     string `json:"successor_id,omitempty"`
	SuccessorDigest string `json:"successor_digest,omitempty"`
}

// LoadActionPolicy reads the policy; an absent file is the empty declared
// policy, under which a role-addressed request has nobody to resolve it.
func LoadActionPolicyIn(files Files, root string) (ActionPolicy, error) {
	policy := ActionPolicy{SchemaVersion: 1, Roles: map[string][]string{}, IdentityAssurance: ReviewIdentityAssuranceDeclared}
	raw, err := files.ReadFile(InstancePath(root, "policy/actions.json"))
	if os.IsNotExist(err) {
		return policy, nil
	}
	if err != nil {
		return policy, err
	}
	return decodeActionPolicy(raw)
}

func decodeActionPolicy(raw []byte) (ActionPolicy, error) {
	policy := ActionPolicy{SchemaVersion: 1, Roles: map[string][]string{}, IdentityAssurance: ReviewIdentityAssuranceDeclared}
	if err := json.Unmarshal(raw, &policy); err != nil {
		return policy, fmt.Errorf("pose: invalid .pose/policy/actions.json: %w", err)
	}
	if policy.SchemaVersion != 1 && policy.SchemaVersion != 2 {
		return policy, fmt.Errorf("pose: unsupported action policy schema %d", policy.SchemaVersion)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return policy, err
	}
	for key := range fields {
		if policy.SchemaVersion == 1 && strings.EqualFold(key, "presence_scope") {
			return policy, errors.New("pose: presence_scope requires action policy schema 2")
		}
	}
	if policy.PresenceScope != "" && policy.PresenceScope != ActionPresenceUniversal && policy.PresenceScope != ActionPresenceSSHSIG {
		return policy, fmt.Errorf("pose: unsupported action presence_scope %q; use universal or sshsig", policy.PresenceScope)
	}
	if policy.SchemaVersion == 2 && policy.RequirePresence && policy.PresenceScope == "" {
		return policy, errors.New("pose: action policy schema 2 with require_presence needs explicit presence_scope universal or sshsig")
	}
	if policy.IdentityAssurance == "" {
		policy.IdentityAssurance = ReviewIdentityAssuranceDeclared
	}
	if policy.IdentityAssurance != ReviewIdentityAssuranceDeclared && policy.IdentityAssurance != ReviewIdentityAssuranceVerified {
		return policy, fmt.Errorf("pose: action policy identity_assurance must be declared or verified")
	}
	if policy.Roles == nil {
		policy.Roles = map[string][]string{}
	}
	if err := ValidatePrincipalKeys(policy.Keys); err != nil {
		return policy, fmt.Errorf("pose: invalid .pose/policy/actions.json: %w", err)
	}
	return policy, nil
}

// LoadActionPolicy reads and writes the filesystem directly; LoadActionPolicyIn takes the
// operation's files.
func LoadActionPolicy(root string) (ActionPolicy, error) {
	return LoadActionPolicyIn(NativeFiles(), root)
}

func (p ActionPolicy) holds(role, principal string) bool {
	for _, candidate := range p.Roles[role] {
		if candidate == principal || strings.HasSuffix(candidate, "*") && strings.HasPrefix(principal, strings.TrimSuffix(candidate, "*")) {
			return true
		}
	}
	return false
}

// authorizeActionActor decides whether actor may resolve r. The recipient
// role, or the named recipient principal, is the authority; an unassigned
// request may be answered by its requester's counterpart only through a role.
func authorizeActionActor(policy ActionPolicy, r ActionRequest, actor, declaredRole string) (string, error) {
	switch {
	case r.Recipient.Role != "":
		if !policy.holds(r.Recipient.Role, actor) {
			// Nobody holding the role is a setup gap, not a wrong actor
			// (spec pose-update-seeds-an-answerable-maintainer).
			if len(policy.Roles[r.Recipient.Role]) == 0 {
				return "", fmt.Errorf("%w: nobody holds role %s in .pose/policy/actions.json, so this request cannot be answered yet; name its holder with pose setup (or add the principal under roles.%s)", ErrActionNotAuthorized, r.Recipient.Role, r.Recipient.Role)
			}
			return "", fmt.Errorf("%w: %s does not hold role %s in .pose/policy/actions.json", ErrActionNotAuthorized, actor, r.Recipient.Role)
		}
		return r.Recipient.Role, nil
	case r.Recipient.Principal != "":
		if actor != r.Recipient.Principal {
			return "", fmt.Errorf("%w: the request is addressed to %s", ErrActionNotAuthorized, r.Recipient.Principal)
		}
		return "", nil
	default:
		// Unassigned: an answer needs a role the policy grants, named by the
		// resolver, so authority is never assumed from the request alone.
		if declaredRole == "" || !policy.holds(declaredRole, actor) {
			return "", fmt.Errorf("%w: the request is unassigned; name a role %s holds with --role", ErrActionNotAuthorized, actor)
		}
		return declaredRole, nil
	}
}

// ResolveActionRequest appends an answer, a cancellation, a waiver or an
// invalidation, under the request's lock, against the revision the writer
// read. It returns the derived view after the write.
func (s ActionWriter) ResolveActionRequest(res ActionResolution, now time.Time) (ActionRequestView, error) {
	var result ActionRequestView
	events, err := readActionRequestEventsForWrite(s.root, s.files, res.RequestID)
	if err != nil {
		return result, err
	}
	request := *events[0].Request
	project, err := s.projectID()
	if err != nil {
		return result, err
	}
	if request.Project != project {
		return result, fmt.Errorf("%w: request %s belongs to %s, this project is %s", ErrActionForeignProject, request.ID, request.Project, project)
	}
	initialRequests, err := actionRequestsForRecovery(s.root, s.files, res.RequestID, request)
	if err != nil {
		return result, err
	}
	lockedProjects, err := actionRequestsProjectSet(s.scope.actionMaterialProjectSet, initialRequests)
	if err != nil {
		return result, err
	}
	err = s.guard("action.request.resolve", governanceProjectIDs(lockedProjects), func(guarded guardedActions) error {
		freshEvents, err := readActionRequestEventsForWrite(guarded.root, guarded.files, res.RequestID)
		if err != nil {
			return err
		}
		freshRequests, err := actionRequestsForRecovery(guarded.root, guarded.files, res.RequestID, *freshEvents[0].Request)
		if err != nil {
			return err
		}
		observedProjects, err := actionRequestsProjectSet(guarded.scope.actionMaterialProjectSet, freshRequests)
		if err != nil {
			return err
		}
		if err := requireSameGovernanceProjectSet("action.request.resolve", lockedProjects, observedProjects); err != nil {
			return err
		}
		result, err = guarded.dispatch.resolveActionRequest(res, now)
		return err
	})
	return result, err
}

func (s actionDispatch) resolveActionRequest(res ActionResolution, now time.Time) (ActionRequestView, error) {
	view, err := s.load(res.RequestID)
	if err != nil {
		return ActionRequestView{}, err
	}
	_, event, _, err := s.checkResolution(view, res, now, false)
	if err != nil {
		return ActionRequestView{}, err
	}
	return s.appendActionEvent(view.Request.ID, event, res.ExpectedRevision, now)
}

func (s actionResolutionPolicy) prepareActionResolutionAgainst(view ActionRequestView, res ActionResolution, now time.Time, allowMissingProof bool) (ActionRequestView, ActionEvent, bool, error) {
	r := view.Request
	project, err := s.actionResolutionProjectID()
	if err != nil {
		return view, ActionEvent{}, false, err
	}
	if r.Project != project {
		return view, ActionEvent{}, false, fmt.Errorf("%w: request %s belongs to %s, this project is %s", ErrActionForeignProject, r.ID, r.Project, project)
	}
	if !delegation.ValidReviewPrincipal(res.Actor) {
		return view, ActionEvent{}, false, fmt.Errorf("%w: actor must be an agent: or human: principal", ErrActionNotAuthorized)
	}
	if res.ExpectedRevision < 1 {
		return view, ActionEvent{}, false, fmt.Errorf("%w: a resolution names the revision it was written against", ErrActionRevisionConflict)
	}
	if strings.TrimSpace(res.IdempotencyKey) == "" {
		return view, ActionEvent{}, false, errors.New("pose: an idempotency key is required so a retry never records twice")
	}
	if res.RequestDigest != r.RequestDigest {
		return view, ActionEvent{}, false, fmt.Errorf("%w: the answer was given for %s; the request is now %s", ErrActionStaleDigest, res.RequestDigest, r.RequestDigest)
	}
	policy, err := LoadActionPolicyIn(s.files, s.root)
	if err != nil {
		return view, ActionEvent{}, false, err
	}
	event := ActionEvent{Type: res.Type, At: now.UTC().Truncate(time.Second).Format(time.RFC3339), Actor: res.Actor, Execution: res.Execution, Channel: res.Channel,
		RequestDigest: res.RequestDigest, Answer: res.Answer, Evidence: res.Evidence, Reason: strings.TrimSpace(res.Reason), PreparedBy: res.PreparedBy, AppliedBy: res.AppliedBy,
		ConfirmationMode: res.ConfirmationMode, IdempotencyKey: res.IdempotencyKey, Claim: res.Claim, Envelope: res.Envelope, Assurance: ReviewIdentityAssuranceDeclared}
	for _, p := range []string{res.PreparedBy, res.AppliedBy} {
		if p != "" && !delegation.ValidReviewPrincipal(p) {
			return view, ActionEvent{}, false, errors.New("pose: prepared_by and applied_by must be agent: or human: principals")
		}
	}
	switch res.ConfirmationMode {
	case "", ReviewConfirmationAdoptedConclusions, ReviewConfirmationAuthorizedOperation:
	default:
		return view, ActionEvent{}, false, fmt.Errorf("pose: unknown confirmation_mode %q", res.ConfirmationMode)
	}
	switch res.Type {
	case ActionEventAnswered:
		if !actionAnswerAdmitted(r, res.Answer) {
			return view, ActionEvent{}, false, fmt.Errorf("%w: %q is not an answer %s admits", ErrActionInvalidAnswer, res.Answer, r.ID)
		}
		if r.Kind == ActionExternalOperation && res.Answer == "done" && len(res.Evidence) == 0 {
			return view, ActionEvent{}, false, fmt.Errorf("%w: an external operation reported done needs an evidence reference", ErrActionInvalidAnswer)
		}
		role, err := authorizeActionActor(policy, r, res.Actor, res.Role)
		if err != nil {
			return view, ActionEvent{}, false, err
		}
		event.Role = role
		// A signature by a registered key and a trusted issuer's claim are
		// two emitters of the same proof; either verifies the answer, and
		// whichever is presented must hold.
		if strings.TrimSpace(res.Signature) != "" {
			signature, err := verifyActionSignature(policy, r, res)
			if err != nil {
				return view, ActionEvent{}, false, err
			}
			event.SSHSignature = signature
			event.Assurance = ReviewIdentityAssuranceVerified
		}
		if res.Claim != nil || res.Envelope != nil || policy.IdentityAssurance == ReviewIdentityAssuranceVerified && event.SSHSignature == nil && !allowMissingProof {
			if err := verifyActionClaimAt(s.root, s.files, r, res, role, now); err != nil {
				return view, ActionEvent{}, false, err
			}
			event.Assurance = ReviewIdentityAssuranceVerified
		}
		if err := policy.CheckPresenceMigration(res.Actor); err != nil {
			return view, ActionEvent{}, false, err
		}
		if !(allowMissingProof && res.Signature == "") {
			if err := admitActionPresence(policy, res.Actor, event.SSHSignature, res.Claim != nil || res.Envelope != nil); err != nil {
				return view, ActionEvent{}, false, err
			}
		}
	case ActionEventCancelled, ActionEventWaived:
		event = lifecycleEvent(res, now)
		if err := admitLifecycleMode(s.root, s.files, r, &event, res.Signature, now, now, allowMissingProof); err != nil {
			return view, ActionEvent{}, false, err
		}
	case ActionEventInvalidated:
		return view, ActionEvent{}, false, fmt.Errorf("%w: invalidation is an engine observation of material change, not an actor resolution", ErrActionNotAuthorized)
	default:
		return view, ActionEvent{}, false, fmt.Errorf("pose: unknown resolution type %q", res.Type)
	}

	// A retry is recognized before state/revision checks, as at the writer.
	for _, prior := range view.Events {
		if prior.IdempotencyKey != "" && prior.IdempotencyKey == event.IdempotencyKey {
			if view.State == ActionStateInvalidated || view.SubjectUnknown {
				return view, ActionEvent{}, false, ErrActionNotOpen
			}
			if !sameActionIntent(prior, event) {
				return view, ActionEvent{}, false, ErrActionIdempotencyConflict
			}
			return view, event, actionProofPending(policy, res), nil
		}
	}
	if res.ExpectedRevision != view.Revision {
		return view, ActionEvent{}, false, ErrActionRevisionConflict
	}
	if view.Recovery != nil && view.Recovery.Phase != "complete" {
		return view, ActionEvent{}, false, ErrActionRecoveryPending
	}
	if view.SubjectUnknown {
		return view, ActionEvent{}, false, ErrActionNotOpen
	}
	if !actionResolutionStateAdmitted(view, res.Type) {
		return view, ActionEvent{}, false, ErrActionNotOpen
	}
	return view, event, actionProofPending(policy, res), nil
}

func actionAnswerAdmitted(r ActionRequest, answer string) bool {
	if r.Kind == ActionInput {
		return strings.TrimSpace(answer) != ""
	}
	for _, option := range r.Options {
		if option.ID == answer {
			return true
		}
	}
	return false
}

// verifyActionClaim checks a signed resolution claim: a trusted issuer bound
// to this project, audience, request digest, principal, role and answer. A
// declared `human:` actor without such a claim never passes as verified.
func verifyActionClaim(projectRoot string, sourceFS Files, r ActionRequest, res ActionResolution, role string) error {
	return verifyActionClaimAt(projectRoot, sourceFS, r, res, role, engineEffects().Now().UTC())
}

func verifyActionClaimAt(projectRoot string, sourceFS Files, r ActionRequest, res ActionResolution, role string, at time.Time) error {
	return verifyActionClaimWithin(projectRoot, sourceFS, r, res, role, at, at)
}

// Historical events stored whole seconds. Their acceptance interval is bounded
// by that precision; a new write has an exact supplied clock instead.
func verifyActionClaimWithin(projectRoot string, sourceFS Files, r ActionRequest, res ActionResolution, role string, earliest, latest time.Time) error {
	fail := func(reason string) error { return fmt.Errorf("%w: %s", ErrActionVerificationFailed, reason) }
	claim, envelope := res.Claim, res.Envelope
	if claim == nil || envelope == nil {
		return fail("the action policy requires verified identity and the resolution carries neither a signature by a key registered to " + res.Actor + " (`pose action resolve --sign`) nor a trusted issuer's claim; a principal string is a declaration, not a proof")
	}
	review, _, err := loadReviewPolicy(projectRoot, sourceFS)
	if err != nil {
		return err
	}
	if envelope.Algorithm != "ed25519" || envelope.Issuer != claim.Issuer {
		return fail("the envelope must be ed25519 and name the claim's issuer")
	}
	if !reviewIssuerHoldsGrant(review.TrustedAttestationIssuers, envelope.Issuer, envelope.PublicKey) {
		return fail("issuer " + envelope.Issuer + " is not a trusted attestation issuer")
	}
	public, err := DecodeCanonicalBase64(base64.StdEncoding, envelope.PublicKey)
	if err != nil || len(public) != ed25519.PublicKeySize {
		return fail("invalid issuer public key")
	}
	signature, err := DecodeCanonicalBase64(base64.StdEncoding, envelope.Signature)
	if err != nil {
		return fail("invalid signature encoding")
	}
	canonical, _ := json.Marshal(claim)
	if !ed25519.Verify(ed25519.PublicKey(public), canonical, signature) {
		return fail("the signature does not cover this claim")
	}
	switch {
	case review.AuthorityAudience == "":
		return fail("the review policy declares no authority_audience, so a claim for any project would satisfy it")
	case review.AuthorityProject == "":
		return fail("the review policy declares no authority_project, so a claim for any project served by this verifier would satisfy it")
	case claim.Audience != review.AuthorityAudience:
		return fail("the claim is addressed to " + claim.Audience + " and this project answers to " + review.AuthorityAudience)
	case claim.Project != review.AuthorityProject:
		return fail("the claim names project " + claim.Project + " and this project is " + review.AuthorityProject)
	case claim.RequestID != r.ID || claim.RequestDigest != r.RequestDigest:
		return fail("the claim binds another request or another version of it")
	case claim.Principal != res.Actor:
		return fail("the claim principal is not the answering actor")
	case claim.Answer != res.Answer:
		return fail("the claim signs another answer")
	case claim.Reason != strings.TrimSpace(res.Reason):
		return fail("the claim does not sign the answer's reason")
	case res.Type != "" && res.Type != ActionEventAnswered && claim.SchemaVersion != 2:
		return fail("lifecycle proof requires claim schema 2")
	case (res.Type == "" || res.Type == ActionEventAnswered) && (claim.SchemaVersion != 1 || claim.Operation != ""):
		return fail("unsupported answer claim schema or operation")
	case claim.SchemaVersion == 2 && (claim.Operation != res.Type || claim.ExpectedRevision != res.ExpectedRevision || claim.IdempotencyKey != res.IdempotencyKey || claim.SuccessorID != res.SuccessorID || claim.SuccessorDigest != res.SuccessorDigest):
		return fail("the lifecycle claim does not bind this operation, revision, idempotency key and successor")
	}
	// The claim's role is the kind of principal (human or agent), as in
	// review authority; the request's role is checked against the policy.
	if (claim.Role == "human") != strings.HasPrefix(claim.Principal, "human:") || (claim.Role != "human" && claim.Role != "agent") {
		return fail("the claim role " + claim.Role + " does not match its principal " + claim.Principal)
	}
	_ = role
	if strings.HasPrefix(claim.Principal, "human:") && !reviewIssuerHoldsGrant(review.HumanAuthorityIssuers, envelope.Issuer, envelope.PublicKey) {
		return fail("issuer " + envelope.Issuer + " is not authorised to assert a human principal")
	}
	issued, err := time.Parse(time.RFC3339, claim.IssuedAt)
	if err != nil {
		return fail("the claim has no valid issued_at")
	}
	if issued.After(latest) {
		return fail("the claim was issued after the answer's acceptance time")
	}
	if claim.ExpiresAt != "" {
		expiry, err := time.Parse(time.RFC3339, claim.ExpiresAt)
		if err != nil || expiry.Before(issued) || expiry.Before(earliest) {
			return fail("the claim is expired or its expiry is unreadable")
		}
	}
	return nil
}

type actionResolutionCheck func(ActionRequestView, ActionResolution, time.Time, bool) (ActionRequestView, ActionEvent, bool, error)

// Resolve the local project against the same federation that authorized the
// request. Keep project lookup lazy for resolutions that do not require it.
type actionResolutionPolicy struct {
	root           string
	files          Files
	project        string
	resolver       *ArtifactResolver
	writeProjectID func() (string, error)
}

func actionResolutionPolicyFor(root string, files Files, binding ProjectBinding) actionResolutionPolicy {
	return actionResolutionPolicy{root: root, files: FilesOrNative(files), project: binding.ProjectID, resolver: binding.Resolver, writeProjectID: ProjectFor(root, files).WriteProjectID}
}

// Dispatch prepares a candidate event. The guarded journal rechecks it
// against the durable history before committing it.
type actionDispatch struct {
	load                   func(string) (ActionRequestView, error)
	writeProjectID         func() (string, error)
	checkResolution        actionResolutionCheck
	appendActionEvent      func(string, ActionEvent, int, time.Time) (ActionRequestView, error)
	verifyFulfillment      fulfillmentVerifier
	fulfillmentEscalations func(ActionRequest, ActionFulfillment, time.Time) ([]string, error)
}

func actionDispatchFor(s ProjectRead) actionDispatch { return actionDispatchInWalk(s, proofWalk{}) }

func actionDispatchInWalk(s ProjectRead, walk proofWalk) actionDispatch {
	return actionDispatch{load: actionHistoryInWalk(s, walk).LoadActionRequest, writeProjectID: ProjectFor(s.Root, s.FS).WriteProjectID,
		checkResolution:   actionResolutionPolicyFor(s.Root, s.FS, s.Federation).prepareActionResolutionAgainst,
		appendActionEvent: actionWritesInWalk(s, walk).appendActionEvent, verifyFulfillment: fulfillmentsInWalk(s, walk).verifyFulfillment, fulfillmentEscalations: fulfillmentsInWalk(s, walk).fulfillmentEscalations}
}
