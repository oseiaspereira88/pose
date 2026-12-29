package validate

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/harne8/pose-mcp/internal/core"
)

// Both streams use the same terminal sink, just as a foreground CLI can.
type concurrentOutput struct{ core.Processes }

func (concurrentOutput) Run(cmd *exec.Cmd) error {
	var wg sync.WaitGroup
	for _, dst := range []io.Writer{cmd.Stdout, cmd.Stderr} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 100 {
				fmt.Fprintln(dst, "secret")
			}
		}()
	}
	wg.Wait()
	return nil
}

func TestExecuteConcurrentStreams(t *testing.T) {
	t.Parallel()
	var terminal bytes.Buffer
	runner := Runner{Processes: concurrentOutput{core.SystemProcesses()}, Configure: func(*exec.Cmd) {}, Verbose: true, BeforeStream: func() {}, Stdout: &terminal, Stderr: &terminal}
	check := Check{Program: "helper", Env: map[string]string{"API_TOKEN": "secret"}}
	var matrix Matrix[int, int]
	var result CheckResult
	Execute(t.Context(), runner, "", check, matrix, &result)
	if result.Outcome != "pass" || strings.Count(result.Output, RedactedValue) != 200 || terminal.Len() != 1400 {
		t.Fatalf("outcome %s, terminal bytes %d", result.Outcome, terminal.Len())
	}
	matrix.Defaults.MaxOutputBytes = 1399
	Execute(t.Context(), runner, "", check, matrix, &result)
	if result.LimitState != "output-limit" {
		t.Fatal(result.LimitState)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	Execute(ctx, runner, "", check, matrix, &result)
	if result.LimitState != "cancelled" || terminal.Len() != 2800 {
		t.Fatal("cancelled check started")
	}
}

func TestPlanCarryMissingCancelledAndDuplicate(t *testing.T) {
	t.Parallel()
	modules := []Module{{Rel: "a", Stack: "go"}, {Rel: "b", Stack: "go"}}
	matrix := Matrix[int, int]{Stacks: map[string]Stack{"go": {Checks: []Check{{Program: "go", Name: "test"}}}}}
	prior := CheckResult{ID: "a/go/test", Outcome: "pass", Severity: "required"}
	run := RunResult{SchemaVersion: 1, EngineVersion: "build", GitHead: "base", Mode: "strict", MatrixSHA256: "matrix", MaterialClean: true, Checks: []CheckResult{prior}}
	queries := 0
	inputs := CarryInputs{Engine: "build", Verifiable: true, Head: "head", Schema: 1, MatrixSHA: "matrix", Mode: "strict",
		Read: func() ([]byte, error) { return json.Marshal(run) }, ValidRevision: func(s string) bool { return s != "" },
		Ancestor: func(base, head string) bool { return base == "base" && head == "head" },
		Inspect: func() (ChangedScope, string) {
			return func(string) (map[string]string, int, error) { queries++; return map[string]string{}, 0, nil }, ""
		}}
	plan := PlanCarry(inputs, matrix, modules)
	if !plan.Carried("a") || plan.Carried("b") || plan.CarriedResult(prior.ID).CarriedFrom != "base" {
		t.Fatalf("%+v", plan.Record)
	}
	run.Checks = append(run.Checks, prior)
	if p := PlanCarry(inputs, matrix, modules); p.Record.Used || !strings.Contains(p.Record.Reason, "more than once") {
		t.Fatal(p.Record)
	}
	run.Checks[0].LimitState = "cancelled"
	if p := PlanCarry(inputs, matrix, modules); p.Record.Used || !strings.Contains(p.Record.Reason, "cancelled") || queries != 1 {
		t.Fatal(p.Record)
	}
}

func TestMatrixPlanAndTally(t *testing.T) {
	t.Parallel()
	matrix := Matrix[int, int]{Stacks: map[string]Stack{"go": {Checks: []Check{
		{Program: "go", Name: "unit", Env: map[string]string{"TOKEN": "hidden"}},
		{Program: "go", Name: "remote", Isolation: "required"},
	}}}}
	modules := []Module{{Rel: "a", Stack: "go"}, {Rel: "b", Stack: "go"}}
	plans, count := Plan(modules, matrix, Filters{OutOfScope: func(rel string) string {
		if rel == "a" {
			return "unchanged"
		}
		return ""
	}}, CarryPlan{})
	if len(plans) != 2 || count != 2 || plans[0].Active || !plans[1].Active || plans[0].Steps[1].Skip != "unchanged" || !plans[1].Steps[1].Isolated || plans[1].Steps[0].Result.Env["TOKEN"] != RedactedValue {
		t.Fatalf("plan %+v", plans)
	}
	run := RunResult{MaterialClean: true, MaterialProvenance: map[string]string{"work": "digest"}}
	var tally Tally
	tally.Add(&run, CheckResult{Outcome: "error", Severity: "optional"}, false)
	tally.Add(&run, CheckResult{Outcome: "skipped"}, false)
	tally.Finish(&run, false, "unset")
	if run.Outcome != "partial" || run.Counts.Executed != 1 || run.Counts.Errored != 1 || run.Counts.Skipped != 1 {
		t.Fatalf("partial %+v", run)
	}
	tally.Add(&run, CheckResult{Outcome: "fail", Severity: "required"}, true)
	tally.Finish(&run, false, "unset")
	if run.Outcome != "fail" || run.Counts.Carried != 1 || run.Counts.Executed != 1 || run.Counts.Failed != 1 {
		t.Fatalf("carried %+v", run)
	}
	tally.Finish(&run, true, "unset")
	if !run.Cancelled || run.MaterialClean || run.MaterialProvenance["work"] != "unset" {
		t.Fatal("cancelled validation retained material")
	}
}
