package validate

import (
	"encoding/json"
	"fmt"
	"strings"
)

// CarryPlan is what a usable base lets the run reuse.
type CarryPlan struct {
	Record   *CarryRecord
	base     map[string]CheckResult
	baseHead string
	baseTime string
}

// Carried reports whether module's checks come from the base.
func (p CarryPlan) Carried(module string) bool {
	if p.Record == nil || !p.Record.Used {
		return false
	}
	_, selected := p.Record.Selected[module]
	return !selected
}

// CarriedResult is the base result of a check as this run records it (R4):
// unchanged, plus where and when it really ran, kept through chained carries.
func (p CarryPlan) CarriedResult(id string) CheckResult {
	result := p.base[id]
	if result.CarriedFrom == "" {
		result.CarriedFrom, result.CarriedGeneratedAt = p.baseHead, p.baseTime
	}
	return result
}

// CarryInputs binds one canonical result to the engine and the pinned tree.
// Inspect checks physical identity before returning the changed-scope query.
type CarryInputs struct {
	ResultsPath, Mode, MatrixSHA, Head, Engine string
	Schema                                     int
	Verifiable                                 bool
	Read                                       func() ([]byte, error)
	ValidRevision                              func(string) bool
	Inspect                                    func() (ChangedScope, string)
	Ancestor                                   func(string, string) bool
}

type ChangedScope func(base string) (selected map[string]string, changed int, err error)

func PlanCarry[M, D any](in CarryInputs, matrix Matrix[M, D], modules []Module) CarryPlan {
	resultsPath, mode, matrixSHA, head := in.ResultsPath, in.Mode, in.MatrixSHA, in.Head
	plan := CarryPlan{Record: &CarryRecord{}}
	engine, engineVerifiable := in.Engine, in.Verifiable
	unused := func(format string, args ...any) CarryPlan {
		plan.Record.Reason = fmt.Sprintf(format, args...)
		return plan
	}
	raw, err := in.Read()
	if err != nil {
		return unused("no canonical result at %s", resultsPath)
	}
	var base RunResult
	if err := json.Unmarshal(raw, &base); err != nil || base.SchemaVersion != in.Schema {
		return unused("the canonical result is unreadable or has another schema")
	}
	switch {
	case base.ModuleFilter != "" || base.StackFilter != "":
		return unused("the canonical result was filtered by module or stack, so it is not comparable")
	case base.Mode != mode:
		return unused("the canonical result ran in mode %q, this run is %q", base.Mode, mode)
	case base.MatrixSHA256 != matrixSHA:
		return unused("the validation matrix changed since the canonical result")
	case !engineVerifiable:
		return unused("this engine build was modified from its recorded revision, so its identity cannot be compared")
	case base.EngineVersion == "" || base.EngineVersion != engine || strings.HasSuffix(base.EngineVersion, ".dirty"):
		return unused("the engine version differs from the canonical result's or was not recorded")
	case base.GitHead == "" || !in.ValidRevision(base.GitHead):
		return unused("the canonical result records no usable head")
	case head == "" || !in.ValidRevision(head):
		return unused("the current head cannot be read")
	}
	if base.Cancelled {
		return unused("the canonical result was cancelled")
	}
	for _, check := range base.Checks {
		if check.LimitState == "cancelled" {
			return unused("the canonical result was cancelled")
		}
	}
	// The base must have validated the commit it records: a run over a working
	// copy that differed from its head proves nothing about that head.
	if !base.MaterialClean {
		return unused("the canonical result did not validate a clean working copy of its head")
	}
	// material_clean is the witness that the base validated its head. A spec
	// whose material the engine cannot compute is recorded unavailable in any
	// clean run, so an unavailable binding is not, by itself, a reason to
	// refuse; a run that was not clean has every binding unavailable and
	// material_clean false.
	query, reason := in.Inspect()
	if reason != "" {
		return unused("%s", reason)
	}
	// Check ids must be unique: two checks sharing an id would share one base
	// result (review round 7, N19).
	if id := DuplicateCheckID(matrix, modules); id != "" {
		return unused("the matrix defines check %s more than once", id)
	}
	baseIDs := map[string]bool{}
	for _, check := range base.Checks {
		if baseIDs[check.ID] {
			return unused("the canonical result records check %s more than once", check.ID)
		}
		baseIDs[check.ID] = true
	}
	if !in.Ancestor(base.GitHead, head) {
		return unused("the canonical result's head %s is not an ancestor of HEAD", base.GitHead)
	}
	selectedModules, changed, err := query(base.GitHead)
	if err != nil {
		return unused("changed-scope selection failed: %v", err)
	}
	plan.base = map[string]CheckResult{}
	for _, check := range base.Checks {
		plan.base[check.ID] = check
	}
	// A module whose checks are not all in the base runs (R3).
	for _, module := range modules {
		if _, selected := selectedModules[module.Rel]; selected {
			continue
		}
		stack, checks, _ := Select(module, matrix, "", "")
		for _, check := range checks {
			if check.Program == "" {
				continue
			}
			id := module.Rel + "/" + stack + "/" + check.Name
			if prior, ok := plan.base[id]; !ok || prior.Outcome == "skipped" || prior.Outcome == "" {
				selectedModules[module.Rel] = "carry: no prior result for " + id
				break
			} else if why := CarriedCheckIncomplete(prior.Outcome, prior.Severity, check); why != "" {
				// A prior record is reused only whole and as the matrix
				// still declares it: a missing or changed severity would
				// count a required failure as optional (batch round 35,
				// prepare N701).
				selectedModules[module.Rel] = "carry: the prior result for " + id + " " + why
				break
			}
		}
	}
	plan.baseHead, plan.baseTime = base.GitHead, base.GeneratedAt
	plan.Record.Used, plan.Record.BaseHead, plan.Record.Changed, plan.Record.Selected = true, base.GitHead, changed, selectedModules
	return plan
}

// carryExclusions are the changed paths that are not changes for the carry
// selection (R3): the canonical result itself and the derived administrative
// records of the engine's closed list (the same classes material bindings
// ignore) that are still regular files, or gone, at HEAD. A symlink,
// submodule or directory in a class stays a change.
// withoutDeclaredDependencies keeps out of the exclusions every path a
// module declares it depends on: an administrative record a module's checks
// read is a change for it, even when the carry treats such records as noise
// otherwise (batch round 50, cost N2).
