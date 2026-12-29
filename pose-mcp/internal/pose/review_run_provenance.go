package pose

import (
	"github.com/harne8/pose-mcp/internal/delegation"

	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const reviewRunProofDir = ".pose/review-run-proofs"
const ReviewRunMachineAttested = "machine-attested"

// Native agent executables include their runtime (Claude Code 2.1.318 is
// 337,814,032 bytes). Hash them as a bounded stream; their size is independent
// of the transcript bytes retained as evidence.
const reviewExecutableMaxBytes int64 = 512 * 1024 * 1024

// ModelIdentity is explicitly declared by the executor's protected policy.
// Signing authenticates that declaration, never an independent vendor receipt.
type ModelIdentity struct {
	Principal string `json:"principal"`
	Execution string `json:"execution,omitempty"`
	Vendor    string `json:"vendor"`
	Model     string `json:"model"`
}
type ReviewRunProvenancePolicy struct {
	Trust          string        `json:"trust"`
	Implementation ModelIdentity `json:"implementation"`
}
type ReviewRunProvenance struct {
	ExecutionState        string        `json:"execution_state"`
	PlannedWireDigest     string        `json:"planned_wire_digest"`
	WireBytes             int64         `json:"wire_bytes"`
	WireComplete          bool          `json:"wire_complete"`
	SchemaVersion         int           `json:"schema_version"`
	Project               string        `json:"project"`
	Audience              string        `json:"audience"`
	WorktreeDigest        string        `json:"worktree_digest"`
	Trust                 string        `json:"trust"`
	Implementation        ModelIdentity `json:"implementation"`
	Reviewer              ModelIdentity `json:"reviewer"`
	ConfigDigest          string        `json:"config_digest"`
	CommandTemplateDigest string        `json:"command_template_digest"`
	ArgvDigest            string        `json:"argv_digest"`
	ExecutableDigest      string        `json:"executable_digest"`
	TemplateVersion       string        `json:"template_version"`
	WireDigest            string        `json:"wire_digest"`
	NotesDigest           string        `json:"notes_digest"`
	RawTranscriptDigest   string        `json:"raw_transcript_digest"`
	RawOutputDigest       string        `json:"raw_output_digest"`
	OutputSource          string        `json:"output_source"`
	OutputComplete        bool          `json:"output_complete"`
}
type ReviewRunReference struct {
	RunID   string `json:"run_id"`
	ProofID string `json:"proof_id"`
	// ReviewerLevel is the reviewer level the run's verified proof
	// established when the attestation was recorded: vendor, model,
	// session, or unproved. Schema 2 states it and verification holds it to
	// the level the proof establishes now (batch round 31, N807).
	ReviewerLevel string `json:"reviewer_level,omitempty"`
}
type ReviewRunProofClaim = delegation.ReviewRunProofClaim
type ReviewRunProof = delegation.ReviewRunProof

type ReviewRunAssurance struct {
	DraftDecision    string        `json:"draft_decision"`
	ProofIssuedAt    string        `json:"proof_issued_at"`
	ProofExpiresAt   string        `json:"proof_expires_at,omitempty"`
	State            string        `json:"state"`
	CompleteReview   bool          `json:"complete_review"`
	Assurance        string        `json:"assurance"`
	RunID            string        `json:"run_id"`
	ProofID          string        `json:"proof_id"`
	Issuer           string        `json:"issuer"`
	Reviewer         ModelIdentity `json:"reviewer"`
	Implementation   ModelIdentity `json:"implementation"`
	IdentitySource   string        `json:"identity_source"`
	VendorDifference bool          `json:"vendor_difference"`
	ModelDifference  bool          `json:"model_difference"`
	// ReviewerLevel is the level the run was verified to reach against the
	// bundle it reviewed; set only by that verification (batch round 24,
	// F6).
	ReviewerLevel  string   `json:"reviewer_level,omitempty"`
	OutputComplete bool     `json:"output_complete"`
	Limitations    []string `json:"limitations"`
	// IndependenceAchieved and ImplementationSource disclose what the run
	// achieved against whom: the identity the bundle sealed (detected or
	// declared) or the policy's, for an earlier bundle (spec
	// pose-delegation-routing R8, R11).
	IndependenceAchieved string `json:"independence_achieved,omitempty"`
	ImplementationSource string `json:"implementation_source,omitempty"`
}

var runIdentityComponent = regexp.MustCompile(`^[a-z0-9][a-z0-9._:/@+\-]{0,255}$`)

func normalizeModelIdentity(id ModelIdentity) (ModelIdentity, error) {
	id.Vendor = strings.ToLower(strings.TrimSpace(id.Vendor))
	id.Model = strings.ToLower(strings.TrimSpace(id.Model))
	if !validReviewPrincipal(id.Principal) || strings.TrimSpace(id.Principal) != id.Principal {
		return id, fmt.Errorf("provenance principal must be explicit")
	}
	for _, value := range []string{id.Vendor, id.Model} {
		if !runIdentityComponent.MatchString(value) || value == "unknown" || value == "unspecified" || value == "default" {
			return id, fmt.Errorf("provenance vendor/model baseline is unknown or malformed")
		}
	}
	if id.Execution != "" && (len(id.Execution) > 256 || strings.TrimSpace(id.Execution) != id.Execution || strings.ContainsAny(id.Execution, "\r\n\x00")) {
		return id, fmt.Errorf("invalid implementation execution")
	}
	return id, nil
}

// runImplementationIdentity is the implementation a run of bundle is compared
// with: the identity the bundle sealed, or for a bundle sealed before it
// recorded one, the policy's declaration (spec pose-delegation-routing R4).
// An unknown vendor cannot be the implementation of an attested run; an
// unknown model stays unknown and never establishes a model difference.
func runImplementationIdentity(bundle ReviewBundle, policy *ReviewRunProvenancePolicy) (ModelIdentity, error) {
	if impl := bundle.Payload.Implementation; impl != nil {
		if !knownIdentityPart(impl.Vendor) || impl.Principal == "" {
			return ModelIdentity{}, fmt.Errorf("the bundle records no known implementation vendor; seal it with --lead <vendor>[/<model>]")
		}
		return ModelIdentity{Principal: impl.Principal, Execution: impl.ExecutionDigest, Vendor: impl.Vendor, Model: impl.Model}, nil
	}
	if policy == nil {
		return ModelIdentity{}, fmt.Errorf("provenance implementation is missing")
	}
	return normalizeModelIdentity(policy.Implementation)
}

func knownIdentityPart(v string) bool {
	v = strings.TrimSpace(v)
	return v != "" && v != ImplementationUnknown
}

func validateRunProvenancePolicy(policy ReviewersPolicy) error {
	if policy.Provenance == nil {
		return nil
	}
	if policy.Provenance.Trust != "executor-attested" {
		return fmt.Errorf("provenance requires explicit executor-attested trust")
	}
	// The implementation is read from here only for bundles sealed before
	// they recorded it (spec pose-delegation-routing R4); a policy for later
	// bundles may omit it, but one that declares it declares it whole.
	if policy.Provenance.Implementation != (ModelIdentity{}) {
		id, e := normalizeModelIdentity(policy.Provenance.Implementation)
		if e != nil {
			return e
		}
		if id.Execution == "" {
			return fmt.Errorf("provenance needs implementation execution")
		}
	}
	for name, adapter := range policy.Adapters {
		reviewer, e := normalizeModelIdentity(ModelIdentity{Principal: adapter.Executor, Vendor: adapter.Vendor, Model: adapter.Model})
		if e != nil || !strings.HasPrefix(reviewer.Principal, "agent:") {
			return fmt.Errorf("adapter %s needs an explicit agent executor and known vendor/model", name)
		}
	}
	return nil
}
func prepareRunProvenance(projectRoot string, sourceFS Files, plan DispatchPlan, policy ReviewersPolicy) (*ReviewRunProvenance, error) {
	if policy.Provenance == nil {
		return nil, nil
	}
	if e := validateRunProvenancePolicy(policy); e != nil {
		return nil, e
	}
	review, _, e := loadReviewPolicy(projectRoot, sourceFS)
	if e != nil {
		return nil, e
	}
	if err := runProvenanceProjectBinding(projectRoot, sourceFS, review.AuthorityProject); err != nil {
		return nil, err
	}
	if !validGovernanceProjectID(review.AuthorityProject) || strings.TrimSpace(review.AuthorityAudience) == "" {
		return nil, fmt.Errorf("run provenance needs protected authority_project and authority_audience")
	}
	implementation, e := runImplementationIdentity(plan.Bundle, policy.Provenance)
	if e != nil {
		return nil, e
	}
	reviewer, e := normalizeModelIdentity(ModelIdentity{Principal: plan.Config.Executor, Vendor: plan.Config.Vendor, Model: plan.Config.Model})
	if e != nil {
		return nil, e
	}
	raw, _ := json.Marshal(plan.Config)
	command := plan.Config.Command
	if plan.predecessor != nil && !plan.handoff || plan.thread.continued() {
		command = plan.Config.Resume.Command
	}
	argv, _ := json.Marshal(command)
	return &ReviewRunProvenance{ExecutionState: "not-started", SchemaVersion: 1, Project: review.AuthorityProject, Audience: review.AuthorityAudience, WorktreeDigest: digestBytes([]byte(plan.OriginWorktree)), Trust: policy.Provenance.Trust, Implementation: implementation, Reviewer: reviewer, ConfigDigest: digestBytes(raw), CommandTemplateDigest: digestBytes(argv), TemplateVersion: plan.Brief.TemplateVersion, PlannedWireDigest: digestBytes([]byte(plan.Brief.Text)), NotesDigest: digestBytes([]byte(plan.notes))}, nil
}
func reviewExecutableDigest(path string) (string, error) {
	return reviewExecutableDigestWithin(path, reviewExecutableMaxBytes)
}

func reviewExecutableDigestWithin(path string, maxBytes int64) (string, error) {
	if maxBytes <= 0 || maxBytes > reviewExecutableMaxBytes {
		return "", fmt.Errorf("invalid provenance executable byte bound")
	}
	// Resolve the observed target for hashing; execution retains the selected
	// path spelling so relative and shebang argv0 semantics stay unchanged.
	resolved, e := filepath.EvalSymlinks(path)
	if e != nil {
		return "", e
	}
	info, e := os.Lstat(resolved)
	if e != nil || !info.Mode().IsRegular() || info.Size() < 0 || info.Size() > maxBytes {
		return "", fmt.Errorf("provenance executable is not a bounded regular file")
	}
	f, e := os.Open(resolved)
	if e != nil {
		return "", e
	}
	opened, e := f.Stat()
	if e != nil || !os.SameFile(info, opened) {
		f.Close()
		return "", fmt.Errorf("executable changed while opening")
	}
	hash := sha256.New()
	n, e := io.Copy(hash, io.LimitReader(f, maxBytes+1))
	closeErr := f.Close()
	if e != nil || closeErr != nil || n > maxBytes {
		return "", fmt.Errorf("executable digest could not be read within bound")
	}
	return "sha256:" + hex.EncodeToString(hash.Sum(nil)), nil
}
func reviewRunCanonicalDigest(run ReviewRun) string {
	run.Path, run.SupersededBy = "", ""
	raw, _ := json.Marshal(run)
	return digestBytes(raw)
}
func (s Store) LoadProvenanceReviewRun(id string) (ReviewRun, error) {
	// One allowance for the whole operation (batch round 20, ledger-read-budget N1/N2).
	s = s.WithReviewInventory()
	if strings.HasPrefix(id, "trn-") {
		if _, carrier := governanceReadViewFromFiles(s.fsys()); carrier != nil {
			markGovernanceReadUnknownForProject(s.fsys(), s.Root, carrier.project, carrier.producer, "task-run identity is checked against external task state")
			return ReviewRun{}, fmt.Errorf("invalid provenance run id")
		}
		if (DelegationTasks{Root: s.Root}).IsDelegationTaskRun(id) {
			return ReviewRun{}, ErrDelegationTaskRun(id)
		}
	}
	if !regexp.MustCompile(`^rrn-[0-9a-f]{16}$`).MatchString(id) {
		return ReviewRun{}, fmt.Errorf("invalid provenance run id")
	}
	// The run is found among every record, then read with its own scope's
	// runs, whose transcripts answer for its lineage (spec
	// pose-governance-ledgers-indexed-by-scope D1).
	// A keyed run's scope is the directory it is kept in: no record is read
	// to find it (spec pose-evidence-ledgers-keyed-by-scope R2).
	scope, found := "", false
	var recordLost []string
	if keyed, ok, e := Evidence(s).keyedRunByID(id); e != nil {
		return ReviewRun{}, e
	} else if ok {
		scope, found = keyed.Bundle.Scope, true
	} else {
		all, lost, e := s.reviewRunRecords()
		if e != nil {
			return ReviewRun{}, e
		}
		recordLost = lost
		for _, run := range all {
			if run.RunID == id {
				scope, found = run.Scope, true
				break
			}
		}
	}
	if !found {
		// A record that could not be read may be the one asked for.
		if len(recordLost) > 0 {
			return ReviewRun{}, fmt.Errorf("%w: %v", errReviewRunHistoryIncomplete, recordLost)
		}
		return ReviewRun{}, fmt.Errorf("provenance run not found")
	}
	runs, lost, e := s.ReadReviewRunsOfScope(scope)
	if e != nil {
		return ReviewRun{}, e
	}
	if len(lost) > 0 {
		return ReviewRun{}, fmt.Errorf("%w: %v", errReviewRunHistoryIncomplete, lost)
	}
	for _, run := range runs {
		if run.RunID == id {
			if err := attemptLedgerFor(s).provenanceAttemptLineage(run, runs); err != nil {
				return ReviewRun{}, err
			}
			return run, nil
		}
	}
	return ReviewRun{}, fmt.Errorf("provenance run not found")
}
func runProofSigningBytes(proof ReviewRunProof) []byte { return delegation.SigningBytes(proof) }
func runProofIdentity(proof ReviewRunProof) string     { return delegation.ProofIdentity(proof) }

// runProofPath is where a proof of run is kept: beside the run, keyed or
// in the proofs ledger of before (spec pose-evidence-ledgers-keyed-by-scope R1).
func runProofPath(run ReviewRun, proof string) (string, error) {
	if !regexp.MustCompile(`^rrn-[0-9a-f]{16}$`).MatchString(run.RunID) || !regexp.MustCompile(`^rrp-[0-9a-f]{64}$`).MatchString(proof) {
		return "", fmt.Errorf("invalid run proof reference")
	}
	return path.Join(reviewRunPlaceOf(run).Proofs, proof+".json"), nil
}

// SignReviewRunProof reuses a loaded native issuer; no key or run is rewritten.
// It signs a captured executor statement, never inventing evidence for legacy runs.
func (s Store) SignReviewRunProof(id string, key IssuerKey, ttl time.Duration, now time.Time, apply bool) (ReviewRunProof, error) {
	run, e := s.LoadProvenanceReviewRun(id)
	if e != nil {
		return ReviewRunProof{}, e
	}
	if run.Provenance == nil {
		return ReviewRunProof{}, fmt.Errorf("legacy run has no captured provenance; it cannot be reconstructed")
	}
	if key.private == nil {
		return ReviewRunProof{}, fmt.Errorf("issuer has no loaded native key")
	}
	policy, _, e := loadReviewPolicy(s.Root, s.fsys())
	if e != nil {
		return ReviewRunProof{}, e
	}
	if !reviewIssuerHoldsGrant(policy.TrustedAttestationIssuers, key.Name, key.PublicKey()) {
		return ReviewRunProof{}, fmt.Errorf("run issuer is not pinned for attestations")
	}
	if ttl < 0 || ttl > 365*24*time.Hour {
		return ReviewRunProof{}, fmt.Errorf("run proof TTL must be nonnegative and at most 365 days")
	}
	if why := s.runProofContextConflict(run); why != "" {
		return ReviewRunProof{}, fmt.Errorf("run proof cannot govern: %s", why)
	}
	snapshot, _ := json.Marshal(run.Provenance)
	claim := ReviewRunProofClaim{SchemaVersion: 1, Project: run.Provenance.Project, Audience: run.Provenance.Audience, RunID: run.RunID, RecordDigest: reviewRunCanonicalDigest(run), BundleDigest: run.BundleDigest, Scope: run.Scope, Kind: run.Kind, AttemptID: run.AttemptID, Resumes: run.Resumes, TranscriptDigest: run.TranscriptDigest, OutputDigest: digestBytes([]byte(run.Output)), ProvenanceDigest: digestBytes(snapshot), IssuedAt: now.UTC().Format(time.RFC3339Nano)}
	if ttl > 0 {
		claim.ExpiresAt = now.Add(ttl).UTC().Format(time.RFC3339Nano)
	}
	proof := ReviewRunProof{SchemaVersion: 1, Issuer: key.Name, Algorithm: "ed25519", PublicKey: key.PublicKey(), Claim: claim}
	proof.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(key.private, runProofSigningBytes(proof)))
	proof.ProofID = runProofIdentity(proof)
	if _, e = s.verifyRunProof(proof, run, now); e != nil {
		return ReviewRunProof{}, e
	}
	if apply {
		rel, e := runProofPath(run, proof.ProofID)
		if e != nil {
			return ReviewRunProof{}, e
		}
		if e = publishLedgerJSON(s.Root, rel, proof); e != nil {
			return ReviewRunProof{}, e
		}
	}
	return proof, nil
}

func (s Store) VerifyReviewRunProof(id, proofID string) (ReviewRunAssurance, error) {
	s = s.reviewOperation()
	run, e := s.LoadProvenanceReviewRun(id)
	if e != nil {
		return ReviewRunAssurance{}, e
	}
	rel, e := runProofPath(run, proofID)
	if e != nil {
		return ReviewRunAssurance{}, e
	}
	if _, e = ensureReviewArtifactDirIn(s.fsys(), s.Root, filepath.ToSlash(filepath.Dir(rel)), false); e != nil {
		return ReviewRunAssurance{}, e
	}
	var proof ReviewRunProof
	if e = readLedgerJSONIn(s.fsys(), filepath.Join(s.Root, rel), &proof); e != nil {
		return ReviewRunAssurance{}, e
	}
	if proof.ProofID != proofID {
		return ReviewRunAssurance{}, fmt.Errorf("run proof filename identity differs")
	}
	return s.verifyRunProof(proof, run, reviewClock(s.reviewTime))
}

// VerifyReviewRunProofRecord verifies what a proof of run says about it —
// its signature under a pinned issuer, the project and audience, and the
// exact run record, output, transcript and provenance it binds — without
// asking whether the run still governs its scope or whether its adapter and
// brief are the current ones: a reader of a record kept after its scope
// moved on (spec pose-delegated-review-action-fulfillment, review round 1).
func (s Store) VerifyReviewRunProofRecord(id, proofID string) (string, error) {
	s = s.reviewOperation()
	run, e := s.LoadProvenanceReviewRun(id)
	if e != nil {
		return "", e
	}
	rel, e := runProofPath(run, proofID)
	if e != nil {
		return "", e
	}
	var proof ReviewRunProof
	if e = readLedgerJSONIn(s.fsys(), filepath.Join(s.Root, rel), &proof); e != nil {
		return "", e
	}
	if proof.ProofID != proofID {
		return "", fmt.Errorf("run proof filename identity differs")
	}
	if _, e := verifyRunProofCore(s.Root, s.fsys(), proof, run); e != nil {
		return "", e
	}
	return proof.Issuer, nil
}

// verifyRunProofCore is the part of a proof's verification that is about
// the proof and the run record alone.
func verifyRunProofCore(projectRoot string, sourceFS Files, proof ReviewRunProof, run ReviewRun) (ReviewPolicy, error) {
	fail := func(message string) (ReviewPolicy, error) {
		return ReviewPolicy{}, fmt.Errorf("run provenance: %s", message)
	}
	if proof.SchemaVersion != 1 || proof.Claim.SchemaVersion != 1 || proof.Algorithm != "ed25519" || proof.ProofID != runProofIdentity(proof) {
		return fail("unsupported or rewritten proof")
	}
	policy, _, e := loadReviewPolicy(projectRoot, sourceFS)
	if e != nil {
		return ReviewPolicy{}, e
	}
	if !reviewIssuerHoldsGrant(policy.TrustedAttestationIssuers, proof.Issuer, proof.PublicKey) {
		return fail("issuer is not trusted under current pins")
	}
	public, e := DecodeCanonicalBase64(base64.StdEncoding, proof.PublicKey)
	if e != nil || len(public) != ed25519.PublicKeySize {
		return fail("invalid issuer key")
	}
	signature, e := DecodeCanonicalBase64(base64.StdEncoding, proof.Signature)
	if e != nil || !ed25519.Verify(public, runProofSigningBytes(proof), signature) {
		return fail("signature verification failed")
	}
	c, p := proof.Claim, run.Provenance
	if p == nil || p.SchemaVersion != 1 || run.LedgerVersion != 1 || p.Trust != "executor-attested" {
		return fail("captured executor provenance is absent")
	}
	if err := runProvenanceProjectBinding(projectRoot, sourceFS, policy.AuthorityProject); err != nil {
		return ReviewPolicy{}, err
	}
	if c.Project != policy.AuthorityProject || c.Project != p.Project || c.Audience == "" || c.Audience != policy.AuthorityAudience || c.Audience != p.Audience {
		return fail("project or audience differs from protected policy")
	}
	if c.RunID != run.RunID || c.RecordDigest != reviewRunCanonicalDigest(run) || c.BundleDigest != run.BundleDigest || c.Scope != run.Scope || c.Kind != run.Kind || c.AttemptID == "" || c.AttemptID != run.AttemptID || c.Resumes != run.Resumes || c.TranscriptDigest != run.TranscriptDigest || c.OutputDigest != digestBytes([]byte(run.Output)) {
		return fail("proof does not bind the exact run and output")
	}
	snapshot, _ := json.Marshal(p)
	if c.ProvenanceDigest != digestBytes(snapshot) {
		return fail("captured provenance digest differs")
	}
	return policy, nil
}

func (s Store) verifyRunProof(proof ReviewRunProof, run ReviewRun, now time.Time) (ReviewRunAssurance, error) {
	fail := func(message string) (ReviewRunAssurance, error) {
		return ReviewRunAssurance{}, fmt.Errorf("run provenance: %s", message)
	}
	_, e := verifyRunProofCore(s.Root, s.fsys(), proof, run)
	if e != nil {
		return ReviewRunAssurance{}, e
	}
	c, p := proof.Claim, run.Provenance
	times := &ReviewAuthorityClaim{IssuedAt: c.IssuedAt, ExpiresAt: c.ExpiresAt}
	noteClaimHorizon(s.fsys(), times, now)
	if blocked := reviewClaimTimeBlockers(times, now, 0); len(blocked) > 0 {
		return fail(strings.Join(blocked, "; "))
	}
	end, e := time.Parse(time.RFC3339Nano, run.EndedAt)
	issued, e2 := time.Parse(time.RFC3339Nano, c.IssuedAt)
	if e != nil || e2 != nil || issued.Before(end) {
		return fail("proof predates the ended run")
	}
	if why := s.runProofContextConflict(run); why != "" {
		return fail(why)
	}
	config, found, e := ReviewSettingsFor(s).LoadReviewersPolicyFor(run.Kind)
	if e != nil || !found || config.Provenance == nil {
		return fail("current execution policy is missing")
	}
	adapter, ok := config.Adapters[run.Adapter]
	if !ok {
		return fail("current adapter is missing")
	}
	raw, _ := json.Marshal(adapter)
	if p.ConfigDigest != digestBytes(raw) {
		return fail("adapter configuration differs")
	}
	bundle, e := Evidence(s).LoadReviewBundle(run.BundleID)
	if e != nil {
		return fail("the reviewed bundle cannot be read")
	}
	implementation, e := runImplementationIdentity(bundle, config.Provenance)
	if e != nil || implementation != p.Implementation || config.Provenance.Trust != p.Trust {
		return fail("implementation baseline differs or is unknown")
	}
	reviewer, e := normalizeModelIdentity(ModelIdentity{Principal: adapter.Executor, Vendor: adapter.Vendor, Model: adapter.Model})
	recorded, recordErr := normalizeModelIdentity(ModelIdentity{Principal: p.Reviewer.Principal, Vendor: run.Vendor, Model: run.Model})
	if e != nil || recordErr != nil || recorded != reviewer || reviewer != p.Reviewer {
		return fail("reviewer identity differs or is unknown")
	}
	// The worktree a run was dispatched from is recorded, not required of
	// the reader: a run a CI job or Harne8's Conductor performed in its own
	// checkout of the project verifies in any other, since the project, the
	// audience, the sealed bundle and the brief it binds are the same there
	// (spec pose-delegated-review-action-fulfillment R3, R9; the amendment
	// of 2026-10-28 to the delegation ADR).
	if !validProofDigest(p.WorktreeDigest) {
		return fail("the origin worktree of the run is not recorded")
	}
	brief, e := renderRunBriefMatching(s.renderReviewBriefPinned, run)
	// A batch-head run was sent the section its own record yields (spec
	// pose-batch-review-checks-out-the-batch-head).
	if e == nil {
		brief.Text += reviewBatchSection(run.CheckoutBasis, run.SealedCommit, run.BatchCommits, run.BatchTouched, run.BatchCommitsRange)
	}
	// A handoff run was sent the brief and the section its predecessor's
	// record yields; the verifier derives the same bytes (spec
	// pose-delegation-handoff R4).
	if e == nil && run.HandsOffFrom != "" {
		prior, priorErr := s.LoadProvenanceReviewRun(run.HandsOffFrom)
		if priorErr != nil {
			return fail("the handoff predecessor cannot be read")
		}
		section := recordedHandoffSection((DelegationActivity{Root: s.Root}).ReadDelegationEvents, run, prior)
		if section == "" {
			return fail("handoff section differs from the predecessor's record")
		}
		brief.Text += section
	}
	// The group section was sent to a run that continued another scope's
	// session, in any round; a grouped run that continued its own scope's
	// earlier round, as earlier engines recorded, was sent none (review
	// round 24).
	if e == nil && run.HandsOffFrom == "" && run.Group != "" {
		cross, cerr := crossScopeContinuation(s.reviewRunRecords, run)
		if cerr != nil {
			return fail("the continued run cannot be read")
		}
		if cross {
			brief.Text += reviewGroupSection(run.Group, run.Thread, run.Round)
		}
	}
	if e != nil || brief.Digest != run.BriefDigest || p.PlannedWireDigest != digestBytes([]byte(brief.Text)) || p.TemplateVersion != brief.TemplateVersion || p.NotesDigest != digestBytes([]byte(run.BriefNotes)) {
		return fail("brief/template/notes/transmitted bytes differ")
	}
	command := adapter.Command
	if run.Resumes != "" || run.Thread.continued() {
		if adapter.Resume == nil {
			return fail("resume configuration missing")
		}
		command = adapter.Resume.Command
	}
	raw, _ = json.Marshal(command)
	if p.CommandTemplateDigest != digestBytes(raw) {
		return fail("command template differs")
	}
	if p.WireBytes < 0 || p.WireBytes > int64(len(brief.Text)) {
		return fail("stdin byte count is outside the configured brief")
	}
	switch p.ExecutionState {
	case "started":
		if !validProofDigest(p.ArgvDigest) || !validProofDigest(p.ExecutableDigest) || !validProofDigest(p.RawTranscriptDigest) || !validProofDigest(p.RawOutputDigest) {
			return fail("execution or original-byte digests missing")
		}
		if p.WireDigest != digestBytes([]byte(brief.Text)[:int(p.WireBytes)]) {
			return fail("actual stdin digest differs from transmitted brief prefix")
		}
		if p.WireComplete && (p.WireBytes != int64(len(brief.Text)) || p.WireDigest != p.PlannedWireDigest) {
			return fail("complete stdin claim is inconsistent")
		}
	case "not-started":
		if p.WireBytes != 0 || p.WireComplete || p.WireDigest != "" || run.Status == ReviewRunCompleted || run.Status == ReviewRunInterrupted {
			return fail("unstarted audit claims an executed or transmitted review")
		}
	default:
		return fail("unknown execution observation")
	}
	if run.Status == ReviewRunCompleted && (!p.WireComplete || !p.OutputComplete || strings.TrimSpace(run.Output) == "") {
		return fail("truncated or incomplete draft cannot establish completed review")
	}
	return runAssuranceFrom(run, proof, bundle, implementation, reviewer), nil
}

// runAssuranceFrom is what a verified run says about who reviewed and how independently.
func runAssuranceFrom(run ReviewRun, proof ReviewRunProof, bundle ReviewBundle, implementation, reviewer ModelIdentity) ReviewRunAssurance {
	c, p := proof.Claim, run.Provenance
	decision := draftReviewDecision(run.Output)
	source := "policy"
	if impl := bundle.Payload.Implementation; impl != nil {
		source = impl.Source
	}
	return ReviewRunAssurance{IndependenceAchieved: AchievedIndependence(implementation.Vendor, implementation.Model, reviewer.Vendor, reviewer.Model), ImplementationSource: source, DraftDecision: decision, ProofIssuedAt: c.IssuedAt, ProofExpiresAt: c.ExpiresAt, State: run.Status, CompleteReview: run.Status == ReviewRunCompleted && p.WireComplete && p.OutputComplete && decision != "unknown" && len(run.DraftProblems) == 0, Assurance: ReviewRunMachineAttested, RunID: run.RunID, ProofID: proof.ProofID, Issuer: proof.Issuer, Reviewer: reviewer, Implementation: implementation, IdentitySource: "native-issuer-signed-executor-declaration", VendorDifference: AchievedIndependence(implementation.Vendor, implementation.Model, reviewer.Vendor, reviewer.Model) == IndependenceDifferentVendor, ModelDifference: knownIdentityPart(implementation.Model) && knownIdentityPart(reviewer.Model) && reviewer.Model != implementation.Model, OutputComplete: p.OutputComplete, Limitations: []string{"executor-declaration-not-independent-vendor-receipt", "raw-bytes-hashed-by-executor-redacted-artifacts-retained", ReviewLimitationIssuerTruthfulness, ReviewLimitationCognitive}}
}

// VerifyReviewRunProofAsSealed verifies a signed run proof as the approval it backed was
// given: what the proof and the run record say, and that the record still stands (the run
// completed and complete, not superseded, the persisted record and the transcript intact,
// the bundle it reviewed readable with the digest it recorded). It does not ask whether the
// run still governs the repository as it is now, nor re-render the brief, nor compare the
// current adapter policy: those are the questions of a live scope, and a scope that is done
// keeps the approval it was closed with, as a person's attestation always has (spec
// pose-delegated-approval-survives-routine-drift). The issuer must still hold its pin.
func (s Store) VerifyReviewRunProofAsSealed(id, proofID string) (ReviewRunAssurance, error) {
	s = s.reviewOperation()
	run, e := s.LoadProvenanceReviewRun(id)
	if e != nil {
		return ReviewRunAssurance{}, e
	}
	rel, e := runProofPath(run, proofID)
	if e != nil {
		return ReviewRunAssurance{}, e
	}
	if _, e = ensureReviewArtifactDirIn(s.fsys(), s.Root, filepath.ToSlash(filepath.Dir(rel)), false); e != nil {
		return ReviewRunAssurance{}, e
	}
	var proof ReviewRunProof
	if e = readLedgerJSONIn(s.fsys(), filepath.Join(s.Root, rel), &proof); e != nil {
		return ReviewRunAssurance{}, e
	}
	if proof.ProofID != proofID {
		return ReviewRunAssurance{}, fmt.Errorf("run proof filename identity differs")
	}
	return reviewProofFor(s).verifyRunProofAsSealed(proof, run)
}

func (s reviewProof) verifyRunProofAsSealed(proof ReviewRunProof, run ReviewRun) (ReviewRunAssurance, error) {
	fail := func(message string) (ReviewRunAssurance, error) {
		return ReviewRunAssurance{}, fmt.Errorf("run provenance: %s", message)
	}
	if _, e := verifyRunProofCore(s.root, s.files, proof, run); e != nil {
		return ReviewRunAssurance{}, e
	}
	c, p := proof.Claim, run.Provenance
	end, e := time.Parse(time.RFC3339Nano, run.EndedAt)
	issued, e2 := time.Parse(time.RFC3339Nano, c.IssuedAt)
	if e != nil || e2 != nil || issued.Before(end) {
		return fail("proof predates the ended run")
	}
	if why := s.reviewRunRecordStands(run); why != "" {
		return fail(why)
	}
	bundle, e := s.loadBundle(run.BundleID)
	if e != nil {
		return fail("the reviewed bundle cannot be read")
	}
	recorded, recordErr := normalizeModelIdentity(ModelIdentity{Principal: p.Reviewer.Principal, Vendor: run.Vendor, Model: run.Model})
	if recordErr != nil || recorded != p.Reviewer {
		return fail("reviewer identity differs or is unknown")
	}
	if !validProofDigest(p.WorktreeDigest) {
		return fail("the origin worktree of the run is not recorded")
	}
	switch p.ExecutionState {
	case "started":
		if !validProofDigest(p.ArgvDigest) || !validProofDigest(p.ExecutableDigest) || !validProofDigest(p.RawTranscriptDigest) || !validProofDigest(p.RawOutputDigest) {
			return fail("execution or original-byte digests missing")
		}
		if p.WireComplete && (p.WireBytes < 0 || p.WireDigest != p.PlannedWireDigest) {
			return fail("complete stdin claim is inconsistent")
		}
	case "not-started":
		if p.WireBytes != 0 || p.WireComplete || p.WireDigest != "" || run.Status == ReviewRunCompleted || run.Status == ReviewRunInterrupted {
			return fail("unstarted audit claims an executed or transmitted review")
		}
	default:
		return fail("unknown execution observation")
	}
	if run.Status == ReviewRunCompleted && (!p.WireComplete || !p.OutputComplete || strings.TrimSpace(run.Output) == "") {
		return fail("truncated or incomplete draft cannot establish completed review")
	}
	return runAssuranceFrom(run, proof, bundle, p.Implementation, p.Reviewer), nil
}

// runApprovalAsSealed reports whether a run-backed approval of this bundle is verified as it
// was given: the scope it approved is done.
func runApprovalAsSealed(lifecycleDone scopeCompletionReader, bundle ReviewBundle) bool {
	ref, err := ParseScopeRef(bundle.Payload.Scope.Ref)
	if err != nil {
		return false
	}
	done, err := lifecycleDone(ref)
	return err == nil && done
}

// VerifyReviewRunProofForReading verifies a signed run proof for a reader that reports on a
// run: as it was given when the scope the run reviewed is done, as it is now otherwise. It is
// the question the closeout asks (verifyRunReviewReference), so a reader and the closeout
// cannot disagree about one run (spec pose-verdict-readers-ask-the-sealed-question). On the
// sealed path the expiry of the proof is not asked: it bounds the window in which a proof may
// back a new attestation, and an attestation already given to a done scope stands.
func (s Store) VerifyReviewRunProofForReading(id, proofID string) (ReviewRunAssurance, error) {
	s = s.reviewOperation()
	run, e := s.LoadProvenanceReviewRun(id)
	if e != nil {
		return ReviewRunAssurance{}, e
	}
	bundle, be := Evidence(s).LoadReviewBundle(run.BundleID)
	var assurance ReviewRunAssurance
	if be == nil && runApprovalAsSealed(scopeLifecycleFor(s).scopeLifecycleDone, bundle) {
		assurance, e = s.VerifyReviewRunProofAsSealed(id, proofID)
	} else {
		assurance, e = s.VerifyReviewRunProof(id, proofID)
	}
	// The level is derived against the seal here too, so every signer that
	// labels a run-backed attestation from this reader states the level
	// verification derives: a same-model review in another session is
	// session (batch round 33, N1001).
	if e == nil && be == nil {
		assurance.ReviewerLevel = runLevelAgainstSeal(bundle, run, assurance)
	}
	return assurance, e
}

func validProofDigest(value string) bool {
	return regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(value)
}

// errReviewRunHistoryIncomplete is a run history that could not be read whole.
var errReviewRunHistoryIncomplete = errors.New("run provenance history is incomplete")

func (s reviewProof) verifyRunReviewReference(bundle ReviewBundle, att ReviewAttestation) (ReviewRunAssurance, error) {
	if att.Run == nil {
		return ReviewRunAssurance{}, fmt.Errorf("signed run reference is missing")
	}
	var assurance ReviewRunAssurance
	var e error
	if runApprovalAsSealed(s.lifecycleDone, bundle) {
		assurance, e = s.verifyReviewRunProofAsSealed(att.Run.RunID, att.Run.ProofID)
	} else {
		assurance, e = s.verifyReviewRunProof(att.Run.RunID, att.Run.ProofID)
	}
	if e != nil {
		return assurance, e
	}
	run, e := s.loadProvenanceReviewRun(att.Run.RunID)
	if e != nil {
		return assurance, e
	}
	if run.BundleID != bundle.BundleID || run.BundleDigest != bundle.BundleDigest || run.Scope != bundle.Payload.Scope.Ref || run.Kind != ReviewBriefKindReview || run.Status != ReviewRunCompleted || !assurance.CompleteReview || att.Reviewer != assurance.Reviewer.Principal {
		return assurance, fmt.Errorf("attestation and referenced run context differ")
	}
	// The level is derived against the seal before it is compared: a
	// same-model review in another signed session states session, which
	// the difference flags alone cannot establish (batch round 32, N901).
	assurance.ReviewerLevel = runLevelAgainstSeal(bundle, run, assurance)
	if att.Run.ReviewerLevel != "" && att.Run.ReviewerLevel != RunReviewerLevel(assurance) {
		return assurance, fmt.Errorf("the attestation states reviewer level %s and its run's proof establishes %s", att.Run.ReviewerLevel, RunReviewerLevel(assurance))
	}
	attested, e1 := time.Parse(time.RFC3339Nano, att.AttestedAt)
	ended, e2 := time.Parse(time.RFC3339Nano, run.EndedAt)
	issued, e3 := time.Parse(time.RFC3339Nano, assurance.ProofIssuedAt)
	if e1 != nil || e2 != nil || e3 != nil || ended.After(attested.Add(reviewTimestampPrecision(att.AttestedAt))) || issued.After(attested.Add(reviewTimestampPrecision(att.AttestedAt))) {
		return assurance, fmt.Errorf("run-backed attestation predates its completed run or authenticated run proof")
	}
	draft := draftReviewDecision(run.Output)
	approval := att.Decision == "approved" || att.Decision == "approved-with-reservations"
	if approval && draft != "approved" {
		return assurance, fmt.Errorf("run draft does not support an approval: decision is %s", draft)
	}
	if approval {
		// A draft that does not account for the previous round is never an
		// approval, whatever its decision line says (spec
		// pose-delegated-review-round-protocol R4, R9, D2).
		round, err := s.reviewRoundOf(bundle)
		if err != nil {
			return assurance, err
		}
		// A run is judged against the rounds its brief stated (spec
		// pose-run-verification-pins-brief-inputs R2, D1). Records retained
		// since can add attempts without a finding, which change nothing the
		// reviewer had to account for; a finding they add is still open.
		judged, problems := briefedRoundDraft(round, run.BriefRound, run.Output)
		if len(problems) > 0 {
			return assurance, fmt.Errorf("the run's draft is invalid for round %d: %s", judged.Number, strings.Join(problems, "; "))
		}
	}
	if !approval && (draft != "rejected" && draft != "changes-requested") {
		return assurance, fmt.Errorf("run draft does not support a rejecting attestation: decision is %s", draft)
	}
	if why := runConclusionDiffers(run, bundle, att); why != "" {
		return assurance, fmt.Errorf("the attestation does not state the run's conclusion: %s", why)
	}
	if att.Authority == nil || att.Authority.Role != "agent" || att.Authority.ReviewExecution != run.RunID || att.Authority.ImplementationPrincipal != assurance.Implementation.Principal || att.Authority.ImplementationExecution != assurance.Implementation.Execution {
		return assurance, fmt.Errorf("attestation authority differs from run provenance")
	}
	if assurance.Implementation.Execution == run.RunID {
		return assurance, fmt.Errorf("implementation and review executions are the same")
	}
	if bundle.Payload.Plan.Independence == "different-actor" && !assurance.VendorDifference && !assurance.ModelDifference {
		return assurance, fmt.Errorf("reviewer vendor and model both match the implementation")
	}
	if why := reviewerLevelShortfall(bundle, run, assurance); why != "" {
		return assurance, fmt.Errorf("%s", why)
	}
	if bundle.Payload.Plan.Independence == "mandatory-human" {
		return assurance, fmt.Errorf("machine-attested run cannot satisfy mandatory-human")
	}
	return assurance, nil
}

// runLevelAgainstSeal is the level a verified run reached against the
// session that sealed its bundle: vendor, model, session or "".
func runLevelAgainstSeal(bundle ReviewBundle, run ReviewRun, a ReviewRunAssurance) string {
	sealing := ""
	if impl := bundle.Payload.Implementation; impl != nil {
		sealing = impl.ExecutionDigest
	}
	return AchievedReviewerLevel(a.VendorDifference, a.ModelDifference, run.SessionDigest, sealing)
}

func (s attestationAuthority) runBackedReviewBlockers(bundle ReviewBundle, att ReviewAttestation) []string {
	blockers := s.verifiedAuthorityBlockers(bundle, att)
	if _, e := s.verifyRunReviewReference(bundle, att); e != nil {
		blockers = append(blockers, e.Error())
	}
	return uniqueSorted(blockers)
}

func (s Store) runProofContextConflict(run ReviewRun) string {
	if why := reviewSafetyConflict(run); why != "" {
		return why
	}
	if run.Status == ReviewRunCompleted {
		// A completed run that does not approve is a fact about the bundle it
		// reviewed: its proof needs its own record to stand, not its bundle
		// to be the current subject. An approving one still does (spec
		// pose-review-conclude-ignores-unrelated-local-edits R1).
		if draft, err := ParseReviewDraft(run.Output); err == nil && draft != nil && !reviewDecisionApproves(draft.Decision) {
			return s.ReviewRunRecordStands(run)
		}
		why := s.ReviewRunStillGoverns(run)
		// An approving run of a scope in progress whose approval carries to
		// the bundle the scope prepares now still proves it: only what other
		// scopes changed moved (spec
		// pose-review-approval-carries-over-other-scopes-changes R1).
		// Only the comparison with today's subject is waived: the record,
		// the origin, the persisted inputs and the policy still have to hold
		// (batch round 27, RC-02).
		if why != "" && s.runApprovalCarries(run) {
			beside, _ := reviewProofFor(s).reviewRunGoverns(run, true)
			return beside
		}
		return why
	}
	if why := runTranscriptsFor(s).reviewRunTranscriptIntact(run); why != "" {
		return why
	}
	bundle, e := Evidence(s).LoadReviewBundle(run.BundleID)
	if e != nil {
		return e.Error()
	}
	if bundle.BundleDigest != run.BundleDigest || bundle.Payload.Scope.Ref != run.Scope || !runCheckoutMatches(s.Root, bundle, run.SealedCommit, run.CheckoutBasis) {
		return "run names conflicting sealed inputs"
	}
	return dispatchOriginFor(s).dispatchNoLongerGoverns(DispatchPlan{Bundle: bundle, Brief: ReviewBrief{Scope: run.Scope}, SealedCommit: run.SealedCommit, checkoutBasis: run.CheckoutBasis, batchTouched: run.BatchTouched, PolicyDigest: run.PolicyDigest})
}

func (s reviewAttemptLedger) provenanceAttemptLineage(run ReviewRun, runs []ReviewRun) error {
	if run.AttemptID == "" {
		return fmt.Errorf("run provenance has no reserved attempt")
	}
	attempts, e := readDelegatedReviewAttempts(s.root, s.files, s.inventory, run.BundleID)
	if e != nil {
		return e
	}
	var rootReceipt *reviewAttemptReceipt
	budget := reviewInventory(s.files, s.inventory)
	for _, attempt := range attempts {
		receipt, e := s.readReceipt(attempt, budget)
		if e != nil {
			return fmt.Errorf("run provenance attempt history incomplete: %w", e)
		}
		if attempt.AttemptID == run.AttemptID {
			rootReceipt = &receipt
		}
	}
	if rootReceipt == nil {
		return fmt.Errorf("run provenance attempt reservation missing")
	}
	byID := map[string]ReviewRun{}
	for _, r := range runs {
		byID[r.RunID] = r
	}
	current := run
	seen := map[string]bool{}
	for current.continues() != "" {
		if seen[current.RunID] {
			return fmt.Errorf("cyclic provenance continuation")
		}
		seen[current.RunID] = true
		parent, ok := byID[current.continues()]
		if !ok || parent.AttemptID != run.AttemptID {
			return fmt.Errorf("provenance predecessor missing or foreign")
		}
		var receipt reviewAttemptReceipt
		if e := readLedgerJSONBudgetIn(s.files, filepath.Join(s.root, continuationPath(parent.RunID, true)), &receipt, budget); e != nil {
			return e
		}
		if receipt.RunID != current.RunID || receipt.AttemptID != run.AttemptID || receipt.RunDigest != reviewRunCanonicalDigest(current) {
			return fmt.Errorf("provenance continuation receipt does not bind its endpoint")
		}
		current = parent
	}
	if rootReceipt.RunID != current.RunID || rootReceipt.RunDigest != reviewRunCanonicalDigest(current) {
		return fmt.Errorf("provenance attempt receipt does not bind the original endpoint")
	}
	return nil
}

// runProvenanceCommand hashes only bytes accepted by the child's stdin pipe.
// The configured brief is a separate digest; partial writes never claim full
// transmission, and no receipt claims that the vendor actually consumed it.
func runProvenanceCommand(cmd *exec.Cmd, text string, admit ...func() (func(), error)) (digest string, count int64, complete, started bool, runErr error) {
	cmd.Stdin = nil
	stdin, e := cmd.StdinPipe()
	if e != nil {
		return "", 0, false, false, e
	}
	if e = engineEffects().Start(cmd); e != nil {
		stdin.Close()
		return "", 0, false, false, e
	}
	if e = attachReviewProcessTree(cmd); e != nil {
		stdin.Close()
		_ = engineEffects().Wait(cmd)
		return "", 0, false, true, e
	}
	// The run is admitted, registered with its batch, before its brief is
	// written; one that cannot be is not reviewed (batch round 33, runs N1).
	admitRun := func() (func(), error) { return holdBatchReviewProcess(cmd, false) }
	if len(admit) > 0 && admit[0] != nil {
		admitRun = admit[0]
	}
	release, aerr := admitRun()
	defer release()
	if aerr != nil {
		stdin.Close()
		_ = engineEffects().Wait(cmd)
		return "", 0, false, true, aerr
	}
	type result struct {
		digest string
		count  int64
		err    error
	}
	done := make(chan result, 1)
	go func() {
		hash := sha256.New()
		total := int64(0)
		writer := provenanceStdinWriter{write: stdin, record: func(p []byte) { hash.Write(p); total += int64(len(p)) }}
		_, copyErr := io.Copy(writer, strings.NewReader(text))
		done <- result{"sha256:" + hex.EncodeToString(hash.Sum(nil)), total, briefDeliveryError(copyErr, stdin.Close())}
	}()
	runErr = engineEffects().Wait(cmd)
	input := <-done
	if runErr == nil && input.err != nil {
		runErr = fmt.Errorf("review brief delivery incomplete: %w", input.err)
	}
	return input.digest, input.count, input.err == nil && input.count == int64(len(text)), true, runErr
}

// briefDeliveryError judges a delivery by its bytes. Wait closes the pipe once the child has
// exited, so a child that finished first leaves Close nothing to do: every byte was accepted.
func briefDeliveryError(copyErr, closeErr error) error {
	if copyErr != nil {
		return copyErr
	}
	if errors.Is(closeErr, os.ErrClosed) {
		return nil
	}
	return closeErr
}

type provenanceStdinWriter struct {
	write  io.Writer
	record func([]byte)
}

func (w provenanceStdinWriter) Write(p []byte) (int, error) {
	n, e := w.write.Write(p)
	if n > 0 {
		w.record(p[:n])
	}
	return n, e
}

func runProvenanceProjectBinding(projectRoot string, sourceFS Files, project string) error {
	if _, err := sourceFS.Lstat(filepath.Join(projectRoot, InstanceRel(projectRoot, "project.json"))); !os.IsNotExist(err) {
		if _, err := dispatchRegularInputPath(projectRoot, InstanceRel(projectRoot, "project.json")); err != nil {
			return err
		}
	}
	declared, found, err := ReadProjectFileIn(sourceFS, projectRoot)
	if err != nil {
		return err
	}
	if found && declared != project {
		return fmt.Errorf("run provenance protected authority_project differs from declared project identity")
	}
	return nil
}

func resolveProvenanceExecutable(command, worktree string) (string, error) {
	_, hashed, e := provenanceExecutableSelection(command, worktree)
	return hashed, e
}

// Keep the exec path's original relative/symlink spelling: kernels use that
// spelling as a shebang script's $0. Resolve only the hash observation.
func provenanceExecutableSelection(command, worktree string) (selected, hashed string, err error) {
	selected = command
	observed := command
	if !filepath.IsAbs(command) {
		if strings.ContainsAny(command, "/\\") {
			observed = filepath.Join(worktree, command)
		} else {
			selected, err = exec.LookPath(command)
			if err != nil {
				return "", "", err
			}
			observed = selected
		}
	}
	hashed, err = filepath.EvalSymlinks(observed)
	if err != nil {
		return "", "", err
	}
	hashed, err = filepath.Abs(hashed)
	return selected, hashed, err
}

// briefedRoundDraft judges a run's draft against the rounds its brief
// stated, when it recorded them, and otherwise against live (spec
// pose-run-verification-pins-brief-inputs D1). The ledger is not consulted
// again for a run that recorded its rounds: its positional finding ids are
// renumbered by runs retained later, so no live comparison is sound (review
// rounds 1 and 2).
func briefedRoundDraft(live ReviewRound, briefed *ReviewBriefRound, output string) (ReviewRound, []string) {
	if briefed == nil {
		return live, ValidateRoundDraft(live, output)
	}
	round := *pinnedReviewRound(*briefed)
	return round, ValidateRoundDraft(round, output)
}

// runBundleStillGoverns reports whether the run's bundle is still the one a
// carried proof may stand on: not replaced in its lineage, no bundle sealed
// after it attested (or with an unreadable attestation history, which
// attested reports as attested), and no other seal anywhere in the history
// holding today's content, an exact match or one that differs only by its
// implementation identity: that seal governs the content, attested or not
// (batch round 30, C49; batch round 31, Seal).
func runBundleStillGoverns(bundles []ReviewBundle, runBundle string, prepared ReviewBundle, attested func(id string) bool) bool {
	if governing := governingSealedBundle(bundles, prepared); governing != nil && governing.BundleID != runBundle {
		return false
	}
	lineage := reviewBundleLineage(bundles)
	if replacedReviewBundles(lineage)[runBundle] {
		return false
	}
	// The lineage is newest first: every bundle ahead of the run's was
	// sealed after it, and none of those may be attested.
	for _, b := range lineage {
		if b.BundleID == runBundle {
			return true
		}
		if sealedBundleMatches(b, prepared) || attested(b.BundleID) {
			return false
		}
	}
	return false
}

// runApprovalCarries tells whether the bundle an approving run reviewed
// still stands for its scope in progress: the bundle the scope prepares now
// has no blockers and differs only by what other scopes changed.
func (s Store) runApprovalCarries(run ReviewRun) bool {
	ref, err := ParseScopeRef(run.Scope)
	if err != nil || ref.Kind != "spec" {
		return false
	}
	if done, err := scopeLifecycleFor(s).scopeLifecycleDone(ref); err != nil || done {
		return false
	}
	bundle, err := Evidence(s).LoadReviewBundle(run.BundleID)
	if err != nil {
		return false
	}
	prepared, err := s.PrepareReviewBundle(run.Scope)
	if err != nil || len(prepared.Blockers) > 0 {
		return false
	}
	// The carry waives only a subject that drifted: when the scope still
	// prepares the bundle the run reviewed, what failed is not drift, such
	// as a live checkout the ordinary verification refused, and no carry
	// waives it (batch round 34, Nested8).
	// The match is the sealed identity's: a declared implementation the
	// preparation leaves out still matches its seal (batch round 35,
	// Identity9).
	if prepared.BundleDigest != "" && sealedBundleMatches(bundle, prepared) {
		return false
	}
	if !approvalCarriesHere(approvalEvidenceFor(s).approvalCarriesHereWhy, bundle, prepared, reviewedCheckoutOfRun(run, bundle)) {
		return false
	}
	// The proof path keeps the authority checks review verification makes
	// before it carries an approval, read without verifying runs again (a
	// run's proof is what is being judged): the scope's sealed-bundle history
	// read whole, the run's bundle not replaced in its lineage and no later
	// bundle of it attested, and the federated manifest it approved (batch
	// round 28, Carry2Lineage).
	read, err := s.ReadReviewBundles(run.Scope)
	if err != nil || len(read.Coverage.LossesFor(run.Scope)) > 0 {
		return false
	}
	attested := func(id string) bool {
		atts, err := s.ReadReviewAttestations(id)
		return err != nil || len(atts.Coverage.LossesFor(id)) > 0 || len(atts.Attestations) > 0
	}
	if !runBundleStillGoverns(read.Bundles, bundle.BundleID, prepared, attested) {
		return false
	}
	return manifestReaderFor(s).retainedApprovalStands(&bundle, prepared.Payload.FederatedManifest)
}

type reviewProof struct {
	reviewRunRecordStands        func(run ReviewRun) string
	root                         string
	loadBundle                   func(string) (ReviewBundle, error)
	files                        Files
	policyHold                   func(DispatchPlan) string
	lifecycleDone                func(ScopeRef) (bool, error)
	verifyReviewRunProofAsSealed func(id, proofID string) (ReviewRunAssurance, error)
	verifyReviewRunProof         func(id, proofID string) (ReviewRunAssurance, error)
	loadProvenanceReviewRun      func(id string) (ReviewRun, error)
	reviewRoundOf                func(bundle ReviewBundle) (ReviewRound, error)
}

func reviewProofFor(s Store) reviewProof {
	return reviewProof{
		reviewRunRecordStands:        s.ReviewRunRecordStands,
		root:                         s.Root,
		loadBundle:                   Evidence(s).LoadReviewBundle,
		files:                        s.fsys(),
		policyHold:                   dispatchOriginFor(s).dispatchBundleAndPolicyHold,
		lifecycleDone:                scopeLifecycleFor(s).scopeLifecycleDone,
		verifyReviewRunProofAsSealed: s.VerifyReviewRunProofAsSealed,
		verifyReviewRunProof:         s.VerifyReviewRunProof,
		loadProvenanceReviewRun:      s.LoadProvenanceReviewRun,
		reviewRoundOf:                s.ReviewRoundOf,
	}
}
