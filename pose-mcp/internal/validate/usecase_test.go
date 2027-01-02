package validate

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harne8/pose-mcp/internal/core"
)

type recorder struct {
	lines []string
	ctx   context.Context
}

func (r *recorder) add(parts ...string)                { r.lines = append(r.lines, strings.Join(parts, " ")) }
func (r *recorder) Scope(s ScopeSelection, _ []Module) { r.add("scope", s.Range()) }
func (r *recorder) Carry(c CarryRecord, _ []Module)    { r.add("carry", c.Reason) }
func (r *recorder) Begin(_ int, jobs func() int) (context.Context, func(string) func()) {
	jobs()
	return r.ctx, nil
}
func (r *recorder) Module(p ModulePlan)            { r.add("module", p.Module.Rel) }
func (r *recorder) Skipped(c Check, why string)    { r.add("skip", c.Name, why) }
func (r *recorder) Started(c Check, _ CheckResult) { r.add("start", c.Name) }
func (r *recorder) Finished(c CheckResult)         { r.add("finish", c.Name, c.Outcome) }

func fixtureProject(t *testing.T, matrix string) Project[struct{}, struct{}] {
	t.Helper()
	root, native := t.TempDir(), core.Native{}
	git := func(args ...string) ([]byte, error) {
		return native.Output(native.Git(context.Background(), append([]string{"-C", root}, args...)...))
	}
	for name, body := range map[string]string{"matrix.json": matrix, "a/f": "1", "b/f": "1"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-qm", "base"}} {
		if out, err := git(args...); err != nil {
			t.Fatal(string(out), err)
		}
	}
	raw := func(args ...string) *exec.Cmd { return native.Git(context.Background(), args...) }
	no := func(string) bool { return false }
	return Project[struct{}, struct{}]{
		Checkout: Checkout{Root: root, Metadata: "metadata.json", Specs: "specs", Processes: native,
			Git: raw, Bounded: func(_ int, args ...string) ([]byte, error) { return git(args...) }, Diff: func(args ...string) ([]byte, error) { return native.Output(raw(args...)) },
			GitError: func(_ string, err error, _ []byte) error { return err }, Administrative: no, MayHoldRecord: no},
		MatrixPath: filepath.Join(root, "matrix.json"), Schema: 1,
		Contract: func(Matrix[struct{}, struct{}]) error { return nil },
		Discover: func() ([]Module, error) {
			return []Module{{Rel: "b", Abs: filepath.Join(root, "b"), Stack: "x"}, {Rel: "a", Abs: filepath.Join(root, "a"), Stack: "x"}}, nil
		},
		Workspace: func([]Module, string) (string, bool) { return "", false },
		Bind: func(run *RunResult, clean func() bool) {
			run.MaterialProvenance = map[string]string{"spec": "bound"}
			if !clean() {
				t.Error("the fixture is not clean")
			}
		},
		Unavailable: "unavailable", MachineJobs: func() JobChoice { return JobChoice{Mode: "fixed", N: 2} },
		Runner:     Runner{Processes: native, Configure: func(*exec.Cmd) {}},
		ReadRecord: func(*os.Root, string, int64) ([]byte, int64, bool) { return nil, 0, false }, Getenv: func(string) string { return "" },
	}
}

const useCaseMatrix = `{"stacks":{"x":{"checks":[
 {"name":"first","program":"sh","args":["-c","sleep 0.2"]},
 {"name":"absent","program":"sh","args":["-c","true"],"when":{"fileExists":"none"}},
 {"name":"apart","program":"sh","args":["-c","true"],"isolation":"required"}]}}}`

// The whole run is reachable without the command line: selection, execution,
// order and the binding to the commit (spec pose-validate-leaves-the-cli R1, R2).
func TestRunIsATypedUseCase(t *testing.T) {
	project := fixtureProject(t, useCaseMatrix)
	show := &recorder{ctx: context.Background()}
	out, err := project.Run(Request{From: "HEAD", To: "HEAD"}, show)
	if err != nil || out.Run.Counts.Executed != 0 || out.Run.Counts.Skipped != 6 || show.lines[0] != "scope HEAD..HEAD" {
		t.Fatal(out.Run, err, show.lines)
	}
	show.lines = nil
	out, err = project.Run(Request{}, show)
	if err != nil || out.Run.Outcome != "pass" || out.Run.Jobs != 2 || !out.Run.MaterialClean || out.Run.Mode != "strict" || len(out.Isolated) != 2 || out.Run.MaterialProvenance["spec"] != "bound" {
		t.Fatal(out, err)
	}
	want := "module a,start first,finish first pass,skip absent"
	if got := strings.Join(show.lines, ","); !strings.HasPrefix(got, want) || !strings.Contains(got, ",module b,start first") {
		t.Fatal(got)
	}
	// A cancelled run binds nothing.
	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	out, err = project.Run(Request{Jobs: 1}, &recorder{ctx: stopped})
	if err != nil || !out.Run.Cancelled || out.Run.Outcome != "fail" || out.Run.MaterialProvenance["spec"] != "unavailable" {
		t.Fatal(out, err)
	}
}

func TestRunRefusalsNameTheirStage(t *testing.T) {
	stage := func(matrix string, req Request, change func(*Project[struct{}, struct{}])) string {
		project := fixtureProject(t, matrix)
		if change != nil {
			change(&project)
		}
		_, err := project.Run(req, &recorder{ctx: context.Background()})
		if refused := AsRefusal(err); refused != nil {
			return refused.Stage
		}
		return ""
	}
	for want, got := range map[string]string{
		RefusedSyntax:    stage("{", Request{}, nil),
		RefusedLegacy:    stage(`{"stacks":{"x":{"checks":[{"name":"n","command":"true"}]}}}`, Request{}, nil),
		RefusedPath:      stage(`{"stacks":{"x":{"checks":[{"name":"n","program":"true","when":{"fileExists":"../x"}}]}}}`, Request{}, nil),
		RefusedOverride:  stage(`{"stacks":{},"moduleOverrides":{"../x":{}}}`, Request{}, nil),
		RefusedRange:     stage(useCaseMatrix, Request{To: "HEAD"}, nil),
		RefusedScope:     stage(useCaseMatrix, Request{From: "--option"}, nil),
		RefusedWorkspace: stage(useCaseMatrix, Request{Workspace: "none"}, nil),
		RefusedMatrix:    stage(useCaseMatrix, Request{}, func(p *Project[struct{}, struct{}]) { p.MatrixPath += ".absent" }),
		RefusedDiscovery: stage(useCaseMatrix, Request{}, func(p *Project[struct{}, struct{}]) {
			p.Discover = func() ([]Module, error) { return nil, os.ErrPermission }
		}),
	} {
		if got != want {
			t.Errorf("stage %q, want %q", got, want)
		}
	}
}
