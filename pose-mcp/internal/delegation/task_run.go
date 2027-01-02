package delegation

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/harne8/pose-mcp/internal/core"
)

// Never interpolate an arbitrary capture error: session persistence errors may
// carry private paths, and future adapters may include raw output in errors.
func DelegationCaptureFailure(agent, events, stage string, err error) string {
	reason := "capture failed (private error details withheld)"
	switch err.Error() {
	case "ambiguous adapter capture", "adapter capture is not a bounded reference",
		"conflicting adapter capture channels", "adapter changed the captured session",
		"adapter reset instant is not RFC3339", "redacted capture exceeds byte budget":
		reason = err.Error()
	}
	message := fmt.Sprintf("the agent's output could not be redacted; it was not kept (agent=%q events=%q stage=%q: %s)", agent, events, stage, reason)
	if reason == "ambiguous adapter capture" {
		message += "; the session/reset pattern must capture one reference per channel"
		if events == "claude-stream-json" {
			message += "; for a session_id repeated across events, restrict the session pattern to the system/init event"
		}
	}
	return message
}

// taskStateOwner tells who owns a directory of the task-state path; tests
// replace it to stand for another user's or root's directory.
var taskStateOwner = StateDirOwner

// DetachedCallerRoot is that spelling, set by the CLI in a detached run
// only; elsewhere it is empty.
var DetachedCallerRoot string

// TaskRuntime is what running a task asks of the project it belongs to and of
// the machine: where it records itself, how it is seen and cancelled while it
// runs, who owns its temporary directory and how its process group ends.
type TaskRuntime struct {
	Host    Host
	Process TaskProcess
	// RecordDir returns the private directory of the record, creating it.
	RecordDir func(inProject bool) (string, error)
	// Create publishes one owner-only file that must not exist yet.
	Create func(path string, data []byte) error
	// MarkActive publishes the run's marker. stop removes it, unless told to
	// keep it; cancelled turns true when another process asked to cancel.
	MarkActive func(run ReviewRun, cancel context.CancelFunc) (stop func(keepMarker ...bool), cancelled *atomic.Bool, err error)
	// OwnRuntime records who owns the temporary directory and marks the run as
	// not confirmed ended; confirmEnded clears the mark.
	OwnRuntime func(dir string) (release, confirmEnded func(), err error)
	// Live opens the file pose delegate watch follows; nil when the stream has
	// no parser. done closes and removes it.
	Live func(attempt, format string, secrets []string, sessionPattern, session string, limit int64) (live io.Writer, done func())
	// ReadOutput reads the agent's output file within a bound.
	ReadOutput     func(path string, limit int64) ([]byte, error)
	SaveSession    func(session string) (string, error)
	DraftAttempted func(output string) bool
	ExecutionCause func(context.Context) string
}

// RunTask runs plan in its directory and records the run; the returned run is
// the record.
func RunTask(parent context.Context, plan DelegationTaskPlan, now func() time.Time, rt TaskRuntime) (result ReviewRun, resultErr error) {
	if plan.Existing != nil {
		return *plan.Existing, nil
	}
	if err := parent.Err(); err != nil {
		return ReviewRun{}, err
	}
	parent, cancelRun := context.WithCancel(parent)
	defer cancelRun()
	safety, err := ResolveReviewerContainment(plan.Adapter, rt.Host)
	if err != nil {
		return ReviewRun{}, err
	}
	dir, err := rt.RecordDir(plan.Record)
	if err != nil {
		return ReviewRun{}, err
	}
	run := ReviewRun{SchemaVersion: 1, Scope: "task", Kind: DelegationPurposeTask, Purpose: DelegationPurposeTask, Adapter: plan.Agent, ResumesSession: plan.Session != "" && plan.Predecessor == nil,
		Vendor: plan.Config.Vendor, Model: plan.Config.Model, Label: plan.Label, Lead: plan.Lead, Access: plan.Access, Dir: plan.Dir,
		AddDirs: plan.AddDirs, NoNetwork: plan.NoNetwork, Recorded: plan.Record, Effort: plan.Effort, Events: plan.Config.Events, Routing: plan.Routing,
		StartedAt: now().UTC().Format(time.RFC3339Nano), ExitCode: -1, PromptDigest: core.DigestBytes([]byte(plan.Prompt)), Safety: safety}
	if plan.Predecessor == nil {
		token := make([]byte, 16)
		if _, err := rand.Read(token); err != nil {
			return ReviewRun{}, err
		}
		run.AttemptID = "tat-" + hex.EncodeToString(token)
	} else {
		prior := plan.Predecessor
		run.AttemptID, run.Label, run.Lead = prior.AttemptID, prior.Label, prior.Lead
		if plan.Handoff {
			run.HandsOffFrom, run.HandoffDigest, run.HandoffRenderer = prior.RunID, core.DigestBytes([]byte(plan.HandoffSection)), HandoffRenderer
		} else {
			run.Resumes = prior.RunID
		}
		// A run is continued once, by a resume or a handoff (as review runs are).
		release, err := ClaimContinuation(prior.Path, prior.RunID, run.StartedAt, rt.Create)
		if err != nil {
			return ReviewRun{}, err
		}
		defer func() { release(result.RunID != "") }()
	}
	stopActive, cancelled, err := rt.MarkActive(run, cancelRun)
	if err != nil {
		return ReviewRun{}, err
	}
	defer func() { stopActive(resultErr != nil || result.RunID == "") }()
	// A failure before anything launched, and before any run is recorded,
	// gives the attempt's marker back: a retry, `pose delegate resume`
	// among them, must find the attempt free (batch round 34, reclaims C20).
	tmp, err := os.MkdirTemp("", "pose-task-run-*")
	if err != nil {
		stopActive(false)
		return ReviewRun{}, err
	}
	// A run whose process group could not be confirmed ended keeps its
	// runtime, marked, as a review does (batch round 36, reclaims K9).
	retainRuntime := false
	defer func() {
		if !retainRuntime {
			os.RemoveAll(tmp)
		}
	}()
	release, confirmEnded, err := rt.OwnRuntime(tmp)
	if err != nil {
		stopActive(false)
		return ReviewRun{}, err
	}
	// Released before the directory is removed (batch round 33, N4 and N5):
	// deferred after the removal, it runs first.
	defer release()
	var stdout, stderr []byte
	// argvSafe is set once the recorded argv was redacted with the session
	// the run printed; a run that ends before that records no argv, which a
	// template could carry the session in (review round 3, B4).
	argvSafe := false
	finish := func(status, failure string) (ReviewRun, error) {
		if !argvSafe {
			run.Argv = nil
		}
		if cancelled.Load() && status != ReviewRunCompleted {
			status, failure = ReviewRunFailed, "cancelled by pose delegate cancel"
			run.Safety.ExecutionCause = "cancelled"
		}
		run.Status, run.Failure = status, failure
		if status != ReviewRunInterrupted {
			run.Interruption = nil
		}
		run.EndedAt = now().UTC().Format(time.RFC3339Nano)
		return recordDelegationTask(dir, run, plan.Prompt, stdout, stderr, rt.Create)
	}
	if plan.OnStart != nil {
		if err := plan.OnStart(run.AttemptID); err != nil {
			return finish(ReviewRunFailed, "the run was not started: its attempt could not be handed back: "+err.Error())
		}
	}
	output := filepath.Join(tmp, "output.txt")
	argv := plan.Argv(output, plan.ResumedSession)
	env, secrets, err := ReviewAdapterEnvironment(plan.Adapter, tmp, plan.Prompt, "")
	if err != nil {
		return finish(ReviewRunFailed, "the run was not started: "+err.Error())
	}
	// The record keeps the argv with the session as {session} and every
	// authorized credential redacted (B1).
	for _, arg := range plan.TaskArgv(output) {
		red, rerr := RedactReviewCapture([]byte(arg), secrets, "", 17*int64(len(arg))+1)
		if rerr != nil {
			return finish(ReviewRunFailed, "the run was not started: its argv could not be redacted")
		}
		run.Argv = append(run.Argv, string(red))
	}
	env, run.EnvRemoved = WithoutParentSession(env, plan.EnvUnset, os.Environ())
	timeout := time.Duration(safety.TimeoutMS) * time.Millisecond
	if plan.ProcessTimeout > 0 && plan.ProcessTimeout < timeout {
		timeout = plan.ProcessTimeout
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	pattern := ""
	if plan.Config.Session != nil {
		pattern = plan.Config.Session.Pattern
	}
	var stream io.Writer
	if live, done := rt.Live(run.AttemptID, plan.Config.Events, secrets, pattern, plan.ResumedSession, safety.StreamBytes); live != nil {
		stream = live
		defer done()
	}
	process := rt.Process
	outcome := process.Run(ctx, cancel, Command{Argv: argv, Directory: plan.Dir, Env: env, Prompt: plan.Prompt, StreamBytes: safety.StreamBytes, Live: stream})
	terminationErr := outcome.TerminationError
	if terminationErr != nil {
		retainRuntime = true
	} else {
		confirmEnded()
	}
	run.ExitCode = outcome.ExitCode
	runErr := outcome.Err
	if runErr != nil && !outcome.Started {
		return finish(ReviewRunFailed, "the agent's command could not start: "+runErr.Error())
	}
	transcript, errText := outcome.Stdout, outcome.Stderr
	safety.ExecutionCause = rt.ExecutionCause(ctx)
	if outcome.Overflow || terminationErr != nil {
		safety.CaptureComplete = false
		if terminationErr != nil {
			return finish(ReviewRunFailed, "process group termination failed; descendants may remain")
		}
		return finish(ReviewRunFailed, "the agent's output exceeded the stream budget")
	}
	safety.CaptureComplete = true
	// The final message obeys output_bytes whatever its source: a file the
	// agent wrote that is not readable within it fails the run, and so does a
	// stream final message beyond it; the stream's tail is cut to it (B3).
	raw, outputErr := rt.ReadOutput(output, safety.OutputBytes)
	final := DelegationStreamFinal(plan.Config.Events, transcript)
	switch {
	case outputErr != nil && !errors.Is(outputErr, os.ErrNotExist):
		safety.CaptureComplete = false
		return finish(ReviewRunFailed, "the agent's output file is not a regular file within output_bytes")
	case outputErr == nil && len(bytes.TrimSpace(raw)) > 0:
		run.Output = string(raw)
	case strings.TrimSpace(final) != "":
		if int64(len(final)) > safety.OutputBytes {
			safety.CaptureComplete = false
			return finish(ReviewRunFailed, "the agent's final message exceeds output_bytes")
		}
		run.Output = final
	}
	// With no final message the stream's tail stands in for it, cut only
	// after the stream is redacted: a cut first could leave the end of a
	// credential or a session that no longer matches (review round 2, B1).
	tailed := run.Output == ""
	// The session, the limit and the reset are recognized on stdout and
	// stderr, each as written; a session both print is one session, two
	// different ones are refused (B2; review round 3, B2 and B3).
	captureStage := "session/interrupt recognition"
	status, failure, captureErr := ClassifyInterruption(&run, InterruptionInput{Config: plan.Adapter, Task: true, Session: plan.ResumedSession, ExtraChannels: []string{string(errText)}, SaveSession: rt.SaveSession, DraftAttempted: rt.DraftAttempted}, transcript, runErr, ctx.Err())
	if run.Interruption != nil {
		// A task resumes with its access's command, not the review's.
		run.Interruption.Resumable = run.SessionDigest != "" && len(TaskResumeTemplate(plan.Config, plan.Access)) > 0
	}
	session := run.SessionForRedaction
	run.SessionForRedaction = ""
	// The recorded argv is redacted again once the session is known: a
	// template may carry it literally.
	for i := 0; captureErr == nil && session != "" && i < len(run.Argv); i++ {
		captureStage = "argv"
		var red []byte
		if red, captureErr = RedactReviewCapture([]byte(run.Argv[i]), secrets, session, 17*int64(len(run.Argv[i]))+1); captureErr == nil {
			run.Argv[i] = string(red)
		}
	}
	argvSafe = captureErr == nil
	if captureErr == nil {
		captureStage = "stdout"
		stdout, captureErr = RedactReviewCapture(transcript, secrets, session, safety.StreamBytes)
	}
	if captureErr == nil && tailed {
		limit := 20000
		if int64(limit) > safety.OutputBytes {
			limit = int(safety.OutputBytes)
		}
		run.Output = Tail(string(stdout), limit)
	}
	if captureErr == nil {
		captureStage = "final output"
		var redacted []byte
		if redacted, captureErr = RedactReviewCapture([]byte(run.Output), secrets, session, safety.OutputBytes); captureErr == nil {
			run.Output = string(redacted)
		}
	}
	if captureErr == nil && run.Events != "" {
		captureStage = "normalized events"
		run.EventsBytes, captureErr = RedactedDelegationEvents(run.Events, transcript, run.Output, secrets, session)
	}
	if captureErr == nil {
		captureStage = "stderr"
		stderr, captureErr = RedactReviewCapture(errText, secrets, session, safety.StreamBytes)
	}
	if captureErr != nil {
		run.Output, stdout, stderr, run.EventsBytes = "", nil, nil, nil
		safety.CaptureComplete = false
		return finish(ReviewRunFailed, DelegationCaptureFailure(run.Adapter, run.Events, captureStage, captureErr))
	}
	if status == "" {
		status = ReviewRunCompleted
	}
	return finish(status, failure)
}

// recordDelegationTask publishes a task run: its record and, beside it, the
// prompt, the stream, the error stream and the normalized events, each
// owner-only and bound by digest in the record (R5).
func recordDelegationTask(dir string, run ReviewRun, prompt string, stdout, stderr []byte, create func(string, []byte) error) (ReviewRun, error) {
	run.RunID, run.Path = "", ""
	run.TranscriptDigest, run.StderrDigest = core.DigestBytes(stdout), core.DigestBytes(stderr)
	events := run.EventsBytes
	run.EventsBytes, run.EventsDigest = nil, ""
	if run.Events != "" && events != nil {
		run.EventsDigest = core.DigestBytes(events)
	}
	identity, _ := json.Marshal(run)
	run.RunID = TaskID(identity)
	run.TranscriptPath = run.RunID + ".transcript"
	pretty, err := json.MarshalIndent(run, "", "  ")
	if err != nil {
		return ReviewRun{}, err
	}
	if run.EventsDigest == "" {
		events = nil
	}
	err = PublishTask(run.RunID, []byte(prompt), stdout, stderr, events, pretty, func(name string, data []byte) error {
		return create(filepath.Join(dir, name), data)
	})
	if err != nil {
		return ReviewRun{}, err
	}
	run.Path, run.EventsDir = filepath.Join(dir, run.RunID+".json"), dir
	return run, nil
}

func Tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}
