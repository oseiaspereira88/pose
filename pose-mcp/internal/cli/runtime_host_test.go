package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	"github.com/harne8/pose-mcp/internal/version"
	"github.com/harne8/pose-mcp/internal/worktreeruntime"
)

// Spec pose-worktree-runtime-resident-cache.

type runtimeFixture struct {
	root string
	run  func(args ...string) (doc map[string]any, stdout string, code int)
	stop func()
}

func newRuntimeFixture(t *testing.T) *runtimeFixture {
	t.Helper()
	if !worktreeruntime.Supported() {
		t.Skip("no protected local endpoint on this platform")
	}
	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Skipf("no git: %v %s", err, out)
	}
	dir, err := os.MkdirTemp(os.Getenv("TMPDIR"), "rth")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Setenv(worktreeruntime.EnvDir, dir+"/r")
	original := runtimeSpawn
	runtimeSpawn = func(r string, serveArgs []string) error {
		go cmdRuntime(r, append([]string{"serve"}, serveArgs...), io.Discard, io.Discard)
		return nil
	}
	t.Cleanup(func() { runtimeSpawn = original })
	f := &runtimeFixture{root: root}
	f.run = func(args ...string) (map[string]any, string, int) {
		var out, errb bytes.Buffer
		code := cmdRuntimeRun(root, append([]string{"--envelope"}, args...), &out, &errb)
		var doc map[string]any
		_ = json.Unmarshal(out.Bytes(), &doc)
		return doc, errb.String(), code
	}
	f.stop = func() { cmdRuntime(root, []string{"stop"}, io.Discard, io.Discard) }
	t.Cleanup(f.stop)
	return f
}

func (f *runtimeFixture) start(t *testing.T, flags ...string) {
	t.Helper()
	if code := cmdRuntime(f.root, append([]string{"start"}, flags...), io.Discard, io.Discard); code != 0 {
		t.Fatalf("start exited %d", code)
	}
}

// R2/R3: a hosted command run through the runtime answers what it answers standalone (the
// same exit code and output), says where it ran, and a command the runtime does not host, or a
// caller whose environment differs, runs standalone with the reason.
func TestAHostedCommandAnswersThroughTheRuntimeAsItDoesStandalone(t *testing.T) {
	f := newRuntimeFixture(t)
	standalone, _, _ := f.run("roadmap-check")
	if standalone["via"] != "standalone" || standalone["fallback_reason"] == nil {
		t.Fatalf("with no runtime: %v", standalone)
	}
	f.start(t)
	hosted, _, code := f.run("roadmap-check")
	if hosted["via"] != "runtime" || hosted["epoch"] == "" {
		t.Fatalf("through the runtime: %v", hosted)
	}
	if hosted["stdout"] != standalone["stdout"] || hosted["stderr"] != standalone["stderr"] || hosted["exit_code"] != standalone["exit_code"] || code != int(standalone["exit_code"].(float64)) {
		t.Fatalf("the answers differ:\nruntime:    %v\nstandalone: %v", hosted, standalone)
	}
	// A command the runtime does not host is not sent to it.
	if doc, _, _ := f.run("state"); doc["via"] != "standalone" || !strings.Contains(doc["fallback_reason"].(string), "not one the runtime hosts") {
		t.Fatalf("an unhosted command: %v", doc)
	}
	// A caller in another environment is refused by the runtime and runs standalone.
	t.Setenv("POSE_RUNTIME_TEST_MARKER", "different")
	if doc, _, _ := f.run("roadmap-check"); doc["via"] != "standalone" || !strings.Contains(doc["fallback_reason"].(string), "environment") {
		t.Fatalf("a different environment: %v", doc)
	}
}

// R4: a hosted command whose deadline passed, or whose answer did not come back, may have run:
// it is reported as unknown and not repeated standalone.
func TestACommandThatMayHaveRunIsNotRepeatedStandalone(t *testing.T) {
	f := newRuntimeFixture(t)
	f.start(t)
	original := runtimeHostedRun.Load()
	var ran atomic.Int64
	slow := hostedRunFunc(func(args []string, out, errb io.Writer, hits *atomic.Int64) int {
		ran.Add(1)
		time.Sleep(400 * time.Millisecond)
		return (*original)(args, out, errb, hits)
	})
	runtimeHostedRun.Store(&slow)
	defer func() {
		time.Sleep(600 * time.Millisecond)
		runtimeHostedRun.Store(original)
	}()
	doc, _, code := f.run("--timeout", "50ms", "roadmap-check")
	if code != 1 || doc["outcome"] != "unknown" || doc["via"] != "runtime" {
		t.Fatalf("a deadline: %v exit %d", doc, code)
	}
	if !strings.Contains(doc["stderr"].(string), "was not repeated here") {
		t.Fatalf("the report does not say it was not repeated: %v", doc["stderr"])
	}
	time.Sleep(600 * time.Millisecond)
	if ran.Load() != 1 {
		t.Fatalf("the command ran %d times: it was repeated", ran.Load())
	}
}

// The digest names what decides an answer and ignores what does not.
func TestTheEnvironmentDigestFollowsWhatDecidesAnAnswer(t *testing.T) {
	t.Parallel()
	base := []string{"POSE_PROJECT_ROOTS=/a", "LC_ALL=C", "PATH=/usr/bin", "PWD=/x", "CLAUDECODE=1"}
	d := runtimeEnvDigest(base)
	if d != runtimeEnvDigest([]string{"PWD=/y", "CLAUDECODE=1", "PATH=/bin", "LC_ALL=C", "POSE_PROJECT_ROOTS=/a"}) {
		t.Fatal("the digest depends on the order or on variables that decide nothing")
	}
	for _, changed := range [][]string{
		{"POSE_PROJECT_ROOTS=/b", "LC_ALL=C", "CLAUDECODE=1"},
		{"POSE_PROJECT_ROOTS=/a", "LC_ALL=pt_BR", "CLAUDECODE=1"},
		{"POSE_PROJECT_ROOTS=/a", "LC_ALL=C"},
	} {
		if runtimeEnvDigest(changed) == d {
			t.Fatalf("the digest ignores a change that decides an answer: %v", changed)
		}
	}
	_ = context.Background
}

// R10: the runtime itself refuses what it does not host and a caller in another environment,
// before it starts anything, whatever the client filtered.
func TestTheRuntimeRefusesWhatItDoesNotHostAndAnotherEnvironment(t *testing.T) {
	f := newRuntimeFixture(t)
	f.start(t)
	id, err := worktreeruntime.ResolveIdentity(f.root, version.Version, runtimeBuild())
	if err != nil {
		t.Skip(err)
	}
	client := worktreeruntime.Client{Identity: id, Dir: worktreeruntime.DefaultDir()}
	good := runtimeEnvDigest(os.Environ())
	if r, err := client.Run(context.Background(), []string{"state"}, good, 0); err != nil || r.Outcome != worktreeruntime.OutcomeRefused {
		t.Fatalf("an unhosted command: %+v %v", r, err)
	}
	if r, err := client.Run(context.Background(), []string{"roadmap-check"}, "another", 0); err != nil || r.Outcome != worktreeruntime.OutcomeRefused || !strings.Contains(r.Reason, "environment") {
		t.Fatalf("another environment: %+v %v", r, err)
	}
	if r, err := client.Run(context.Background(), nil, good, 0); err != nil || r.Outcome != worktreeruntime.OutcomeRefused {
		t.Fatalf("no command: %+v %v", r, err)
	}
}

// A command left running after its deadline still counts as work in the runtime: the status
// shows it in flight, and a stop waits for it and reports what it abandoned.
func TestACommandRunningPastItsDeadlineStillCountsAsInFlight(t *testing.T) {
	f := newRuntimeFixture(t)
	f.start(t)
	original := runtimeHostedRun.Load()
	slow := hostedRunFunc(func(args []string, out, errb io.Writer, hits *atomic.Int64) int {
		time.Sleep(700 * time.Millisecond)
		return (*original)(args, out, errb, hits)
	})
	runtimeHostedRun.Store(&slow)
	defer func() {
		time.Sleep(900 * time.Millisecond)
		runtimeHostedRun.Store(original)
	}()
	f.run("--timeout", "50ms", "roadmap-check")
	id, err := worktreeruntime.ResolveIdentity(f.root, version.Version, runtimeBuild())
	if err != nil {
		t.Skip(err)
	}
	client := worktreeruntime.Client{Identity: id, Dir: worktreeruntime.DefaultDir()}
	status, err := client.Status(context.Background())
	if err != nil || status.InFlight < 1 {
		t.Fatalf("the command running past its deadline is not in flight: %+v %v", status, err)
	}
	stopped, err := client.Stop(context.Background(), 50*time.Millisecond)
	if err != nil || stopped.Abandoned < 1 {
		t.Fatalf("a stop did not report the running command abandoned: %+v %v", stopped, err)
	}
}

// A command still waiting for its turn when its deadline passes did not start: it is refused,
// the caller runs it standalone, and the runtime never runs it later as well.
func TestACommandThatNeverStartedIsRefusedAndNotRunLater(t *testing.T) {
	f := newRuntimeFixture(t)
	f.start(t)
	original := runtimeHostedRun.Load()
	var ran atomic.Int64
	slow := hostedRunFunc(func(args []string, out, errb io.Writer, hits *atomic.Int64) int {
		ran.Add(1)
		time.Sleep(600 * time.Millisecond)
		return (*original)(args, out, errb, hits)
	})
	runtimeHostedRun.Store(&slow)
	defer func() {
		time.Sleep(900 * time.Millisecond)
		runtimeHostedRun.Store(original)
	}()
	first := make(chan map[string]any, 1)
	go func() { doc, _, _ := f.run("closeout-check"); first <- doc }()
	time.Sleep(150 * time.Millisecond)
	doc, _, _ := f.run("--timeout", "100ms", "closeout-check")
	if doc["via"] != "standalone" || !strings.Contains(doc["fallback_reason"].(string), "did not start") {
		t.Fatalf("a command queued past its deadline: %v", doc)
	}
	if d := <-first; d["via"] != "runtime" {
		t.Fatalf("the first command: %v", d)
	}
	time.Sleep(300 * time.Millisecond)
	if ran.Load() != 1 {
		t.Fatalf("the runtime ran %d commands: the refused one ran later", ran.Load())
	}
}

// R6: a short query is not queued behind a heavy check, and a full lane refuses before it waits.
func TestAShortQueryIsNotQueuedBehindAHeavyCheckAndAFullLaneRefuses(t *testing.T) {
	f := newRuntimeFixture(t)
	f.start(t, "--heavy-slots", "1", "--heavy-queue", "0")
	original := runtimeHostedRun.Load()
	slow := hostedRunFunc(func(args []string, out, errb io.Writer, hits *atomic.Int64) int {
		if args[0] == "closeout-check" {
			time.Sleep(900 * time.Millisecond)
		}
		return (*original)(args, out, errb, hits)
	})
	runtimeHostedRun.Store(&slow)
	defer func() {
		time.Sleep(1200 * time.Millisecond)
		runtimeHostedRun.Store(original)
	}()
	heavy := make(chan map[string]any, 1)
	go func() { doc, _, _ := f.run("closeout-check"); heavy <- doc }()
	time.Sleep(200 * time.Millisecond)
	started := time.Now()
	short, _, _ := f.run("surface-check", "--help")
	if short["via"] != "runtime" || time.Since(started) > 600*time.Millisecond {
		t.Fatalf("a short query waited for the heavy check: %v after %v", short["via"], time.Since(started))
	}
	full, _, _ := f.run("closeout-check")
	if full["via"] != "standalone" || !strings.Contains(full["fallback_reason"].(string), "lane of the runtime is full") {
		t.Fatalf("a full heavy lane: %v", full)
	}
	if d := <-heavy; d["via"] != "runtime" {
		t.Fatalf("the first heavy check: %v", d)
	}
	id, err := worktreeruntime.ResolveIdentity(f.root, version.Version, runtimeBuild())
	if err != nil {
		t.Skip(err)
	}
	// The command's own status says it too, in JSON and in the human output.
	var jsonOut, humanOut bytes.Buffer
	cmdRuntime(f.root, []string{"status", "--json"}, &jsonOut, io.Discard)
	var doc struct {
		Metrics map[string]int64 `json:"metrics"`
	}
	if err := json.Unmarshal(jsonOut.Bytes(), &doc); err != nil || doc.Metrics["heavy_refused"] != 1 || doc.Metrics["short_admitted"] != 1 {
		t.Fatalf("pose runtime status --json does not carry the lane metrics: %s", jsonOut.String())
	}
	cmdRuntime(f.root, []string{"status"}, &humanOut, io.Discard)
	if !strings.Contains(humanOut.String(), "runtime.metrics.heavy_refused=1") {
		t.Fatalf("pose runtime status does not print the lane metrics: %s", humanOut.String())
	}
	status, err := worktreeruntime.Client{Identity: id, Dir: worktreeruntime.DefaultDir()}.Status(context.Background())
	if err != nil || status.Metrics["heavy_refused"] != 1 || status.Metrics["heavy_admitted"] != 1 || status.Metrics["short_admitted"] != 1 || status.Metrics["heavy_slots"] != 1 {
		t.Fatalf("the metrics do not say what happened: %+v %v", status.Metrics, err)
	}
}

// A command whose caller still waits counts once as in flight, not twice (once as its open
// connection and once as busy work).
func TestARunningCommandIsCountedOnceAsInFlight(t *testing.T) {
	f := newRuntimeFixture(t)
	f.start(t)
	original := runtimeHostedRun.Load()
	slow := hostedRunFunc(func(args []string, out, errb io.Writer, hits *atomic.Int64) int {
		time.Sleep(700 * time.Millisecond)
		return (*original)(args, out, errb, hits)
	})
	runtimeHostedRun.Store(&slow)
	defer func() {
		time.Sleep(900 * time.Millisecond)
		runtimeHostedRun.Store(original)
	}()
	go f.run("closeout-check")
	time.Sleep(250 * time.Millisecond)
	id, err := worktreeruntime.ResolveIdentity(f.root, version.Version, runtimeBuild())
	if err != nil {
		t.Skip(err)
	}
	status, err := worktreeruntime.Client{Identity: id, Dir: worktreeruntime.DefaultDir()}.Status(context.Background())
	if err != nil || status.InFlight != 1 {
		t.Fatalf("one running command with its caller waiting is %d in flight: %+v %v", status.InFlight, status, err)
	}
}

// The short command spans a full warm heavy command but reads nothing itself.
func TestHostedMemoHitsBelongToTheCommand(t *testing.T) {
	root := closeoutCLIFixture(t)
	t.Chdir(root)
	posemodel.EnableResidentGitMemo(1 << 20)
	defer posemodel.DisableResidentGitMemo()
	handle := runtimeHostedHandler("", new(atomic.Int64), newHostedLanes(defaultRuntimeAdmission()))
	run := func(args ...string) worktreeruntime.Reply {
		r, _ := handle(context.Background(), worktreeruntime.Request{Op: "run", Args: args})
		return r
	}

	started, release := make(chan struct{}), make(chan struct{})
	original := runtimeHostedRun.Load()
	overlap := hostedRunFunc(func(args []string, out, errb io.Writer, hits *atomic.Int64) int {
		if args[0] == "surface-check" {
			close(started)
			<-release
			return 0
		}
		store := posemodel.WithMemoHits(posemodel.Store{Root: root}, hits)
		err := posemodel.WithGovernanceReadView(store, "fixture", func(bound posemodel.ProjectRead) error {
			_, e := posemodel.CaptureGovernanceGitIn(bound.FS, root, "fixture", 1024, "log", "-1", "--format=%H", "--", "z_fixture_test.go")
			return e
		})
		if err != nil {
			io.WriteString(errb, err.Error())
			return 1
		}
		return 0
	})
	runtimeHostedRun.Store(&overlap)
	defer runtimeHostedRun.Store(original)
	if first := run("closeout-check"); first.ExitCode != 0 {
		t.Fatal(first.Stderr)
	}
	done := make(chan worktreeruntime.Reply, 1)
	go func() { done <- run("surface-check") }()
	<-started
	heavy := run("closeout-check")
	close(release)
	short := <-done
	total, _, _, _ := posemodel.ResidentGitMemoStats()
	if heavy.MemoHits == 0 || short.MemoHits != 0 || heavy.MemoHits != total {
		t.Fatalf("heavy=%d short=%d total=%d stderr=%s", heavy.MemoHits, short.MemoHits, total, heavy.Stderr)
	}
}
