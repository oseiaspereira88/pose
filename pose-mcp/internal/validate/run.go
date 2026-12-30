package validate

// ModulePlan preserves the position of skipped and reused checks in the
// matrix. Only active modules receive a heading and contribute to step count.
type ModulePlan struct {
	Module      Module
	Stack, Mode string
	Active      bool
	Steps       []Step
}

type Step struct {
	Check             Check
	Result            CheckResult
	Skip              string
	Carried, Isolated bool
}

type Filters struct {
	Stack, Module, Mode string
	OutOfScope          func(string) string
}

func Plan[M, D any](modules []Module, matrix Matrix[M, D], filters Filters, carry CarryPlan) ([]ModulePlan, int) {
	var plans []ModulePlan
	count := 0
	for _, mod := range modules {
		stack, checks, selected := Select(mod, matrix, filters.Stack, filters.Module)
		if !selected {
			continue
		}
		reason := ""
		if filters.OutOfScope != nil {
			reason = filters.OutOfScope(mod.Rel)
		}
		carried := reason == "" && carry.Carried(mod.Rel)
		plan := ModulePlan{Module: mod, Stack: stack, Mode: filters.Mode, Active: reason == "" && !carried}
		if mode := matrix.ModuleOverrides[mod.Rel].Mode; mode != "" {
			plan.Mode = mode
		}
		for _, check := range checks {
			if check.Program == "" {
				continue
			}
			id := mod.Rel + "/" + stack + "/" + check.Name
			if carried {
				plan.Steps = append(plan.Steps, Step{Check: check, Carried: true, Result: carry.CarriedResult(id)})
				continue
			}
			severity := check.Severity
			if severity == "" {
				severity = "required"
			}
			step := Step{Check: check, Skip: reason, Result: CheckResult{ID: id, Module: mod.Rel, Stack: stack, Name: check.Name, Program: check.Program, Args: check.Args, Env: RedactedEnv(check.Env), Severity: severity, EvidenceClass: check.EvidenceClass}}
			if plan.Active {
				count++
				if check.Isolation == "required" {
					step.Skip = "requires isolated execution (harness) — include via --emit-plan"
					step.Isolated = true
				}
			}
			plan.Steps = append(plan.Steps, step)
		}
		plans = append(plans, plan)
	}
	return plans, count
}

// Tally records results in matrix order, including carried failures and
// infrastructure errors, which have separate evidence and verdict counts.
type Tally struct{ Required, Optional int }

func (t *Tally) Add(run *RunResult, c CheckResult, carried bool) {
	run.Checks = append(run.Checks, c)
	if carried {
		run.Counts.Carried++
	} else if c.Outcome != "skipped" {
		run.Counts.Executed++
	}
	switch c.Outcome {
	case "pass":
		run.Counts.Passed++
		return
	case "skipped":
		run.Counts.Skipped++
		return
	case "fail":
		if c.Severity == "required" {
			run.Counts.Failed++
		} else {
			run.Counts.OptionalFailed++
		}
	default:
		run.Counts.Errored++
	}
	if c.Severity == "required" {
		t.Required++
	} else {
		t.Optional++
	}
}

func (t Tally) Finish(run *RunResult, cancelled bool, unavailable string) {
	for _, check := range run.Checks {
		cancelled = cancelled || check.LimitState == "cancelled"
	}
	run.Cancelled = cancelled
	if cancelled {
		run.MaterialClean = false
	}
	if !run.MaterialClean {
		for spec := range run.MaterialProvenance {
			run.MaterialProvenance[spec] = unavailable
		}
	}
	switch {
	case cancelled || t.Required > 0:
		run.Outcome = "fail"
	case t.Optional > 0:
		run.Outcome = "partial"
	default:
		run.Outcome = "pass"
	}
}

// BindMaterial requires both a stable revision and an unchanged movement
// witness. Matching endpoints alone cannot rule out a move away and back.
func (run *RunResult) BindMaterial(startedClean, endedClean bool, endHead, startReflog, endReflog string, clean func(string) bool) {
	run.MaterialClean = startedClean && endedClean && run.GitHead != "" && endHead == run.GitHead && clean(run.GitHead) && startReflog != "" && endReflog == startReflog
}
