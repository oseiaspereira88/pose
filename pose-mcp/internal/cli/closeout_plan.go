package cli

import (
	"github.com/harne8/pose-mcp/internal/core"

	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/harne8/pose-mcp/internal/cli/cliout"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// cmdClosePlan is `pose close spec:<slug> --plan|--apply|--resume` (spec
// pose-recoverable-closeout-plan): the closeout as an ordered, recoverable
// plan. --plan previews; --apply runs every mechanical step in order and stops
// at the first one that needs a person (a judgment criterion) or fails;
// --resume is --apply after an interruption — the plan is recomputed from the
// repository, so done steps are not repeated.
//
// Apply and resume build one posemodel.OperationResult (spec
// pose-cli-mcp-operation-results); --json writes it as the only document on
// stdout and the human renderer reads the same value.
func cmdClosePlan(root string, args []string, stdout, stderr io.Writer) int {
	const usage = "Usage: pose close spec:<slug> --plan [--json] | --apply|--resume [--digest <plan digest>] [--reviewer agent:<id>] [--skip-evidence] [--commit-records <batch spec slug>] [--commit] [--json]"
	ref, mode, digest, reviewer, jsonOutput, skipEvidence := "", "", "", "", false, false
	commitRecords, commitClose, commitRecordsGiven := "", false, false
	refuse := func(reason string) int {
		render(io.Discard, stderr).Failure("pose close: " + reason)
		return usageError(stderr, usage)
	}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--plan", "--apply", "--resume":
			// One mode per call: a second, different mode is refused rather
			// than resolved by its position (R3).
			next := strings.TrimPrefix(args[i], "--")
			if mode != "" && mode != next {
				return refuse("--" + mode + " and --" + next + " are exclusive modes")
			}
			mode = next
		case "--json":
			jsonOutput = true
		case "--skip-evidence":
			skipEvidence = true
		case "--commit":
			commitClose = true
		case "--commit-records":
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
				return refuse("--commit-records needs the batch spec slug its trailer names")
			}
			i++
			commitRecords, commitRecordsGiven = strings.TrimPrefix(strings.TrimSpace(args[i]), "spec:"), true
		case "--digest", "--reviewer":
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
				return refuse(args[i] + " needs a value")
			}
			i++
			if args[i-1] == "--digest" {
				digest = args[i]
			} else {
				reviewer = args[i]
			}
		default:
			if strings.HasPrefix(args[i], "-") || ref != "" {
				return usageError(stderr, usage)
			}
			ref = args[i]
		}
	}
	// The records' trailer is a spec slug, and not the closed spec's own: a
	// commit under it would change the change set the close's evidence names
	// (batch round 14, close F06).
	// The scope is read once, as the parser reads it: the same-slug guard and
	// both trailers name the parsed slug (batch round 15, close-orders N6).
	if scope, perr := posemodel.ParseScopeRef(ref); perr == nil && scope.Kind == "spec" {
		ref = "spec:" + scope.Slug
	}
	// A given option is validated even when empty (close-orders N12).
	if commitRecordsGiven {
		if err := posemodel.ValidateSlug(commitRecords); err != nil {
			return refuse("--commit-records: " + strings.TrimPrefix(err.Error(), "pose: "))
		}
		if strings.TrimPrefix(ref, "spec:") == commitRecords {
			return refuse("--commit-records names the closed spec itself; name the batch's spec, whose trailer the review records go under")
		}
	}
	if ref == "" || mode == "" {
		return usageError(stderr, usage)
	}
	// The plan modes are the closeout of a spec. Any other scope closes by the guarded
	// transition, which takes no mode: say so before anything is read, instead of pointing at
	// the invocation that was just refused.
	if scope, perr := posemodel.ParseScopeRef(ref); perr == nil && scope.Kind != "spec" {
		return refuse("--" + mode + " is the closeout plan of a spec; a " + scope.Kind + " scope closes with `pose close " + ref + "` and no --plan, --apply or --resume (it verifies the gate and names the next closeout), and is read with `pose closeout-check " + ref + "`")
	}
	if mode == "plan" && (digest != "" || reviewer != "" || skipEvidence || commitRecords != "" || commitClose) {
		return refuse("--digest, --reviewer, --skip-evidence, --commit-records and --commit are taken only by --apply and --resume")
	}
	store := cliGovernedStore(root)
	out := render(stdout, stderr)
	if mode == "plan" {
		plan, err := posemodel.CloseoutPlans(store).PlanCloseout(ref)
		if err != nil && jsonOutput {
			return writeOperationFailure(stdout, stderr, "close.plan", ref, "plan-unavailable", "pose close: "+err.Error())
		}
		if err != nil {
			out.Failure("pose close: " + err.Error())
			return 1
		}
		read := posemodel.Checkpoints(store).InspectCloseoutCheckpoint(ref)
		if read.State != posemodel.CheckpointAbsent {
			read.Residue, read.CandidateDigest = posemodel.Checkpoints(store).CheckpointResidue(ref, read)
			plan.Checkpoint = &read
		}
		if jsonOutput {
			return writeJSON(stdout, plan)
		}
		renderCloseoutPlan(out, plan)
		if read.Residue != "" {
			out.Field("closeout_plan.checkpoint_residue", read.Residue)
		}
		switch read.State {
		case posemodel.CheckpointAbsent:
		case posemodel.CheckpointValid:
			if read.Residue == "terminal" {
				out.Field("closeout_plan.checkpoint_next_action", checkpointRecoveryPreview(read.Path))
				break
			}
			if read.Residue == "in-use" || read.Residue == "invalid" {
				out.Field("closeout_plan.checkpoint_next_action", "preserve the checkpoint and recheck ownership and references before retrying")
				break
			}
			out.Field("closeout_plan.interrupted", fmt.Sprintf("an apply started %s completed %s; --resume continues", read.Checkpoint.StartedAt, strings.Join(read.Checkpoint.Completed, ",")))
			if lost := checkpointNotReflected(*read.Checkpoint, plan); len(lost) > 0 {
				out.Field("closeout_plan.checkpoint", "the checkpoint records "+strings.Join(lost, ",")+" as completed and the repository does not reflect them; --resume refuses, `--apply --digest "+plan.Digest+"` applies this plan as a new run")
			}
		default:
			out.Field("closeout_plan.checkpoint", read.State+" "+read.Path+": "+read.Reason)
			out.Field("closeout_plan.checkpoint_next_action", checkpointNextAction(read))
		}
		return 0
	}
	// The review records go into history first, under the batch's trailer:
	// an approval closes a spec only once it is committed, and a commit under
	// the spec's own trailer would change the change set its delivery
	// evidence names (spec pose-close-orders-the-batch-records R2).
	// The records are committed inside the close's write guard, after the
	// plan digest the caller gave is checked against the repository as it
	// stands: no other governed writer runs between, and a stale plan
	// changes no history (batch round 24, N502 and N505).
	recordsCommit, recordsCount := "", 0
	hook := &closeCommitHook{before: func(string) error { return nil }, after: func(string, *posemodel.OperationResult) {}}
	if commitRecords != "" {
		hook.records = func(r string, get func(string) (*posemodel.Spec, error), plans posemodel.CloseoutPlanner) (string, error) {
			headBefore, _ := batchGit(r, "rev-parse", "HEAD")
			commit, records, err := commitReviewRecords(get, plans, r, ref, commitRecords)
			recordsCommit, recordsCount = commit, len(records)
			// The records commit is this command's own: a marker an
			// earlier invocation of this close bound to the head before it
			// follows it, so the outputs that marker recorded stay the
			// close's (batch round 28, Close9ResumeHead).
			if err == nil && commit != "" && commitClose {
				if m, ok, merr := loadCloseCommitMarker(r, ref); merr == nil && ok && m.Head != "" && m.Head == headBefore {
					m.Head = commit
					if serr := saveCloseCommitMarker(r, m); serr != nil {
						return commit, fmt.Errorf("the records were committed in %s, and the close commit marker could not follow them: %w", commit, serr)
					}
				}
			}
			return commit, err
		}
	}
	// The close commits only what it changes itself: whatever was already
	// dirty is not the closeout's (batch round 14, F03). The state before
	// is the one before the first invocation of this close, kept in the Git
	// directory across a resume, so the outputs of earlier steps stay the
	// close's (batch round 24, N501); a transition whose commit failed is
	// committed by the next --commit call (N504).
	var marker closeCommitMarker
	var baseline map[string]string
	var baselineErr error
	commitNote, commitFailed := "", false
	if commitClose {
		hook.before = func(r string) error {
			now, err := dirtyContentsErr(r)
			if err != nil {
				// A state before that cannot be read cannot tell the
				// close's changes from anyone's: nothing runs (batch round
				// 27, N807; round 28, Close9MarkerFailure).
				baselineErr = err
				return fmt.Errorf("the state before the close cannot be read: %w", err)
			}
			head, _ := batchGit(r, "rev-parse", "HEAD")
			m, ok, err := loadCloseCommitMarker(r, ref)
			if err != nil {
				// An unreadable marker is not an absent one: the close it
				// belongs to may have left outputs (Close9MarkerFailure).
				baselineErr = err
				return fmt.Errorf("the close commit marker cannot be read: %w", err)
			}
			if ok && (m.Head == "" || m.Head == head) {
				marker = m
				baseline = marker.invocationBaseline(now)
				return nil
			}
			marker = closeCommitMarker{Ref: ref, DirtyBefore: now, Head: head}
			baseline = now
			if err := saveCloseCommitMarker(r, marker); err != nil {
				// Without its marker a stopped close cannot be resumed
				// safely: the close stops before the transition (N802,
				// Close9MarkerFailure).
				baselineErr = fmt.Errorf("the close commit marker could not be saved: %w", err)
				return baselineErr
			}
			return nil
		}
		hook.after = func(r string, result *posemodel.OperationResult) {
			result.NextAction = resumeKeepsCommit(result.NextAction, ref)
			if baselineErr != nil {
				result.Unconfirmed = append(result.Unconfirmed, posemodel.OperationUncertain{Step: "commit", Reason: baselineErr.Error()})
				commitNote = "not committed: " + baselineErr.Error()
				return
			}
			// The commit an earlier transition owes is read from the
			// repository as well as from the marker: a close stopped after
			// it transitioned, before its marker said so, still owes it
			// (batch round 27, close-orders N802).
			closedNow := false
			for _, effect := range result.Effects {
				if effect.Effect == "spec-closed" {
					closedNow = true
				}
			}
			if !closedNow && !marker.Transitioned && closeTransitionUnpublished(r, ref) {
				// The stopped invocation transitioned and recorded no
				// outputs: nothing tells what it wrote from edits made
				// since in the same directories, so nothing is adopted
				// under the spec's trailer. The close stops for explicit
				// recovery and names what is left (batch round 28, N701
				// and Close9CrashOwnership).
				left, _ := worktreeChanges(r)
				result.Unconfirmed = append(result.Unconfirmed, posemodel.OperationUncertain{Step: "commit", Reason: "a stopped close transitioned " + ref + " without recording its outputs"})
				commitNote = "not committed: a stopped close transitioned " + ref + " without recording its outputs, so what it wrote cannot be told from later edits; review " + strings.Join(left, ", ") + " and commit the close's outputs under POSE-Spec: " + strings.TrimPrefix(ref, "spec:") + " yourself, or restore them and rerun the close from the committed base"
				result.NextAction = commitNote
				// A marker that stays tells the next close a recovery is
				// pending; the operator is told rather than left with stale
				// state (batch round 29, MarkerCleanup).
				if err := removeCloseCommitMarker(r, ref); err != nil {
					result.Unconfirmed = append(result.Unconfirmed, posemodel.OperationUncertain{Step: "commit-marker", Reason: "the close's commit marker could not be removed: " + err.Error()})
					result.NextAction += "; then remove the close's commit marker, which could not be removed: " + err.Error()
				}
				return
			}
			commitNote = commitCloseout(r, ref, baseline, marker.Transitioned, result)
			settleCloseCommitMarker(r, &marker, baseline, commitNote, result)
		}
	}
	// Without --commit or --commit-records nothing is published: no hook is
	// passed, so a terminal verification stays read-only and takes no
	// writer lease (batch round 27, N809).
	var publish *closeCommitHook
	if commitClose || commitRecords != "" {
		publish = hook
	}
	result := applyClosePlanWith(root, store, ref, mode, digest, reviewer, skipEvidence, publish)
	if recordsCommit != "" && !jsonOutput {
		out.Field("closeout_plan.records_committed", fmt.Sprintf("%d review record(s) in %s under POSE-Spec: %s", recordsCount, recordsCommit, commitRecords))
	}
	// The review records are already in history: what is left to commit is
	// the closeout's own outputs (batch round 28, Close9QuickstartCount).
	if recordsCommit != "" && result.Outcome == posemodel.OutcomeCompleted && result.NextAction == closeoutCommitAction {
		result.NextAction = "commit the closeout (spec, index, results) in one commit with its POSE-Spec trailer; the review records are in " + recordsCommit
	}
	if result.Outcome == posemodel.OutcomeBlocked && (result.Step == "" || result.Step == posemodel.CloseoutStepContext) {
		if hint := recordsCommitHint(posemodel.CloseoutPlans(store), root, ref); hint != "" {
			result.NextAction = hint
		}
	}
	if commitClose {
		if commitNote == "" {
			commitNote = "not committed: the close did not run"
		}
		// A close that took effect and could not be committed is not a
		// success of --commit (batch round 14, close-orders F04).
		commitFailed = strings.HasPrefix(commitNote, "not committed")
		if data, ok := result.Data.(*closeApplyData); ok && data != nil {
			data.Commit = commitNote
		} else if result.Data == nil && commitNote != "" {
			result.Data = &closeApplyData{Commit: commitNote}
		}
	}
	if result.Outcome == posemodel.OutcomeWaiting {
		// A stop on another actor is not a failed execution (R8).
		noteCommandUsage(stdout, commandUsageResult{SemanticOutcome: "unknown", ExecutionOutcome: "waiting"})
	}
	if jsonOutput {
		if writeJSON(stdout, result) != 0 {
			return 1
		}
	} else {
		renderClosePlanResult(out, result)
		if commitNote != "" {
			out.Field("closeout_plan.commit", commitNote)
		}
	}
	if code := closePlanExitCode(result); code != 0 || !commitFailed {
		return code
	}
	return 1
}

// resultsSnapshot is the results file as it stood before this run.
type resultsSnapshot struct {
	existed bool
	digest  [32]byte
}

func snapshotResults(root, resultsPath string) resultsSnapshot {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(resultsPath)))
	if err != nil {
		return resultsSnapshot{}
	}
	return resultsSnapshot{existed: true, digest: sha256.Sum256(raw)}
}

// observePublishedResults confirms that this validate run published its
// results by observing the file, never the run's text output (a check's
// own output is replayed there and can say anything): a regular file holding
// a JSON document whose bytes differ from the snapshot taken before the run
// and whose generated_at is not older than the run. A write that failed
// leaves the earlier bytes in place and confirms nothing.
func observePublishedResults(root, resultsPath string, before resultsSnapshot, started time.Time) error {
	target := filepath.Join(root, filepath.FromSlash(resultsPath))
	info, err := os.Stat(target)
	if err != nil {
		return fmt.Errorf("no results were published at %s", resultsPath)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a results file", resultsPath)
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		return fmt.Errorf("%s could not be read back", resultsPath)
	}
	if before.existed && sha256.Sum256(raw) == before.digest {
		return fmt.Errorf("%s still holds the bytes it had before this run", resultsPath)
	}
	var published struct {
		GeneratedAt string `json:"generated_at"`
	}
	if err := json.Unmarshal(raw, &published); err != nil {
		return fmt.Errorf("%s does not hold a JSON document", resultsPath)
	}
	generated, err := time.Parse(time.RFC3339, published.GeneratedAt)
	if err != nil || generated.Before(started.Truncate(time.Second)) {
		return fmt.Errorf("%s was not generated by this run", resultsPath)
	}
	return nil
}

// writeOperationFailure is the failure of a route that supports --json and
// keeps its legacy success document: stdout carries one operation result
// with the typed cause, and stderr the human line (spec
// pose-cli-mcp-operation-results R2).
func writeOperationFailure(stdout, stderr io.Writer, operation, scope, cause, message string) int {
	result := posemodel.NewOperationResult(operation, scope)
	result.Fail(posemodel.OutcomeFailed, "", cause, message)
	render(io.Discard, stderr).Failure(message)
	if writeJSON(stdout, result) != 0 {
		return 1
	}
	return 1
}

// closeApplyData is the payload of a close apply/resume result: the plan as
// the repository stands after this call and, at a judgment, what the
// reviewer needs.
type closeApplyData struct {
	Plan          *posemodel.CloseoutPlan `json:"plan,omitempty"`
	BundleID      string                  `json:"bundle_id,omitempty"`
	EvidenceRefs  []string                `json:"evidence_refs,omitempty"`
	AttestCommand string                  `json:"attest_command,omitempty"`
	// NextCloses names the closes this one left reachable.
	NextCloses []string `json:"next_closes,omitempty"`
	// ReplacedCheckpoint is the checkpoint of an earlier run whose recorded
	// progress the repository no longer reflects, replaced by this run
	// because the caller applied the plan it reviewed.
	ReplacedCheckpoint *posemodel.CloseoutCheckpoint `json:"replaced_checkpoint,omitempty"`
	// Commit is what --commit did: the commit and the paths it left, or why
	// it committed nothing (batch round 14, close-orders F07).
	Commit string `json:"commit,omitempty"`
}

// closeoutEffectSteps are the steps whose completion is an effect in the
// repository; the others are checks the plan re-evaluates.
var closeoutEffectSteps = map[string]bool{
	posemodel.CloseoutStepEvidence: true, posemodel.CloseoutStepIndex: true, posemodel.CloseoutStepSeal: true,
	posemodel.CloseoutStepMechanical: true, posemodel.CloseoutStepTransition: true,
}

// checkpointNotReflected lists the steps a checkpoint records as completed
// whose effect the current plan does not see done. Re-running them would
// replay a step on the word of an editable file (R5).
func checkpointNotReflected(cp posemodel.CloseoutCheckpoint, plan posemodel.CloseoutPlan) []string {
	done := map[string]bool{}
	for _, st := range plan.Steps {
		// A plan stopped at its context evaluates no later step: their
		// effects are unknown, not lost, and the context blocker is what
		// the caller acts on (batch round 15: an uncommitted reviewer
		// attestation read as lost evidence).
		if st.ID == posemodel.CloseoutStepContext && st.State == posemodel.CloseoutStateBlocked {
			return nil
		}
		done[st.ID] = st.State == posemodel.CloseoutStateDone
	}
	var lost []string
	for _, id := range cp.Completed {
		if closeoutEffectSteps[id] && !done[id] {
			lost = append(lost, id)
		}
	}
	return lost
}

func checkpointRecoveryPreview(path string) string {
	return "preserve the checkpoint and preview recovery with `pose storage cleanup --select " + path + " --json`"
}

// checkpointNextAction is the supported next step for a checkpoint that does
// not read: it is inspected and removed by a person, never by the engine.
func checkpointNextAction(read posemodel.CloseoutCheckpointRead) string {
	return "inspect " + read.Path + "; the plan is computed from the repository and does not depend on it, so once it is understood remove it and run the plan again"
}

// closePlanExitCode keeps the documented exit codes: 0 when the call
// completed or had nothing to do, 3 at a judgment, 1 otherwise.
func closePlanExitCode(result posemodel.OperationResult) int {
	switch result.Outcome {
	case posemodel.OutcomeCompleted, posemodel.OutcomeAlreadySatisfied:
		return 0
	case posemodel.OutcomeWaiting:
		return 3
	default:
		return 1
	}
}

// closeStepEffect is the effect a step confirms once the re-planned
// repository reflects it; verify and judgment write nothing.
func closeStepEffect(stepID string) string {
	switch stepID {
	case posemodel.CloseoutStepEvidence:
		return "results-written"
	case posemodel.CloseoutStepIndex:
		return "index-regenerated"
	case posemodel.CloseoutStepSeal:
		return "bundle-sealed"
	case posemodel.CloseoutStepMechanical:
		return "attestation-recorded"
	case posemodel.CloseoutStepTransition:
		return "spec-closed"
	default:
		return ""
	}
}

func applyClosePlan(root string, store posemodel.ProjectRead, ref, mode, digest, reviewer string, skipEvidence bool) posemodel.OperationResult {
	return applyClosePlanWith(root, store, ref, mode, digest, reviewer, skipEvidence, nil)
}

// closeCommitHook runs inside the close's write guard: before is read
// before the close runs, after once it returns, so what the commit selects
// is what the close changed while no other governed writer could (batch
// round 20, close-orders N303).
type closeCommitHook struct {
	// records commits the review records first, inside the guard.
	records func(root string, get func(string) (*posemodel.Spec, error), plans posemodel.CloseoutPlanner) (string, error)
	// before reads the state the commit is measured against; an error
	// stops the close before any step runs (batch round 28,
	// Close9MarkerFailure).
	before func(root string) error
	after  func(root string, result *posemodel.OperationResult)
}

func applyClosePlanWith(root string, store posemodel.ProjectRead, ref, mode, digest, reviewer string, skipEvidence bool, hook *closeCommitHook) posemodel.OperationResult {
	// Only a call with no commit hook is read-only: a --commit recovery
	// publishes a commit and updates its marker, so it takes the write guard
	// even over a scope already done (batch round 26, close-orders N701).
	readOnly := hook == nil
	if hook == nil {
		hook = &closeCommitHook{before: func(string) error { return nil }, after: func(string, *posemodel.OperationResult) {}}
	}
	// Completed scopes are verification-only. A valid terminal read can return
	// before taking a writer lease because this path executes no operation step
	// and publishes no checkpoint or lifecycle transition.
	if plan, err := posemodel.CloseoutPlans(store).PlanCloseout(ref); err == nil && plan.LifecycleDone && readOnly {
		if err := hook.before(root); err != nil {
			result := posemodel.NewOperationResult("close."+mode, ref)
			result.Fail(posemodel.OutcomeFailed, "", "commit-baseline", err.Error()+"; nothing was run")
			return result
		}
		result := applyClosePlanGuarded(root, store, ref, mode, digest, reviewer, skipEvidence)
		hook.after(root, &result)
		return result
	}
	var result posemodel.OperationResult
	ran := false
	err := posemodel.WithCloseoutWriteGuard(store, "closeout.apply", ref, func(guarded posemodel.ProjectRead) error {
		ran = true
		if hook.records != nil {
			// The digest authorizes the repository the caller planned on:
			// checked before the records commit, which then changes it in
			// the way the plan asked (N505).
			if digest != "" {
				if plan, perr := posemodel.CloseoutPlans(guarded).PlanCloseout(ref); perr != nil || plan.Digest != digest {
					result = posemodel.NewOperationResult("close."+mode, ref)
					current := ""
					if perr == nil {
						current = plan.Digest
					}
					result.Fail(posemodel.OutcomeConflict, "", "plan-digest-mismatch", "the repository changed since the plan was computed ("+digest+" → "+current+"); no record was committed")
					result.NextAction = "review the new plan with `pose close " + ref + " --plan`"
					return nil
				}
			}
			commit, rerr := hook.records(guarded.Root, posemodel.Specs(guarded).Get, posemodel.CloseoutPlans(guarded))
			if rerr != nil {
				result = posemodel.NewOperationResult("close."+mode, ref)
				// A commit that landed before a later step failed is in
				// history: the result says so and carries it (batch round
				// 30, C11Report).
				if commit != "" {
					result.Effects = append(result.Effects, posemodel.OperationEffect{Step: "records", Effect: "records-committed", Ref: commit})
					result.Fail(posemodel.OutcomeFailed, "records", "records-committed-close-not-run", rerr.Error())
					// The resume is its own mode: --apply beside it is refused
					// (batch round 31, Recovery12).
					result.NextAction = "the review records are in " + commit + "; correct what stopped the close (" + lastLine(rerr.Error()) + "), then resume with `pose close " + ref + " --resume --commit`"
					return nil
				}
				result.Fail(posemodel.OutcomeFailed, "", "records-not-committed", rerr.Error())
				return nil
			}
			if commit != "" {
				result.Effects = append(result.Effects, posemodel.OperationEffect{Step: "records", Effect: "records-committed", Ref: commit})
				digest = ""
			}
		}
		recordsEffects := result.Effects
		if err := hook.before(guarded.Root); err != nil {
			result = posemodel.NewOperationResult("close."+mode, ref)
			result.Effects = recordsEffects
			result.Fail(posemodel.OutcomeFailed, "", "commit-baseline", err.Error()+"; the spec was not transitioned")
			return nil
		}
		result = applyClosePlanGuarded(guarded.Root, guarded, ref, mode, digest, reviewer, skipEvidence)
		result.Effects = append(recordsEffects, result.Effects...)
		hook.after(guarded.Root, &result)
		return nil
	})
	if err != nil && ran {
		result.Unconfirmed = append(result.Unconfirmed, posemodel.OperationUncertain{Step: "guard", Reason: err.Error()})
		return result
	}
	if err != nil {
		result = posemodel.NewOperationResult("close."+mode, ref)
		result.Fail(posemodel.OutcomeConflict, "guard", "governance-write-guard", err.Error())
		result.NextAction = "retry after the root's current governance writer has finished"
	}
	return result
}

// resumeKeepsCommit carries --commit into the resume command a stopped
// close shows: following it without the flag would transition the spec and
// leave the Git action the caller asked for undone (batch round 15, N14).
func resumeKeepsCommit(next, ref string) string {
	return strings.ReplaceAll(next, "`pose close "+ref+" --resume`", "`pose close "+ref+" --resume --commit`")
}

// closeoutStopLeavesNoCheckpoint reports a stop that is not progress: the verification of
// a scope already done, blocked because the governance read view is not current.
func closeoutStopLeavesNoCheckpoint(plan posemodel.CloseoutPlan, step posemodel.CloseoutPlanStep) bool {
	return step.ID == posemodel.CloseoutStepVerify && step.State == posemodel.CloseoutStateBlocked && plan.StoppedOnUnstableInputs()
}

// stopOnUnstableInputs ends a call at the terminal verification of a scope already done
// whose governance read view is not current. It clears the checkpoint instead of
// recording the stop, and says where the state is.
func stopOnUnstableInputs(checkpoints posemodel.CheckpointService, ref, resume string, result *posemodel.OperationResult, step, reason string) posemodel.OperationResult {
	kept := ""
	if err := checkpoints.ClearCloseoutCheckpoint(ref); err != nil {
		kept = err.Error()
		result.Unconfirmed = append(result.Unconfirmed, posemodel.OperationUncertain{Step: "checkpoint", Reason: "the checkpoint of the finished steps was not removed: " + err.Error()})
	}
	result.Fail(posemodel.OutcomeBlocked, step, "terminal-verification-unstable-inputs", reason)
	result.Resumable = true
	if kept != "" {
		result.NextAction = "the checkpoint could not be removed. Preserve it and verify again with `pose closeout-check " + ref + "` or " + resume
		return *result
	}
	result.NextAction = "the lifecycle is done and the repository carries the state; no checkpoint is kept for this stop. Verify again with `pose closeout-check " + ref + "` or " + resume
	return *result
}

func applyClosePlanGuarded(root string, store posemodel.ProjectRead, ref, mode, digest, reviewer string, skipEvidence bool) posemodel.OperationResult {
	result := posemodel.NewOperationResult("close."+mode, ref)
	resume := "`pose close " + ref + " --resume`"
	data := &closeApplyData{}
	result.Data = data
	plan, err := posemodel.CloseoutPlans(store).PlanCloseout(ref)
	if err != nil {
		result.Fail(posemodel.OutcomeFailed, "", "plan-unavailable", err.Error())
		return result
	}
	data.Plan = &plan
	if digest != "" && digest != plan.Digest {
		result.Fail(posemodel.OutcomeConflict, "", "plan-digest-mismatch", "the repository changed since the plan was computed ("+digest+" → "+plan.Digest+")")
		result.NextAction = "review the new plan with `pose close " + ref + " --plan`"
		return result
	}
	// A done scope is verification-only: never repair history or checkpoints
	// by running the pipeline again. The query result carries the fresh basis;
	// no operation step or effect ran (B12 already-satisfied contract).
	if plan.LifecycleDone {
		if !plan.Terminal {
			if plan.StoppedOnUnstableInputs() {
				// The same stop as inside the loop, reached by a call made after it: a
				// checkpoint an earlier stop left is not progress either (R4).
				return stopOnUnstableInputs(posemodel.Checkpoints(store), ref, resume, &result, posemodel.CloseoutStepVerify, strings.Join(plan.Blockers, "; "))
			}
			result.Fail(posemodel.OutcomeBlocked, posemodel.CloseoutStepVerify, "terminal-verification-blocked", strings.Join(plan.Blockers, "; "))
			result.NextAction = plan.NextAction
			return result
		}
		data.NextCloses = nextCloses(posemodel.Progress(store), ref)
		result.Outcome = posemodel.OutcomeAlreadySatisfied
		result.NextAction = "the applicable terminal verifier passed; no lifecycle operation ran; repeat verification with `pose closeout-check " + ref + "`"
		return result
	}
	// The checkpoint is progress, never authority: a checkpoint that does
	// not read stops the call before anything runs, and one that records
	// effects the repository does not reflect is a conflict, unless the
	// caller applies the plan it reviewed as a new run (spec
	// pose-journal-checkpoint-and-lock-recovery R3/R5).
	read := posemodel.Checkpoints(store).InspectCloseoutCheckpoint(ref)
	fresh := posemodel.CloseoutCheckpoint{SchemaVersion: posemodel.CloseoutCheckpointSchemaVersion, Scope: ref, StartedAt: core.SystemClock().Now().UTC().Format(time.RFC3339), PlanDigest: plan.Digest}
	checkpoint := fresh
	switch read.State {
	case posemodel.CheckpointAbsent:
	case posemodel.CheckpointValid:
		checkpoint = *read.Checkpoint
		if lost := checkpointNotReflected(checkpoint, plan); len(lost) > 0 {
			if mode != "apply" || digest == "" {
				result.Fail(posemodel.OutcomeConflict, "", "checkpoint-progress-mismatch", fmt.Sprintf("the apply started %s recorded %s as completed and the repository does not reflect them", checkpoint.StartedAt, strings.Join(lost, ",")))
				result.NextAction = "inspect " + read.Path + " and `pose close " + ref + " --plan`; `pose close " + ref + " --apply --digest " + plan.Digest + "` applies the current plan as a new run"
				return result
			}
			data.ReplacedCheckpoint = read.Checkpoint
			checkpoint = fresh
		}
	default:
		result.Fail(posemodel.OutcomeBlocked, "", "checkpoint-"+read.State, read.Path+" is "+read.State+": "+read.Reason)
		result.NextAction = checkpointNextAction(read)
		return result
	}
	record := func(stepID string, stepErr error) {
		if stepErr != nil {
			checkpoint.LastError = stepID + ": " + stepErr.Error()
		} else {
			checkpoint.LastError = ""
			checkpoint.Completed = append(checkpoint.Completed, stepID)
		}
		if err := posemodel.Checkpoints(store).WriteCloseoutCheckpoint(checkpoint); err != nil {
			result.Unconfirmed = append(result.Unconfirmed, posemodel.OperationUncertain{Step: "checkpoint", Reason: "progress after " + stepID + " was not recorded: " + err.Error() + "; --resume re-plans from the repository"})
		}
	}
	confirm := func(stepID, ref string) {
		result.StepsRun = append(result.StepsRun, posemodel.OperationStep{ID: stepID, Result: "done"})
		if effect := closeStepEffect(stepID); effect != "" {
			result.Effects = append(result.Effects, posemodel.OperationEffect{Step: stepID, Effect: effect, Ref: ref})
		}
	}
	// fail ends the call at a step that ran. wrote says the step may have
	// written before failing: its effect is then neither confirmed nor
	// presumed rolled back (R6).
	fail := func(stepID, cause string, stepErr error, wrote bool) posemodel.OperationResult {
		record(stepID, stepErr)
		result.StepsRun = append(result.StepsRun, posemodel.OperationStep{ID: stepID, Result: "failed"})
		if wrote {
			result.Unconfirmed = append(result.Unconfirmed, posemodel.OperationUncertain{Step: stepID, Reason: "the step failed after it may have written; inspect it before retrying"})
		}
		result.Fail(posemodel.OutcomeFailed, stepID, cause, stepErr.Error())
		result.Resumable = true
		result.NextAction = "fix the cause, then " + resume
		return result
	}
	ran := false
	evidenceRan := false
	for guard := 0; guard < 12; guard++ {
		next, remaining := plan.NextCloseoutStep()
		if !remaining {
			break
		}
		if next.State == posemodel.CloseoutStateBlocked {
			if closeoutStopLeavesNoCheckpoint(plan, next) {
				// The transition is made and the repository carries the state; what is
				// unknown is whether the inputs are stable. A checkpoint recording that
				// would be read as an open defect and is not progress, so none is kept:
				// --resume re-plans from the repository (R4).
				return stopOnUnstableInputs(posemodel.Checkpoints(store), ref, resume, &result, next.ID, next.Reason)
			}
			record(next.ID, fmt.Errorf("%s", next.Reason))
			result.Fail(posemodel.OutcomeBlocked, next.ID, "step-blocked", next.Reason)
			result.Resumable = true
			result.NextAction = "resolve the blocker, then " + resume
			return result
		}
		if next.State == posemodel.CloseoutStateWaiting {
			result.Outcome, result.Step, result.Resumable = posemodel.OutcomeWaiting, next.ID, true
			for _, p := range plan.Pending {
				result.Pending = append(result.Pending, posemodel.OperationPending{ID: p.Criterion, Kind: p.Kind, Reason: p.Reason})
			}
			result.NextAction = "answer the pending criteria with `pose review attest " + plan.BundleID + " --reviewer <id> --decision approved --evidence <ref> --criterion ID|passed|<evidence>|<conclusion> ... --apply`, then " + resume
			data.BundleID = plan.BundleID
			// The reviewer should not have to discover the evidence refs and
			// required tools by trial and error (spec
			// pose-quickstart-real-lifecycle): the sealed bundle names them.
			data.EvidenceRefs, data.AttestCommand = closeoutAttestTemplate(posemodel.Evidence(store), plan)
			record(next.ID, fmt.Errorf("waiting on a reviewer"))
			return result
		}
		ran = true
		var stepErr error
		var buffer bytes.Buffer
		stepRef, cause, wrote := "", "step-failed", true
		switch next.ID {
		case posemodel.CloseoutStepEvidence, posemodel.CloseoutStepIndex:
			// Evidence and index run as a pair, in that order: results are
			// regenerated into results_path, then indexed, so the seal reads
			// this run and not a previous one. They run once per apply; if
			// the bundle still reports blockers afterwards, those are real.
			if evidenceRan {
				stepErr, cause, wrote = fmt.Errorf("evidence was regenerated and indexed, and the bundle still reports: %s", next.Reason), "evidence-insufficient", false
				break
			}
			evidenceRan = true
			if next.ID == posemodel.CloseoutStepEvidence && !skipEvidence {
				policy, policyErr := posemodel.LoadDeliveryPolicyIn(store.FS, root)
				if policyErr != nil {
					return fail(posemodel.CloseoutStepEvidence, "policy-unavailable", policyErr, false)
				}
				before, started := snapshotResults(root, policy.ResultsPath), core.SystemClock().Now().UTC()
				code := cmdValidateWithStore(store, []string{"--tolerant", "--json-out", pathOperand(policy.ResultsPath)}, &buffer, &buffer)
				if code > 1 {
					return fail(posemodel.CloseoutStepEvidence, "validate-error", fmt.Errorf("validate exited %d: %s", code, lastLine(buffer.String())), true)
				}
				// Exit 1 is both a failing check, whose results are published,
				// and a results file validate could not write. The effect is
				// confirmed only by observing the published document (R1/R6).
				if err := observePublishedResults(root, policy.ResultsPath, before, started); err != nil {
					return fail(posemodel.CloseoutStepEvidence, "results-not-published", fmt.Errorf("validate exited %d and %v: %s", code, err, lastLine(buffer.String())), true)
				}
				record(posemodel.CloseoutStepEvidence, nil)
				confirm(posemodel.CloseoutStepEvidence, policy.ResultsPath)
			}
			buffer.Reset()
			if code := cmdIndexIn(store.FS, root, nil, &buffer, &buffer); code != 0 {
				stepErr = fmt.Errorf("index exited %d: %s", code, lastLine(buffer.String()))
			} else {
				recordCloseOutputs(posemodel.Checkpoints(store), root, &checkpoint, &result, skipEvidence)
			}
			next.ID, stepRef = posemodel.CloseoutStepIndex, posemodel.InstanceRel(root, "indexes")
		case posemodel.CloseoutStepSeal:
			var bundle posemodel.ReviewBundle
			bundle, stepErr = posemodel.Sealer(store).SealReviewBundle(ref, core.SystemClock().Now())
			stepRef = bundle.BundleID
			if bundle.BundleID != "" {
				// Recorded before the next plan reads its gate, which
				// admits only the bundle this close sealed (batch round
				// 28, Close9BundleGate).
				rel, relErr := posemodel.Evidence(store).ReviewBundleRecordRel(bundle.BundleID)
				if relErr != nil {
					rel = posemodel.InstanceRel(root, "review-bundles/"+bundle.BundleID+".json")
				}
				if checkpoint.BundleDigests == nil {
					checkpoint.BundleDigests = map[string]string{}
				}
				checkpoint.BundleDigests[rel] = posemodel.CloseoutAttestationDigest(root, rel)
				if err := posemodel.Checkpoints(store).WriteCloseoutCheckpoint(checkpoint); err != nil {
					result.Unconfirmed = append(result.Unconfirmed, posemodel.OperationUncertain{Step: "checkpoint", Reason: "the sealed bundle was not recorded as this close's: " + err.Error()})
				}
			}
			var durability *posemodel.PublishDurabilityError
			if errors.As(stepErr, &durability) && bundle.BundleID != "" {
				persisted, loadErr := posemodel.Evidence(store).LoadReviewBundle(bundle.BundleID)
				if loadErr == nil && persisted.BundleDigest == bundle.BundleDigest {
					result.Unconfirmed = append(result.Unconfirmed, posemodel.OperationUncertain{Step: "seal-durability", Reason: "the bundle is published and readable; " + stepErr.Error()})
					stepErr = nil
				}
			}
		case posemodel.CloseoutStepMechanical:
			if reviewer == "" {
				stepErr, cause, wrote = fmt.Errorf("--reviewer is required to record the mechanical attestation; it names the reviewing execution and is never invented"), "reviewer-required", false
				break
			}
			var attestation posemodel.ReviewAttestation
			attestation, stepErr = posemodel.Attestations(store).AutoAttestReviewBundle(plan.BundleID, reviewer, true, core.SystemClock().Now())
			stepRef = attestation.AttestationID
			if attestation.AttestationID != "" {
				// Recorded before the next plan reads its gate, which admits
				// only this close's own attestation (close-orders N1).
				rel, relErr := posemodel.Evidence(store).ReviewAttestationRecordRel(attestation.AttestationID)
				if relErr != nil {
					rel = posemodel.InstanceRel(root, "review-attestations/"+attestation.AttestationID+".json")
				}
				checkpoint.Attestations = append(checkpoint.Attestations, rel)
				if checkpoint.AttestationDigests == nil {
					checkpoint.AttestationDigests = map[string]string{}
				}
				checkpoint.AttestationDigests[rel] = posemodel.CloseoutAttestationDigest(root, rel)
				if err := posemodel.Checkpoints(store).WriteCloseoutCheckpoint(checkpoint); err != nil {
					result.Unconfirmed = append(result.Unconfirmed, posemodel.OperationUncertain{Step: "checkpoint", Reason: "the mechanical attestation was not recorded as this close's: " + err.Error()})
				}
			}
			var durability *posemodel.PublishDurabilityError
			if errors.As(stepErr, &durability) && attestation.AttestationID != "" {
				persisted, loadErr := posemodel.Evidence(store).LoadReviewAttestation(attestation.AttestationID)
				if loadErr == nil && persisted.BundleDigest == attestation.BundleDigest {
					result.Unconfirmed = append(result.Unconfirmed, posemodel.OperationUncertain{Step: "attestation-durability", Reason: "the attestation is published and readable; " + stepErr.Error()})
					stepErr = nil
				}
			}
		case posemodel.CloseoutStepJudgment:
			// Pending only before sealing; after re-planning it is waiting or done.
			wrote = false
		case posemodel.CloseoutStepVerify:
			wrote = false
			verification, verifyErr := posemodel.Verification(store).VerifyReviewBundle(ref)
			if verifyErr != nil {
				stepErr = verifyErr
			} else if !verification.Approved {
				stepErr, cause = fmt.Errorf("review is not approved: %s", strings.Join(verification.Blockers, "; ")), "review-not-approved"
			}
		case posemodel.CloseoutStepTransition:
			stepRef = ref
			transitioned := false
			var unsynced error
			if code := cmdCloseLocalWithGuardedStore(root, store, ref, nil, &buffer, &buffer, func(err error) { transitioned, unsynced = true, err }); code != 0 {
				stepErr, cause = fmt.Errorf("guarded transition refused: %s", strings.TrimSpace(buffer.String())), "transition-refused"
			} else if !transitioned {
				stepErr, cause, wrote = fmt.Errorf("the lifecycle was already done when the transition ran; re-plan to verify that state"), "transition-not-executed", false
			}
			if unsynced != nil {
				result.Unconfirmed = append(result.Unconfirmed, posemodel.OperationUncertain{Step: "transition-durability", Reason: "the close took effect, and " + unsynced.Error()})
			}
		}
		if stepErr != nil {
			return fail(next.ID, cause, stepErr, wrote)
		}
		record(next.ID, nil)
		replanned, replanErr := posemodel.CloseoutPlans(store).PlanCloseout(ref)
		if replanErr != nil {
			// A transition the callback confirmed took effect, whatever the
			// re-planning read: the effect is recorded so the commit it owes
			// is kept (batch round 26, close-orders N705).
			if next.ID == posemodel.CloseoutStepTransition {
				result.Effects = append(result.Effects, posemodel.OperationEffect{Step: next.ID, Effect: closeStepEffect(next.ID), Ref: stepRef})
			}
			return fail(next.ID, "plan-unavailable", replanErr, true)
		}
		if after, ok := replanned.NextCloseoutStep(); ok && after.ID == next.ID && after.State == next.State && next.ID != posemodel.CloseoutStepJudgment && next.ID != posemodel.CloseoutStepIndex {
			data.Plan = &replanned
			return fail(next.ID, "no-effect", fmt.Errorf("the step ran but the repository does not reflect it: %s", after.Reason), true)
		}
		confirm(next.ID, stepRef)
		plan = replanned
		data.Plan = &plan
	}
	if _, remaining := plan.NextCloseoutStep(); remaining {
		result.Fail(posemodel.OutcomeFailed, "", "not-converged", "the plan did not converge")
		result.Resumable = true
		return result
	}
	if err := posemodel.Checkpoints(store).ClearOwnedCloseoutCheckpoint(checkpoint); err != nil {
		result.Unconfirmed = append(result.Unconfirmed, posemodel.OperationUncertain{Step: "checkpoint", Reason: "the checkpoint of the finished run was not removed: " + err.Error() + ". " + checkpointRecoveryPreview(posemodel.Checkpoints(store).InspectCloseoutCheckpoint(ref).Path)})
	}
	if !ran {
		// No operation step ran; the plan carries its readonly verification.
		result.Outcome = posemodel.OutcomeAlreadySatisfied
		result.NextAction = "no step ran in this call; `pose closeout-check " + ref + "` verifies the current gates"
		return result
	}
	result.Outcome = posemodel.OutcomeCompleted
	result.NextAction = closeoutCommitAction
	data.NextCloses = nextCloses(posemodel.Progress(store), ref)
	return result
}

// renderClosePlanResult is the human rendering of a close apply/resume
// result; it keeps the closeout_plan.* lines the quickstart reads.
func renderClosePlanResult(out *cliout.Renderer, result posemodel.OperationResult) {
	data, _ := result.Data.(*closeApplyData)
	for _, step := range result.StepsRun {
		if step.Result == "done" {
			out.Field("closeout_plan.step."+step.ID, "done")
		}
	}
	for _, uncertain := range result.Unconfirmed {
		out.Field("closeout_plan.unconfirmed."+uncertain.Step, uncertain.Reason)
	}
	message := ""
	if result.Error != nil {
		message = result.Error.Message
	}
	switch result.Outcome {
	case posemodel.OutcomeCompleted:
		transitioned := false
		for _, effect := range result.Effects {
			if effect.Effect == "spec-closed" {
				transitioned = true
			}
		}
		if transitioned {
			out.Field("closeout_plan.result", "closed "+result.Scope+"; "+result.NextAction)
		} else {
			out.Field("closeout_plan.result", "completed-steps "+result.Scope+"; no lifecycle transition was executed by this call; "+result.NextAction)
		}
		if data != nil {
			renderCloseNext(out, data.NextCloses)
		}
	case posemodel.OutcomeAlreadySatisfied:
		out.Field("closeout_plan.result", "already-satisfied "+result.Scope+"; "+result.NextAction)
		if data != nil {
			renderCloseNext(out, data.NextCloses)
		}
	case posemodel.OutcomeWaiting:
		if data != nil && data.Plan != nil {
			renderCloseoutPlan(out, *data.Plan)
		}
		out.Field("closeout_plan.stopped", "waiting on a reviewer: "+result.NextAction)
		if data != nil && data.AttestCommand != "" {
			out.Field("closeout_plan.evidence", strings.Join(data.EvidenceRefs, ", "))
			out.Field("closeout_plan.attest", data.AttestCommand)
		}
	case posemodel.OutcomeBlocked:
		if data != nil && data.Plan != nil {
			renderCloseoutPlan(out, *data.Plan)
		}
		if result.Step == "" {
			out.Field("closeout_plan.next_action", result.NextAction)
			out.Failure("pose close: " + message)
			break
		}
		if result.NextAction != "" {
			out.Field("closeout_plan.next_action", result.NextAction)
		}
		out.Failure("pose close: step " + result.Step + " is blocked: " + message)
	case posemodel.OutcomeConflict:
		out.Failure("pose close: " + message + "; " + result.NextAction)
	default:
		// A close that transitioned and then failed its commit still closed
		// the spec; the result says both (batch round 29, Outcome).
		for _, effect := range result.Effects {
			if effect.Effect == "spec-closed" {
				out.Field("closeout_plan.result", "closed "+result.Scope+"; the call failed after the transition")
				break
			}
		}
		if result.Step == "" {
			out.Failure("pose close: " + message)
			return
		}
		out.Failure("pose close: step " + result.Step + " failed: " + message + " (" + result.NextAction + ")")
	}
}

func renderCloseoutPlan(out interface{ Field(string, string) }, plan posemodel.CloseoutPlan) {
	out.Field("closeout_plan.scope", plan.Scope)
	out.Field("closeout_plan.digest", plan.Digest)
	for _, st := range plan.Steps {
		line := st.State
		if st.Reason != "" {
			line += " — " + st.Reason
		}
		out.Field("closeout_plan.step."+st.ID, line)
	}
	for _, p := range plan.Pending {
		out.Field("closeout_plan.pending."+p.Criterion, p.Kind+": "+p.Reason)
	}
	for _, b := range plan.Blockers {
		out.Field("closeout_plan.blocker", b)
	}
}

func lastLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	return lines[len(lines)-1]
}

// closeoutAttestTemplate returns the sealed evidence refs and an attest
// command filled with them: one --tool per required tool the review owes,
// one --criterion per pending judgment, each with a conclusion left for the
// reviewer to write.
func closeoutAttestTemplate(evidence posemodel.EvidenceLedger, plan posemodel.CloseoutPlan) ([]string, string) {
	bundle, err := evidence.LoadReviewBundle(plan.BundleID)
	if err != nil {
		return nil, ""
	}
	refs := []string{}
	byClass := map[string]string{}
	for _, ev := range bundle.Payload.Evidence {
		ref := ev.EvidenceClass + ":" + ev.ID
		refs = append(refs, ref)
		if _, ok := byClass[ev.EvidenceClass]; !ok && ev.Outcome == "pass" {
			byClass[ev.EvidenceClass] = ref
		}
	}
	if len(refs) == 0 {
		return nil, ""
	}
	pick := func(classes []string) string {
		for _, class := range classes {
			if ref, ok := byClass[class]; ok {
				return ref
			}
		}
		for _, class := range []string{"unit", "integration", "e2e", "build"} {
			if ref, ok := byClass[class]; ok {
				return ref
			}
		}
		return refs[0]
	}
	primary := pick(nil)
	parts := []string{"pose review attest " + plan.BundleID, "--reviewer <id>", "--decision approved", "--evidence " + primary}
	for _, tool := range bundle.Payload.Plan.Tools {
		if tool.Requiredness != "required" || cliReviewToolHasPrecondition(tool, "review-complete") {
			continue
		}
		component := tool.Component
		if component == "" {
			component = "-"
		}
		disposition := "passed|check:" + tool.ID + "|"
		if len(tool.EvidenceClasses) > 0 {
			matched := ""
			for _, class := range tool.EvidenceClasses {
				if ref, ok := byClass[class]; ok {
					matched = ref
					break
				}
			}
			switch {
			case matched != "":
				disposition = "passed|" + matched + "|"
			case cliReviewToolHasPrecondition(tool, "delivery-target-declared"):
				// No sealed evidence of its class and no delivery target in
				// scope: the tool is deferred, never fed evidence of another
				// class it would refuse.
				disposition = "deferred||no delivery target in this scope"
			case tool.ProducerCoverage == "none":
				disposition = "not-used||no registered check produces " + strings.Join(tool.EvidenceClasses, "|") + " here"
			default:
				disposition = "passed|<" + strings.Join(tool.EvidenceClasses, "|") + " evidence>|"
			}
		}
		parts = append(parts, "--tool '"+tool.ID+"|"+component+"|"+disposition+"'")
	}
	pendingIDs := map[string]bool{}
	for _, pending := range plan.Pending {
		pendingIDs[pending.Criterion] = true
		parts = append(parts, "--criterion '"+pending.Criterion+"|passed|"+primary+"|<your conclusion>'")
	}
	for _, criterion := range bundle.Payload.Plan.Criteria {
		// A mechanical criterion with no sealed evidence of its class (a
		// configuration-only spec) is answered as not applicable, with the
		// reviewer's reason — never with evidence of another class.
		if !criterion.Required || pendingIDs[criterion.ID] || len(criterion.EvidenceClasses) == 0 {
			continue
		}
		covered := false
		for _, class := range criterion.EvidenceClasses {
			if _, ok := byClass[class]; ok {
				covered = true
				break
			}
		}
		if !covered {
			parts = append(parts, "--criterion '"+criterion.ID+"|not-applicable||<why no "+strings.Join(criterion.EvidenceClasses, "|")+" evidence applies>'")
		}
	}
	if structure := bundle.Payload.Plan.Structure; structure != nil {
		for _, criterion := range bundle.Payload.Plan.Criteria {
			if !criterion.RequiresStructuralMapping {
				continue
			}
			for _, fact := range structure.Material {
				parts = append(parts, "--mapping '"+criterion.ID+"|"+fact.ID+"|<decision that reaches a requirement, e.g. D1>|<why "+fact.Kind+" "+fact.Action+" "+fact.Subject+">'")
			}
		}
	}
	parts = append(parts, "--apply")
	return refs, strings.Join(parts, " ")
}

// commitCloseout commits what a close generated under the spec's own trailer,
// and only after its transition (spec pose-close-orders-the-batch-records R3):
// a close that did not transition commits nothing and names what it left.
func commitCloseout(root, ref string, dirtyBefore map[string]string, pending bool, result *posemodel.OperationResult) string {
	// A transition an earlier call made and could not commit is this call's
	// to commit (batch round 24, N504).
	transitioned := pending
	for _, effect := range result.Effects {
		if effect.Effect == "spec-closed" {
			transitioned = true
		}
	}
	done := result.Outcome == posemodel.OutcomeCompleted || pending && result.Outcome == posemodel.OutcomeAlreadySatisfied
	// A commit the call owed and could not make fails the call: the JSON
	// says so, not only the exit status and the unconfirmed list (batch
	// round 29, Outcome).
	commitFailed := func(why string) {
		if done && transitioned {
			result.Outcome = posemodel.OutcomeFailed
			result.Step = "commit"
			result.Error = &posemodel.OperationError{Cause: "commit-failed", Message: "the spec was closed and its commit failed: " + why}
			result.StepsRun = append(result.StepsRun, posemodel.OperationStep{ID: "commit", Result: "failed"})
		}
	}
	// A spec that closed owes its changelog fragment, which goes in the
	// close's commit; one written before the close is kept (spec
	// pose-check-warnings-are-real R1).
	if done && transitioned {
		if _, err := changelogFragments(posemodel.NativeFiles(), root).WriteClosed(strings.TrimPrefix(ref, "spec:")); err != nil {
			result.Unconfirmed = append(result.Unconfirmed, posemodel.OperationUncertain{Step: "changelog", Reason: "the spec's changelog fragment was not written: " + err.Error() + "; run `pose changelog-fill --apply`"})
		}
	}
	changed, err := worktreeChanges(root)
	if err != nil {
		result.Unconfirmed = append(result.Unconfirmed, posemodel.OperationUncertain{Step: "commit", Reason: err.Error()})
		commitFailed(err.Error())
		return "not committed: " + err.Error()
	}
	paths, left := closeoutCommitSelection(root, changed, dirtyBefore)
	if !done || !transitioned {
		if len(paths) == 0 {
			return "nothing committed: the spec did not transition, and the close left no change"
		}
		return "nothing committed: the spec did not transition; it left " + strings.Join(paths, ", ") + " (a later --resume continues from them; nothing of it belongs under the spec's trailer yet)"
	}
	slug := strings.TrimPrefix(ref, "spec:")
	commit, err := commitPaths(root, paths, "chore(pose): close "+slug, slug)
	if err != nil {
		result.Unconfirmed = append(result.Unconfirmed, posemodel.OperationUncertain{Step: "commit", Reason: "the close took effect, and its commit failed: " + err.Error()})
		commitFailed(err.Error())
		return "not committed: " + err.Error()
	}
	// Publication is confirmed from the repository: the spec's transition
	// is in history, whatever subset of paths qualified (batch round 28,
	// Close9PartialPublication).
	if unpublished, known := closeTransitionState(root, ref); unpublished || !known {
		why := "the spec's transition was not among the paths this close could commit"
		switch {
		case !known:
			why = "whether the spec's transition is in history cannot be read"
		case commit != "":
			why = "commit " + commit + " does not hold the spec's transition"
		}
		result.Unconfirmed = append(result.Unconfirmed, posemodel.OperationUncertain{Step: "commit", Reason: why})
		commitFailed(why)
		return "not committed: " + why + "; commit the spec under POSE-Spec: " + slug + " once it holds only the close's change"
	}
	if commit == "" {
		return "nothing to commit"
	}
	result.Effects = append(result.Effects, posemodel.OperationEffect{Step: "commit", Effect: "closeout-committed", Ref: commit})
	result.NextAction = "the closeout is committed in " + commit + " under POSE-Spec: " + slug
	note := fmt.Sprintf("%d path(s) in %s under POSE-Spec: %s", len(paths), commit, slug)
	if len(left) > 0 {
		note += "; left uncommitted, dirty before the close: " + strings.Join(left, ", ")
	}
	return note
}

// closeoutCommitSelection splits the dirty paths after a close into what the
// close may commit and what it leaves. A close writes only instance records:
// a path outside the instance is never its own, whoever changed it while it
// ran. A path dirty before the close is the close's only if the close
// rewrote it, or if it is an index the index writer generates and the close
// read; the validation matrix and every other file beside the indexes are not
// (batch round 15, close-orders N3).
func closeoutCommitSelection(root string, changed []string, dirtyBefore map[string]string) (paths, left []string) {
	outputs := closeoutOutputs(root)
	var published map[string]bool
	inventory := func() map[string]bool {
		if published == nil {
			published = posemodel.PublishedIndexInventory(root)
		}
		return published
	}
	for _, p := range changed {
		if !closeoutOutput(outputs, p) {
			left = append(left, p)
			continue
		}
		// The state before is the one before the close's first invocation,
		// so an index an earlier step of this close regenerated is not in
		// it. An index dirty before the close and not rewritten is the
		// close's only as part of the generation the descriptor names,
		// verified against its digests, never by directory membership
		// (batch round 24, N506).
		current := closeoutFileDigest(root, p)
		// Content that cannot be observed is never committed as the
		// close's (Close9FileObservation).
		if closeoutDigestUnavailable(current) {
			left = append(left, p)
			continue
		}
		if digest, ok := dirtyBefore[p]; ok && digest == current && !inventory()[p] {
			left = append(left, p)
			continue
		}
		paths = append(paths, p)
	}
	return paths, left
}

// closeCommitMarker is what a `pose close --commit` keeps in the Git
// directory between its invocations: the dirty state before the first one,
// and whether the spec transitioned and its commit is still owed.
type closeCommitMarker struct {
	Ref          string            `json:"ref"`
	DirtyBefore  map[string]string `json:"dirty_before"`
	Transitioned bool              `json:"transitioned,omitempty"`
	// Head is the commit the first invocation started from: a marker from
	// another HEAD binds nothing in this worktree (batch round 27, N810).
	Head string `json:"head,omitempty"`
	// Outputs are the paths earlier invocations left for this close to
	// commit, with their content then: a later invocation commits one only
	// while it still holds those bytes, so an edit made between the
	// invocations is never taken for the close's (N601, N803, N810).
	Outputs map[string]string `json:"outputs,omitempty"`
}

// invocationBaseline is the state a resumed close commits against: the
// state before its first invocation, plus every path that changed since
// then other than the close's own recorded outputs.
func (m closeCommitMarker) invocationBaseline(now map[string]string) map[string]string {
	base := make(map[string]string, len(m.DirtyBefore)+len(now))
	for p, d := range m.DirtyBefore {
		base[p] = d
	}
	for p, d := range now {
		if out, ok := m.Outputs[p]; ok && out == d {
			continue
		}
		if before, ok := m.DirtyBefore[p]; ok && before == d {
			continue
		}
		base[p] = d
	}
	return base
}

func closeCommitMarkerPath(root, ref string) (string, error) {
	d, err := batchGitDir(root)
	if err != nil {
		return "", err
	}
	name := strings.NewReplacer(":", "-", "/", "-").Replace(ref)
	return filepath.Join(d, "pose-close-commit", name+".json"), nil
}

func loadCloseCommitMarker(root, ref string) (closeCommitMarker, bool, error) {
	path, err := closeCommitMarkerPath(root, ref)
	if err != nil {
		return closeCommitMarker{}, false, err
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return closeCommitMarker{}, false, nil
	}
	if err != nil {
		return closeCommitMarker{}, false, err
	}
	var m closeCommitMarker
	if err := json.Unmarshal(raw, &m); err != nil {
		return closeCommitMarker{}, false, fmt.Errorf("%s does not read as a close commit marker: %w", path, err)
	}
	if m.Ref != ref {
		return closeCommitMarker{}, false, fmt.Errorf("%s names %s, not %s", path, m.Ref, ref)
	}
	return m, true, nil
}

// removeCloseCommitMarker removes ref's marker; an absent one is no error.
func removeCloseCommitMarker(root, ref string) error {
	path, err := closeCommitMarkerPath(root, ref)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func saveCloseCommitMarker(root string, m closeCommitMarker) error {
	path, err := closeCommitMarkerPath(root, m.Ref)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	// Published whole: a reader sees the old marker or the new one, never
	// a torn write (Close9MarkerFailure).
	tmp, err := os.CreateTemp(filepath.Dir(path), ".marker-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

// settleCloseCommitMarker keeps the marker while the close can still go on
// (a resumable stop, or a transition whose commit failed) and removes it
// otherwise.
func settleCloseCommitMarker(root string, m *closeCommitMarker, baseline map[string]string, note string, result *posemodel.OperationResult) {
	transitioned := m.Transitioned
	for _, effect := range result.Effects {
		if effect.Effect == "spec-closed" {
			transitioned = true
		}
	}
	// A transition whose commit is not published keeps its marker, on the
	// call that transitioned and on any retry that committed nothing: the
	// commit stays owed until one publishes it (batch round 26,
	// close-orders N702). A marker that cannot be saved is reported.
	unpublished := strings.HasPrefix(note, "not committed") || strings.HasPrefix(note, "nothing committed")
	keep := func() {
		// What this invocation leaves for the close to commit is recorded
		// with its content, so the next one recognizes it.
		if changed, err := worktreeChanges(root); err == nil {
			paths, _ := closeoutCommitSelection(root, changed, baseline)
			if m.Outputs == nil {
				m.Outputs = map[string]string{}
			}
			for _, p := range paths {
				m.Outputs[p] = closeoutFileDigest(root, p)
			}
		}
		if err := saveCloseCommitMarker(root, *m); err != nil {
			result.Unconfirmed = append(result.Unconfirmed, posemodel.OperationUncertain{Step: "commit-marker", Reason: "the close commit marker could not be saved: " + err.Error()})
		}
	}
	switch {
	case transitioned && unpublished:
		m.Transitioned = true
		keep()
	case !transitioned && result.Resumable:
		keep()
	case closeTransitionUnpublished(root, m.Ref):
		// Retired only on a verified publication: a transition the
		// repository still shows uncommitted keeps its marker, and the
		// operation says so (N802).
		m.Transitioned = true
		result.Unconfirmed = append(result.Unconfirmed, posemodel.OperationUncertain{Step: "commit", Reason: "the spec is done in the worktree and not in history, and this close committed none of it: it was dirty before the close; commit it under POSE-Spec: " + strings.TrimPrefix(m.Ref, "spec:")})
		keep()
	default:
		path, err := closeCommitMarkerPath(root, m.Ref)
		if err == nil {
			err = os.Remove(path)
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			result.Unconfirmed = append(result.Unconfirmed, posemodel.OperationUncertain{Step: "commit-marker", Reason: "the close commit marker could not be removed: " + err.Error()})
		}
	}
}

// closeTransitionUnpublished reports whether ref's spec is done in the
// worktree while its file differs from HEAD: a transition whose commit is
// still owed.
func closeTransitionUnpublished(root, ref string) bool {
	unpublished, _ := closeTransitionState(root, ref)
	return unpublished
}

// closeTransitionState is closeTransitionUnpublished with whether the
// answer is known: a spec that cannot be read, or a git diff that fails
// other than by finding a difference, confirms nothing (batch round 31,
// Verify12).
func closeTransitionState(root, ref string) (unpublished, known bool) {
	spec, err := posemodel.Specs(cliGovernedStore(root)).Get(strings.TrimPrefix(ref, "spec:"))
	if err != nil || spec == nil {
		return false, false
	}
	if spec.Status != "done" || spec.Path == "" {
		return false, true
	}
	rel := spec.Path
	if filepath.IsAbs(rel) {
		if r, err := filepath.Rel(root, rel); err == nil {
			rel = r
		}
	}
	err = core.SystemProcesses().Run(posemodel.RawHistoryGit(root, "diff", "--quiet", "HEAD", "--", filepath.ToSlash(rel)))
	if err == nil {
		return false, true
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return true, true
	}
	return false, false
}

// dirtyContents maps each dirty path of root to the digest of its content.
func dirtyContents(root string) map[string]string {
	out, _ := dirtyContentsErr(root)
	return out
}

// dirtyContentsErr is dirtyContents with the listing error.
func dirtyContentsErr(root string) (map[string]string, error) {
	paths, err := worktreeChanges(root)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(paths))
	for _, p := range paths {
		d := closeoutFileDigest(root, p)
		// A state whose content is unavailable tells no edit from another:
		// the baseline fails closed (batch round 28,
		// Close9FileObservation).
		if closeoutDigestUnavailable(d) {
			return nil, fmt.Errorf("the content of %s cannot be observed (%s)", p, d)
		}
		out[p] = d
	}
	return out, nil
}

// closeoutDigestUnavailable is a file state that names no content: an
// unreadable file or one past the read bound.
func closeoutDigestUnavailable(d string) bool {
	return strings.HasPrefix(d, "unreadable:") || strings.HasPrefix(d, "large:")
}

// closeoutFileDigest names a worktree file's state: "absent", the kind of a
// non-regular entry (never followed), the size and time of one past the read
// bound, an unreadable one by its error, or the SHA-256 of its bytes (batch
// round 15, close-orders N11).
// recordCloseOutputs records, after the evidence and index steps wrote them,
// the evidence outputs now in the worktree with their bytes, so a later
// invocation of this close owns them even before its commit marker exists
// (batch round 28, Close9OtherDirty).
//
// With the evidence step skipped, validate wrote no results: a dirty results
// file is someone else's and is not claimed (batch round 30, C11Results).
func recordCloseOutputs(checkpoints posemodel.CheckpointService, root string, checkpoint *posemodel.CloseoutCheckpoint, result *posemodel.OperationResult, evidenceSkipped bool) {
	changes, err := worktreeChanges(root)
	if err != nil {
		return
	}
	resultsPath := ""
	if policy, err := posemodel.LoadDeliveryPolicy(root); err == nil && policy.ResultsPath != "" {
		resultsPath = filepath.ToSlash(filepath.Clean(policy.ResultsPath))
	}
	for _, p := range changes {
		if !closeEvidenceOutput(root, p) {
			continue
		}
		if evidenceSkipped && p == resultsPath {
			if _, own := checkpoint.OutputDigests[p]; !own {
				continue
			}
		}
		if checkpoint.OutputDigests == nil {
			checkpoint.OutputDigests = map[string]string{}
		}
		checkpoint.OutputDigests[p] = closeoutFileDigest(root, p)
	}
	if err := checkpoints.WriteCloseoutCheckpoint(*checkpoint); err != nil {
		result.Unconfirmed = append(result.Unconfirmed, posemodel.OperationUncertain{Step: "checkpoint", Reason: "the evidence outputs were not recorded as this close's: " + err.Error()})
	}
}

func closeoutFileDigest(root, rel string) string {
	const bound = 64 << 20
	path := filepath.Join(root, filepath.FromSlash(rel))
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "absent"
	}
	if err != nil {
		return "unreadable:" + err.Error()
	}
	if !info.Mode().IsRegular() {
		return "kind:" + info.Mode().Type().String()
	}
	if info.Size() > bound {
		return fmt.Sprintf("large:%d:%d", info.Size(), info.ModTime().UnixNano())
	}
	f, err := os.Open(path)
	if err != nil {
		return "unreadable:" + err.Error()
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(f, bound+1)); err != nil {
		return "unreadable:" + err.Error()
	}
	return hex.EncodeToString(h.Sum(nil))
}

// closeoutOutputs are the instance directories a close writes (the spec,
// its state, evidence, reviews, reports, indexes and the plan checkpoint),
// with the generated index copies a distributed tree keeps: a change
// anywhere else is never the close's (batch round 20, close-orders N303).
func closeoutOutputs(root string) []string {
	out := []string{}
	for _, d := range []string{"specs", "state", "indexes", "reports", "assessments", "reviews", "review-attestations", "review-bundles", "roadmaps", "changelogs", "closeout-plans"} {
		out = append(out, strings.TrimSuffix(posemodel.InstanceRel(root, d), "/")+"/")
	}
	// The validation results the close writes live where the policy says,
	// which may be outside the default results directory: that exact path
	// is an output too, not its directory (batch round 26, N704).
	if policy, err := posemodel.LoadDeliveryPolicy(root); err == nil && policy.ResultsPath != "" {
		recorded := filepath.ToSlash(filepath.Clean(policy.ResultsPath))
		out = append(out, recorded)
		if resolved, err := posemodel.Evidence(posemodel.ProjectRead{Root: root}).ResolveRelocatedWritablePath(recorded); err == nil && resolved != "" && resolved != recorded {
			out = append(out, resolved)
		}
	} else if err == nil {
		out = append(out, posemodel.InstanceRel(root, "results/delivery-validation.json"))
	}
	return append(out, generatedIndexCopies(root)...)
}

func closeoutOutput(outputs []string, p string) bool {
	// The bundles and attestations a close seals and writes by scope, never
	// the runs kept beside them (spec pose-evidence-ledgers-keyed-by-scope
	// R1).
	if rec, ok := posemodel.EvidenceRecordOf(p); ok && rec.Keyed {
		return rec.Kind == posemodel.EvidenceBundle || rec.Kind == posemodel.EvidenceAttestation
	}
	for _, output := range outputs {
		if ownsStepOutput(output, p) {
			return true
		}
	}
	return false
}

// A policy may name an exact destination. A directory grant never
// includes transient files, rotated logs or nested scratch directories.
func ownsStepOutput(output, p string) bool {
	if p == output {
		return true
	}
	if !strings.HasSuffix(output, "/") || !strings.HasPrefix(p, output) {
		return false
	}
	for component := range strings.SplitSeq(strings.ToLower(p), "/") {
		for _, suffix := range []string{".log", ".tmp", ".probe"} {
			if strings.Contains(component+".", suffix+".") {
				return false
			}
		}
	}
	return true
}
