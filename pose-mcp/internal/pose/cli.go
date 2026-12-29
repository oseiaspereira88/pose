package pose

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const cliTimeout = 30 * time.Second

// cliWaitDelay bounds how long a stopped subprocess may hold its output pipes
// open (a child it started can keep them); past it Wait returns.
const cliWaitDelay = 2 * time.Second

// cliCleanupNote is the cleanup limit an inconclusive result discloses.
const cliCleanupNote = "the pose process was killed; a process it started may outlive it, and its partial output is incomplete"

// CommandAdapter invokes read commands and validation gates for one project.
type CommandAdapter struct{ Root string }

// Suggest wraps `pose suggest <type> [--domain d] [--path p] --json`. The
// CLI stays the deterministic source of truth for the canonical trail
// (workflow + skill + rules + validation) — ADR-003: adapter, not fork.
func (s CommandAdapter) Suggest(ctx context.Context, taskType, domain, relPath string) (any, error) {
	if err := ValidateName(taskType); err != nil {
		return nil, fmt.Errorf("pose_suggest: invalid task_type: %w", err)
	}
	args := []string{"suggest", taskType}
	if domain != "" {
		if err := ValidateName(domain); err != nil {
			return nil, fmt.Errorf("pose_suggest: invalid domain: %w", err)
		}
		args = append(args, "--domain", domain)
	}
	if relPath != "" {
		if filepath.IsAbs(relPath) || strings.Contains(relPath, "..") {
			return nil, fmt.Errorf("pose_suggest: invalid path %q", relPath)
		}
		args = append(args, "--path", relPath)
	}
	args = append(args, "--json")

	var run InProcessCommand
	if ops := readAdapters.Load(); ops != nil && ops.Suggest != nil {
		run = func(root string, _ []string, out, err io.Writer) int {
			return ops.Suggest(root, taskType, domain, relPath, out, err)
		}
	}
	raw, err := runCLI(s.Root, ctx, args, run)
	if err != nil {
		return nil, err
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("pose suggest: unexpected non-JSON output")
	}
	return out, nil
}

// Followups wraps `pose followups --open|--all --json` — the live backlog
// of spec follow-ups with lexical near-duplicate candidates (always exit 0).
func (s CommandAdapter) Followups(ctx context.Context, all bool) (any, error) {
	scope := "--open"
	if all {
		scope = "--all"
	}
	raw, err := runFollowups(s.Root, ctx, scope)
	if err != nil {
		return nil, err
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("pose followups: unexpected non-JSON output")
	}
	return out, nil
}

func runFollowups(projectRoot string, ctx context.Context, scope string) ([]byte, error) {
	var run InProcessCommand
	if ops := readAdapters.Load(); ops != nil && ops.Followups != nil {
		run = func(root string, _ []string, out, err io.Writer) int {
			return ops.Followups(root, scope == "--all", out, err)
		}
	}
	return runCLI(projectRoot, ctx, []string{"followups", scope, "--json"}, run)
}

// GateResult is the outcome of a deterministic POSE gate evaluated in
// read-only mode: the exit code is the verdict, the output is the evidence.
type GateResult struct {
	Command  string `json:"command"`
	ExitCode int    `json:"exit_code"`
	Passed   bool   `json:"passed"`
	Output   string `json:"output"`
}

// Check evaluates `pose check` (structural integrity gate). A failing gate
// is a legitimate result (Passed=false), not a tool error.
func (s CommandAdapter) Check(ctx context.Context, strict bool) (*GateResult, error) {
	return runGate(s.Root, ctx, []string{"check", modeFlag(strict)})
}

// SkillsCheck evaluates `pose skills-check` (Agent Skills conformance gate:
// required metadata, layout, linked resources and the offline security
// scan — spec pose-agent-skills-conformance). A failing gate is a
// legitimate result (Passed=false), not a tool error.
func (s CommandAdapter) SkillsCheck(ctx context.Context, strict bool) (*GateResult, error) {
	return runGate(s.Root, ctx, []string{"skills-check", modeFlag(strict)})
}

// LintSpec evaluates `pose lint-spec <slug>|--all` (spec content + lifecycle
// gate). Empty slug evaluates every spec. The optional designCheck flag adds
// the read-only ABM Decisions projection without changing the default gate.
func (s CommandAdapter) LintSpec(ctx context.Context, slug string, strict bool, designCheck ...bool) (*GateResult, error) {
	target := "--all"
	if slug != "" {
		if err := ValidateSlug(slug); err != nil {
			return nil, err
		}
		target = slug
	}
	args := []string{"lint-spec", target, modeFlag(strict)}
	if len(designCheck) > 0 && designCheck[0] {
		args = append(args, "--design-check")
	}
	return runGate(s.Root, ctx, args)
}

func modeFlag(strict bool) string {
	if strict {
		return "--strict"
	}
	return "--tolerant"
}

// RegisterSkillsGate connects the read-only scanner at CLI initialization.
// Other gates still require a process that can be killed on timeout.
type SkillsGate func(context.Context, string, []string, io.Writer, io.Writer) int

var skillsGate SkillsGate

func RegisterSkillsGate(scan SkillsGate) { skillsGate = scan }

func gateExit(projectRoot string, ctx context.Context, args []string) ([]byte, int, error) {
	if args[0] != "skills-check" || skillsGate == nil || !inProcessRunsTheSpawnedEngine() {
		return runCLIExit(projectRoot, ctx, args)
	}
	ctx, cancel := context.WithTimeout(ctx, cliTimeout)
	defer cancel()
	// The existing bounded runner owns cancellation and panic containment.
	// Both streams share a buffer, exactly as in runCLIExit. A failed scan
	// remains a verdict. The runner only reports execution failures.
	code := -1
	out, err := runInProcess(projectRoot, ctx, func(root string, args []string, stdout, stderr io.Writer) int {
		code = skillsGate(ctx, root, args, stdout, stdout)
		return 0
	}, args)
	if err != nil {
		return nil, -1, err
	}
	return out, code, nil
}

func runGate(projectRoot string, ctx context.Context, args []string) (*GateResult, error) {
	out, exitCode, err := gateExit(projectRoot, ctx, args)
	if err != nil {
		return nil, err
	}
	return &GateResult{
		Command:  "pose " + strings.Join(args, " "),
		ExitCode: exitCode,
		Passed:   exitCode == 0,
		Output:   strings.TrimSpace(string(out)),
	}, nil
}

// runCLI executes a JSON-emitting, side-effect-free pose command; any
// non-zero exit is an error (these commands always succeed structurally).
func runCLI(projectRoot string, ctx context.Context, args []string, run InProcessCommand) ([]byte, error) {
	// A read-only command whose semantics the CLI package owns runs in process: one
	// source of results, errors and coverage, and no second binary to start (spec
	// pose-common-domain-and-cli-mcp-handoff R1).
	if run != nil && inProcessRunsTheSpawnedEngine() {
		return runInProcess(projectRoot, ctx, run, args)
	}
	cliSpawnAttempts.Add(1)
	executable, err := nativeExecutablePath()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, cliTimeout)
	defer cancel()

	cmd := engineEffects().NewProcessContext(ctx, executable, args...)
	cmd.Dir = projectRoot
	cmd.Env = append(os.Environ(), "POSE_USAGE_SUPPRESS_CLI=1")
	cmd.WaitDelay = cliWaitDelay
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := engineEffects().Run(cmd); err != nil {
		if cause := executionCause(ctx); cause != "" {
			return nil, &GateExecutionError{Command: "pose " + strings.Join(args, " "), Cause: cause, PartialOutput: strings.TrimSpace(stdout.String() + stderr.String()), Cleanup: cliCleanupNote}
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("pose %s failed: %s", args[0], msg)
	}
	return stdout.Bytes(), nil
}

// runCLIExit executes a gate command capturing stdout+stderr together; a
// non-zero exit is returned as a verdict, not an error. Errors are reserved
// for execution failures (native executable missing, timeout). The context
// is read before the exit status: a process killed because its deadline
// passed or its caller cancelled also ends with an *exec.ExitError, and that
// is an inconclusive execution, never a failed gate (spec
// pose-cli-mcp-operation-results R5).
func runCLIExit(projectRoot string, ctx context.Context, args []string) ([]byte, int, error) {
	cliSpawnAttempts.Add(1)
	executable, err := nativeExecutablePath()
	if err != nil {
		return nil, -1, err
	}
	ctx, cancel := context.WithTimeout(ctx, cliTimeout)
	defer cancel()

	cmd := engineEffects().NewProcessContext(ctx, executable, args...)
	cmd.Dir = projectRoot
	cmd.Env = append(os.Environ(), "POSE_USAGE_SUPPRESS_CLI=1")
	cmd.WaitDelay = cliWaitDelay
	var combined bytes.Buffer
	cmd.Stdout, cmd.Stderr = &combined, &combined
	if err := engineEffects().Run(cmd); err != nil {
		if cause := executionCause(ctx); cause != "" {
			return nil, -1, &GateExecutionError{Command: "pose " + strings.Join(args, " "), Cause: cause, PartialOutput: strings.TrimSpace(combined.String()), Cleanup: cliCleanupNote}
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return combined.Bytes(), exitErr.ExitCode(), nil
		}
		return nil, -1, fmt.Errorf("pose %s: %v", args[0], err)
	}
	return combined.Bytes(), 0, nil
}

// executableAtStart is the path this process was started from, resolved
// before anything could move it. `pose update` renames the running binary to
// `.old`, writes the new one in its place and removes the `.old`; resolving
// again afterwards, as os.Executable() does through /proc/self/exe on Linux,
// names the removed file — and a long-running `pose serve-mcp` could not run a
// single CLI-backed tool until it was restarted (spec
// pose-mcp-server-survives-self-update). The path is where the operator
// installed pose, so after an update it holds the updated engine.
var executableAtStart, executableAtStartErr = os.Executable()

// executableInfoAtStart is the identity of the file executableAtStart named when this
// process started, so a later replacement of that file can be told from the same file.
var executableInfoAtStart = statExecutableAtStart()

func statExecutableAtStart() os.FileInfo {
	if executableAtStartErr != nil {
		return nil
	}
	info, err := os.Stat(executableAtStart)
	if err != nil {
		return nil
	}
	return info
}

func nativeExecutablePath() (string, error) {
	if configured := os.Getenv("POSE_EXECUTABLE"); configured != "" {
		if !filepath.IsAbs(configured) {
			return "", fmt.Errorf("pose: POSE_EXECUTABLE must be absolute")
		}
		return configured, nil
	}
	executable, err := executableAtStart, executableAtStartErr
	if err != nil {
		return "", fmt.Errorf("pose: resolving native executable: %w", err)
	}
	if strings.HasSuffix(executable, ".test") {
		return "", fmt.Errorf("pose: native executable unavailable in test process")
	}
	return executable, nil
}
