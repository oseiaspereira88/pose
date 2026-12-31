package pose

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// CloseoutPlan is the ordered, recoverable closeout of one spec (spec
// pose-recoverable-closeout-plan). It is computed from the repository every
// time, so resuming after an interruption is re-planning: steps already
// satisfied by the current state read as done, and nothing is repeated.
//
// The plan automates only mechanical steps — regenerating evidence, indexing,
// sealing, recording criteria answered by sealed evidence, the guarded
// transition. A judgment criterion stays pending until a reviewer answers
// it; the plan never writes that answer. It promises a recoverable
// operation, not a transaction over Git and external processes.
type CloseoutPlan struct {
	LifecycleDone bool                        `json:"lifecycle_done"`
	Verification  *CloseoutState              `json:"verification,omitempty"`
	ReadView      *ReadViewMetadata           `json:"read_view,omitempty"`
	NextAction    string                      `json:"next_action,omitempty"`
	SchemaVersion int                         `json:"schema_version"`
	Scope         string                      `json:"scope"`
	Digest        string                      `json:"digest"`
	Inputs        CloseoutPlanInputs          `json:"inputs"`
	Steps         []CloseoutPlanStep          `json:"steps"`
	BundleID      string                      `json:"bundle_id,omitempty"`
	Pending       []ReviewAttestationPendency `json:"pending,omitempty"`
	Blockers      []string                    `json:"blockers,omitempty"`
	Terminal      bool                        `json:"terminal"`
	// Checkpoint is how the checkpoint of an earlier apply reads, set by the
	// adapter that shows the plan; it is outside the digest.
	Checkpoint *CloseoutCheckpointRead `json:"checkpoint,omitempty"`
}

// CloseoutPlanInputs bind a plan to the state it was computed from.
type CloseoutPlanInputs struct {
	SpecDigest   string `json:"spec_digest"`
	Revision     string `json:"revision"`
	PolicyDigest string `json:"policy_digest"`
	VerifyState  string `json:"verify_state"`
}

// CloseoutPlanStep is one step and its state: done, pending, blocked,
// waiting (on a reviewer), or not-run (no historical execution inferred).
type CloseoutPlanStep struct {
	ID     string `json:"id"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
}

// Closeout step ids, in execution order.
const (
	CloseoutStepContext       = "context"
	CloseoutStepTrace         = "trace"
	CloseoutStepEvidence      = "evidence"
	CloseoutStepIndex         = "index"
	CloseoutStepSeal          = "seal"
	CloseoutStepMechanical    = "mechanical-attestation"
	CloseoutStepJudgment      = "judgment"
	CloseoutStepVerify        = "verify"
	CloseoutStepTransition    = "transition"
	CloseoutStateDone         = "done"
	CloseoutStatePending      = "pending"
	CloseoutStateBlocked      = "blocked"
	CloseoutStateWaiting      = "waiting"
	CloseoutStateNotRun       = "not-run"
	closeoutCheckpointDir     = ".pose/closeout-plans"
	CloseoutPlanSchemaVersion = 1
)

// PlanCloseout computes the plan for a spec scope.
func (s CloseoutPlanner) PlanCloseout(ref string) (CloseoutPlan, error) {
	return s.read(ref)
}

func applyCloseoutPlanReadView(plan *CloseoutPlan, metadata *ReadViewMetadata, scope string, audit governanceReadViewAudit) {
	if metadata == nil {
		return
	}
	copy := *metadata
	copy.Scope = scope
	plan.ReadView = &copy
	if plan.Verification != nil {
		applyCloseoutReadView(plan.Verification, metadata, scope, audit)
	}
	if copy.Freshness == ReadViewFreshnessCurrent {
		return
	}
	if plan.LifecycleDone && plan.Terminal && !governanceReviewAuditChanged(audit) &&
		(plan.Verification == nil || plan.Verification.Terminal) {
		// The plan is verification-only for a completed scope. Retain its
		// historical terminal result with the unknown view attached; no step can
		// use it to perform a new transition.
		return
	}
	plan.Terminal = false
	plan.Blockers = appendUnique(plan.Blockers, "governance read view is unknown; closeout plan inputs were not proven stable")
	plan.NextAction = "verify current governance inputs before closeout for " + scope
	for i := range plan.Steps {
		if plan.Steps[i].ID == CloseoutStepVerify && plan.Steps[i].State != CloseoutStateNotRun {
			plan.Steps[i].State = CloseoutStateBlocked
			plan.Steps[i].Reason = "governance read view is unknown; closeout inputs were not proven stable"
		}
	}
}

// StoppedOnUnstableInputs reports a completed scope whose terminal verification cannot
// proceed because the governance read view is not current: the lifecycle has been
// transitioned, the repository carries the state, and what is unknown is whether the
// inputs read are stable (spec pose-done-spec-keeps-its-sealed-plan R4).
func (p CloseoutPlan) StoppedOnUnstableInputs() bool {
	return p.LifecycleDone && p.ReadView != nil && p.ReadView.Freshness != ReadViewFreshnessCurrent
}

func (s CloseoutPlanner) planCloseout(ref string) (CloseoutPlan, error) {
	scope, err := ParseScopeRef(ref)
	if err != nil {
		return CloseoutPlan{}, err
	}
	if scope.Kind != "spec" {
		return CloseoutPlan{}, fmt.Errorf("pose: the closeout plan (--plan, --apply, --resume) covers spec scopes; a %s scope closes with `pose close %s` and none of those flags, and is read with `pose closeout-check %s`", scope.Kind, ref, ref)
	}
	spec, err := s.spec(scope.Slug)
	if err != nil {
		return CloseoutPlan{}, err
	}
	raw, err := s.files.ReadFile(spec.Path)
	if err != nil {
		return CloseoutPlan{}, err
	}
	plan := CloseoutPlan{SchemaVersion: CloseoutPlanSchemaVersion, Scope: ref}
	files := s.files
	producer := governanceProducerFromFiles(files, "closeout-plan")
	head, gitErr := captureGovernanceGit(files, s.root, producer, "rev-parse", "--verify", "HEAD")
	if gitErr != nil {
		return CloseoutPlan{}, gitErr
	}
	plan.Inputs = CloseoutPlanInputs{SpecDigest: digestHex(raw), Revision: strings.TrimSpace(string(head)), PolicyDigest: directoryDigestIn(s.files, InstancePath(s.root, "policy"))}
	step := func(id, state, reason string) {
		plan.Steps = append(plan.Steps, CloseoutPlanStep{ID: id, State: state, Reason: reason})
	}

	if spec.Status == "done" {
		state, err := s.state(ref)
		if err != nil {
			return plan, err
		}
		plan.LifecycleDone = true
		plan.Verification = &state
		plan.Terminal = state.Terminal
		plan.Blockers = append([]string{}, state.Blockers...)
		plan.NextAction = state.NextAction
		plan.BundleID = state.Review.BundleID
		step(CloseoutStepContext, CloseoutStateDone, "current scope and applicable contract read")
		for _, id := range []string{CloseoutStepTrace, CloseoutStepEvidence, CloseoutStepIndex, CloseoutStepSeal, CloseoutStepMechanical, CloseoutStepJudgment} {
			step(id, CloseoutStateNotRun, "no historical execution is inferred from lifecycle done; see verification basis and limitations")
		}
		if state.Terminal {
			plan.Inputs.VerifyState = "terminal-verified"
			step(CloseoutStepVerify, CloseoutStateDone, "applicable terminal verifier passed in this query")
		} else {
			plan.Inputs.VerifyState = "terminal-blocked"
			step(CloseoutStepVerify, CloseoutStateBlocked, strings.Join(state.Blockers, "; ")+"; "+state.NextAction)
		}
		step(CloseoutStepTransition, CloseoutStateDone, "lifecycle is already done; no transition executed")
		plan.Digest = closeoutPlanDigest(plan)
		return plan, nil
	}
	if spec.Status != "in-progress" {
		step(CloseoutStepContext, CloseoutStateBlocked, "the spec is "+spec.Status+"; only an in-progress spec is closed")
		plan.Blockers = append(plan.Blockers, "spec status is "+spec.Status)
		plan.Digest = closeoutPlanDigest(plan)
		return plan, nil
	}
	// A spec closes ahead of its local spec dependencies that are not done:
	// its own approval is what the close needs, and the context step records
	// each dependency it closes ahead of (spec
	// pose-approval-outlives-other-specs-changes R3, which replaces the close
	// rule of pose-settings-and-deferred-gates-mode R6).
	ahead := ""
	if open := s.openDependencies(*spec); len(open) > 0 {
		ahead = "closes ahead of its spec dependencies that are not done: " + strings.Join(open, ", ")
	}
	dirty, gitErr := s.ungeneratedChanges(scope.Slug, plan.Inputs.Revision)
	if gitErr != nil {
		return CloseoutPlan{}, gitErr
	}
	if len(dirty) > 0 {
		step(CloseoutStepContext, CloseoutStateBlocked, "uncommitted changes outside generated paths ("+strings.Join(dirty, ", ")+"): evidence sealed now would not describe a commit")
		plan.Blockers = append(plan.Blockers, "commit or discard the working-tree changes before closing")
		plan.Digest = closeoutPlanDigest(plan)
		return plan, nil
	}
	step(CloseoutStepContext, CloseoutStateDone, ahead)
	if _, findings, historyErr := s.amendments(*spec); historyErr != nil || len(findings) > 0 {
		reason := strings.Join(findings, "; ")
		if historyErr != nil {
			reason = historyErr.Error()
		}
		reason = "amendment history: " + reason
		step(CloseoutStepTrace, CloseoutStateBlocked, reason)
		plan.Blockers = append(plan.Blockers, reason)
		plan.NextAction = "inspect amendment history and explicitly acknowledge or repair it before closing " + ref
		plan.Digest = closeoutPlanDigest(plan)
		return plan, nil
	}

	// The exit gate comes before sealing: completing the trace edits the spec,
	// which would supersede a bundle sealed first (spec
	// pose-quickstart-real-lifecycle).
	if blockers := RequirementTraceCloseoutBlockers(string(raw)); len(blockers) > 0 {
		reason := "requirement trace incomplete: " + strings.Join(blockers, "; ") + " — declare each under `### Requirement trace`, e.g. `- R1 [satisfied] test:<TestName>`, or [waived: <reason>] / [withdrawn: <reason>], and commit"
		step(CloseoutStepTrace, CloseoutStateBlocked, reason)
		plan.Blockers = append(plan.Blockers, reason)
		plan.Digest = closeoutPlanDigest(plan)
		return plan, nil
	}
	step(CloseoutStepTrace, CloseoutStateDone, "")

	verification, err := s.verify(ref)
	if err != nil {
		return plan, err
	}
	plan.Inputs.VerifyState = verification.State
	if verification.Bundle != nil {
		plan.BundleID = verification.Bundle.BundleID
	}
	sealedOK := func(reason string) {
		step(CloseoutStepEvidence, CloseoutStateDone, reason)
		step(CloseoutStepIndex, CloseoutStateDone, reason)
		step(CloseoutStepSeal, CloseoutStateDone, reason)
	}
	switch verification.State {
	case "ready-to-close", "closed":
		sealedOK("a current sealed bundle exists")
		step(CloseoutStepMechanical, CloseoutStateDone, "an approved attestation exists")
		step(CloseoutStepJudgment, CloseoutStateDone, "an approved attestation exists")
		step(CloseoutStepVerify, CloseoutStateDone, "")
	case "ready-for-review":
		sealedOK("a current sealed bundle exists")
		prepared, prepErr := s.prepare(plan.BundleID, "agent:closeout-plan", engineEffects().Now())
		switch {
		case prepErr != nil:
			step(CloseoutStepMechanical, CloseoutStateBlocked, prepErr.Error())
			plan.Blockers = append(plan.Blockers, prepErr.Error())
		case len(prepared.Pending) > 0:
			plan.Pending = prepared.Pending
			step(CloseoutStepMechanical, CloseoutStateWaiting, "mechanical criteria are recorded together with the judgment in one attestation")
			step(CloseoutStepJudgment, CloseoutStateWaiting, fmt.Sprintf("%d criterion/criteria need a reviewer's conclusion; the plan never writes it", len(prepared.Pending)))
		default:
			step(CloseoutStepMechanical, CloseoutStatePending, "every required criterion is answered by sealed evidence")
			step(CloseoutStepJudgment, CloseoutStateDone, "no judgment criterion is pending")
		}
		step(CloseoutStepVerify, CloseoutStatePending, "")
	case "ready-to-seal":
		step(CloseoutStepEvidence, CloseoutStateDone, "the prepared bundle has no blocker")
		step(CloseoutStepIndex, CloseoutStateDone, "the prepared bundle has no blocker")
		step(CloseoutStepSeal, CloseoutStatePending, "")
		step(CloseoutStepMechanical, CloseoutStatePending, "")
		step(CloseoutStepJudgment, CloseoutStatePending, "known after sealing")
		step(CloseoutStepVerify, CloseoutStatePending, "")
	case "changes-requested":
		sealedOK("")
		step(CloseoutStepMechanical, CloseoutStateBlocked, "the latest review requested changes; remediate and seal a superseding bundle")
		plan.Blockers = append(plan.Blockers, verification.Blockers...)
	default:
		// needs-validation, superseded, or a prepared bundle with blockers:
		// regenerate the evidence, index it and seal.
		reason := "the prepared bundle reports: " + strings.Join(verification.Blockers, "; ")
		step(CloseoutStepEvidence, CloseoutStatePending, reason)
		step(CloseoutStepIndex, CloseoutStatePending, "change sets and evidence must be in the index before sealing")
		step(CloseoutStepSeal, CloseoutStatePending, "")
		step(CloseoutStepMechanical, CloseoutStatePending, "")
		step(CloseoutStepJudgment, CloseoutStatePending, "known after sealing")
		step(CloseoutStepVerify, CloseoutStatePending, "")
	}
	step(CloseoutStepTransition, CloseoutStatePending, "")
	plan.Digest = closeoutPlanDigest(plan)
	return plan, nil
}

func closeoutPlanDigest(plan CloseoutPlan) string {
	plan.Digest, plan.Checkpoint = "", nil
	digest, _ := digestJSON(plan)
	return digest
}

// NextCloseoutStep is the first step that is not done.
func (p CloseoutPlan) NextCloseoutStep() (CloseoutPlanStep, bool) {
	for _, st := range p.Steps {
		if st.State != CloseoutStateDone && st.State != CloseoutStateNotRun {
			return st, true
		}
	}
	return CloseoutPlanStep{}, false
}

// ungeneratedChanges lists working-tree changes outside the paths the plan
// itself writes.
func (s CloseoutPlanner) ungeneratedChanges(slug, head string) ([]string, error) {
	files := s.files
	producer := governanceProducerFromFiles(files, "closeout-plan")
	paths, err := gitChangedPathsGovernedIn(files, s.root, producer)
	if err != nil {
		return nil, err
	}
	hidden, err := gitMaterializedChangesForIn(files, s.root, head, nil, producer)
	if err != nil {
		return nil, err
	}
	paths = append(paths, hidden...)
	// A bundle or attestation Git ignores is outside history as much as an
	// untracked one, and status does not list it: it is inventoried too, so
	// an approval never counts before it is committed (spec
	// pose-close-orders-the-batch-records R1; batch round 30, C11Gate).
	// Only a directory that exists is named: Git warns on stderr about a
	// missing one, as a fresh layout-2 instance has before its first bundle,
	// and a warning is a failed capture (spec pose-instance-layout-switch R1).
	pathspecs := []string{}
	for _, dir := range []string{"review-bundles", "review-attestations"} {
		if info, err := files.Lstat(InstancePath(s.root, dir)); err == nil && info.IsDir() {
			pathspecs = append(pathspecs, InstanceRel(s.root, dir)+"/")
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	// Bundles and attestations kept by scope are inventoried the same way
	// (spec pose-evidence-ledgers-keyed-by-scope R1).
	if info, err := files.Lstat(filepath.Join(s.root, filepath.FromSlash(KeyedEvidenceRoot))); err == nil && info.IsDir() {
		pathspecs = append(pathspecs, ":(glob)"+KeyedEvidenceRoot+"/**/"+keyedBundleFile, ":(glob)"+KeyedEvidenceRoot+"/**/"+keyedAttestationsSubdir+"/*.json")
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var ignored []byte
	if len(pathspecs) > 0 {
		ignored, err = captureGovernanceGit(files, s.root, producer, append([]string{"ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--"}, pathspecs...)...)
		if err != nil {
			return nil, err
		}
	}
	for _, path := range strings.Split(string(ignored), "\x00") {
		if path != "" {
			paths = append(paths, path)
		}
	}
	trackedChanges := map[string]bool{}
	for _, path := range hidden {
		trackedChanges[path] = true
	}
	policy, err := LoadDeliveryPolicyIn(s.files, s.root)
	if err != nil {
		return nil, err
	}
	// An attestation outside history is an approval input only when this
	// scope's own close wrote it; any other must be committed first, so the
	// transition never rests on a record the worktree alone carries (batch
	// round 15, close-orders N1).
	ownAttestations := map[string]bool{}
	if read := s.inspect("spec:" + slug); read.State == CheckpointValid && read.Checkpoint != nil {
		for _, path := range read.Checkpoint.Attestations {
			// Named by the checkpoint is not enough: the record must still
			// hold the bytes the close wrote (batch round 20, N301).
			// Matching bytes show equality with the checkpoint, which the
			// worktree can edit too: the record must also be what the
			// mechanical attestation of this scope's bundle produces, read
			// again from the sealed bundle (batch round 28,
			// Close9InputAuthority). Any other approval is committed first.
			if want := read.Checkpoint.AttestationDigests[path]; want != "" && CloseoutAttestationDigest(s.root, path) == want && s.mechanical(path, slug) {
				ownAttestations[path] = true
			}
		}
	}
	ownBundles := map[string]bool{}
	if read := s.inspect("spec:" + slug); read.State == CheckpointValid && read.Checkpoint != nil {
		for path, want := range read.Checkpoint.BundleDigests {
			if want == "" || CloseoutAttestationDigest(s.root, path) != want {
				continue
			}
			if rec, ok := EvidenceRecordOf(path); !ok || rec.Kind != EvidenceBundle {
				continue
			} else if b, err := s.bundle(rec.ID); err == nil && b.Payload.Scope.Ref == "spec:"+slug {
				ownBundles[path] = true
			}
		}
	}
	isRecord := func(path, kind string) bool {
		rec, ok := EvidenceRecordOf(path)
		return ok && rec.Kind == kind
	}
	dirty := []string{}
	seen := map[string]bool{}
	for _, path := range paths {
		// The lifecycle owner file is operational state of this exact spec.
		if path == InstanceRel(s.root, "starts/")+"."+slug+".lock" {
			continue
		}
		if IsPublisherStaging(path) {
			continue
		}
		// Another scope's closeout checkpoint is the operational state of
		// that close, never evidence of this one: it does not keep this
		// scope from closing (batch round 20). This scope's own checkpoint
		// stays guarded.
		if name, ok := strings.CutPrefix(path, InstanceRel(s.root, closeoutCheckpointDir)+"/"); ok && !strings.Contains(name, "/") && strings.HasPrefix(name, "spec-") && strings.HasSuffix(name, ".json") && name != "spec-"+slug+".json" {
			continue
		}
		// The producers' outputs are named in the layout-1 vocabulary (spec
		// pose-instance-layout-docs-and-scaffold).
		// Only the active layout's own output path is a generated output;
		// the other layout's spelling of it is not (batch review F8).
		generated := ResolveInstanceRef(s.root, LayoutV1Path(path)) == path && closeoutProducedPath(LayoutV1Path(path), slug, LayoutV1Path(policy.ResultsPath), trackedChanges[path])
		if generated && (isRecord(path, EvidenceAttestation) || strings.HasPrefix(path, InstanceRel(s.root, "review-attestations/"))) && !ownAttestations[path] {
			generated = false
		}
		if generated && (isRecord(path, EvidenceBundle) || strings.HasPrefix(path, InstanceRel(s.root, "review-bundles/"))) && !ownBundles[path] {
			generated = false
		}
		if generated {
			_, err := dispatchRegularInputPath(s.root, path)
			generated = err == nil
		}
		if generated && strings.HasPrefix(path, InstanceRel(s.root, "indexes/generations/")) {
			view := s.index()
			generated = false
			if view.Status == IndexGenerationCurrent && strings.HasPrefix(path, InstanceRel(s.root, "indexes/generations/")+view.Descriptor.GenerationID+"/") {
				name := filepath.Base(path)
				if file, found := view.Descriptor.File(name); found {
					raw, readErr := s.files.ReadFile(filepath.Join(s.root, filepath.FromSlash(path)))
					generated = readErr == nil && sha256Prefixed(raw) == file.SHA256
				}
			}
		}
		if !generated && !seen[path] {
			dirty = append(dirty, path)
			seen[path] = true
		}
	}
	observedHead, err := captureGovernanceGit(files, s.root, producer, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(observedHead)) != head {
		return nil, &GitSnapshotError{"HEAD coherence", fmt.Errorf("HEAD changed during closeout observation; retry with the current inputs")}
	}
	return dirty, nil
}

// Each exception names the actual producer's output, never an entire tree.
// Evidence and attestations already in HEAD are immutable even while closing.
func closeoutProducedPath(path, slug, resultsPath string, trackedChange bool) bool {
	if path == filepath.ToSlash(filepath.Join(closeoutCheckpointDir, "spec-"+slug+".json")) {
		return true
	}
	if resultsPath != "" && path == resultsPath {
		return true
	}
	for _, name := range append(append([]string{}, IndexGenerationFiles...), indexDescriptorName) {
		if path == ".pose/indexes/"+name {
			return true
		}
	}
	parts := strings.Split(path, "/")
	if len(parts) == 5 && parts[0] == ".pose" && parts[1] == "indexes" && parts[2] == indexGenerationsDir && strings.HasPrefix(parts[3], "gen-") {
		id := strings.TrimPrefix(parts[3], "gen-")
		valid := len(id) == 16
		for _, c := range id {
			valid = valid && strings.ContainsRune("0123456789abcdef", c)
		}
		if valid && !trackedChange {
			for _, name := range IndexGenerationFiles {
				if parts[4] == name {
					return true
				}
			}
		}
	}
	if trackedChange {
		return false
	}
	// A bundle or attestation kept by scope is one too, when it is new (spec
	// pose-evidence-ledgers-keyed-by-scope R1).
	if rec, ok := EvidenceRecordOf(path); ok && rec.Keyed {
		return rec.Kind == EvidenceBundle || rec.Kind == EvidenceAttestation
	}
	for prefix, idPrefix := range map[string]string{".pose/review-bundles/": "rvb-", ".pose/review-attestations/": "rva-"} {
		if !strings.HasPrefix(path, prefix) {
			continue
		}
		name := strings.TrimPrefix(path, prefix)
		if !strings.HasPrefix(name, idPrefix) || !strings.HasSuffix(name, ".json") {
			return false
		}
		id := strings.TrimSuffix(strings.TrimPrefix(name, idPrefix), ".json")
		if len(id) != 16 {
			return false
		}
		for _, c := range id {
			if !strings.ContainsRune("0123456789abcdef", c) {
				return false
			}
		}
		return true
	}
	return false
}

// CloseoutCheckpoint records how far an apply got, so an interrupted run is
// visible and its resume reports where it continues.
type CloseoutCheckpoint struct {
	SchemaVersion int      `json:"schema_version"`
	Scope         string   `json:"scope"`
	StartedAt     string   `json:"started_at"`
	PlanDigest    string   `json:"plan_digest"`
	Completed     []string `json:"completed"`
	LastError     string   `json:"last_error,omitempty"`
	// Attestations are the attestation records this close wrote itself
	// (its mechanical attestation): the only uncommitted attestations its
	// clean-tree gate admits (batch round 15, close-orders N1).
	Attestations []string `json:"attestations,omitempty"`
	// AttestationDigests bind each of those records to the bytes the close
	// wrote: a path the checkpoint names admits only that content (batch
	// round 20, close-orders N301).
	AttestationDigests map[string]string `json:"attestation_digests,omitempty"`
	// BundleDigests are the review bundles this close sealed itself, by
	// path and bytes: the only uncommitted bundles its clean-tree gate
	// admits; any other fresh bundle is a review input committed first
	// (batch round 28, Close9BundleGate).
	BundleDigests map[string]string `json:"bundle_digests,omitempty"`
	// OutputDigests are the evidence outputs this close's evidence and
	// index steps wrote, by path and bytes: a later invocation that stops
	// before its commit marker still owns them (batch round 28,
	// Close9OtherDirty, the resume after a reviewer stop).
	OutputDigests map[string]string `json:"output_digests,omitempty"`
}

// isMechanicalAttestationOf tells whether the attestation record at rel is
// the mechanical attestation of a sealed bundle of spec slug: the content the
// engine's own automatic attestation produces for that bundle and reviewer at
// that time, criterion by criterion, with no pendency left.
func (s reviewPreparation) isMechanicalAttestationOf(rel, slug string) bool {
	id := strings.TrimSuffix(filepath.Base(rel), ".json")
	att, err := s.loadAttestation(id)
	if err != nil || att.Envelope != nil || att.Run != nil || att.Authority != nil || len(att.ReusedFrom) > 0 || att.Supersedes != "" {
		return false
	}
	bundle, err := s.loadBundle(att.BundleID)
	if err != nil || bundle.Payload.Scope.Ref != "spec:"+slug || bundle.BundleDigest != att.BundleDigest {
		return false
	}
	at, err := time.Parse(time.RFC3339Nano, att.AttestedAt)
	if err != nil {
		return false
	}
	want, pending, err := s.prepareReviewAttestation(att.BundleID, att.Reviewer, at)
	if err != nil || len(pending) > 0 {
		return false
	}
	pick := func(a ReviewAttestation) []any {
		return []any{a.BundleID, a.BundleDigest, a.Reviewer, a.Decision, a.Limitations, a.Criteria, a.Tools, a.EvidenceRefs, a.Findings}
	}
	x, ex := json.Marshal(pick(att))
	y, ey := json.Marshal(pick(want))
	return ex == nil && ey == nil && bytes.Equal(x, y)
}

// CloseoutAttestationDigest is the digest a checkpoint binds an attestation
// record by, or "" when the record cannot be read.
//
// rel comes from a checkpoint the worktree can edit: it is read only as a
// bounded regular file inside root, never through a link out of it, and a
// FIFO or a device is never opened (batch round 30, C11Read).
func CloseoutAttestationDigest(root, rel string) string {
	local := filepath.FromSlash(rel)
	if !filepath.IsLocal(local) {
		return ""
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return ""
	}
	info, err := r.Lstat(local)
	r.Close()
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	raw, err := ReadRegularFileBounded(filepath.Join(root, local), info, closeoutRecordMaxBytes)
	if err != nil {
		return ""
	}
	return sha256Prefixed(raw)
}

// closeoutRecordMaxBytes bounds a record a checkpoint names.
const closeoutRecordMaxBytes = 64 << 20

func closeoutCheckpointPath(root, ref string) string {
	return filepath.Join(InstancePath(root, closeoutCheckpointDir), strings.ReplaceAll(ref, ":", "-")+".json")
}

// States of a closeout checkpoint (spec pose-journal-checkpoint-and-lock-recovery R3).
const (
	CheckpointAbsent      = "absent"      // no apply was interrupted
	CheckpointValid       = "valid"       // reads, supported, of this scope
	CheckpointCorrupt     = "corrupt"     // does not read as a checkpoint of this scope
	CheckpointUnsupported = "unsupported" // another schema version
	CheckpointUnavailable = "unavailable" // could not be read
)

// CloseoutCheckpointRead is how a checkpoint reads. Only a valid one is
// progress; the others are never taken as absent, because an apply started
// over them would hide what the earlier run left.
type CloseoutCheckpointRead struct {
	CandidateDigest string              `json:"candidate_digest,omitempty"`
	Residue         string              `json:"residue,omitempty"`
	State           string              `json:"state"`
	Path            string              `json:"path"`
	Reason          string              `json:"reason,omitempty"`
	Checkpoint      *CloseoutCheckpoint `json:"recorded,omitempty"`
}

// maxCloseoutCheckpointBytes bounds a checkpoint.
const maxCloseoutCheckpointBytes = 1 << 20

// InspectCloseoutCheckpoint reads the checkpoint of an interrupted apply and
// says whether it is absent, valid, corrupt, unsupported or unavailable. A
// valid checkpoint names this scope, a plan digest, a start time and only
// known steps, each once. It is a record of progress, not a receipt: the plan
// is computed from the repository, and a completed step the repository does
// not reflect is a conflict for the adapter to report (R5).
func (s CheckpointService) InspectCloseoutCheckpoint(ref string) CloseoutCheckpointRead {
	return inspectCloseoutCheckpoint(s.root, ref, false)
}

func inspectCloseoutCheckpoint(projectRoot string, ref string, requireOwner bool) CloseoutCheckpointRead {
	path := closeoutCheckpointPath(projectRoot, ref)
	read := CloseoutCheckpointRead{Path: filepath.ToSlash(filepath.Join(closeoutCheckpointDir, filepath.Base(path)))}
	fail := func(state, reason string) CloseoutCheckpointRead {
		read.State, read.Reason = state, reason
		return read
	}
	scope, err := ParseScopeRef(ref)
	if err != nil || scope.Kind != "spec" || ref != "spec:"+scope.Slug {
		return fail(CheckpointCorrupt, "invalid checkpoint scope")
	}
	read.Path = InstanceRel(projectRoot, closeoutCheckpointDir) + "/" + filepath.Base(path)
	dir, err := OpenInstanceDir(projectRoot, InstanceRel(projectRoot, closeoutCheckpointDir), false)
	if errors.Is(err, fs.ErrNotExist) {
		read.State = CheckpointAbsent
		return read
	}
	if err != nil {
		return fail(CheckpointUnavailable, err.Error())
	}
	defer dir.Close()
	raw, info, exists, err := ReadRegularIn(dir, filepath.Base(path), maxCloseoutCheckpointBytes)
	if err != nil {
		if info != nil && (!info.Mode().IsRegular() || info.Size() > maxCloseoutCheckpointBytes) {
			return fail(CheckpointCorrupt, err.Error())
		}
		return fail(CheckpointUnavailable, err.Error())
	}
	if !exists {
		read.State = CheckpointAbsent
		return read
	}
	if requireOwner {
		f, current, _, err := OpenRegularIn(dir, filepath.Base(path), maxCloseoutCheckpointBytes)
		if err != nil || f == nil {
			return fail(CheckpointUnavailable, "checkpoint no longer available")
		}
		defer f.Close()
		if !os.SameFile(info, current) || !ExclusiveResidueFile(f) {
			return fail(CheckpointUnavailable, "exclusive checkpoint ownership required")
		}
	}
	return decodeCloseoutCheckpoint(projectRoot, ref, read.Path, raw)
}

func decodeCloseoutCheckpoint(root, ref, name string, raw []byte) CloseoutCheckpointRead {
	read := CloseoutCheckpointRead{Path: name}
	fail := func(state, reason string) CloseoutCheckpointRead {
		read.State, read.Reason = state, reason
		return read
	}
	var version struct {
		SchemaVersion int `json:"schema_version"`
	}
	if err := json.Unmarshal(raw, &version); err != nil {
		return fail(CheckpointCorrupt, err.Error())
	}
	if version.SchemaVersion != CloseoutCheckpointSchemaVersion {
		return fail(CheckpointUnsupported, fmt.Sprintf("schema_version %d is not supported", version.SchemaVersion))
	}
	var cp CloseoutCheckpoint
	if err := rejectDuplicateJSONKeys(raw, false, true); err != nil {
		return fail(CheckpointCorrupt, err.Error())
	}
	if err := strictJSONBytes(raw, &cp); err != nil {
		return fail(CheckpointCorrupt, err.Error())
	}
	if cp.Scope != ref {
		return fail(CheckpointCorrupt, fmt.Sprintf("it records scope %q", cp.Scope))
	}
	if cp.PlanDigest == "" {
		return fail(CheckpointCorrupt, "it records no plan digest")
	}
	if _, err := time.Parse(time.RFC3339, cp.StartedAt); err != nil {
		return fail(CheckpointCorrupt, "started_at is not an RFC 3339 time")
	}
	seen := map[string]bool{}
	for _, id := range cp.Completed {
		if !closeoutStepIDs[id] || seen[id] {
			return fail(CheckpointCorrupt, fmt.Sprintf("completed step %q is unknown or repeated", id))
		}
		seen[id] = true
	}
	// The records a checkpoint names are the close's own attestations and
	// bundles, under their directories: any other path makes it corrupt
	// before anything reads it (batch round 30, C11Read).
	recordUnder := func(rel, dir string) bool {
		if rec, ok := EvidenceRecordOf(rel); ok && rec.Keyed {
			want := map[string]string{"review-attestations/": EvidenceAttestation, "review-bundles/": EvidenceBundle}[dir]
			return rec.Kind == want && filepath.ToSlash(filepath.Clean(rel)) == rel
		}
		prefix := InstanceRel(root, dir)
		rest, ok := strings.CutPrefix(rel, prefix)
		return ok && rest != "" && !strings.Contains(rest, "/") && filepath.IsLocal(filepath.FromSlash(rel))
	}
	for _, rel := range cp.Attestations {
		if !recordUnder(rel, "review-attestations/") {
			return fail(CheckpointCorrupt, fmt.Sprintf("attestation %q is not a record of review-attestations/", rel))
		}
	}
	for rel := range cp.AttestationDigests {
		if !recordUnder(rel, "review-attestations/") {
			return fail(CheckpointCorrupt, fmt.Sprintf("attestation %q is not a record of review-attestations/", rel))
		}
	}
	for rel := range cp.BundleDigests {
		if !recordUnder(rel, "review-bundles/") {
			return fail(CheckpointCorrupt, fmt.Sprintf("bundle %q is not a record of review-bundles/", rel))
		}
	}
	for rel := range cp.OutputDigests {
		if !filepath.IsLocal(filepath.FromSlash(rel)) {
			return fail(CheckpointCorrupt, fmt.Sprintf("output %q is not a path inside the project", rel))
		}
	}
	read.State, read.Checkpoint = CheckpointValid, &cp
	return read
}

// CloseoutCheckpointSchemaVersion is the schema of CloseoutCheckpoint.
const CloseoutCheckpointSchemaVersion = 1

var closeoutStepIDs = map[string]bool{
	CloseoutStepContext: true, CloseoutStepTrace: true, CloseoutStepEvidence: true, CloseoutStepIndex: true,
	CloseoutStepSeal: true, CloseoutStepMechanical: true, CloseoutStepJudgment: true, CloseoutStepVerify: true,
	CloseoutStepTransition: true,
}

// WriteCloseoutCheckpoint replaces the checkpoint through an exclusive
// temporary file and a rename, so a reader sees the previous checkpoint or
// this one, never part of either. It is not synced: the checkpoint is a
// record of progress the plan does not depend on, not an authoritative
// artifact, so a crash may lose the last update but never presents a torn
// one (R4).
func (s CheckpointService) WriteCloseoutCheckpoint(cp CloseoutCheckpoint) error {
	return s.guard("closeout.checkpoint.write", func(guarded CheckpointService) error {
		return writeCloseoutCheckpoint(guarded.root, guarded.files, cp)
	})
}

func writeCloseoutCheckpoint(projectRoot string, sourceFS Files, cp CloseoutCheckpoint) error {
	if _, err := ensureReviewArtifactDirIn(sourceFS, projectRoot, closeoutCheckpointDir, true); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cp, "", "  ")
	if err != nil {
		return err
	}
	return sourceFS.Publish(closeoutCheckpointPath(projectRoot, cp.Scope), append(raw, '\n'), 0o644, PublishDerived, PublishExpectation{Mode: ExpectAny})
}

// ClearCloseoutCheckpoint removes the checkpoint when the closeout completes
// and reports a removal that failed, so a stale checkpoint is never left
// behind silently. The directory is removed only when it is empty.
func (s CheckpointService) ClearCloseoutCheckpoint(ref string) error {
	return s.guard("closeout.checkpoint.clear", func(guarded CheckpointService) error {
		// A stop on unstable inputs may retire an old checkpoint, but
		// must never unlink a foreign, malformed or shared record.
		read := inspectCloseoutCheckpoint(guarded.root, ref, true)
		if read.State == CheckpointAbsent {
			return nil
		}
		if read.State != CheckpointValid || !checkpointReferencesMatch(guarded.root, *read.Checkpoint) || !sameCheckpoint(inspectCloseoutCheckpoint(guarded.root, ref, true), *read.Checkpoint) {
			return ErrInstanceFileChanged
		}
		return clearCloseoutCheckpoint(guarded.root, guarded.files, ref)
	})
}

func clearCloseoutCheckpoint(projectRoot string, sourceFS Files, ref string) error {
	if err := sourceFS.Remove(closeoutCheckpointPath(projectRoot, ref)); err != nil && !os.IsNotExist(err) {
		return err
	}
	dir := filepath.Join(InstancePath(projectRoot, closeoutCheckpointDir))
	if entries, err := sourceFS.ReadDir(dir); err == nil && len(entries) == 0 {
		_ = sourceFS.Remove(dir)
	}
	return nil
}

// RequirementTraceCloseoutBlockers is the requirement-trace gate lint applies
// to a done spec, for a spec about to become done.
func RequirementTraceCloseoutBlockers(text string) []string {
	trace := ParseRequirementTrace(text)
	blockers := append([]string{}, trace.Errors...)
	for _, id := range trace.Orphans {
		blockers = append(blockers, id+" is traced but not declared in Requirements")
	}
	if trace.HasSection {
		for _, id := range trace.Missing {
			blockers = append(blockers, id+" has no trace entry")
		}
	} else if len(trace.Requirements) > 0 {
		blockers = append(blockers, "no `### Requirement trace` subsection in Validation")
	}
	return blockers
}

// CloseoutBlockingChanges lists the worktree changes that keep the close of
// ref from planning: every change outside the paths the closeout itself
// produces (spec pose-close-orders-the-batch-records R1).
func (s CloseoutPlanner) CloseoutBlockingChanges(ref string) ([]string, error) {
	scope, err := ParseScopeRef(ref)
	if err != nil {
		return nil, err
	}
	files := s.files
	head, err := captureGovernanceGit(files, s.root, governanceProducerFromFiles(files, "closeout-plan"), "rev-parse", "--verify", "HEAD")
	if err != nil {
		return nil, err
	}
	return s.ungeneratedChanges(scope.Slug, strings.TrimSpace(string(head)))
}

// openSpecDependencies lists the local spec dependencies of sp that are not
// done, with their status.
// localSpecDependency is the slug of a dependency that names a spec of this
// project, bare, typed or qualified with this project's id, xref included,
// and "" for a milestone, a roadmap, another project's spec or a malformed
// reference (round 45, F1).
func localSpecDependency(localID string, writeProjectID func() (string, error), raw string) string {
	ref, err := ParseArtifactRef(strings.TrimSpace(raw))
	if err != nil || ref.Kind != "spec" || ref.Milestone != "" || ValidateSlug(ref.Slug) != nil {
		return ""
	}
	if ref.Project == "" {
		return ref.Slug
	}
	project := localID
	if project == "" {
		id, err := writeProjectID()
		if err != nil {
			return ""
		}
		project = id
	}
	if ref.Project != project {
		return ""
	}
	return ref.Slug
}

func (s specDependencyReader) openSpecDependencies(sp Spec) []string {
	open := []string{}
	for _, raw := range sp.DependsOn {
		raw = strings.TrimSpace(raw)
		local := localSpecDependency(s.project, s.writeProjectID, raw)
		if local == "" {
			continue
		}
		dep, err := s.spec(local)
		if err != nil {
			open = append(open, raw+" (unreadable)")
			continue
		}
		if dep.Status != "done" {
			open = append(open, raw+" ("+dep.Status+")")
		}
	}
	return open
}
