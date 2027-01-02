package validate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/harne8/pose-mcp/internal/core"
)

// Request is what one run validates.
type Request struct {
	// Mode overrides the matrix's. Workspace names a module by its manifest.
	Mode, Stack, Module, Workspace string
	// From and To select the modules a range changed; To alone is refused.
	From, To string
	// Results is the canonical result Carry refreshes.
	Results string
	Carry   bool
	// Jobs bounds the checks that run together; 0 asks the machine.
	Jobs int
}

// whole reports whether the request leaves no check out.
func (r Request) whole() bool {
	return r.Module == "" && r.Stack == "" && r.Workspace == "" && r.From == ""
}

// Project is the repository a run validates and the evidence it is bound to.
type Project[M, D any] struct {
	Checkout   Checkout
	MatrixPath string
	Schema     int
	// Contract checks the parts of the matrix other capabilities declare.
	Contract func(Matrix[M, D]) error
	Discover func() ([]Module, error)
	// Workspace resolves a manifest name to the module that declares it.
	Workspace func([]Module, string) (string, bool)
	Engine    Build
	// Bind records the delivery evidence the run covers. Clean tells whether
	// the working copy is the commit the run names.
	Bind func(run *RunResult, clean func() bool)
	// Unavailable is the material binding of a run that validated no commit.
	Unavailable string
	MachineJobs func() JobChoice
	Runner      Runner
	ReadRecord  RecordReader
	Getenv      func(string) string
	// Cache keeps whole runs for a later carry; its places are the checkout's.
	Cache Cache
}

// Observer shows a run as it happens, in matrix order.
type Observer interface {
	Scope(ScopeSelection, []Module)
	Carry(CarryRecord, []Module)
	// Begin announces the steps of the plan. The context it returns cancels
	// the run, and progress, which may be nil, follows checks that overlap.
	Begin(steps int, jobs func() int) (ctx context.Context, progress func(name string) func())
	Module(ModulePlan)
	Skipped(check Check, reason string)
	Started(Check, CheckResult)
	Finished(CheckResult)
}

// Refusal is why a run did not start: the input it stopped at and its cause.
type Refusal struct {
	Stage  string
	Detail string
	Err    error
}

// Stages of a Refusal.
const (
	RefusedMatrix    = "matrix"
	RefusedSyntax    = "syntax"
	RefusedPath      = "path"
	RefusedContract  = "contract"
	RefusedLegacy    = "legacy"
	RefusedDiscovery = "discovery"
	RefusedWorkspace = "workspace"
	RefusedOverride  = "override"
	RefusedRange     = "range"
	RefusedScope     = "scope"
)

func (r *Refusal) Error() string {
	out := "validation refused: " + r.Stage
	if r.Detail != "" {
		out += ": " + r.Detail
	}
	if r.Err != nil {
		out += ": " + r.Err.Error()
	}
	return out
}
func (r *Refusal) Unwrap() error { return r.Err }

func refuse(stage, detail string, err error) error {
	return &Refusal{Stage: stage, Detail: detail, Err: err}
}

// Outcome is a finished run, with the checks left for isolated execution.
type Outcome struct {
	Run      RunResult
	Isolated []CheckResult
	Tally    Tally
}

// Run validates the project: it pins the head, reads the matrix, selects or
// carries modules, runs the checks and binds the result to the commit it ran
// on. A refused run executed nothing and returns a *Refusal.
func (p Project[M, D]) Run(req Request, obs Observer) (Outcome, error) {
	var out Outcome
	// HEAD and its movement witness are pinned before any plan input is read:
	// the matrix and the module discovery then belong to this head, or the
	// end-of-run comparison sees the move (review round 13, N37).
	head := p.Checkout.Head()
	startReflog := p.Checkout.MovementWitness(head)
	// The working copy must match the pinned head before the plan inputs are
	// read, by the same full predicate checked at the end: status, hidden
	// index entries and submodule checkouts (review round 14, N40 and N41).
	startedClean := head != "" && p.Checkout.Validates(head)
	matrix, digest, err := p.readMatrix()
	if err != nil {
		return out, err
	}
	if req.Mode == "" {
		if req.Mode = matrix.Defaults.Mode; req.Mode == "" {
			req.Mode = "strict"
		}
	}
	modules, err := p.modules(matrix, &req)
	if err != nil {
		return out, err
	}
	var scope *ScopeSelection
	if req.To != "" && req.From == "" {
		return out, refuse(RefusedRange, "", nil)
	}
	if req.From != "" {
		sel, err := p.Checkout.ChangedScope(req.From, req.To, modules)
		if err != nil {
			return out, refuse(RefusedScope, "", err)
		}
		scope = &sel
		obs.Scope(sel, modules)
	}
	engine, _ := p.Engine.Identity()
	// The head is pinned before anything is planned: selection, carried
	// results and the end-of-run comparison all name this one commit (review
	// round 5, N14).
	run := RunResult{
		SchemaVersion: p.Schema,
		GeneratedAt:   core.SystemClock().Now().UTC().Format(time.RFC3339),
		Mode:          req.Mode,
		StackFilter:   req.Stack,
		ModuleFilter:  req.Module,
		Checks:        []CheckResult{},
		MatrixSHA256:  digest,
		EngineVersion: engine,
		GitHead:       head,
	}
	var carry CarryPlan
	if req.Carry {
		carry = p.PlanCarry(req, matrix, digest, head, modules)
		run.Carry = carry.Record
		obs.Carry(*carry.Record, modules)
	}
	p.Bind(&run, p.Checkout.Clean)
	filters := Filters{Stack: req.Stack, Module: req.Module, Mode: req.Mode}
	if scope != nil {
		filters.OutOfScope = func(rel string) string {
			if _, selected := scope.Selected[rel]; !selected {
				return "changed-scope: module not affected by " + scope.Range()
			}
			return ""
		}
	}
	plans, steps := Plan(modules, matrix, filters, carry)
	cancelled := p.execute(req, matrix, plans, steps, &run, &out, obs)
	// A check that changed a tracked file changed the material it ran over: the
	// committed tree no longer describes what was validated.
	endedClean := p.Checkout.TrackedUnchanged()
	// The run validated its recorded head only if HEAD never moved: a commit
	// made while checks ran would let them observe code the record does not
	// name (review round 4, N10).
	endHead := p.Checkout.Head()
	// Untracked material created while checks ran counts too (review round 8,
	// N21): only ignored files may differ from the recorded head.

	// Equal endpoints do not show HEAD never moved: H -> H' -> H leaves them
	// equal. The reflog must not have grown (review round 12, N34).
	// The witness covers HEAD and every submodule's HEAD: a submodule moved
	// away and back while checks ran is movement too (review round 15, N43).
	endReflog := p.Checkout.MovementWitness(head)
	run.BindMaterial(startedClean, endedClean, endHead, startReflog, endReflog, p.Checkout.Validates)
	// A run that did not validate its recorded head binds no material: its
	// bindings would let a later tree make a misattributed pass current again
	// (review round 5, N12).
	out.Tally.Finish(&run, cancelled(), p.Unavailable)
	out.Run = run
	return out, nil
}

// PlanCarry is what the canonical result lets a run of req at head reuse.
func (p Project[M, D]) PlanCarry(req Request, matrix Matrix[M, D], digest, head string, modules []Module) CarryPlan {
	engine, comparable := p.Engine.Identity()
	return PlanCarry(CarryInputs{
		ResultsPath: req.Results, Mode: req.Mode, MatrixSHA: digest, Head: head, Engine: engine, Verifiable: comparable, Schema: p.Schema,
		ValidRevision: safeRevision.MatchString,
		Read: func() ([]byte, error) {
			return os.ReadFile(filepath.Join(p.Checkout.Root, filepath.FromSlash(req.Results)))
		},
		Ancestor: p.Checkout.isAncestor,
		Inspect:  func() (ChangedScope, string) { return p.Checkout.inspectCarry(req.Results, head, modules) },
	}, matrix, modules)
}

// execute runs the plan and records each result in matrix order, whatever
// order the checks finish in (spec pose-validate-concurrent-steps R1). It
// answers whether the run was cancelled, now or later.
func (p Project[M, D]) execute(req Request, matrix Matrix[M, D], plans []ModulePlan, steps int, run *RunResult, out *Outcome, obs Observer) func() bool {
	entries := planEntries(plans)
	ctx, progress := obs.Begin(steps, func() int {
		// A streamed check runs alone: two outputs would mix.
		run.Jobs, run.JobsSource = ResolveJobs(req.Jobs, p.Runner.Verbose, p.MachineJobs, func() Resources { return EffectiveResources(os.ReadFile, runtime.NumCPU()) })
		return run.Jobs
	})
	worker := Worker[M, D]{Runner: p.Runner, Matrix: matrix, ReadRecord: p.ReadRecord, Getenv: p.Getenv}
	worker.Runner.Progress = progress
	started := core.SystemClock().Now()
	if run.Jobs > 1 {
		go worker.Dispatch(ctx, entries, run.Jobs)
	}
	for _, entry := range entries {
		if entry.Module != nil {
			obs.Module(*entry.Module)
			continue
		}
		if entry.Carried {
			// A carried result counts toward the outcome exactly as it did in
			// its own run; a carried failure stays a failure (R4).
			out.Tally.Add(run, entry.Result, true)
			continue
		}
		if !entry.Silent && !entry.Isolated {
			if run.Jobs > 1 {
				<-entry.done
			} else if ctx.Err() != nil {
				entry.Result.MarkCancelled()
			} else {
				entry.resolveWhen()
			}
		}
		if entry.Skip != "" {
			entry.Result.Outcome, entry.Result.SkipReason = "skipped", entry.Skip
			if entry.Isolated {
				entry.Result.Isolation = "required"
				out.Isolated = append(out.Isolated, entry.Result)
			}
			out.Tally.Add(run, entry.Result, false)
			if !entry.Silent {
				obs.Skipped(entry.Check, entry.Skip)
			}
			continue
		}
		obs.Started(entry.Check, entry.Result)
		if run.Jobs == 1 && entry.Result.Outcome == "" {
			worker.execute(ctx, entry)
		}
		obs.Finished(entry.Result)
		out.Tally.Add(run, entry.Result, false)
	}
	run.WallSeconds = time.Since(started).Seconds()
	return func() bool { return ctx.Err() != nil }
}

func planEntries(plans []ModulePlan) []*Entry {
	var entries []*Entry
	for _, plan := range plans {
		if plan.Active {
			entries = append(entries, &Entry{Module: &plan})
		}
		for _, step := range plan.Steps {
			entry := &Entry{Check: step.Check, Result: step.Result, Isolated: step.Isolated, Skip: step.Skip, Carried: step.Carried, Silent: !plan.Active}
			if plan.Active {
				entry.Dir, entry.done = plan.Module.Abs, make(chan struct{})
			}
			entries = append(entries, entry)
		}
	}
	return entries
}

func (p Project[M, D]) readMatrix() (Matrix[M, D], string, error) {
	var matrix Matrix[M, D]
	raw, err := os.ReadFile(p.MatrixPath)
	if err != nil {
		return matrix, "", refuse(RefusedMatrix, p.MatrixPath, err)
	}
	if matrix, err = Parse[M, D](raw); err != nil {
		return matrix, "", refuse(RefusedSyntax, "", err)
	}
	if err := CheckPaths(matrix); err != nil {
		return matrix, "", refuse(RefusedPath, "", err)
	}
	if err := p.Contract(matrix); err != nil {
		return matrix, "", refuse(RefusedContract, "", err)
	}
	if HasLegacyChecks(matrix) {
		return matrix, "", refuse(RefusedLegacy, "", nil)
	}
	sum := sha256.Sum256(raw)
	return matrix, "sha256:" + hex.EncodeToString(sum[:]), nil
}

// modules are the discovered ones and those only the matrix declares, with the
// stacks it overrides, by path. A workspace name becomes the module filter.
func (p Project[M, D]) modules(matrix Matrix[M, D], req *Request) ([]Module, error) {
	modules, err := p.Discover()
	if err != nil {
		return nil, refuse(RefusedDiscovery, "", err)
	}
	if req.Workspace != "" {
		resolved, ok := p.Workspace(modules, req.Workspace)
		if !ok {
			return nil, refuse(RefusedWorkspace, req.Workspace, nil)
		}
		req.Module = resolved
	}
	known := map[string]bool{}
	for _, module := range modules {
		known[module.Rel] = true
	}
	for rel, override := range matrix.ModuleOverrides {
		clean := filepath.ToSlash(filepath.Clean(rel))
		if clean == ".." || strings.HasPrefix(clean, "../") || filepath.IsAbs(rel) {
			return nil, refuse(RefusedOverride, rel, nil)
		}
		if known[clean] {
			for i := range modules {
				if modules[i].Rel == clean && override.Stack != "" {
					modules[i].Stack = override.Stack
				}
			}
			continue
		}
		abs := filepath.Join(p.Checkout.Root, filepath.FromSlash(clean))
		if info, err := os.Stat(abs); err == nil && info.IsDir() {
			stack := override.Stack
			if stack == "" {
				stack = "contract"
			}
			modules = append(modules, Module{Rel: clean, Abs: abs, Stack: stack})
			known[clean] = true
		}
	}
	sort.Slice(modules, func(i, j int) bool { return modules[i].Rel < modules[j].Rel })
	return modules, nil
}

// Keep stores a whole, clean run beside the repository, so a later run at a
// descendant head can carry what the change did not touch (spec
// pose-review-batch-prepare-reuses-and-parallelizes R1).
func (p Project[M, D]) Keep(req Request, run RunResult) {
	if req.whole() && run.MaterialClean && !run.Cancelled {
		p.Cache.Keep(run)
	}
}

// Seed publishes as results the kept run, in mode, whose head is the nearest
// ancestor of HEAD (or HEAD itself), so a carry reuses what changed nothing
// since. It answers the head it seeded, "" when no kept run applies. A results
// path outside the administrative records is not seeded, since the seed would
// make the material unclean before the validation reads it (batch round 30,
// N6).
func (c Checkout) Seed(results, mode string, schema int, publish func(RunResult) error) string {
	if !c.Administrative(results) {
		return ""
	}
	cache, err := c.OpenCache(false)
	if err != nil {
		return ""
	}
	defer cache.Close()
	return Seed(cache, mode, schema, func(head string) bool { return c.isAncestor(head, "HEAD") }, c.parentDistance, publish)
}

func (c Checkout) isAncestor(base, head string) bool {
	return c.Processes.Run(c.Git("-C", c.Root, "merge-base", "--is-ancestor", base, head)) == nil
}

// AsRefusal is err as the refusal it holds.
func AsRefusal(err error) *Refusal {
	var refused *Refusal
	errors.As(err, &refused)
	return refused
}

// Place binds the cache to the checkout's repository and project.
func (c Cache) Place(at Checkout) Cache {
	c.Open = func() (*os.Root, error) { return at.OpenCache(true) }
	c.Common, c.OrderPath = at.CacheDir, at.orderPath
	return c
}
