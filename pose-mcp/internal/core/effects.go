package core

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"
)

type Clock interface{ Now() time.Time }
type Git interface {
	Git(context.Context, ...string) *exec.Cmd
}
type Processes interface {
	NewProcess(string, ...string) *exec.Cmd
	NewProcessContext(context.Context, string, ...string) *exec.Cmd
	Start(*exec.Cmd) error
	Wait(*exec.Cmd) error
	CombinedOutput(*exec.Cmd) ([]byte, error)
	Run(*exec.Cmd) error
	Output(*exec.Cmd) ([]byte, error)
}
type Effects interface {
	Clock
	Git
	Processes
}
type Native struct{}

// SystemClock supplies the native wall clock without a mutable package hook.
func SystemClock() Clock { return Native{} }

// SystemProcesses returns the native process adapter without mutable global
// state. Use Git instead for history reads that require a sanitized environment.
func SystemProcesses() Processes                                { return Native{} }
func (Native) NewProcess(name string, args ...string) *exec.Cmd { return exec.Command(name, args...) }
func (Native) NewProcessContext(ctx context.Context, name string, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, name, args...)
}
func (Native) Start(cmd *exec.Cmd) error                    { return cmd.Start() }
func (Native) Wait(cmd *exec.Cmd) error                     { return cmd.Wait() }
func (Native) CombinedOutput(cmd *exec.Cmd) ([]byte, error) { return cmd.CombinedOutput() }

func (Native) Now() time.Time                       { return time.Now() }
func (Native) Run(cmd *exec.Cmd) error              { return cmd.Run() }
func (Native) Output(cmd *exec.Cmd) ([]byte, error) { return cmd.Output() }

var gitRedirectingEnv = map[string]bool{
	"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true, "GIT_OBJECT_DIRECTORY": true,
	"GIT_ALTERNATE_OBJECT_DIRECTORIES": true, "GIT_COMMON_DIR": true, "GIT_NAMESPACE": true,
	"GIT_CEILING_DIRECTORIES": true, "GIT_PREFIX": true, "GIT_QUARANTINE_PATH": true, "GIT_REPLACE_REF_BASE": true,
}

// gitCommand is a git subprocess that reads the repository of the directory it is given with
// -C, whatever the environment of the process says: an inherited GIT_DIR or GIT_WORK_TREE would
// answer for another materialization than the one that was asked about.

// Git builds a command under ctx. Both read raw object history: a
// replace ref or a graft changes what a commit is, and every gate has to judge
// the same commit (spec pose-history-readers-read-raw R1, D1).
func (Native) Git(ctx context.Context, args ...string) *exec.Cmd {
	// The graft file below is the null device, and Git hints at any graft file on
	// stderr, which a caller that reads stderr as uncertainty would take for a failure.
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "advice.graftFileDeprecated=false"}, args...)...)
	env := make([]string, 0, len(os.Environ())+2)
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if !gitRedirectingEnv[name] && name != "GIT_ATTR_SOURCE" {
			env = append(env, kv)
		}
	}
	// An engine read never takes the optional index lock nor rewrites the
	// index's stat cache: a concurrent reader would see .git change under
	// it (spec pose-validate-reads-leave-the-index-alone R1).
	// Nor does it fetch: a missing object fails instead of being imported
	// from a promisor remote (spec pose-review-dispatch-materializes-sealed-gitlinks,
	// batch review F1).
	// Every engine Git call speaks the C locale, as the matrix commands
	// do: a message the engine matches is never translated (spec
	// pose-engine-diagnoses-operating-pitfalls R3; batch round 31, Locale).
	cmd.Env = append(env, "GIT_NO_REPLACE_OBJECTS=1", "GIT_GRAFT_FILE="+os.DevNull, "GIT_OPTIONAL_LOCKS=0", "GIT_NO_LAZY_FETCH=1", "LC_ALL=C", "LANGUAGE=C")
	return cmd
}
