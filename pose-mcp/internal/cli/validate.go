package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/harne8/pose-mcp/internal/cli/cliout"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

type validationWhen struct {
	FileExists    string `json:"fileExists"`
	FileNotExists string `json:"fileNotExists"`
	// FileNotExistsAny (spec pose-stack-catalog-expansion): skip when ANY of
	// these files exist — expresses manager-priority exclusion (e.g. a pip
	// check yields to poetry/pipenv when their lockfiles are present)
	// without needing repeated single-field checks.
	FileNotExistsAny []string `json:"fileNotExistsAny"`
}

type validationCheck struct {
	Name          string            `json:"name"`
	Command       string            `json:"command"`
	Program       string            `json:"program"`
	Args          []string          `json:"args"`
	Env           map[string]string `json:"env"`
	Severity      string            `json:"severity"`
	EvidenceClass string            `json:"evidenceClass,omitempty"`
	When          validationWhen    `json:"when"`
	// Runtime guardrails (spec pose-validation-runtime-guardrails).
	TimeoutSeconds int    `json:"timeoutSeconds"` // 0 = defaults.timeoutSeconds (600)
	Isolation      string `json:"isolation"`      // "" | "required" — required never runs locally
	// Exclusive runs the check with no other check running (spec
	// pose-validate-concurrent-steps R2).
	Exclusive bool `json:"exclusive,omitempty"`
}

// validationEntry is one line of a validation run, in matrix order: a module
// note, a skipped check or a check to execute.
type validationEntry struct {
	progress  *validationProgress
	note      string
	check     validationCheck
	moduleDir string
	severity  string
	// skip is why the check does not run. silent marks a changed-scope skip,
	// recorded in order without a step line.
	skip     string
	silent   bool
	isolated bool
	// carried marks a check whose result comes from the canonical base (spec
	// pose-validate-carries-unchanged-checks R4); it is silent and never runs.
	carried bool
	result  checkResult
	done    chan struct{}
	// recordPath is where a check that runs Go test slices may list what it
	// ran, and record what it listed (spec
	// pose-validate-derives-integration-checks R1).
	recordPath string
	record     *testRecord
}

// resolveWhen evaluates the check's condition at the moment it would start,
// so an earlier check, finished by then, can decide it (review round 1, B1).
func (e *validationEntry) resolveWhen() {
	if e.skip == "" {
		e.skip = validationSkipReason(e.moduleDir, e.check.When)
	}
}

// execute runs the check and records its outcome in the entry's result. It
// touches nothing else, so entries can run concurrently; the caller counts.
func (e *validationEntry) execute(parent context.Context, matrix validationMatrix, verbose bool, stdout, stderr io.Writer, beforeStream func()) {
	check, result := e.check, &e.result
	timeout := check.TimeoutSeconds
	if timeout <= 0 {
		timeout = matrix.Defaults.TimeoutSeconds
	}
	if timeout <= 0 {
		timeout = 600 // documented safe default
	}
	maxOutput := matrix.Defaults.MaxOutputBytes
	if maxOutput <= 0 {
		maxOutput = 1 << 20 // 1 MiB documented safe default
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(timeout)*time.Second)
	capture := &tailBuffer{capacity: 4096}
	limiter := &outputLimiter{limit: maxOutput, cancel: cancel}
	packages := &goTestPackages{}
	execArgs := sanitizeGoCheckArgs(ctx, e.moduleDir, check.Program, check.Args)
	if parent.Err() != nil {
		cancel()
		e.markCancelled()
		return
	}
	if e.progress != nil {
		defer e.progress.start(e.result.ID + " " + check.Name)()
	}
	cmd := exec.CommandContext(ctx, check.Program, execArgs...)
	setProcessGroup(cmd)
	cmd.Cancel = func() error { return killProcessGroup(cmd) }
	cmd.Dir = e.moduleDir
	// The renderer owns the terminal while a step is active: a child
	// writing to it would fight the status line, and streaming every
	// check's output is what buried the run's own verdict. The output is
	// captured and shown when the check fails; --verbose streams it
	// (spec pose-cli-output-rendering-system R7).
	if verbose {
		beforeStream()
		cmd.Stdout = io.MultiWriter(stdout, capture, limiter, packages)
		cmd.Stderr = io.MultiWriter(stderr, capture, limiter)
	} else {
		cmd.Stdout = io.MultiWriter(capture, limiter, packages)
		cmd.Stderr = io.MultiWriter(capture, limiter)
	}
	// Git and the tools a check runs answer in the C locale: a check that
	// reads their output would otherwise fail under another locale (spec
	// pose-engine-diagnoses-operating-pitfalls R3). A check's own env wins.
	cmd.Env = append(os.Environ(), "LC_ALL=C", "LANGUAGE=C")
	if e.recordPath != "" && check.Program != "go" {
		cmd.Env = append(cmd.Env, validateTestRecordEnv+"="+e.recordPath)
	}
	for key, value := range check.Env {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	started := time.Now()
	err := cmd.Run()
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
		e.markCancelled()
	case err == nil:
		result.Outcome = "pass"
		if e.recordPath != "" {
			if record, ok := readTestRecord(e.recordPath); ok {
				e.record = &record
			}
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
func goTestSelection(check validationCheck) (flag, pattern string, judged bool) {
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

// markCancelled records a check the run's cancellation stopped or kept from
// starting.
func (e *validationEntry) markCancelled() {
	e.result.Outcome, e.result.LimitState = "error", "cancelled"
	e.result.Output = "validation cancelled — process group terminated"
}

// dispatchValidationEntries starts the entries in matrix order, up to jobs at
// a time; an exclusive check waits for the running ones and runs alone (spec
// pose-validate-concurrent-steps R1–R2). A cancelled run starts nothing more.
func dispatchValidationEntries(ctx context.Context, entries []*validationEntry, jobs int, matrix validationMatrix) {
	slots := make(chan struct{}, jobs)
	var running sync.WaitGroup
	// A plain go test check waits for the slices and is answered by them
	// when they ran its packages whole and passed; otherwise it runs then
	// (spec pose-validate-derives-integration-checks R4).
	records, _ := os.MkdirTemp("", "pose-validate-records-")
	if records != "" {
		defer os.RemoveAll(records)
	}
	deferred := []*validationEntry{}
	recordSeq := 0
	cancelled := func(entry *validationEntry) bool {
		if ctx.Err() == nil {
			return false
		}
		entry.markCancelled()
		close(entry.done)
		return true
	}
	for _, entry := range entries {
		if entry.note != "" || entry.silent || entry.isolated {
			continue
		}
		if records != "" {
			if _, _, plain := plainGoTestSelection(entry.check, os.Getenv); plain {
				deferred = append(deferred, entry)
				continue
			}
			recordSeq++
			entry.recordPath = filepath.Join(records, fmt.Sprintf("record-%d", recordSeq))
		}
		if entry.check.Exclusive {
			running.Wait()
			if cancelled(entry) {
				continue
			}
			if entry.resolveWhen(); entry.skip == "" {
				entry.execute(ctx, matrix, false, nil, nil, nil)
			}
			close(entry.done)
			continue
		}
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			cancelled(entry)
			continue
		}
		if cancelled(entry) {
			<-slots
			continue
		}
		running.Add(1)
		go func(entry *validationEntry) {
			defer running.Done()
			defer func() { <-slots }()
			if entry.resolveWhen(); entry.skip == "" {
				entry.execute(ctx, matrix, false, nil, nil, nil)
			}
			close(entry.done)
		}(entry)
	}
	if len(deferred) == 0 {
		running.Wait()
		return
	}
	running.Wait()
	coverage := coverageOf(entries)
	for _, entry := range deferred {
		if cancelled(entry) {
			continue
		}
		if entry.resolveWhen(); entry.skip != "" || deriveFromSlices(entry, coverage, os.Getenv) {
			close(entry.done)
			continue
		}
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			cancelled(entry)
			continue
		}
		running.Add(1)
		go func(entry *validationEntry) {
			defer running.Done()
			defer func() { <-slots }()
			entry.execute(ctx, matrix, false, nil, nil, nil)
			close(entry.done)
		}(entry)
	}
	running.Wait()
}

// validationResources is what a run may use. memoryKnown separates an empty
// reading from none; unresolved says a cgroup applies whose limits could not
// be located.
type validationResources struct {
	cpus        float64
	memory      uint64
	memoryKnown bool
	unresolved  bool
}

func (r *validationResources) limitMemory(available uint64) {
	if !r.memoryKnown || available < r.memory {
		r.memory, r.memoryKnown = available, true
	}
}

func (r *validationResources) limitCPU(quota, period float64) {
	if quota > 0 && period > 0 && quota/period < r.cpus {
		r.cpus = quota / period
	}
}

// defaultValidationJobs is half the cores, bounded by the memory available at
// roughly 1.5 GiB per check — a Go test link is what filled a small machine —
// and by 8, never below 1; while the budget is not established it stays at 4
// or below.
func defaultValidationJobs(available validationResources) int {
	jobs := int(available.cpus / 2)
	if available.memoryKnown {
		if byMemory := int(available.memory / (3 << 29)); byMemory < jobs {
			jobs = byMemory
		}
	}
	if (!available.memoryKnown || available.unresolved) && jobs > 4 {
		jobs = 4
	}
	if jobs > 8 {
		jobs = 8
	}
	if jobs < 1 {
		jobs = 1
	}
	return jobs
}

// allValidationJobs is every core, bounded by the memory available at roughly
// 1.5 GiB per check, never below 1 (machine.jobs=all, spec
// pose-machine-use-settings R1).
func allValidationJobs(available validationResources) int {
	jobs := int(available.cpus)
	if available.memoryKnown {
		if byMemory := int(available.memory / (3 << 29)); byMemory < jobs {
			jobs = byMemory
		}
	}
	// Without an effective memory budget (an unresolved cgroup, or a platform
	// whose memory is not read) all is as conservative as auto (batch review
	// F1).
	if (!available.memoryKnown || available.unresolved) && jobs > 4 {
		jobs = 4
	}
	if jobs < 1 {
		jobs = 1
	}
	return jobs
}

// cgroupMount is one mounted cgroup hierarchy: the subtree root it exposes,
// where, and, for v1, its controllers.
type cgroupMount struct {
	root, point string
	controllers []string
	unified     bool
}

// decodeMountField undoes mountinfo's octal escapes of whitespace and
// backslashes (review round 3, B6a).
func decodeMountField(field string) string {
	return strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`).Replace(field)
}

// parseCgroupMounts reads the cgroup hierarchies of /proc/self/mountinfo.
func parseCgroupMounts(raw string) []cgroupMount {
	var mounts []cgroupMount
	for _, line := range strings.Split(raw, "\n") {
		before, after, ok := strings.Cut(line, " - ")
		fields, tail := strings.Fields(before), strings.Fields(after)
		if !ok || len(fields) < 5 || len(tail) < 3 {
			continue
		}
		mount := cgroupMount{root: decodeMountField(fields[3]), point: decodeMountField(fields[4])}
		switch tail[0] {
		case "cgroup2":
			mount.unified = true
		case "cgroup":
			mount.controllers = strings.Split(tail[2], ",")
		default:
			continue
		}
		mounts = append(mounts, mount)
	}
	return mounts
}

// visibleCgroupDirs translates a cgroup path into the directories of mount,
// innermost first, up to the mount's own root; false when the path is not in
// that subtree.
func (m cgroupMount) visibleCgroupDirs(path string) ([]string, bool) {
	// A membership that names a parent (a namespace-relative "/.." path)
	// is outside every view: it is unresolved, never joined onto the mount
	// (batch round 15, machine-use CgroupMembershipContainment).
	for _, part := range strings.Split(path, "/") {
		if part == ".." || part == "." {
			return nil, false
		}
	}
	root := strings.TrimRight(m.root, "/")
	if path != root && !strings.HasPrefix(path, root+"/") {
		return nil, false
	}
	relative := strings.TrimPrefix(path, root)
	var dirs []string
	for {
		dirs = append(dirs, strings.TrimRight(m.point, "/")+relative)
		if relative == "" {
			return dirs, true
		}
		relative = relative[:strings.LastIndex(relative, "/")]
	}
}

// effectiveValidationResources reads the machine's cores and available memory
// and narrows them to the limits of the process's cgroup and its visible
// ancestors, v2 and v1, located through the process's own mounts, so a
// container is judged by its budget (review rounds 1–2, B6). read is
// os.ReadFile outside tests.
func effectiveValidationResources(read func(string) ([]byte, error), cores int) validationResources {
	found := validationResources{cpus: float64(cores)}
	if raw, err := read("/proc/meminfo"); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			if rest, ok := strings.CutPrefix(line, "MemAvailable:"); ok {
				if fields := strings.Fields(rest); len(fields) > 0 {
					if kib, err := strconv.ParseUint(fields[0], 10, 64); err == nil {
						found.limitMemory(kib * 1024)
					}
				}
			}
		}
	}
	membership, err := read("/proc/self/cgroup")
	if err != nil {
		// Where cgroup hierarchies are mounted, one applies that this
		// process cannot place itself in: the budget is not established
		// (batch review, machine-use F1). Without any, none applies.
		raw, mountErr := read("/proc/self/mountinfo")
		if (mountErr == nil && len(parseCgroupMounts(string(raw))) > 0) || (mountErr != nil && !errors.Is(mountErr, os.ErrNotExist)) {
			found.unresolved = true
		}
		return found
	}
	var mounts []cgroupMount
	if raw, err := read("/proc/self/mountinfo"); err == nil {
		mounts = parseCgroupMounts(string(raw))
	}
	number := func(path string) (uint64, bool) {
		raw, err := read(path)
		if err != nil {
			return 0, false
		}
		n, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
		return n, err == nil
	}
	memoryLimit := func(limitFile, usedFile string) {
		// A limit file that exists but cannot be read, or holds neither a
		// number nor "max", leaves the budget unresolved (batch review round
		// 5, memory-limit-read-failure).
		// One read of the limit is both judged and used (batch review round
		// 6, memory-limit-read-twice).
		var limit uint64
		ok := false
		if raw, err := read(limitFile); err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				found.unresolved = true
			}
		} else if text := strings.TrimSpace(string(raw)); text != "max" {
			n, perr := strconv.ParseUint(text, 10, 64)
			if perr != nil {
				found.unresolved = true
			} else {
				limit, ok = n, true
			}
		}
		if ok && limit < 1<<62 {
			used, usedKnown := number(usedFile)
			if !usedKnown {
				// A finite limit with unknown usage is not free memory: the
				// limit still bounds it, and the budget is unresolved.
				found.unresolved = true
			}
			if used > limit {
				used = limit
			}
			found.limitMemory(limit - used)
		}
	}
	// A hierarchy that applies but is not mounted where this process can see
	// it leaves the budget unknown, not unlimited.
	// A hierarchy can be mounted more than once, a narrower view hiding the
	// ancestors a fuller one shows: every view counts (review round 3, B6b).
	resolve := func(path string, match func(cgroupMount) bool) []string {
		var all []string
		for _, mount := range mounts {
			if match(mount) {
				if dirs, ok := mount.visibleCgroupDirs(path); ok {
					all = append(all, dirs...)
				}
			}
		}
		if len(all) == 0 {
			found.unresolved = true
		}
		// A subtree-only view hides the ancestors above its root, whose
		// limits may still bind: without a view of the hierarchy root the
		// budget is not established (batch review round 6,
		// all-misses-hidden-cgroup-ancestors).
		reachesRoot := false
		for _, mount := range mounts {
			if match(mount) && strings.TrimRight(mount.root, "/") == "" {
				reachesRoot = true
			}
		}
		if len(all) > 0 && !reachesRoot {
			found.unresolved = true
		}
		return all
	}
	hasController := func(name string) func(cgroupMount) bool {
		return func(m cgroupMount) bool {
			for _, controller := range m.controllers {
				if controller == name {
					return true
				}
			}
			return false
		}
	}
	v1Memory := false
	for _, mount := range mounts {
		if !mount.unified && slices.Contains(mount.controllers, "memory") {
			v1Memory = true
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(string(membership)), "\n") {
		parts := strings.SplitN(line, ":", 3)
		if len(parts) != 3 {
			continue
		}
		path := strings.TrimRight(parts[2], "/")
		if parts[1] == "" {
			// The true root of a cgroup v2 hierarchy has no memory.max: one
			// at a view's root means a namespace presents a subtree as /,
			// whose hidden ancestors may still bind (batch review round 7,
			// N2).
			for _, mount := range mounts {
				if mount.unified && strings.TrimRight(mount.root, "/") == "" {
					point := strings.TrimRight(mount.point, "/")
					if _, err := read(point + "/memory.max"); err == nil {
						found.unresolved = true
					}
					// A view whose root lists no memory controller is a
					// namespace whose parent did not delegate it: a hidden
					// ancestor may still limit (batch review round 9).
					// On a hybrid host memory belongs to a v1 hierarchy and
					// is absent from v2 by design (round 11, N51).
					if controllers, err := read(point + "/cgroup.controllers"); !v1Memory && (err != nil || !slices.Contains(strings.Fields(string(controllers)), "memory")) {
						found.unresolved = true
					}
				}
			}
			for _, dir := range resolve(path, func(m cgroupMount) bool { return m.unified }) {
				memoryLimit(dir+"/memory.max", dir+"/memory.current")
				if cpu, err := read(dir + "/cpu.max"); err == nil {
					if fields := strings.Fields(string(cpu)); len(fields) == 2 {
						quota, errQuota := strconv.ParseFloat(fields[0], 64)
						period, errPeriod := strconv.ParseFloat(fields[1], 64)
						if errQuota == nil && errPeriod == nil {
							found.limitCPU(quota, period)
						}
					}
				}
			}
			continue
		}
		controllers := "," + parts[1] + ","
		if strings.Contains(controllers, ",memory,") {
			// The smallest limit any visible directory sets: an inherited
			// limit below it comes from an ancestor this view hides (batch
			// review round 12, N59).
			dirs := resolve(path, hasController("memory"))
			visibleMin := uint64(1 << 62)
			for _, dir := range dirs {
				if local, ok := number(dir + "/memory.limit_in_bytes"); ok && local < visibleMin {
					visibleMin = local
				}
			}
			for _, dir := range dirs {
				memoryLimit(dir+"/memory.limit_in_bytes", dir+"/memory.usage_in_bytes")
				// v1 reports the limit inherited from every ancestor, hidden
				// ones included, as memory.stat's hierarchical_memory_limit
				// (batch review round 8, N2).
				// A limit that comes from a hidden ancestor is shared with
				// siblings whose usage is not visible, and a sample without
				// the field establishes nothing: either way the budget is
				// not established (batch review round 9).
				inherited := false
				if stat, err := read(dir + "/memory.stat"); err == nil {
					for _, line := range strings.Split(string(stat), "\n") {
						if fields := strings.Fields(line); len(fields) == 2 && fields[0] == "hierarchical_memory_limit" {
							limit, err := strconv.ParseUint(fields[1], 10, 64)
							if err != nil {
								break
							}
							inherited = true
							if limit < 1<<62 {
								// Usage that cannot be read is not zero (round
								// 11, N54).
								used, usedOK := number(dir + "/memory.usage_in_bytes")
								if !usedOK {
									found.unresolved = true
								}
								if used > limit {
									used = limit
								}
								found.limitMemory(limit - used)
								// An inherited limit that some visible
								// directory sets is a visible ancestor's,
								// whose own limit and usage were read (round
								// 11, N53); one below every visible limit is
								// a hidden ancestor's, shared with siblings
								// this view cannot see (round 12, N59).
								if limit < visibleMin {
									found.unresolved = true
								}
							}
						}
					}
				}
				if !inherited {
					found.unresolved = true
				}
			}
		}
		if strings.Contains(controllers, ",cpu,") {
			for _, dir := range resolve(path, hasController("cpu")) {
				quota, okQuota := number(dir + "/cpu.cfs_quota_us")
				period, okPeriod := number(dir + "/cpu.cfs_period_us")
				if okQuota && okPeriod {
					found.limitCPU(float64(quota), float64(period))
				}
			}
		}
	}
	return found
}

// validationTimingNotes says where the run's time went: its wall time beside
// the sum of its checks, and the slowest checks (spec
// pose-validate-concurrent-steps R4).
func validationTimingNotes(run validationRunResult) []string {
	var total float64
	ran := make([]checkResult, 0, len(run.Checks))
	for _, check := range run.Checks {
		if check.DurationSeconds > 0 {
			total += check.DurationSeconds
			ran = append(ran, check)
		}
	}
	sort.SliceStable(ran, func(i, j int) bool { return ran[i].DurationSeconds > ran[j].DurationSeconds })
	// The scheduling configuration is reported even when no check ran
	// (batch review F7).
	lines := []string{fmt.Sprintf("[time] wall %.1fs, checks %.1fs, jobs %d", run.WallSeconds, total, run.Jobs)}
	if run.JobsSource != "" {
		lines[0] += " (" + run.JobsSource + ")"
	}
	for i, check := range ran {
		if i == 5 {
			break
		}
		lines = append(lines, fmt.Sprintf("[time] %.1fs %s/%s", check.DurationSeconds, check.Module, check.Name))
	}
	return lines
}

type validationStack struct {
	Checks []validationCheck `json:"checks"`
}

type validationOverride struct {
	MutationTest         *mutationTest     `json:"mutationTest,omitempty"`
	Stack                string            `json:"stack"`
	Mode                 string            `json:"mode"`
	Checks               []validationCheck `json:"checks"`
	ReplaceDefaultChecks bool              `json:"replaceDefaultChecks"`
}

type validationMatrix struct {
	Defaults struct {
		Mode           string `json:"mode"`
		TimeoutSeconds int    `json:"timeoutSeconds"` // safe default 600 when 0
		MaxOutputBytes int    `json:"maxOutputBytes"` // safe default 1 MiB when 0
	} `json:"defaults"`
	Stacks           map[string]validationStack           `json:"stacks"`
	ModuleOverrides  map[string]validationOverride        `json:"moduleOverrides"`
	DeliveryProfiles map[string]posemodel.DeliveryProfile `json:"deliveryProfiles,omitempty"`
}

func parseValidationMatrix(raw []byte) (validationMatrix, error) {
	var matrix validationMatrix
	err := json.Unmarshal(raw, &matrix)
	return matrix, err
}

func parseStructuredChecks(raw []byte) ([]validationCheck, error) {
	matrix, err := parseValidationMatrix(raw)
	if err != nil {
		return nil, err
	}
	var checks []validationCheck
	for _, stack := range matrix.Stacks {
		for _, check := range stack.Checks {
			if check.Program != "" {
				checks = append(checks, check)
			}
		}
	}
	return checks, nil
}

type validationModule struct {
	Rel, Abs, Stack string
}

func confinedRelativePath(path string) bool {
	if strings.TrimSpace(path) == "" {
		return true
	}
	clean := filepath.Clean(filepath.FromSlash(path))
	return !filepath.IsAbs(clean) && clean != ".." && !strings.HasPrefix(clean, ".."+string(filepath.Separator))
}

func discoverValidationModulesIn(files posemodel.Files, root string) ([]validationModule, error) {
	// testdata/fixture(s): see index.go's scanModules for why these are
	// excluded (spec pose-upgrade-path-audit-fixes).
	ignored := map[string]bool{".git": true, ".qwen": true, "node_modules": true, "vendor": true, ".venv": true, ".pnpm-store": true, "target": true, "dist": true, "build": true, ".next": true, "coverage": true, ".pose": true, "testdata": true, "fixture": true, "fixtures": true}
	// A gitignored subtree (a locally-checked-out project the repository
	// deliberately excludes, e.g. a vendored tool) is never a governed
	// deliverable module — see posemodel.GitIgnoredPaths (spec
	// pose-discovery-gitignore-and-root-alias-fix).
	gitIgnored := posemodel.GitIgnoredPathsIn(files, root)
	byPath := map[string]string{}
	err := posemodel.WalkDirIn(files, root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != root && ignored[entry.Name()] {
				return filepath.SkipDir
			}
			if path != root {
				if rel, relErr := filepath.Rel(root, path); relErr == nil && (gitIgnored[filepath.ToSlash(rel)+"/"] || gitIgnored[filepath.ToSlash(rel)]) {
					return filepath.SkipDir
				}
			}
			return nil
		}
		// spec pose-stack-catalog-expansion: the Python manager (poetry/
		// pipenv/pip/setuptools/pep517) is resolved by the matrix `when`
		// predicates, not at discovery time — every marker maps to the
		// "python" stack. stackForManifestFile is shared with scanModules
		// (spec pose-validation-scanner-consolidation) so a stack-detection
		// fix here applies there too.
		stack := stackForManifestFile(entry.Name())
		if stack != "" {
			// Existing overwrite-by-walk-order semantics preserved
			// unchanged for compatibility; `pose stacks` surfaces the full
			// per-directory catalog resolution (including any conflicting
			// markers) independently of what this single-stack map picks.
			byPath[filepath.Dir(path)] = stack
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	modules := make([]validationModule, 0, len(byPath))
	for abs, stack := range byPath {
		if stack == "java" && isAndroidModuleIn(files, abs) {
			// A Gradle module carrying an AndroidManifest.xml is an Android
			// app/library, not a generic JVM backend module — conflating the
			// two under "java" made every Android module's domain
			// misleading (spec pose-upgrade-path-audit-fixes). Kotlin-only
			// non-Android Gradle modules are unaffected: they have no
			// AndroidManifest.xml and keep classifying as "java".
			stack = "android"
		}
		rel, err := filepath.Rel(root, abs)
		if err != nil {
			return nil, err
		}
		modules = append(modules, validationModule{filepath.ToSlash(rel), abs, stack})
	}
	sort.Slice(modules, func(i, j int) bool { return modules[i].Rel < modules[j].Rel })
	return modules, nil
}

// discoverValidationModules reads and writes the filesystem directly; discoverValidationModulesIn takes the
// operation's files.
func discoverValidationModules(root string) ([]validationModule, error) {
	return discoverValidationModulesIn(posemodel.NativeFiles(), root)
}

// isAndroidModule reports whether a Gradle module directory is an Android
// app/library rather than a generic JVM module, by the one file every
// Android module has and no other Gradle module does: AndroidManifest.xml,
// at its conventional root-relative location or directly in the module
// (some legacy layouts skip the src/main nesting).
func isAndroidModuleIn(files posemodel.Files, moduleDir string) bool {
	for _, candidate := range []string{
		filepath.Join(moduleDir, "src", "main", "AndroidManifest.xml"),
		filepath.Join(moduleDir, "AndroidManifest.xml"),
	} {
		if _, err := files.Stat(candidate); err == nil {
			return true
		}
	}
	return false
}

// isAndroidModule reads and writes the filesystem directly; isAndroidModuleIn takes the
// operation's files.
func isAndroidModule(moduleDir string) bool {
	return isAndroidModuleIn(posemodel.NativeFiles(), moduleDir)
}

// validationSkipReason returns the deterministic selection reason when a
// check must be skipped ("" = run it). Every skip is recorded with its
// reason in the structured result (spec pose-structured-validation-results).
func validationSkipReason(module string, when validationWhen) string {
	if when.FileExists != "" {
		if !confinedRelativePath(when.FileExists) {
			return "when.fileExists escapes the module: " + when.FileExists
		}
		if _, err := os.Stat(filepath.Join(module, filepath.FromSlash(when.FileExists))); err != nil {
			return "when.fileExists not met: " + when.FileExists
		}
	}
	if when.FileNotExists != "" {
		if !confinedRelativePath(when.FileNotExists) {
			return "when.fileNotExists escapes the module: " + when.FileNotExists
		}
		if _, err := os.Stat(filepath.Join(module, filepath.FromSlash(when.FileNotExists))); err == nil {
			return "when.fileNotExists violated: " + when.FileNotExists + " exists"
		}
	}
	for _, excl := range when.FileNotExistsAny {
		if !confinedRelativePath(excl) {
			return "when.fileNotExistsAny escapes the module: " + excl
		}
		if _, err := os.Stat(filepath.Join(module, filepath.FromSlash(excl))); err == nil {
			return "when.fileNotExistsAny violated: higher-priority manager marker present: " + excl
		}
	}
	return ""
}

func validateStructuredMatrixPaths(matrix validationMatrix) error {
	validate := func(scope string, checks []validationCheck) error {
		for index, check := range checks {
			for field, path := range map[string]string{"fileExists": check.When.FileExists, "fileNotExists": check.When.FileNotExists} {
				if !confinedRelativePath(path) {
					return fmt.Errorf("%s.checks[%d].when.%s must remain inside its module", scope, index, field)
				}
			}
			for i, path := range check.When.FileNotExistsAny {
				if !confinedRelativePath(path) {
					return fmt.Errorf("%s.checks[%d].when.fileNotExistsAny[%d] must remain inside its module", scope, index, i)
				}
			}
		}
		return nil
	}
	for name, stack := range matrix.Stacks {
		if err := validate("stacks."+name, stack.Checks); err != nil {
			return err
		}
	}
	for name, override := range matrix.ModuleOverrides {
		if err := validate("moduleOverrides."+name, override.Checks); err != nil {
			return err
		}
	}
	return nil
}

func validateDeliveryMatrixContract(matrix validationMatrix) error {
	for scope, checks := range matrix.Stacks {
		for _, check := range checks.Checks {
			if check.EvidenceClass != "" && !posemodel.ValidEvidenceClasses[check.EvidenceClass] {
				return fmt.Errorf("stacks.%s check %s has unknown evidenceClass %q", scope, check.Name, check.EvidenceClass)
			}
		}
	}
	for scope, override := range matrix.ModuleOverrides {
		for _, check := range override.Checks {
			if check.EvidenceClass != "" && !posemodel.ValidEvidenceClasses[check.EvidenceClass] {
				return fmt.Errorf("moduleOverrides.%s check %s has unknown evidenceClass %q", scope, check.Name, check.EvidenceClass)
			}
		}
	}
	for name, profile := range matrix.DeliveryProfiles {
		if _, _, err := posemodel.ParseDeliveryRef(profile.Kind + ":profile"); err != nil {
			return fmt.Errorf("deliveryProfiles.%s has invalid kind %q", name, profile.Kind)
		}
		for _, class := range append(append([]string{}, profile.RequiredEvidenceClasses...), profile.AnyEvidenceClasses...) {
			if !posemodel.ValidEvidenceClasses[class] {
				return fmt.Errorf("deliveryProfiles.%s has unknown evidence class %q", name, class)
			}
		}
		if profile.Kind == "surface" {
			requiresReachability := false
			for _, class := range profile.RequiredEvidenceClasses {
				if class == "reachability" {
					requiresReachability = true
				}
			}
			hasIntegrationLevel := false
			for _, class := range append(append([]string{}, profile.RequiredEvidenceClasses...), profile.AnyEvidenceClasses...) {
				if class == "integration" || class == "e2e" {
					hasIntegrationLevel = true
				}
			}
			if !requiresReachability || !hasIntegrationLevel {
				return fmt.Errorf("deliveryProfiles.%s surface profile requires reachability and integration/e2e evidence", name)
			}
		}
		if profile.Kind == "capability" {
			hasIntegration := false
			for _, class := range append(append([]string{}, profile.RequiredEvidenceClasses...), profile.AnyEvidenceClasses...) {
				if class == "integration" {
					hasIntegration = true
				}
			}
			if !hasIntegration {
				return fmt.Errorf("deliveryProfiles.%s capability profile requires integration evidence", name)
			}
		}
	}
	return nil
}

func matrixHasLegacyChecks(matrix validationMatrix) bool {
	for _, stack := range matrix.Stacks {
		for _, check := range stack.Checks {
			if check.Command != "" {
				return true
			}
		}
	}
	for _, override := range matrix.ModuleOverrides {
		for _, check := range override.Checks {
			if check.Command != "" {
				return true
			}
		}
	}
	return false
}

func cmdValidate(root string, args []string, stdout, stderr io.Writer) int {
	return cmdValidateWithStore(cliGovernedStore(root), args, stdout, stderr)
}

// Closeout already holds its root lease. Keep that Store through canonical
// result publication instead of trying to acquire a second, competing lease.
func cmdValidateWithStore(store posemodel.Store, args []string, stdout, stderr io.Writer) int {
	root := store.Root
	locale := cliLocaleValue()
	mode, stackFilter, moduleFilter, reportTask := "", "", "", ""
	jsonOut, junitOut, sarifOut, planOut := "", "", "", ""
	changedFrom, changedTo := "", ""
	explain := false
	verbose := false
	autoReport := false
	rootOnly := false
	carry := false
	workspaceFilter := ""
	jobs := 0
	var isolationChecks []checkResult
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--strict":
			mode = "strict"
		case "--tolerant":
			mode = "tolerant"
		case "--report":
			autoReport = true
		case "--explain":
			explain = true
		case "--verbose":
			// A check's output is captured by default; --verbose streams it
			// (spec pose-cli-output-rendering-system R7).
			verbose = true
		case "--carry":
			// Refresh the canonical result, carrying the checks a change
			// cannot affect (spec pose-validate-carries-unchanged-checks).
			carry = true
		case "--root-only":
			// Documented alias of --module . (spec
			// pose-monorepo-validation-advisory, R2) — sugar over the
			// existing selector, no new selection logic.
			rootOnly = true
		case "--stack", "--module", "--workspace", "--report-task", "--json", "--json-out", "--junit", "--sarif", "--emit-plan", "--changed-from", "--changed-to", "--jobs":
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
				fmt.Fprintf(stderr, cliText(locale, "Error: %s requires a value.\n", "Erro: %s exige um valor.\n"), args[i])
				return 2
			}
			i++
			switch args[i-1] {
			case "--jobs":
				n, err := strconv.Atoi(args[i])
				if err != nil || n < 1 {
					render(stdout, stderr).Failure(cliText(locale, "--jobs must be a positive integer", "--jobs deve ser um inteiro positivo"))
					return 2
				}
				jobs = n
			case "--stack":
				stackFilter = args[i]
			case "--module":
				moduleFilter = filepath.ToSlash(filepath.Clean(args[i]))
			case "--workspace":
				// Documented alias of --module <path> (R3) that resolves a
				// package/crate name to its module path, for the case
				// where the operator knows the workspace member's name but
				// not its relative directory.
				workspaceFilter = args[i]
			case "--report-task":
				reportTask = args[i]
			case "--json-out":
				jsonOut = args[i]
			case "--json":
				// Everywhere else --json prints to stdout; here it named a file.
				// It keeps working, announced as deprecated (spec
				// pose-cli-output-machine-channel, R2).
				jsonOut = args[i]
				render(stdout, stderr).Hint(cliText(locale, "validate --json <path> is deprecated; use --json-out <path>.", "validate --json <path> está depreciado; use --json-out <path>."))
			case "--junit":
				junitOut = args[i]
			case "--sarif":
				sarifOut = args[i]
			case "--emit-plan":
				planOut = args[i]
			case "--changed-from":
				changedFrom = args[i]
			case "--changed-to":
				changedTo = args[i]
			}
		default:
			fmt.Fprintf(stderr, cliText(locale, "Error: invalid argument: %s\n", "Erro: argumento inválido: %s\n"), args[i])
			return 2
		}
	}
	if rootOnly && moduleFilter != "" {
		fmt.Fprintln(stderr, cliText(locale, "Error: --root-only and --module are mutually exclusive.", "Erro: --root-only e --module são mutuamente exclusivos."))
		return 2
	}
	if workspaceFilter != "" && (moduleFilter != "" || rootOnly) {
		fmt.Fprintln(stderr, cliText(locale, "Error: --workspace, --module and --root-only are mutually exclusive.", "Erro: --workspace, --module e --root-only são mutuamente exclusivos."))
		return 2
	}
	if rootOnly {
		moduleFilter = "."
	}
	for _, out := range []string{jsonOut, junitOut, sarifOut, planOut} {
		if out != "" && !confinedRelativePath(out) {
			fmt.Fprintln(stderr, cliText(locale, "Error: result output paths must remain inside the project.", "Erro: paths de saída de resultado devem permanecer dentro do projeto."))
			return 2
		}
	}
	// An output path written in the layout-1 vocabulary lands where the
	// instance's layout keeps it (spec pose-instance-path-resolver).
	jsonOut, junitOut, sarifOut, planOut = resolveOutputPath(root, jsonOut), resolveOutputPath(root, junitOut), resolveOutputPath(root, sarifOut), resolveOutputPath(root, planOut)
	// Two outputs that resolve to one file would replace each other: refuse
	// them before anything runs (batch review round 3 of
	// pose-instance-path-resolver, validation-output-alias-collision).
	// In a fixed order, so the refusal names the same flags, in the same
	// order, every time (batch round 39, path-resolver Order22).
	seenOutputs := map[string]string{}
	for _, output := range []struct{ flag, out string }{{"--json-out", jsonOut}, {"--junit", junitOut}, {"--sarif", sarifOut}, {"--emit-plan", planOut}} {
		flag, out := output.flag, output.out
		if out == "" {
			continue
		}
		key := filepath.Clean(filepath.FromSlash(out))
		if other, clash := seenOutputs[key]; clash {
			render(stdout, stderr).Failure(fmt.Sprintf(cliText(locale, "%s and %s resolve to the same file %s", "%s e %s resolvem para o mesmo arquivo %s"), other, flag, out))
			return 2
		}
		seenOutputs[key] = flag
	}
	canonicalResultsPath := ""
	if jsonOut != "" || carry {
		canonicalResultsPath = configuredDeliveryResultsPath(root)
	}
	if carry {
		switch {
		case moduleFilter != "" || stackFilter != "" || workspaceFilter != "" || changedFrom != "" || changedTo != "":
			render(stdout, stderr).Failure(cliText(locale, "--carry refreshes the whole canonical result; it cannot be combined with --module, --stack, --workspace, --root-only, --changed-from or --changed-to", "--carry renova o resultado canônico inteiro; não combina com --module, --stack, --workspace, --root-only, --changed-from ou --changed-to"))
			return 2
		case canonicalResultsPath == "":
			render(stdout, stderr).Failure(cliText(locale, "--carry needs results_path in .pose/policy/delivery.json", "--carry exige results_path em .pose/policy/delivery.json"))
			return 2
		case normalizeValidationOutputPath(jsonOut) != canonicalResultsPath:
			render(stdout, stderr).Failure(fmt.Sprintf(cliText(locale, "--carry writes the canonical result: use --json-out %s", "--carry grava o resultado canônico: use --json-out %s"), shellOperand(canonicalResultsPath)))
			return 2
		}
	}
	// The report --report writes records this run, so it reads this run's own
	// output. It used to look for a pose-validate.latest.log that native
	// validation never writes, and every report said "Fill manually" and "No
	// validation output detected" under an outcome it could not support (spec
	// pose-validate-report-carries-its-run).
	// The report records this run from the run's own structured result, not
	// from its printed output (spec pose-cli-output-rendering-system R5).
	// Capturing stdout to re-parse it is what made every printed line a
	// contract.
	if stackFilter != "" && !map[string]bool{"node": true, "go": true, "rust": true, "java": true, "python": true, "dotnet": true, "contract": true}[stackFilter] {
		fmt.Fprintf(stderr, cliText(locale, "Error: invalid --stack: %s\n", "Erro: --stack inválido: %s\n"), stackFilter)
		return 2
	}
	if moduleFilter == ".." || strings.HasPrefix(moduleFilter, "../") || filepath.IsAbs(moduleFilter) {
		fmt.Fprintln(stderr, cliText(locale, "Error: --module must remain inside the project.", "Erro: --module deve permanecer dentro do projeto."))
		return 2
	}
	// HEAD and its movement witness are pinned before any plan input is read:
	// the matrix and the module discovery then belong to this head, or the
	// end-of-run comparison sees the move (review round 13, N37).
	pinnedHead := ""
	if head, err := gitOutputBounded(root, 1024, "rev-parse", "HEAD"); err == nil {
		pinnedHead = strings.TrimSpace(string(head))
	}
	startReflog := movementWitness(root, pinnedHead)
	// The working copy must match the pinned head before the plan inputs are
	// read, by the same full predicate checked at the end: status, hidden
	// index entries and submodule checkouts (review round 14, N40 and N41).
	startedClean := pinnedHead != "" && validationMaterialClean(root, pinnedHead)
	matrixPath := posemodel.InstancePath(root, "indexes/validation-matrix.json")
	raw, err := os.ReadFile(matrixPath)
	if err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: validation matrix not found at %s\n", "Erro: matriz de validação não encontrada em %s\n"), matrixPath)
		return 2
	}
	matrix, err := parseValidationMatrix(raw)
	if err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: invalid validation matrix: %v\n", "Erro: matriz de validação inválida: %v\n"), err)
		return 2
	}
	if err := validateStructuredMatrixPaths(matrix); err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: invalid validation matrix path: %v\n", "Erro: path inválido na matriz de validação: %v\n"), err)
		return 2
	}
	if err := validateDeliveryMatrixContract(matrix); err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: invalid delivery validation contract: %v\n", "Erro: contrato de validação de delivery inválido: %v\n"), err)
		return 2
	}
	if matrixHasLegacyChecks(matrix) {
		fmt.Fprintln(stderr, cliText(locale, "Error: legacy shell 'command' checks are unsupported; migrate each check to program + args + env.", "Erro: checks shell legados em 'command' não são suportados; migre cada check para program + args + env."))
		return 2
	}
	if mode == "" {
		mode = matrix.Defaults.Mode
		if mode == "" {
			mode = "strict"
		}
	}
	modules, err := discoverValidationModules(root)
	if err != nil {
		fmt.Fprintf(stderr, cliText(locale, "Error: discovering modules: %v\n", "Erro: descobrir módulos: %v\n"), err)
		return 1
	}
	if workspaceFilter != "" {
		resolved, ok := resolveWorkspaceModulePath(root, modules, workspaceFilter)
		if !ok {
			fmt.Fprintf(stderr, cliText(locale, "Error: no module's manifest name matches --workspace %q.\n", "Erro: nenhum module tem name de manifesto igual a --workspace %q.\n"), workspaceFilter)
			return 2
		}
		moduleFilter = resolved
	}
	knownModules := map[string]bool{}
	for _, module := range modules {
		knownModules[module.Rel] = true
	}
	for rel, override := range matrix.ModuleOverrides {
		clean := filepath.ToSlash(filepath.Clean(rel))
		if clean == ".." || strings.HasPrefix(clean, "../") || filepath.IsAbs(rel) {
			fmt.Fprintf(stderr, cliText(locale, "Error: moduleOverrides contains a path outside the project: %s\n", "Erro: moduleOverrides contém path fora do projeto: %s\n"), rel)
			return 2
		}
		if knownModules[clean] {
			if override.Stack != "" {
				for idx := range modules {
					if modules[idx].Rel == clean {
						modules[idx].Stack = override.Stack
					}
				}
			}
			continue
		}
		abs := filepath.Join(root, filepath.FromSlash(clean))
		if info, err := os.Stat(abs); err == nil && info.IsDir() {
			stack := override.Stack
			if stack == "" {
				stack = "contract"
			}
			modules = append(modules, validationModule{Rel: clean, Abs: abs, Stack: stack})
			knownModules[clean] = true
		}
	}
	sort.Slice(modules, func(i, j int) bool { return modules[i].Rel < modules[j].Rel })
	var scope *scopeSelection
	if changedTo != "" && changedFrom == "" {
		fmt.Fprintln(stderr, cliText(locale, "Error: --changed-to requires --changed-from.", "Erro: --changed-to exige --changed-from."))
		return 2
	}
	if changedFrom != "" {
		sel, err := computeChangedScope(root, changedFrom, changedTo, modules)
		if err != nil {
			fmt.Fprintf(stderr, cliText(locale, "Error: changed-scope selection: %v\n", "Erro: seleção por escopo alterado: %v\n"), err)
			return 2
		}
		scope = &sel
		if explain {
			fmt.Fprintf(stdout, "[changed-scope] %s: %d changed file(s), %d/%d module(s) selected\n", sel.rangeLabel(), len(sel.Changed), len(sel.Selected), len(modules))
			for _, m := range modules {
				if reason, ok := sel.Selected[m.Rel]; ok {
					fmt.Fprintf(stdout, "  + %s: %s\n", m.Rel, reason)
				} else {
					fmt.Fprintf(stdout, "  - %s: not affected by %s\n", m.Rel, sel.rangeLabel())
				}
			}
		}
	}
	run := validationRunResult{
		SchemaVersion: validationResultSchema,
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		Mode:          mode,
		StackFilter:   stackFilter,
		ModuleFilter:  moduleFilter,
		Checks:        []checkResult{},
	}
	matrixDigest := sha256.Sum256(raw)
	run.MatrixSHA256 = "sha256:" + hex.EncodeToString(matrixDigest[:])
	run.EngineVersion = validationEngineIdentity()
	// The head is pinned before anything is planned: selection, carried
	// results and the end-of-run comparison all name this one commit (review
	// round 5, N14).
	run.GitHead = pinnedHead
	var carryState carryPlan
	if carry {
		carryState = planCarry(root, canonicalResultsPath, mode, run.MatrixSHA256, run.GitHead, matrix, modules)
		run.Carry = carryState.record
		out := render(stdout, stderr)
		if !carryState.record.Used {
			out.ContractLine("[carry] full run: " + carryState.record.Reason)
		} else {
			out.ContractLine(fmt.Sprintf("[carry] base %s: %d changed file(s), %d/%d module(s) run", carryState.record.BaseHead, carryState.record.Changed, len(carryState.record.Selected), len(modules)))
			if explain {
				for _, m := range modules {
					if reason, ok := carryState.record.Selected[m.Rel]; ok {
						out.ContractLine("  + " + m.Rel + ": " + reason)
					} else {
						out.ContractLine("  = " + m.Rel + ": carried from " + carryState.record.BaseHead)
					}
				}
			}
		}
	}
	if graph, err := buildCurrentDeliveryGraph(root); err == nil {
		run.ProvenanceDigest = graph.ProvenanceDigest
		run.ScopeProvenance = map[string]string{}
		seenSpecs := map[string]bool{}
		for _, set := range graph.ChangeSets {
			if set.Spec != "" {
				seenSpecs[set.Spec] = true
			}
		}
		// The binding names the committed tree. Checks run on the working copy, so a
		// working copy that differs from it in any material path validated something
		// else: the run then records the binding as unavailable.
		clean := materialWorktreeClean(root)
		for spec := range seenSpecs {
			run.ScopeProvenance[spec] = posemodel.ScopedDeliveryProvenanceDigest(graph, spec)
			if !clean {
				if run.MaterialProvenance == nil {
					run.MaterialProvenance = map[string]string{}
				}
				run.MaterialProvenance[spec] = posemodel.MaterialBindingUnavailable
			} else if material, ok := posemodel.MaterialBinding(graph, spec); ok {
				if run.MaterialProvenance == nil {
					run.MaterialProvenance = map[string]string{}
				}
				run.MaterialProvenance[spec] = material
			}
		}
	}
	failures := 0
	optionalFailures := 0
	executed := 0
	r := render(stdout, stderr)
	// A run recorded somewhere else is not the evidence a close reads (spec
	// pose-engine-diagnoses-operating-pitfalls R5). It is said before the
	// checks run, so a run that fails later, at the checks, the export or
	// the plan, still names the canonical command (batch round 32, N402).
	if hint := validationEvidenceHint(configuredDeliveryResultsPath(root), jsonOut, autoReport, locale); hint != "" {
		r.Hint(hint)
	}
	r.SetVerbose(verbose)
	for _, warning := range foreignProjectEnv(store.Root, os.Getenv) {
		r.Hint(warning)
	}
	// The counter needs the whole plan up front, so the checks a module runs are
	// resolved by one helper called twice: counting here, executing below. A
	// second copy of the filter logic would drift from this one.
	planned := 0
	for _, module := range modules {
		_, checks, selected := moduleValidationChecks(module, matrix, stackFilter, moduleFilter)
		if !selected {
			continue
		}
		if scope != nil {
			if _, inScope := scope.Selected[module.Rel]; !inScope {
				continue
			}
		}
		if carryState.carried(module.Rel) {
			continue
		}
		for _, check := range checks {
			if check.Program != "" {
				planned++
			}
		}
	}
	steps := r.Steps(planned)
	var entries []*validationEntry
	for _, module := range modules {
		override := matrix.ModuleOverrides[module.Rel]
		stack := module.Stack
		if override.Stack != "" {
			stack = override.Stack
		}
		if stackFilter != "" && stack != stackFilter || moduleFilter != "" && module.Rel != moduleFilter {
			continue
		}
		checks := append([]validationCheck(nil), matrix.Stacks[stack].Checks...)
		if override.ReplaceDefaultChecks {
			checks = nil
		}
		checks = append(checks, override.Checks...)
		if scope != nil {
			if _, selected := scope.Selected[module.Rel]; !selected {
				// R3: every unselected check keeps a machine-readable reason.
				reason := "changed-scope: module not affected by " + scope.rangeLabel()
				for _, check := range checks {
					if check.Program == "" {
						continue
					}
					severity := check.Severity
					if severity == "" {
						severity = "required"
					}
					entries = append(entries, &validationEntry{check: check, severity: severity, skip: reason, silent: true, result: checkResult{
						ID: module.Rel + "/" + stack + "/" + check.Name, Module: module.Rel,
						Stack: stack, Name: check.Name, Program: check.Program,
						Args: check.Args, Env: redactedEnv(check.Env), Severity: severity, EvidenceClass: check.EvidenceClass,
					}})
				}
				continue
			}
		}
		if carryState.carried(module.Rel) {
			for _, check := range checks {
				if check.Program == "" {
					continue
				}
				id := module.Rel + "/" + stack + "/" + check.Name
				entries = append(entries, &validationEntry{check: check, silent: true, carried: true, result: carryState.carriedResult(id)})
			}
			continue
		}
		moduleMode := mode
		if override.Mode != "" {
			moduleMode = override.Mode
		}
		entries = append(entries, &validationEntry{note: fmt.Sprintf("[module] %s (%s, mode=%s)", module.Rel, stack, moduleMode)})
		for _, check := range checks {
			if check.Program == "" {
				continue
			}
			severity := check.Severity
			if severity == "" {
				severity = "required"
			}
			entry := &validationEntry{check: check, moduleDir: module.Abs, severity: severity, done: make(chan struct{}), result: checkResult{
				ID: module.Rel + "/" + stack + "/" + check.Name, Module: module.Rel,
				Stack: stack, Name: check.Name, Program: check.Program,
				Args: check.Args, Env: redactedEnv(check.Env), Severity: severity, EvidenceClass: check.EvidenceClass,
			}}
			if check.Isolation == "required" {
				// The local CLI never weakens its boundary: isolated
				// execution is delegated to the Harness via --emit-plan.
				entry.skip = "requires isolated execution (harness) — include via --emit-plan"
				entry.isolated = true
			}
			entries = append(entries, entry)
		}
	}
	// Checks run up to jobs at a time; results are shown and counted here,
	// in matrix order, whatever order they finish in (spec
	// pose-validate-concurrent-steps R1). --verbose streams a check's output,
	// so it runs them one at a time.
	jobsSource := "flag"
	if jobs == 0 {
		// machine.jobs, then the engine's default (spec
		// pose-machine-use-settings R2).
		choice := posemodel.MachineJobsIn(store.FS, store.Root)
		// The machine is sampled only for a choice that uses it (batch
		// review round 8, N7).
		var resources validationResources
		if choice.Mode != "fixed" {
			resources = effectiveValidationResources(os.ReadFile, runtime.NumCPU())
		}
		switch choice.Mode {
		case "fixed":
			jobs, jobsSource = choice.N, "setting machine.jobs"
		case posemodel.MachineJobsAll:
			jobs, jobsSource = allValidationJobs(resources), "setting machine.jobs=all"
			// Which branch all took is said: the memory budget, or the
			// ceiling of 4 when that budget is not established (batch review
			// round 7, N5).
			if !resources.memoryKnown || resources.unresolved {
				jobsSource += ", memory budget not established: at most 4"
			}
		default:
			// Where auto came from is reported, and a stored value set aside
			// says why (batch review F2).
			jobs, jobsSource = defaultValidationJobs(resources), "auto ("+choice.Source+")"
			if choice.Source == "setting machine.jobs" {
				jobsSource = "setting machine.jobs=auto"
			}
			if choice.Problem != "" {
				// A source label, never the rejected value (batch review,
				// machine-use F2).
				jobsSource = "auto: machine.jobs was set aside as not valid"
				if choice.FileUnreadable {
					jobsSource = "auto: the settings file was set aside as unreadable"
				}
			}
		}
	}
	if verbose {
		jobs, jobsSource = 1, "--verbose"
	}
	run.Jobs = jobs
	run.JobsSource = jobsSource
	runCtx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	// The first signal cancels the run; a second one acts as it always did,
	// even while the run shuts down (review round 1, B4).
	go func() {
		<-runCtx.Done()
		stopSignals()
	}()
	if profile := r.ErrProfile(); profile.TTY && !profile.Quiet {
		r.Hint(fmt.Sprintf(cliText(locale, "jobs is a maximum (%d). Executed includes checks cancelled before launch. wall_seconds covers dispatch through ordered results, including waits and excluding setup and exports.", "jobs é o máximo (%d). Executed inclui checks cancelados antes de iniciar. wall_seconds vai do despacho até os resultados em ordem, incluindo esperas e excluindo preparação e exportação."), jobs))
		if jobs > 1 && cliout.IsTerminal(stderr) {
			progress := &validationProgress{out: stderr}
			for _, entry := range entries {
				entry.progress = progress
			}
		}
	}
	wallStart := time.Now()
	if jobs > 1 {
		go dispatchValidationEntries(runCtx, entries, jobs, matrix)
	}
	for _, entry := range entries {
		if entry.note != "" {
			steps.Note(entry.note)
			continue
		}
		if entry.carried {
			// A carried result counts toward the outcome exactly as it did in
			// its own run; a carried failure stays a failure (R4).
			run.Counts.Carried++
			switch entry.result.Outcome {
			case "pass":
				run.Counts.Passed++
			case "fail":
				if entry.result.Severity == "required" {
					failures++
					run.Counts.Failed++
				} else {
					optionalFailures++
					run.Counts.OptionalFailed++
				}
			case "skipped":
				run.Counts.Skipped++
			default:
				run.Counts.Errored++
				if entry.result.Severity == "required" {
					failures++
				} else {
					optionalFailures++
				}
			}
			run.Checks = append(run.Checks, entry.result)
			continue
		}
		if !entry.silent && !entry.isolated {
			if jobs > 1 {
				<-entry.done
			} else if runCtx.Err() != nil {
				entry.markCancelled()
			} else {
				entry.resolveWhen()
			}
		}
		if entry.skip != "" {
			entry.result.Outcome, entry.result.SkipReason = "skipped", entry.skip
			run.Counts.Skipped++
			if entry.isolated {
				entry.result.Isolation = "required"
				isolationChecks = append(isolationChecks, entry.result)
			}
			run.Checks = append(run.Checks, entry.result)
			// A skipped check used to print nothing at all, so a reader
			// could not tell it from one that never existed (R7).
			if !entry.silent {
				steps.Start(entry.check.Name, "").Resolve(cliout.StateSkipped, entry.skip)
			}
			continue
		}
		executed++
		run.Counts.Executed++
		step := steps.Start(entry.check.Name, strings.TrimSpace(entry.check.Program+" "+strings.Join(entry.check.Args, " "))).Named(entry.result.ID)
		if jobs == 1 && entry.result.Outcome == "" {
			entry.execute(runCtx, matrix, verbose, stdout, stderr, steps.Release)
		}
		result := &entry.result
		severity := entry.severity
		switch result.Outcome {
		case "pass":
			run.Counts.Passed++
		case "fail":
			if severity == "required" {
				failures++
				run.Counts.Failed++
			} else {
				optionalFailures++
				run.Counts.OptionalFailed++
			}
		default:
			run.Counts.Errored++
			if severity == "required" {
				failures++
			} else {
				optionalFailures++
			}
		}
		note := ""
		if result.LimitState != "" {
			note = result.LimitState
		} else if result.ExitCode != nil {
			note = fmt.Sprintf("exit=%d", *result.ExitCode)
		}
		if result.Outcome == "fail" || result.Outcome == "error" {
			// The summary names what failed inside the check too, so the
			// last lines a publish keeps say which tests to look at.
			if what := failedTestsIn(result.Output); what != "" {
				step.Named(result.ID + " (" + what + ")")
			}
		}
		step.Resolve(cliout.StateFromKey(result.Outcome), note)
		if !verbose && (result.Outcome == "fail" || result.Outcome == "error") {
			step.Detail(failureExcerpt(result.Output), jsonOut)
		}
		run.Checks = append(run.Checks, *result)
	}
	run.WallSeconds = time.Since(wallStart).Seconds()
	// A check that changed a tracked file changed the material it ran over: the
	// committed tree no longer describes what was validated.
	endedClean := materialTrackedUnchanged(root)
	// The run validated its recorded head only if HEAD never moved: a commit
	// made while checks ran would let them observe code the record does not
	// name (review round 4, N10).
	endHead := ""
	if head, err := gitOutputBounded(root, 1024, "rev-parse", "HEAD"); err == nil {
		endHead = strings.TrimSpace(string(head))
	}
	// Untracked material created while checks ran counts too (review round 8,
	// N21): only ignored files may differ from the recorded head.

	// Equal endpoints do not show HEAD never moved: H -> H' -> H leaves them
	// equal. The reflog must not have grown (review round 12, N34).
	// The witness covers HEAD and every submodule's HEAD: a submodule moved
	// away and back while checks ran is movement too (review round 15, N43).
	endReflog := movementWitness(root, run.GitHead)
	run.MaterialClean = startedClean && endedClean && run.GitHead != "" && endHead == run.GitHead && validationMaterialClean(root, run.GitHead) && startReflog != "" && endReflog == startReflog
	// A run that did not validate its recorded head binds no material: its
	// bindings would let a later tree make a misattributed pass current again
	// (review round 5, N12).
	if len(run.MaterialProvenance) > 0 && !run.MaterialClean {
		for spec := range run.MaterialProvenance {
			run.MaterialProvenance[spec] = posemodel.MaterialBindingUnavailable
		}
	}
	// A cancelled run never reads as a success, whatever the severity of the
	// checks it stopped (review round 1, B5).
	// A signal cancels the run even when no executed check saw it, as in an
	// all-carried run (review round 15, N45).
	cancelled := runCtx.Err() != nil
	for _, check := range run.Checks {
		cancelled = cancelled || check.LimitState == "cancelled"
	}
	if cancelled {
		run.Cancelled = finalizeCancellation(&run)
	}
	for _, line := range validationTimingNotes(run) {
		steps.Note(line)
	}
	steps.Summary()
	if executed == 0 && run.Counts.Carried == 0 {
		fmt.Fprintln(stdout, "No modules/checks matched the matrix and filters.")
	}
	result := "pass"
	if cancelled {
		failures++
		result = "fail"
		r.Verdict(cliout.Verdict{State: cliout.StateFail, Text: cliText(locale, "validation cancelled", "validação cancelada")})
	} else if failures > 0 {
		result = "fail"
		r.Verdict(cliout.Verdict{State: cliout.StateFail, Text: cliText(locale, "required check failed", "check obrigatório falhou")})
	} else {
		if optionalFailures > 0 {
			result = "partial"
			r.Finding(cliout.Finding{State: cliout.StateWarning, Code: "optional-check",
				Message: fmt.Sprintf(cliText(locale, "%d optional check(s) failed", "%d check(s) opcional(is) falharam"), optionalFailures)})
		}
		r.Verdict(cliout.Verdict{State: cliout.StatePass})
	}
	run.Outcome = result
	usageFindings := make([]usageFinding, 0, run.Counts.Failed+run.Counts.OptionalFailed+run.Counts.Errored)
	for _, check := range run.Checks {
		if check.Outcome != "fail" && check.Outcome != "error" {
			continue
		}
		severity := check.Severity
		if check.Outcome == "error" {
			severity = "error"
		}
		usageFindings = append(usageFindings, usageFinding{ID: check.ID, Severity: severity})
	}
	noteUsageFindings(stdout, result, usageFindings, true)
	for name, writer := range map[string]struct {
		path  string
		write func(string, validationRunResult) error
	}{
		"json":  {jsonOut, writeValidationJSON},
		"junit": {junitOut, writeValidationJUnit},
		"sarif": {sarifOut, writeValidationSARIF},
	} {
		if writer.path == "" {
			continue
		}
		target := filepath.Join(root, filepath.FromSlash(writer.path))
		if name == "json" && canonicalResultsPath != "" && normalizeValidationOutputPath(writer.path) == canonicalResultsPath {
			err := publishCanonicalValidationJSONIn(store, writer.path, canonicalResultsPath, run)
			if err != nil {
				if errors.Is(err, posemodel.ErrPublishUnsynced) {
					out := render(stdout, stderr)
					out.ContractLine(fmt.Sprintf("%s: %s", name, target))
					out.Finding(cliout.Finding{State: cliout.StateWarning, Code: "validation-result-durability",
						Message: fmt.Sprintf("%s result was published but durability is unconfirmed: %v", name, err)})
					return 1
				}
				render(io.Discard, stderr).Failure(fmt.Sprintf(cliText(locale, "writing %s result: %v", "escrevendo resultado %s: %v"), name, err))
				return 1
			}
			render(stdout, stderr).ContractLine(fmt.Sprintf("%s: %s", name, target))
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			fmt.Fprintf(stderr, cliText(locale, "Error: creating %s result directory: %v\n", "Erro: criando diretório do resultado %s: %v\n"), name, err)
			return 1
		}
		if err := writer.write(target, run); err != nil {
			fmt.Fprintf(stderr, cliText(locale, "Error: writing %s result: %v\n", "Erro: escrevendo resultado %s: %v\n"), name, err)
			return 1
		}
		fmt.Fprintf(stdout, "%s: %s\n", name, target)
	}
	// A whole, clean run is kept beside the repository, so a later run at a
	// descendant head can carry what the change did not touch (spec
	// pose-review-batch-prepare-reuses-and-parallelizes R1).
	if moduleFilter == "" && stackFilter == "" && workspaceFilter == "" && changedFrom == "" && run.MaterialClean && !run.Cancelled {
		keepValidationForCarry(root, run)
	}
	if planOut != "" {
		digest := sha256.Sum256(raw)
		head := ""
		if out, err := posemodel.RawHistoryGit(root, "rev-parse", "HEAD").Output(); err == nil {
			head = strings.TrimSpace(string(out))
		}
		plan := executionPlan{
			SchemaVersion: validationResultSchema,
			GeneratedAt:   run.GeneratedAt,
			ProjectID:     posemodel.DefaultProjectID(root),
			Spec:          reportTask,
			GitHead:       head,
			MatrixSHA256:  hex.EncodeToString(digest[:]),
			Checks:        isolationChecks,
			Approval:      planApproval{Required: true},
		}
		if plan.Checks == nil {
			plan.Checks = []checkResult{}
		}
		target := filepath.Join(root, filepath.FromSlash(planOut))
		if err := writeExecutionPlan(target, plan); err != nil {
			fmt.Fprintf(stderr, cliText(locale, "Error: writing execution plan: %v\n", "Erro: escrevendo plano de execução: %v\n"), err)
			return 1
		}
		fmt.Fprintf(stdout, "plan: %s (%d isolated check(s); approval required before Harness execution)\n", target, len(plan.Checks))
	}
	if autoReport {
		if reportTask == "" {
			reportTask = "validate-native"
		}
		reportArgs := []string{"--task", reportTask, "--context", "auto-validate", "--validation-profile", mode}
		// The outcome travels inside the summary, so it stays derived rather
		// than being recorded as a manual assertion.
		_ = runReportWith(root, reportArgs, nil, validationSummaryOf(run), io.Discard, stderr)
	}
	if failures > 0 {
		return 1
	}
	return 0
}

// validationSummaryOf projects a finished run for `pose report`: the commands
// it executed and one line per check, with the outcome the run reached. It is
// the structured replacement for parsing the printed output (spec
// pose-cli-output-rendering-system R5).
// moduleValidationChecks resolves the stack and checks one module runs after
// overrides, and whether the stack/module filters select it at all. The counting
// pass and the executing pass share it so a filter can never mean two things
// (spec pose-cli-output-rendering-system R6).
func moduleValidationChecks(module validationModule, matrix validationMatrix, stackFilter, moduleFilter string) (string, []validationCheck, bool) {
	override := matrix.ModuleOverrides[module.Rel]
	stack := module.Stack
	if override.Stack != "" {
		stack = override.Stack
	}
	if stackFilter != "" && stack != stackFilter || moduleFilter != "" && module.Rel != moduleFilter {
		return stack, nil, false
	}
	checks := append([]validationCheck(nil), matrix.Stacks[stack].Checks...)
	if override.ReplaceDefaultChecks {
		checks = nil
	}
	return stack, append(checks, override.Checks...), true
}

// tailLines keeps the last n lines of a check's captured output: enough to see
// why it failed, with the full output one path away.
// goTestFailure matches the lines go test prints for what failed: a test
// (--- FAIL: name), a package that did not build, a panic.
var goTestFailure = regexp.MustCompile(`^\s*--- FAIL: (\S+)|^FAIL\s+(\S+)\s+\[(build failed|setup failed)\]|^(panic): `)

// failedTestsIn names, from a check's output, the tests that failed, the
// packages that did not build and a panic, at most five and then "+N";
// "" when the output names none, as a check that is not go test.
func failedTestsIn(output string) string {
	seen := map[string]bool{}
	names := []string{}
	named := false
	for _, line := range strings.Split(output, "\n") {
		// A package that failed with no failure named in it exited on its
		// own (os.Exit, log.Fatal, a detected race): the package is what
		// failed (spec pose-a-failed-package-is-named).
		if pkg := goTestPackageFailure.FindStringSubmatch(line); pkg != nil {
			if !named && !seen[pkg[1]] {
				seen[pkg[1]] = true
				names = append(names, pkg[1])
			}
			named = false
			continue
		}
		m := goTestFailure.FindStringSubmatch(line)
		name := ""
		switch {
		case m == nil:
			continue
		case m[1] != "":
			name = m[1]
		case m[2] != "":
			name = m[2] + " " + m[3]
		default:
			name = m[4]
		}
		named = true
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	if len(names) > 5 {
		names = append(names[:5], fmt.Sprintf("+%d", len(names)-5))
	}
	return strings.Join(names, ", ")
}

// goTestPackageFailure is a package's failed result line, with its time;
// goTestPackageResult is any package's result line.
var (
	goTestPackageFailure = regexp.MustCompile(`^FAIL\s+(\S+)\s+[0-9.]+s$`)
	goTestPackageResult  = regexp.MustCompile(`^(ok|FAIL|\?)\s+\S+`)
)

// goTestPackageLeadLines bounds the lines an excerpt shows before a package
// that failed with no failure named in it.
const goTestPackageLeadLines = 15

// goTestBoundary ends the excerpt of one failure: the next test's start or
// result, or the package's.
var goTestBoundary = regexp.MustCompile(`^\s*(=== (RUN|PAUSE|CONT|NAME)|--- (PASS|FAIL|SKIP):)|^(PASS|FAIL)$|^(ok|FAIL|---)\s`)

// failureExcerptLines bounds the excerpt a failed check prints.
const failureExcerptLines = 40

// failureExcerpt is what a failed check shows: each go test failure with the
// lines it printed, and a panic with its first lines, at most
// failureExcerptLines; the last ten lines when the output holds none, as a
// check that is not go test (spec pose-operator-flow-gaps-of-2026-12-15 R5).
func failureExcerpt(output string) string {
	lines := strings.Split(strings.TrimRight(output, "\n"), "\n")
	out := []string{}
	named := false
	for i := 0; i < len(lines) && len(out) < failureExcerptLines; i++ {
		if goTestPackageFailure.MatchString(lines[i]) {
			// What made the package fail precedes its result line: the
			// lines since the previous package's result, at most
			// goTestPackageLeadLines.
			if !named {
				start := i
				for start > 0 && i-start < goTestPackageLeadLines && !goTestPackageResult.MatchString(lines[start-1]) {
					start--
				}
				for _, line := range lines[start : i+1] {
					if len(out) < failureExcerptLines {
						out = append(out, line)
					}
				}
			}
			named = false
			continue
		}
		m := goTestFailure.FindStringSubmatch(lines[i])
		if m == nil || m[2] != "" {
			continue
		}
		named = true
		out = append(out, lines[i])
		for j := i + 1; j < len(lines) && len(out) < failureExcerptLines; j++ {
			if m[4] == "" && goTestBoundary.MatchString(lines[j]) || m[4] != "" && j-i > 10 {
				break
			}
			out = append(out, lines[j])
			i = j
		}
	}
	if len(out) == 0 {
		return tailLines(output, 10)
	}
	if len(out) >= failureExcerptLines {
		out = append(out, "…")
	}
	return strings.Join(out, "\n")
}

func tailLines(text string, n int) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) <= n {
		return strings.Join(lines, "\n")
	}
	return strings.Join(lines[len(lines)-n:], "\n")
}

func validationSummaryOf(run validationRunResult) *validationSummary {
	summary := &validationSummary{Outcome: run.Outcome}
	for _, check := range run.Checks {
		if check.CarriedFrom != "" {
			// Carried, not executed: kept apart with where and when it ran
			// (spec pose-validate-carry-report-and-closeout-coverage R1, R2).
			carriedLine := fmt.Sprintf("[%s] %s (carried from %s, generated at %s)", check.Outcome, check.ID, check.CarriedFrom, check.CarriedGeneratedAt)
			// The skip reason and exit code the check had, as an executed
			// check shows them (review round 1, N6).
			if check.SkipReason != "" {
				carriedLine += " (" + check.SkipReason + ")"
			}
			if check.ExitCode != nil {
				carriedLine += fmt.Sprintf(" exit=%d", *check.ExitCode)
			}
			summary.Carried = append(summary.Carried, carriedLine)
			continue
		}
		command := strings.TrimSpace(check.Program + " " + strings.Join(check.Args, " "))
		if check.Outcome != "skipped" && command != "" {
			summary.Commands = append(summary.Commands, command)
		}
		line := "- [" + check.Outcome + "] " + check.ID
		switch {
		case check.SkipReason != "":
			line += " (" + check.SkipReason + ")"
		case check.DurationSeconds > 0:
			line += fmt.Sprintf(" (%.1fs)", check.DurationSeconds)
		}
		if check.ExitCode != nil {
			line += fmt.Sprintf(" exit=%d", *check.ExitCode)
		}
		summary.Results = append(summary.Results, line)
	}
	// The report records the run's verdict too, built from the outcome rather
	// than copied from the printed line, so the recorded evidence keeps its
	// shape while the terminal is free to change.
	if run.Counts.OptionalFailed > 0 {
		summary.Results = append(summary.Results, fmt.Sprintf("Warning: %d optional check(s) failed.", run.Counts.OptionalFailed))
	}
	switch run.Outcome {
	case "fail":
		summary.Results = append(summary.Results, "Result: FAILURE (required check failed)")
	default:
		summary.Results = append(summary.Results, "Result: SUCCESS")
	}
	return summary
}

func sanitizeGoCheckArgs(ctx context.Context, dir, program string, args []string) []string {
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
	cmd := exec.CommandContext(ctx, "go", "list", "./...")
	cmd.Dir = dir
	setProcessGroup(cmd)
	cmd.Cancel = func() error { return killProcessGroup(cmd) }
	out, err := cmd.Output()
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

// materialWorktreeClean reports whether the working copy equals HEAD in every
// path outside the administrative classes, untracked files included. A status
// that cannot be read is not clean.
func materialWorktreeClean(root string) bool {
	// Mode changes count whatever core.fileMode says (review round 13, N36).
	out, err := gitOutputBounded(root, 16*1024*1024, "-c", "core.fileMode=true", "status", "--porcelain=v1", "-z", "--ignore-submodules=none", "--untracked-files=all")
	if err != nil {
		return false
	}
	records := strings.Split(string(out), "\x00")
	var administrative []string
	for i := 0; i < len(records); i++ {
		record := records[i]
		if len(record) < 4 {
			continue
		}
		paths := []string{record[3:]}
		if record[0] == 'R' || record[0] == 'C' || record[1] == 'R' || record[1] == 'C' {
			// A rename or copy carries its source as the next record.
			if i+1 < len(records) {
				i++
				paths = append(paths, records[i])
			}
		}
		for _, p := range paths {
			if !posemodel.IsAdministrativePathAt(root, p) {
				return false
			}
			administrative = append(administrative, p)
		}
	}
	return administrativeRecordsAreRegular(root, administrative)
}

// materialTrackedUnchanged reports whether no tracked file differs from HEAD
// outside the administrative records. Untracked files are not counted: checks
// leave build products behind, and those are not the material they ran over.
func materialTrackedUnchanged(root string) bool {
	out, err := gitOutputBounded(root, 16*1024*1024, "-c", "core.fileMode=true", "status", "--porcelain=v1", "-z", "--ignore-submodules=none", "--untracked-files=no")
	if err != nil {
		return false
	}
	records := strings.Split(string(out), "\x00")
	var administrative []string
	for i := 0; i < len(records); i++ {
		record := records[i]
		if len(record) < 4 {
			continue
		}
		paths := []string{record[3:]}
		if record[0] == 'R' || record[0] == 'C' || record[1] == 'R' || record[1] == 'C' {
			if i+1 < len(records) {
				i++
				paths = append(paths, records[i])
			}
		}
		for _, p := range paths {
			if !posemodel.IsAdministrativePathAt(root, p) {
				return false
			}
			administrative = append(administrative, p)
		}
	}
	return administrativeRecordsAreRegular(root, administrative)
}

// administrativeRecordsAreRegular reports whether every changed administrative
// path is a regular file at HEAD (or new): editing a committed symlink or
// submodule inside a class is a material change, as in MaterialSetDigest.
func administrativeRecordsAreRegular(root string, paths []string) bool {
	if len(paths) == 0 {
		return true
	}
	args := []string{"ls-tree", "-z", "HEAD", "--"}
	for _, p := range paths {
		if strings.ContainsAny(p, "\n\x00") {
			return false
		}
		// The working copy as well as HEAD: a regular record replaced by a link, or
		// a new link, is not a record.
		if info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(p))); err == nil && !info.Mode().IsRegular() {
			return false
		}
		args = append(args, ":(literal)"+p)
	}
	out, err := gitOutputBounded(root, 8*1024*1024, args...)
	if err != nil {
		return false
	}
	for _, record := range strings.Split(string(out), "\x00") {
		meta, _, ok := strings.Cut(record, "\t")
		if !ok {
			continue
		}
		if fields := strings.Fields(meta); len(fields) == 3 && fields[0] != "100644" && fields[0] != "100755" {
			return false
		}
	}
	return true
}

func resolveOutputPath(root, out string) string {
	if out == "" {
		return ""
	}
	return posemodel.ResolveInstanceRef(root, out)
}

// foreignProjectEnv names the project variables of the environment that
// point to another project than root: the checks inherit them and resolve
// that project instead (spec pose-engine-diagnoses-operating-pitfalls R3).
func foreignProjectEnv(root string, getenv func(string) string) []string {
	out := []string{}
	const fix = "; the checks inherit it: unset it for this run"
	// The values are the environment's: quoted, so a newline in one cannot
	// read as another diagnostic (batch round 30, N11).
	if v := getenv("POSE_PROJECT_ROOT"); v != "" && !sameCLIProjectRoot(v, root) {
		out = append(out, "POSE_PROJECT_ROOT points to "+strconv.Quote(v)+", not to this project"+fix)
	}
	// Both directions of the binding are checked, as the resolver checks
	// them: the ids the roots map binds to this root, and where it maps this
	// project's id (batch round 31, Binding).
	here := []string{}
	roots, err := posemodel.ParseRootsJSON(getenv("POSE_PROJECT_ROOTS"))
	if err != nil {
		out = append(out, "POSE_PROJECT_ROOTS does not read: "+err.Error()+fix)
	} else if len(roots) > 0 {
		for id, path := range roots {
			if sameCLIProjectRoot(path, root) {
				here = append(here, id)
			}
		}
		sort.Strings(here)
		switch len(here) {
		case 0:
			out = append(out, "POSE_PROJECT_ROOTS names no root at this project"+fix)
		case 1:
		default:
			out = append(out, "POSE_PROJECT_ROOTS binds this project to more than one id ("+strings.Join(here, ", ")+")"+fix)
		}
	}
	declared := ""
	if id, ok, err := posemodel.ReadProjectFile(root); err == nil && ok {
		declared = id
	}
	if declared != "" && len(here) == 1 && here[0] != declared {
		out = append(out, "POSE_PROJECT_ROOTS binds this project to "+strconv.Quote(here[0])+", and .pose/project.json declares "+declared+fix)
	}
	// The default project ID is compared with what .pose/project.json
	// declares, with or without a roots map, as the resolver does; a map
	// alias does not stand in for the declaration (batch round 30, N2).
	envID := getenv("POSE_DEFAULT_PROJECT_ID")
	want := declared
	if want == "" && len(here) == 1 {
		want = here[0]
	}
	if envID != "" && want != "" && envID != want {
		out = append(out, "POSE_DEFAULT_PROJECT_ID is "+strconv.Quote(envID)+", and this project is "+want+fix)
	}
	// This project's id mapped to another root is a binding the resolver
	// refuses, whatever binds this root.
	self := want
	if self == "" {
		self = envID
	}
	if path, ok := roots[self]; ok && self != "" && !sameCLIProjectRoot(path, root) {
		out = append(out, "POSE_PROJECT_ROOTS maps "+self+", this project's id, to "+strconv.Quote(path)+fix)
	}
	return out
}

// validationEvidenceHint says when a run's recorded results are not the
// closeout evidence: written to another file than results_path, or only as a
// report.
func validationEvidenceHint(resultsPath, jsonOut string, report bool, locale cliLocale) string {
	if resultsPath == "" || (jsonOut == "" && !report) {
		return ""
	}
	if jsonOut != "" && normalizeValidationOutputPath(jsonOut) == resultsPath {
		return ""
	}
	return fmt.Sprintf(cliText(locale,
		"these results are not the closeout evidence: pose close and the review seal read %s; record it with `pose validate --json-out %s`",
		"estes resultados não são a evidência do fechamento: o pose close e o selo da revisão leem %s; grave-a com `pose validate --json-out %s`"), resultsPath, shellOperand(resultsPath))
}

// shellOperand writes a path into a suggested command as one shell operand:
// as is when it holds only characters no shell splits or expands, quoted
// otherwise (batch round 30, N5).
func shellOperand(s string) string {
	// A path that starts with a dash would be read as an option: it is
	// quoted as ./-path (batch round 31, Operand).
	if strings.HasPrefix(s, "-") {
		s = "./" + s
	}
	if s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._/@%+=:,-", r))
	}) < 0 {
		return s
	}
	return shellQuote(s)
}

// validationCarryCacheKeep is how many whole runs the carry cache keeps.
const validationCarryCacheKeep = 8

// validationCarryCacheDir is where whole, clean runs are kept: in the
// repository's common Git directory, shared by its worktrees and never
// committed.
func validationCarryCacheDir(root string) (string, error) {
	out, err := posemodel.RawHistoryGit(root, "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	if err != nil {
		return "", err
	}
	return filepath.Join(gitOutputLine(out), "pose-validations"), nil
}

// gitOutputLine is a one-line Git answer without its line ending only: a
// path may end in spaces, and trimming them would name a sibling (batch
// round 33, Common5).
// Git ends its answer with LF on every platform but Windows, where a CR
// may precede it; a path of its own may end in a carriage return on Unix,
// which is kept, or it would name a sibling (batch round 34, prepare N602).
func gitOutputLine(out []byte) string {
	line := strings.TrimSuffix(string(out), "\n")
	if runtime.GOOS == "windows" {
		line = strings.TrimSuffix(line, "\r")
	}
	return line
}

// validationCarryCacheName is a kept run's file name: a full commit id and
// a mode. Nothing else in the cache directory is the cache's (batch round
// 30, N3 and N4).
var validationCarryCacheName = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})-([a-z0-9][a-z0-9_-]*)\.json$`)

// validationCarryCacheMaxBytes bounds a kept run read back.
const validationCarryCacheMaxBytes = 64 << 20

// openValidationCarryCache opens the cache directory as a root, creating
// it when asked; a directory that is a link is not the cache. The directory
// opened must be the one checked: OpenRoot follows a link, so a swap between
// the check and the opening is refused (batch round 31, Dir3). A project
// below the Git top keeps its runs apart, keyed by its path from the top,
// which every worktree shares: the relative check ids of sub/ are not those
// of the repository's top (batch round 31, Root3).
func openValidationCarryCache(root string, create bool) (*os.Root, error) {
	dir, err := validationCarryCacheDir(root)
	if err != nil {
		return nil, err
	}
	prefix, err := posemodel.RawHistoryGit(root, "rev-parse", "--show-prefix").Output()
	if err != nil {
		return nil, err
	}
	if create {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	cache, err := openCheckedDir(dir, nil, "")
	if err != nil {
		return nil, err
	}
	sub := gitPrefixKey(prefix)
	if sub == "" {
		return cache, nil
	}
	sum := sha256.Sum256([]byte(sub))
	name := "p-" + hex.EncodeToString(sum[:8])
	if create {
		if err := cache.Mkdir(name, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
			cache.Close()
			return nil, err
		}
	}
	defer cache.Close()
	return openCheckedDir(name, cache, name)
}

// gitPrefixKey is the subdirectory git rev-parse --show-prefix printed,
// without its trailing slash: only Git's line terminator is stripped, so a
// directory named with spaces keeps its own key and never shares the
// top-level one (batch round 32, Prefix4).
func gitPrefixKey(out []byte) string {
	p := strings.TrimSuffix(string(out), "\n")
	p = strings.TrimSuffix(p, "\r")
	return strings.TrimSuffix(p, "/")
}

// openCheckedDir opens dir (in parent when given) as a root only when it is
// a directory, not a link, and the directory opened is the one checked.
func openCheckedDir(dir string, parent *os.Root, name string) (*os.Root, error) {
	var info fs.FileInfo
	var err error
	if parent != nil {
		info, err = parent.Lstat(name)
	} else {
		info, err = os.Lstat(dir)
	}
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("the validation cache is not a directory")
	}
	if betweenCacheCheckAndOpen != nil {
		betweenCacheCheckAndOpen()
	}
	var opened *os.Root
	if parent != nil {
		opened, err = parent.OpenRoot(name)
	} else {
		opened, err = os.OpenRoot(dir)
	}
	if err != nil {
		return nil, err
	}
	if now, err := opened.Stat("."); err != nil || !os.SameFile(info, now) {
		opened.Close()
		return nil, fmt.Errorf("the validation cache changed while it was opened")
	}
	return opened, nil
}

// betweenCacheCheckAndOpen lets a test act between a cache directory's
// check and its opening.
var betweenCacheCheckAndOpen func()

// beforeCarryList lets a test act once a keep published its entry, before
// it lists the cache.
var beforeCarryList func()

// keptValidationOf is run as the cache keeps it: without any check's
// output. A check's output can print an inherited value only the
// configured ones are redacted from; the cache serves the carry, which
// needs the outcomes, never the output, and a cached run without it stays
// within the reader's bound (batch round 36, prepare N808 and N807).
func keptValidationOf(run validationRunResult) validationRunResult {
	checks := make([]checkResult, len(run.Checks))
	for i, c := range run.Checks {
		c.Output = ""
		checks[i] = c
	}
	run.Checks = checks
	return run
}

// betweenCarryListAndPrune lets a test act while a keep holds the cache lock,
// between listing the entries and pruning them.
var betweenCarryListAndPrune func()

// keepValidationForCarry stores run under its head and mode, keeping the
// newest few; a failure to keep it changes nothing about the run. The entry
// is published whole, never through a link, and only the cache's own
// regular entries are pruned (batch round 30, N2 and N4).
func keepValidationForCarry(root string, run validationRunResult) {
	name := run.GitHead + "-" + run.Mode + ".json"
	if !validationCarryCacheName.MatchString(name) {
		return
	}
	cache, err := openValidationCarryCache(root, true)
	if err != nil {
		return
	}
	defer cache.Close()
	// Publication and retention are one step across the worktrees: a keep
	// that listed the oldest entry never removes one another keep just
	// published under that name (batch round 31, Prune3).
	common, err := validationCarryCacheDir(root)
	if err != nil {
		return
	}
	release, err := posemodel.LockFileAt(common+".lock", "the validation cache lock")
	if err != nil {
		return
	}
	defer release()
	payload, err := marshalValidationJSON(keptValidationOf(run))
	// What the reader refuses is never kept, so it never takes a slot of
	// the newest runs (batch round 36, prepare N807).
	if err != nil || len(payload) > validationCarryCacheMaxBytes || posemodel.PublishIn(cache, name, payload, 0o600) != nil {
		return
	}
	// The publication order is kept under the lock beside the entries: a
	// run that started earlier but was kept later is newer, whatever time
	// it records or the clock stamps (batch round 36, prepare N801).
	// Each project's cache keeps its own order: a nested project sharing
	// the Git directory never reorders the root's entries (batch round 37,
	// prepare N901).
	orderPath, err := validationCarryOrderPath(root, common)
	if err != nil {
		return
	}
	order := readCarryPublicationOrder(orderPath)
	order = append(slices.DeleteFunc(order, func(n string) bool { return n == name }), name)
	if len(order) > validationCarryOrderMax {
		order = order[len(order)-validationCarryOrderMax:]
	}
	_ = posemodel.WriteFileAtomic(orderPath, []byte(strings.Join(order, "\n")+"\n"), 0o600)
	position := map[string]int{}
	for i, n := range order {
		position[n] = i + 1
	}
	if beforeCarryList != nil {
		beforeCarryList()
	}
	dir, err := cache.Open(".")
	if err != nil {
		return
	}
	entries, err := dir.ReadDir(-1)
	dir.Close()
	if err != nil {
		return
	}
	type aged struct {
		name      string
		mod       time.Time
		generated string
	}
	files := []aged{}
	for _, e := range entries {
		if !validationCarryCacheName.MatchString(e.Name()) {
			continue
		}
		if info, err := cache.Lstat(e.Name()); err == nil && info.Mode().IsRegular() {
			files = append(files, aged{name: e.Name(), mod: info.ModTime()})
		}
	}
	if betweenCarryListAndPrune != nil {
		betweenCarryListAndPrune()
	}
	if len(files) <= validationCarryCacheKeep {
		return
	}
	// The newest eight are kept: the entry just published always, then by
	// time; entries a coarse clock stamps alike are ordered by the time
	// their run records, never by listing order (batch round 35, prepare
	// N706).
	for i := range files {
		if head, mode, ok := strings.Cut(strings.TrimSuffix(files[i].name, ".json"), "-"); ok {
			if kept, ok := readKeptValidation(cache, head, mode); ok {
				files[i].generated = kept.GeneratedAt
			}
		}
	}
	sort.SliceStable(files, func(i, j int) bool {
		if (files[i].name == name) != (files[j].name == name) {
			return files[i].name == name
		}
		if position[files[i].name] != position[files[j].name] {
			return position[files[i].name] > position[files[j].name]
		}
		if !files[i].mod.Equal(files[j].mod) {
			return files[i].mod.After(files[j].mod)
		}
		return files[i].generated > files[j].generated
	})
	for _, f := range files[validationCarryCacheKeep:] {
		_ = cache.Remove(f.name)
	}
}

// validationCarryOrderSuffix names the cache's publication order, oldest
// first, beside its lock; validationCarryOrderMax bounds it.
const (
	validationCarryOrderSuffix = ".order"
	validationCarryOrderMax    = 64
)

// validationCarryOrderPath is the publication order file of root's
// project cache, beside the shared cache lock.
func validationCarryOrderPath(root, common string) (string, error) {
	prefix, err := posemodel.RawHistoryGit(root, "rev-parse", "--show-prefix").Output()
	if err != nil {
		return "", err
	}
	sub := gitPrefixKey(prefix)
	if sub == "" {
		return common + validationCarryOrderSuffix, nil
	}
	sum := sha256.Sum256([]byte(sub))
	return common + ".p-" + hex.EncodeToString(sum[:8]) + validationCarryOrderSuffix, nil
}

// readCarryPublicationOrder reads the cache's publication order, bounded,
// keeping only entry names; an unreadable order is none.
func readCarryPublicationOrder(path string) []string {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	raw, err := posemodel.ReadRegularFileBounded(path, info, 64<<10)
	if err != nil {
		return nil
	}
	order := []string{}
	for _, line := range strings.Split(string(raw), "\n") {
		if validationCarryCacheName.MatchString(line) && !slices.Contains(order, line) {
			order = append(order, line)
		}
	}
	return order
}

// readKeptValidation reads a kept run, bounded, from a regular entry, and
// only when it records the head and mode its name gives (batch round 30,
// N3 and N4).
func readKeptValidation(cache *os.Root, head, mode string) (validationRunResult, bool) {
	var run validationRunResult
	name := head + "-" + mode + ".json"
	info, err := cache.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > validationCarryCacheMaxBytes {
		return run, false
	}
	f, err := cache.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return run, false
	}
	defer f.Close()
	if opened, err := f.Stat(); err != nil || !os.SameFile(opened, info) {
		return run, false
	}
	raw, err := io.ReadAll(io.LimitReader(f, validationCarryCacheMaxBytes+1))
	if err != nil || len(raw) > validationCarryCacheMaxBytes || json.Unmarshal(raw, &run) != nil {
		return run, false
	}
	// A cache file kept by an earlier engine may still hold check output:
	// it is stripped on read, before anything publishes the run (batch
	// round 37, prepare N902).
	run = keptValidationOf(run)
	return run, run.GitHead == head && run.Mode == mode && keptRunWhole(run)
}

// keptRunWhole reports whether a kept run is one the carry can use: of the
// current schema, unfiltered, not cancelled and over a clean working copy. A
// closer file that is not is skipped for the next candidate, rather than
// published as the seed the carry would then refuse (batch round 32,
// Base4).
func keptRunWhole(run validationRunResult) bool {
	if run.SchemaVersion != validationResultSchema || run.ModuleFilter != "" || run.StackFilter != "" || run.Cancelled || !run.MaterialClean {
		return false
	}
	// The fields its producer always writes are there too: a nearer object
	// without its matrix, engine, time or checks is skipped for a run the
	// carry can compare, not published as a seed it then refuses (batch
	// round 33, Whole5).
	if run.MatrixSHA256 == "" || run.EngineVersion == "" || len(run.Checks) == 0 {
		return false
	}
	if _, err := time.Parse(time.RFC3339Nano, run.GeneratedAt); err != nil {
		return false
	}
	// Every check is named once: a duplicate or empty id, which the carry
	// refuses, makes the run no seed, and the search goes on to a farther
	// one (batch round 34, prepare N601).
	seen := map[string]bool{}
	for _, check := range run.Checks {
		if check.LimitState == "cancelled" || strings.TrimSpace(check.ID) == "" || seen[check.ID] {
			return false
		}
		seen[check.ID] = true
	}
	return true
}

// parentPathDistance is the length of the shortest parent path from HEAD
// back to head, the nearest-ancestor measure: rev-list --count counts every
// commit of the range, so at a merge a grandparent on a short side could
// outrank a parent on a long one (batch round 32, Distance4).
func parentPathDistance(root, head string) (int, bool) {
	top, err := posemodel.RawHistoryGit(root, "rev-parse", "HEAD").Output()
	if err != nil {
		return 0, false
	}
	start := strings.TrimSpace(string(top))
	if start == head {
		return 0, true
	}
	out, err := posemodel.RawHistoryGit(root, "rev-list", "--parents", "--ancestry-path", head+"..HEAD").Output()
	if err != nil {
		return 0, false
	}
	parents := map[string][]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 0 {
			parents[fields[0]] = fields[1:]
		}
	}
	dist := map[string]int{start: 0}
	queue := []string{start}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		for _, p := range parents[c] {
			if p == head {
				return dist[c] + 1, true
			}
			if _, seen := dist[p]; !seen {
				if _, inRange := parents[p]; inRange {
					dist[p] = dist[c] + 1
					queue = append(queue, p)
				}
			}
		}
	}
	return 0, false
}

// seedValidationCarry copies into root's results path the kept run, in
// mode, whose head is the nearest ancestor of root's HEAD (or HEAD itself),
// so `pose validate --carry` carries what changed nothing since. It answers
// the head it seeded, "" when no kept run applies. The seed is published
// as validate publishes its results: the policy is read again under the
// governance guard and the file replaced whole, never through a link
// (batch round 30, N1); a results path outside the administrative records
// is not seeded, since the seed would make the material unclean before the
// validation reads it (N6).
func seedValidationCarry(root, resultsPath, mode string) string {
	if !posemodel.IsAdministrativePathAt(root, resultsPath) {
		return ""
	}
	cache, err := openValidationCarryCache(root, false)
	if err != nil {
		return ""
	}
	defer cache.Close()
	dir, err := cache.Open(".")
	if err != nil {
		return ""
	}
	entries, err := dir.ReadDir(-1)
	dir.Close()
	if err != nil {
		return ""
	}
	// Every applicable run is a candidate, nearest first: a closer name
	// that is malformed, of another run or not a file gives way to the next
	// valid one (batch round 31, Base3).
	type candidate struct {
		head     string
		distance int
	}
	var candidates []candidate
	for _, e := range entries {
		m := validationCarryCacheName.FindStringSubmatch(e.Name())
		if m == nil || m[2] != mode {
			continue
		}
		head := m[1]
		if posemodel.RawHistoryGit(root, "merge-base", "--is-ancestor", head, "HEAD").Run() != nil {
			continue
		}
		distance, ok := parentPathDistance(root, head)
		if !ok {
			continue
		}
		candidates = append(candidates, candidate{head, distance})
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].distance < candidates[j].distance })
	for _, c := range candidates {
		run, ok := readKeptValidation(cache, c.head, mode)
		if !ok {
			continue
		}
		if publishCanonicalValidationJSON(root, resultsPath, normalizeValidationOutputPath(resultsPath), run) != nil {
			return ""
		}
		return c.head
	}
	return ""
}
