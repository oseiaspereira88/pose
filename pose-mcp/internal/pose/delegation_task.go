package pose

// Delegating a general task to another agent (spec pose-delegation-task).
//
// A task runs in a real directory with the access its caller chose, under the
// lifecycle every delegated run shares — active marker, live events, cancel,
// interruption, resume and handoff — but it is never governance evidence: its
// record lives under the user's state directory unless --record asks for
// .pose/delegate-runs, no review reader reads either place, and attestation
// refuses a task run (R5, R7; D1, D2).

import (
	"github.com/harne8/pose-mcp/internal/delegation"

	"context"

	"fmt"

	"os"
	"path/filepath"

	"strings"

	"time"
)

const (
	// delegationTaskRunsDir keeps the runs of --record inside the project.
	delegationTaskRunsDir = ".pose/delegate-runs"
	// DelegationTaskContinueMessage is what a resumed task is told when its
	// caller gives no prompt (R8).
	DelegationTaskContinueMessage = "Continue the task where you stopped. Redo the command that was interrupted, if one was. Do not repeat steps you completed unless their result must be fresh.\n"

	delegationTaskRecordMaxBytes = 4 << 20
)

// DelegationTasks plans, runs and resumes tasks in one project.
type DelegationTasks struct{ Root string }

// PlanDelegationTask checks a request against the policy and the flags'
// rules; nothing runs and nothing is written (R1–R4).
func (s DelegationTasks) PlanDelegationTask(req DelegationTaskRequest) (DelegationTaskPlan, error) {
	policy, _, found, err := (DelegationSettings{Root: s.Root}).LoadDelegationPolicy()
	if err != nil {
		return DelegationTaskPlan{}, err
	}
	if !found {
		return DelegationTaskPlan{}, ErrNoReviewerAdapter
	}
	return delegation.PlanTask(policy, req, ReviewHost(), GitNotARepository)
}

// DelegateLegacyRootEnv names, in a detached run's environment, the
// spelling of the root its caller used when that spelling is not the
// resolved root the run is pinned to: only a key for reading the history an
// earlier engine kept under that spelling, never a path anything is opened
// through (spec pose-delegation-task-detach-and-state R11; review round 5,
// F2F3-R5-01).
const DelegateLegacyRootEnv = "POSE_DELEGATE_LEGACY_ROOT"

// DelegationSupervisorDir is where a detached run's log and hand-back live:
// a run trusts what it finds there, so the directory, every directory
// between it and the project root, and the root itself must be the user's
// and writable by no one else, and the root's ancestors those of R6 (spec
// pose-delegation-task-detach-and-state R10).
func (s DelegationActivity) DelegationSupervisorDir() (string, error) {
	dir, err := s.DelegationPrivateDir("supervisors")
	if err != nil {
		return "", err
	}
	root, err := filepath.EvalSymlinks(s.Root)
	if err != nil {
		return "", err
	}
	if root, err = filepath.Abs(root); err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("pose: %s is not inside the project", dir)
	}
	for d := resolved; ; d = filepath.Dir(d) {
		if err := delegation.PrivateStateComponent(d); err != nil {
			return "", fmt.Errorf("%w (a detached run trusts the files there; detach from a checkout on a private path)", err)
		}
		if d == root {
			break
		}
	}
	if err := delegation.TrustedStateAncestors(filepath.Dir(root), "detach from a checkout on a private path (a detached run trusts the files below it)"); err != nil {
		return "", err
	}
	// The checked directory, not the spelling that reached it.
	return resolved, nil
}

// taskRunsDir is the directory a task's record goes to; it is created private
// and refused when it is a link.
func taskRunsDir(root string, record, create bool) (string, error) {
	if record {
		dir, err := ensureReviewArtifactDir(root, delegationTaskRunsDir, create)
		if err == nil && create {
			err = os.Chmod(dir, 0700)
		}
		return dir, err
	}
	dir, err := delegation.TaskStateDir(root, create)
	if err != nil {
		return "", err
	}
	if info, err := os.Lstat(dir); err != nil {
		return "", err
	} else if create && info.Mode().Perm() != 0700 {
		if err := os.Chmod(dir, 0700); err != nil {
			return "", err
		}
	}
	return dir, nil
}

// DelegationTaskRecordDir is where a task records itself, --record or not;
// nothing is created.
func (s DelegationTasks) DelegationTaskRecordDir(record bool) (string, error) {
	return taskRunsDir(s.Root, record, false)
}

// ReadDelegationTaskRuns reads the task runs of the project from both places
// a task records itself, oldest first, with what could not be read.
func (s DelegationTasks) ReadDelegationTaskRuns() ([]ReviewRun, []string) {
	dirs := []func() (string, error){
		func() (string, error) { return taskRunsDir(s.Root, false, false) },
		func() (string, error) { return taskRunsDir(s.Root, true, false) },
	}
	legacy, legacyErrs := delegation.LegacyTaskStateDirs(s.Root)
	for i := range legacy {
		dir, err := legacy[i], legacyErrs[i]
		dirs = append(dirs, func() (string, error) { return dir, err })
	}
	return delegation.ReadHistory(dirs, func(path string) ([]byte, error) { return readBoundedRegular(path, delegationTaskRecordMaxBytes) },
		func(run ReviewRun, name string) bool {
			return run.Purpose == DelegationPurposeTask && run.RunID+".json" == name && strings.HasPrefix(run.RunID, "trn-")
		},
		func(run *ReviewRun, path, dir string) { run.Path, run.EventsDir = path, dir },
		func(run ReviewRun) (string, string) { return run.StartedAt, run.RunID })
}

// IsDelegationTaskRun reports whether id names a recorded task run, so a
// review reader can refuse it by name rather than not finding it (R7).
func (s DelegationTasks) IsDelegationTaskRun(id string) bool {
	runs, _ := s.ReadDelegationTaskRuns()
	for _, run := range runs {
		if run.RunID == id {
			return true
		}
	}
	return false
}

// ErrDelegationTaskRun refuses a task run where a review run is expected (R7,
// D2).
func ErrDelegationTaskRun(id string) error {
	return fmt.Errorf("pose: run %s is a task run: a task never produces an attestation, a verdict or evidence; run it as a review", id)
}

// ReadDelegationTaskPrompt is the prompt run was given, checked against the
// digest its record binds.
func (s DelegationTasks) ReadDelegationTaskPrompt(run ReviewRun) (string, error) {
	if run.EventsDir == "" || run.PromptDigest == "" {
		return "", fmt.Errorf("pose: run %s keeps no prompt", run.RunID)
	}
	raw, err := readBoundedRegular(filepath.Join(run.EventsDir, run.RunID+".prompt"), delegation.DelegationTaskPromptMaxBytes)
	if err != nil {
		return "", err
	}
	if digestBytes(raw) != run.PromptDigest {
		return "", fmt.Errorf("pose: the prompt of run %s is not the one its record binds", run.RunID)
	}
	return string(raw), nil
}

// RunDelegationTask runs plan in its directory and records the run; the
// returned run is the record (R1, R5, R6).
func (s DelegationTasks) RunDelegationTask(parent context.Context, plan DelegationTaskPlan, now func() time.Time) (ReviewRun, error) {
	return delegation.RunTask(parent, plan, now, s.taskRuntime())
}

func createTaskFile(path string, data []byte) error {
	_, err := publishVerifiedOutput(NativeFiles(), "diagnostic", "delegation-task", path, data, 0600, PublishExpectation{Mode: ExpectAbsent})
	return err
}

// planTaskContinuation is what a resume and a handoff of a task share: the
// predecessor, its existing continuation and the attempt's budget.
func planTaskContinuation(s DelegationTasks, id string) (DelegationPolicy, []ReviewRun, *ReviewRun, *ReviewRun, time.Duration, error) {
	policy, _, found, err := (DelegationSettings{Root: s.Root}).LoadDelegationPolicy()
	if err != nil || !found {
		if err == nil {
			err = ErrNoReviewerAdapter
		}
		return policy, nil, nil, nil, 0, err
	}
	runs, _ := s.ReadDelegationTaskRuns()
	prior, existing := delegation.FindContinuation(runs, id, func(run ReviewRun) string { return run.RunID }, func(run ReviewRun) string { return run.Continues() })
	if prior == nil {
		return policy, nil, nil, nil, 0, fmt.Errorf("pose: no task run %s", id)
	}
	if existing != nil {
		return policy, runs, prior, existing, 0, nil
	}
	count, spent, limit, total, err := delegation.AttemptContinuationBudget(runs, *prior, delegation.TaskBudgetPolicy(policy))
	if err != nil {
		return policy, nil, nil, nil, 0, err
	}
	if count >= limit || spent >= total {
		return policy, nil, nil, nil, 0, delegation.Refusal(DelegationReasonBudgetExhausted, fmt.Errorf("pose: the attempt's continuation budget is spent: %d continuations, %s wall-clock", count, spent))
	}
	return policy, runs, prior, nil, total - spent, nil
}

// PlanDelegationTaskResume continues task run id with its own agent and
// session; an empty prompt sends the default continuation message (R8).
func (s DelegationTasks) PlanDelegationTaskResume(id, prompt string) (DelegationTaskPlan, error) {
	policy, _, prior, existing, left, err := planTaskContinuation(s, id)
	if err != nil {
		return DelegationTaskPlan{}, err
	}
	if existing != nil {
		if existing.HandsOffFrom == prior.RunID {
			return DelegationTaskPlan{}, fmt.Errorf("pose: run %s was handed off to run %s; it is not resumed", prior.RunID, existing.RunID)
		}
		return DelegationTaskPlan{Existing: existing}, nil
	}
	if prior.Status != ReviewRunInterrupted || prior.Interruption == nil || !prior.Interruption.Resumable || prior.SessionDigest == "" {
		return DelegationTaskPlan{}, fmt.Errorf("pose: run %s did not stop resumably", prior.RunID)
	}
	agent, ok := policy.Agents[prior.Adapter]
	if !ok || agent.Resume == nil {
		return DelegationTaskPlan{}, fmt.Errorf("pose: agent %s declares no resume", prior.Adapter)
	}
	template := delegation.TaskResumeTemplate(agent, prior.Access)
	if len(template) == 0 {
		return DelegationTaskPlan{}, fmt.Errorf("pose: agent %s declares no resume command for --access %s", prior.Adapter, prior.Access)
	}
	session, err := readReviewSession(s.Root, prior.SessionDigest)
	if err != nil {
		return DelegationTaskPlan{}, err
	}
	if prompt == "" {
		prompt = DelegationTaskContinueMessage
	}
	plan, err := delegation.TaskContinuationPlan(policy, *prior, prior.Adapter, template, prompt, left, GitNotARepository)
	plan.ResumedSession = session
	return plan, err
}

// PlanDelegationTaskHandoff continues task run id with another agent, its
// prompt the predecessor's followed by the handoff section (R8; spec
// pose-delegation-handoff).
func (s DelegationTasks) PlanDelegationTaskHandoff(id, agentName string) (DelegationTaskPlan, error) {
	policy, _, prior, existing, left, err := planTaskContinuation(s, id)
	if err != nil {
		return DelegationTaskPlan{}, err
	}
	if existing != nil {
		if existing.HandsOffFrom != prior.RunID || existing.Adapter != agentName {
			return DelegationTaskPlan{}, fmt.Errorf("pose: run %s was already continued by run %s", prior.RunID, existing.RunID)
		}
		return DelegationTaskPlan{Existing: existing}, nil
	}
	if why := delegation.Handoffable(*prior); why != "" {
		return DelegationTaskPlan{}, fmt.Errorf("pose: run %s cannot be handed off: %s", prior.RunID, why)
	}
	if prior.Adapter == agentName {
		return DelegationTaskPlan{}, fmt.Errorf("pose: run %s already ran agent %s; resume it to continue the same agent", prior.RunID, agentName)
	}
	agent, ok := policy.Agents[agentName]
	if !ok || len(agent.Commands[prior.Access]) == 0 {
		return DelegationTaskPlan{}, fmt.Errorf("pose: no agent %q can run a task with --access %s", agentName, prior.Access)
	}
	original, err := s.ReadDelegationTaskPrompt(*prior)
	if err != nil {
		return DelegationTaskPlan{}, err
	}
	events, eventsErr := (DelegationActivity{Root: s.Root}).ReadDelegationEvents(*prior)
	section := delegation.RenderHandoffSection(*prior, events, eventsErr)
	plan, err := delegation.TaskContinuationPlan(policy, *prior, agentName, agent.Commands[prior.Access], original+section, left, GitNotARepository)
	plan.Handoff, plan.HandoffSection = true, section
	return plan, err
}
