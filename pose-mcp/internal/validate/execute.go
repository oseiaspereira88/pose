package validate

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/harne8/pose-mcp/internal/core"
)

const TestRecordEnv = "POSE_VALIDATE_TEST_RECORD"

type Runner struct {
	Processes      core.Processes
	Configure      func(*exec.Cmd)
	Progress       func(string) func()
	Verbose        bool
	Stdout, Stderr io.Writer
	BeforeStream   func()
	RecordPath     string
	OnRecord       func(string)
}

type lockedWriter struct {
	mu  *sync.Mutex
	dst io.Writer
}

func (w lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.dst.Write(p)
}

func (result *CheckResult) MarkCancelled() {
	result.Outcome, result.LimitState = "error", "cancelled"
	result.Output = "validation cancelled — process group terminated"
}

// Execute runs one selected check. Only this entry owns result.
func Execute[M, D any](parent context.Context, r Runner, moduleDir string, check Check, matrix Matrix[M, D], result *CheckResult) {
	timeout, maxOutput := Limits(check, matrix)
	ctx, cancel := context.WithTimeout(parent, time.Duration(timeout)*time.Second)
	capture := &TailBuffer{Capacity: 4096}
	limiter := &outputLimiter{limit: maxOutput, cancel: cancel}
	packages := &goTestPackages{}
	execArgs := r.SanitizeGoCheckArgs(ctx, moduleDir, check.Program, check.Args)
	if parent.Err() != nil {
		cancel()
		result.MarkCancelled()
		return
	}
	if r.Progress != nil {
		defer r.Progress(result.ID + " " + check.Name)()
	}
	cmd := r.Processes.NewProcessContext(ctx, check.Program, execArgs...)
	r.Configure(cmd)
	cmd.Dir = moduleDir
	// The renderer owns the terminal while a step is active: a child
	// writing to it would fight the status line, and streaming every
	// check's output is what buried the run's own verdict. The output is
	// captured and shown when the check fails; --verbose streams it
	// (spec pose-cli-output-rendering-system R7).
	if r.Verbose {
		r.BeforeStream()
		cmd.Stdout = io.MultiWriter(r.Stdout, capture, limiter, packages)
		cmd.Stderr = io.MultiWriter(r.Stderr, capture, limiter)
	} else {
		cmd.Stdout = io.MultiWriter(capture, limiter, packages)
		cmd.Stderr = io.MultiWriter(capture, limiter)
	}
	// os/exec drains the two pipes concurrently. Serialize access to the
	// capture, output budget and any shared terminal writer.
	var mu sync.Mutex
	cmd.Stdout = lockedWriter{&mu, cmd.Stdout}
	cmd.Stderr = lockedWriter{&mu, cmd.Stderr}
	// Git and the tools a check runs answer in the C locale: a check that
	// reads their output would otherwise fail under another locale (spec
	// pose-engine-diagnoses-operating-pitfalls R3). A check's own env wins.
	cmd.Env = append(os.Environ(), "LC_ALL=C", "LANGUAGE=C")
	for key, value := range check.Env {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	// A nested run, a matrix entry or a plain Go process must never
	// inherit a different check's record destination.
	recordPath := r.RecordPath
	if check.Program == "go" {
		recordPath = ""
	}
	cmd.Env = append(cmd.Env, TestRecordEnv+"="+recordPath)
	started := core.SystemClock().Now()
	err := r.Processes.Run(cmd)
	deadline := ctx.Err()
	cancel()
	result.DurationSeconds = time.Since(started).Seconds()
	result.Output = redactSecrets(capture.String(), check.Env)
	var exitErr *exec.ExitError
	switch {
	case limiter.exceeded:
		// Explicit guardrail state: the check flooded output and was
		// cancelled (never conflated with a normal check failure).
		result.Outcome, result.LimitState = "error", "output-limit"
		result.Output = fmt.Sprintf("output limit exceeded (%d bytes) — process group terminated", maxOutput)
	case deadline == context.DeadlineExceeded:
		result.Outcome, result.LimitState = "error", "timeout"
		result.Output = fmt.Sprintf("timeout after %ds — process group terminated", timeout)
	case parent.Err() != nil:
		result.MarkCancelled()
	case err == nil:
		result.Outcome = "pass"
		if recordPath != "" {
			r.OnRecord(recordPath)
		}
		// go test exits 0 when a pattern selects nothing: a check that ran
		// no test has no evidence (spec pose-validate-refuses-empty-go-checks).
		if flag, pattern, judged := goTestSelection(check); judged && packages.ranNone() {
			result.Outcome, result.LimitState = "fail", "no-tests"
			result.Output = fmt.Sprintf("no test ran: %s %s selected nothing in the check's packages\n%s", flag, pattern, result.Output)
		}
	case errors.As(err, &exitErr):
		code := exitErr.ExitCode()
		result.Outcome, result.ExitCode = "fail", &code
	default:
		// Infrastructure failure: the tool never ran (R3 keeps this
		// distinguishable from a real check failure).
		result.Outcome = "error"
		result.Output = redactSecrets(err.Error(), check.Env)
	}
}

// outputLimiter cancels the check when total output exceeds the limit —
// an explicit guardrail state, distinct from the bounded capture tail.
type outputLimiter struct {
	limit    int
	written  int
	exceeded bool
	cancel   func()
}

func (l *outputLimiter) Write(p []byte) (int, error) {
	l.written += len(p)
	if !l.exceeded && l.written > l.limit {
		l.exceeded = true
		l.cancel()
	}
	return len(p), nil
}

// secretEnvKeyRE marks configured env keys whose values are redacted from
// both metadata and captured output.
var secretEnvKeyRE = regexp.MustCompile(`(?i)(token|secret|password|passwd|credential|apikey|api_key|private)`)

const RedactedValue = "«redacted»"

// RedactedEnv returns the check's configured env with secret values masked.
// Inherited process environment is never included by design.
func RedactedEnv(env map[string]string) map[string]string {
	if len(env) == 0 {
		return nil
	}
	out := make(map[string]string, len(env))
	for k, v := range env {
		if secretEnvKeyRE.MatchString(k) {
			out[k] = RedactedValue
		} else {
			out[k] = v
		}
	}
	return out
}

// redactSecrets removes configured secret values from captured output.
func redactSecrets(text string, env map[string]string) string {
	for k, v := range env {
		if secretEnvKeyRE.MatchString(k) && v != "" {
			text = strings.ReplaceAll(text, v, RedactedValue)
		}
	}
	return text
}

// TailBuffer keeps the last Capacity bytes written (bounded capture).
type TailBuffer struct {
	Capacity int
	data     []byte
	trimmed  bool
}

func (b *TailBuffer) Write(p []byte) (int, error) {
	b.data = append(b.data, p...)
	if len(b.data) > b.Capacity {
		b.data = b.data[len(b.data)-b.Capacity:]
		b.trimmed = true
	}
	return len(p), nil
}

func (b *TailBuffer) String() string {
	s := string(b.data)
	if b.trimmed {
		// The trim can cut a token in two: a URL whose scheme was cut keeps
		// its credentials past the redaction that looks for the scheme. The
		// incomplete leading token is dropped (batch round 35, operator
		// Tail8).
		if i := strings.IndexAny(s, " \t\r\n"); i >= 0 {
			s = s[i:]
		} else {
			s = ""
		}
		s = "…" + s
	}
	return s
}

// The flags of the plain go test grammar, by what they take and whether they
// have a test. spelling: a short list of what checks use, each exactly as Go
// registers it. Any other flag leaves a check unjudged.
var (
	goTestFlagsWithValue    = map[string]bool{"count": true, "timeout": true, "parallel": true, "cpu": true, "outputdir": true}
	goTestFlagsWithoutValue = map[string]bool{"v": true, "short": true, "failfast": true}
	goBuildFlagsWithValue   = map[string]bool{"tags": true, "p": true, "covermode": true, "coverpkg": true}
	goBuildFlagsWithout     = map[string]bool{"race": true, "cover": true}
)

// goFlagName splits a flag into its name and inline value: one or two dashes,
// nothing else.
func goFlagName(arg string) (name, value string, inline, ok bool) {
	rest := strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-")
	if rest == "" || strings.HasPrefix(rest, "-") {
		return "", "", false, false
	}
	name, value, inline = strings.Cut(rest, "=")
	return name, value, inline, true
}

// goTestSelection says which flag and pattern select a go test check's tests
// by name, within a plain grammar: packages, then the flags listed above and
// -run and -skip, in GOFLAGS or the arguments, the last value counting. Any
// other form — another flag, a missing value, -args, --, a positional argument
// after the packages, quoted GOFLAGS — leaves the check unjudged: reading it
// wrong would fail a good check (spec pose-validate-refuses-empty-go-checks
// R1-R2).
func goTestSelection(check Check) (flag, pattern string, judged bool) {
	if check.Program != "go" || len(check.Args) == 0 || check.Args[0] != "test" {
		return "", "", false
	}
	selected := false
	scan := func(args []string, packagesAllowed bool) bool {
		packages, afterPackages := false, false
		for i := 0; i < len(args); i++ {
			arg := args[i]
			if !strings.HasPrefix(arg, "-") {
				if !packagesAllowed || afterPackages {
					return false
				}
				packages = true
				continue
			}
			afterPackages = packages
			name, value, inline, ok := goFlagName(arg)
			if !ok {
				return false
			}
			testName, testSpelling := strings.CutPrefix(name, "test.")
			switch {
			case testName == "run", testName == "skip":
				if !inline {
					if i+1 >= len(args) {
						return false
					}
					i++
					value = args[i]
				}
				flag, pattern, selected = "-"+testName, value, true
			case goTestFlagsWithValue[testName], !testSpelling && goBuildFlagsWithValue[name]:
				if !inline {
					if i+1 >= len(args) {
						return false
					}
					i++
				}
			case goTestFlagsWithoutValue[testName], !testSpelling && goBuildFlagsWithout[name]:
				if inline && value != "true" && value != "false" {
					return false
				}
			default:
				return false
			}
		}
		return true
	}
	goflags, set := check.Env["GOFLAGS"]
	if !set {
		goflags = os.Getenv("GOFLAGS")
	}
	if strings.ContainsAny(goflags, `'"`) || !scan(strings.Fields(goflags), false) || !scan(check.Args[1:], true) || !selected {
		return "", "", false
	}
	if pattern == "" {
		pattern = `""`
	}
	return flag, pattern, true
}

// A package's result line of go test: the tab-separated forms Go prints, not
// any line of a test's output that starts with ok (review round 1, B2, B3).
var (
	goTestEmptyLine    = regexp.MustCompile(`^ok  \t\S+\t(\(cached\)|[0-9.]+s)(\tcoverage: [^\t]*)? ?\[no tests to run\]$`)
	goTestRanLine      = regexp.MustCompile(`^ok  \t\S+\t(\(cached\)|[0-9.]+s)(\tcoverage: .*)?$`)
	goTestNoFiles      = regexp.MustCompile(`^\?   \t\S+\t\[no test files\]$`)
	goTestNoFilesCover = regexp.MustCompile(`^\s+\S+\t+coverage: [0-9.]+% of statements$`)
)

// goTestPackages reads go test's per-package result lines from a check's
// standard output, a line at a time and in bounded memory.
type goTestPackages struct {
	partial   []byte
	overflow  bool
	withTests int
	empty     int
}

// goTestLineLimit bounds a line kept across writes; a package result line is
// far shorter, and a longer line is test output.
const goTestLineLimit = 4096

func (p *goTestPackages) Write(data []byte) (int, error) {
	for rest := data; len(rest) > 0; {
		i := bytes.IndexByte(rest, '\n')
		if i < 0 {
			if len(p.partial)+len(rest) > goTestLineLimit {
				p.overflow = true
				p.partial = p.partial[:0]
			} else {
				p.partial = append(p.partial, rest...)
			}
			break
		}
		if !p.overflow && len(p.partial)+i <= goTestLineLimit {
			p.partial = append(p.partial, rest[:i]...)
			p.line(string(p.partial))
		}
		p.partial, p.overflow = p.partial[:0], false
		rest = rest[i+1:]
	}
	return len(data), nil
}

func (p *goTestPackages) line(line string) {
	line = strings.TrimSuffix(line, "\r")
	switch {
	case goTestEmptyLine.MatchString(line), goTestNoFiles.MatchString(line), goTestNoFilesCover.MatchString(line):
		p.empty++
	case goTestRanLine.MatchString(line):
		p.withTests++
	}
}

// ranNone reports that Go named packages and said of each that it ran no test.
func (p *goTestPackages) ranNone() bool {
	return p.empty > 0 && p.withTests == 0
}

func (r Runner) SanitizeGoCheckArgs(ctx context.Context, dir, program string, args []string) []string {
	if program != "go" || len(args) == 0 {
		return args
	}

	hasWildcard := false
	for _, a := range args {
		if a == "./..." || strings.HasSuffix(a, "/...") {
			hasWildcard = true
			break
		}
	}
	if !hasWildcard {
		return args
	}

	hasNodeModules := false
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() && d.Name() == "node_modules" {
			hasNodeModules = true
			return filepath.SkipDir
		}
		return nil
	})
	if !hasNodeModules {
		return args
	}

	// Cancelling the run stops this too (review round 1, B4).
	cmd := r.Processes.NewProcessContext(ctx, "go", "list", "./...")
	cmd.Dir = dir
	r.Configure(cmd)
	out, err := r.Processes.Output(cmd)
	if err != nil {
		return args
	}

	var filteredPkgs []string
	lines := strings.Split(string(out), "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !strings.Contains(trimmed, "/node_modules/") {
			filteredPkgs = append(filteredPkgs, trimmed)
		}
	}

	if len(filteredPkgs) == 0 {
		return args
	}

	var newArgs []string
	for _, a := range args {
		if a == "./..." || strings.HasSuffix(a, "/...") {
			newArgs = append(newArgs, filteredPkgs...)
		} else {
			newArgs = append(newArgs, a)
		}
	}
	return newArgs
}
