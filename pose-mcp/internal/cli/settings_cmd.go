package cli

import (
	"github.com/harne8/pose-mcp/internal/core"

	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/harne8/pose-mcp/internal/cli/cliout"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	cfg "github.com/harne8/pose-mcp/internal/settings"
)

// cmdSettings reads and changes the project settings (spec
// pose-settings-and-deferred-gates-mode R1, R2, R4).
func cmdSettings(root string, args []string, stdout, stderr io.Writer) int {
	out := render(stdout, stderr)
	asJSON, apply := false, false
	rest := []string{}
	for _, arg := range args {
		switch arg {
		case "--json":
			asJSON = true
		case "--apply":
			apply = true
		case "-h", "--help":
			out.ContractLine(settingsUsage)
			return 0
		default:
			if strings.HasPrefix(arg, "--") {
				out.UnknownToken("flag", arg, []string{"--json", "--apply"})
				out.Usage(settingsUsage)
				return 2
			}
			rest = append(rest, arg)
		}
	}
	verb := "list"
	if len(rest) > 0 {
		verb, rest = rest[0], rest[1:]
	}
	settings, err := posemodel.SettingsReader(posemodel.Store{Root: root}).Load()
	if err != nil {
		out.Failure(fmt.Sprintf("pose settings: %v; fix or remove the file first", err))
		return 1
	}
	switch verb {
	case "list":
		if len(rest) != 0 || apply {
			out.Usage(settingsUsage)
			return 2
		}
		return settingsList(out, root, settings, asJSON)
	case "get":
		if len(rest) != 1 || apply {
			out.Usage(settingsUsage)
			return 2
		}
		value, err := settings.Resolve(rest[0])
		if err != nil {
			out.Failure(fmt.Sprintf("pose settings: %v", err))
			return 1
		}
		if asJSON {
			return writeSettingsJSON(out, value)
		}
		out.ContractLine(value.Value)
		return 0
	case "set", "unset":
		want := 2
		if verb == "unset" {
			want = 1
		}
		if len(rest) != want {
			out.Usage(settingsUsage)
			return 2
		}
		def, ok := cfg.LookupSetting(rest[0])
		if !ok {
			_, err := settings.Resolve(rest[0])
			out.Failure(fmt.Sprintf("pose settings: %v", err))
			return 1
		}
		var raw json.RawMessage
		if verb == "set" {
			raw, err = cfg.ParseSettingValue(def, rest[1])
			if err != nil {
				out.Failure(fmt.Sprintf("pose settings: %v", err))
				return 1
			}
		}
		before, _ := settings.Resolve(def.Key)
		next := settings.WithValue(def.Key, raw)
		after, err := next.Resolve(def.Key)
		if err != nil {
			out.Failure(fmt.Sprintf("pose settings: %v", err))
			return 1
		}
		// The default independence is never below a floor review.json
		// declares (spec pose-reviewer-independence-levels R2).
		if def.Key == cfg.SettingReviewIndependence {
			floor, ferr := (posemodel.ReviewSettings{Root: root}).StrongestDeclaredReviewerFloor()
			if ferr != nil {
				out.Failure(fmt.Sprintf("pose settings: the review policy cannot be read to check the floor: %v", ferr))
				return 1
			}
			if floor != "" && posemodel.ReviewerLevelBelow(after.Value, floor) {
				out.Failure(fmt.Sprintf(tr("pose settings: %s is below the reviewer floor %s that review.json declares; choose %s or a stronger level", "pose settings: %s está abaixo do piso de revisor %s que o review.json declara; escolha %s ou um nível mais forte"), after.Value, floor, floor))
				return 1
			}
		}
		result := map[string]any{"key": def.Key, "before": before.Value, "after": after.Value, "source": after.Source, "applied": apply}
		// A policy change moves the contract digest an open batch's runs
		// were dispatched under: an interrupted run can no longer resume
		// (spec pose-engine-diagnoses-operating-pitfalls R6). The advice
		// comes before the write, and an unreadable batch record makes the
		// batch's state unknown rather than closed (batch round 31, Timing
		// and Lookup).
		if warning := settingsOpenBatchWarning(root); warning != "" {
			result["warning"] = warning
			if !asJSON {
				out.Hint(warning)
			}
		}
		if apply {
			// The change is applied to the file as it is when written, so a
			// concurrent change of another key stands.
			// The transition reported is the one applied, read from the
			// file as the update found it (batch review round 6,
			// settings-update-reports-stale-before).
			if err := posemodel.SettingsDisk(root).Update(func(current cfg.ProjectSettings) cfg.ProjectSettings {
				if b, err := current.Resolve(def.Key); err == nil {
					result["before"] = b.Value
				}
				return current.WithValue(def.Key, raw)
			}); err != nil {
				out.Failure(fmt.Sprintf("pose settings: %v", err))
				return 1
			}
		}
		if asJSON {
			return writeSettingsJSON(out, result)
		}
		out.ContractLine(fmt.Sprintf("%s: %s -> %s (%s)", def.Key, before.Value, after.Value, after.Source))
		if !apply {
			out.ContractLine("preview only; rerun with --apply to write " + posemodel.InstanceRel(root, "policy/"+cfg.SettingsPolicyFile))
		}
		return 0
	}
	out.UnknownToken("command", verb, []string{"list", "get", "set", "unset"})
	out.Usage(settingsUsage)
	return 2
}

// settingsOpenBatchWarning is the advice a policy change takes while a
// review batch is open, or while whether one is cannot be read.
func settingsOpenBatchWarning(root string) string {
	return policyChangeOpenBatchWarning(root, tr("the settings are", "as settings fazem"))
}

// policyChangeOpenBatchWarning is that advice for any policy file the
// engine writes: the whole policy directory is the baseline a run was
// dispatched under (batch round 31, Policy).
func policyChangeOpenBatchWarning(root, what string) string {
	b, err := loadOpenBatch(root)
	// The record's id and the read error come from files the batch wrote:
	// escaped, so a newline cannot forge another line (batch round 32,
	// N408).
	switch {
	case err != nil:
		return fmt.Sprintf(tr("whether a review batch is open is unknown (%v): if one is, an interrupted run cannot resume after this change; check `pose review batch status` first", "não se sabe se há um lote de revisão aberto (%v): se houver, um run interrompido não pode ser retomado depois desta mudança; confira `pose review batch status` antes"), escapeFindingText(err.Error()))
	case b != nil:
		return fmt.Sprintf(tr("review batch %s is open: %s part of the policy its runs were dispatched under, so an interrupted run cannot resume after this change; change it after `pose review batch finish`", "o lote de revisão %s está aberto: %s parte da policy sob a qual os runs dele foram despachados, então um run interrompido não pode ser retomado depois desta mudança; mude depois do `pose review batch finish`"), escapeFindingText(b.ID), what)
	}
	return ""
}

const settingsUsage = "Usage: pose settings [list] [--json] | pose settings get <key> [--json] | pose settings set <key> <value> [--apply] [--json] | pose settings unset <key> [--apply] [--json]"

func settingsList(out *cliout.Renderer, root string, settings cfg.ProjectSettings, asJSON bool) int {
	// The review policy's convergence rule is refused here as pose check
	// refuses it (spec pose-review-convergence-rule-in-the-flow R1; batch
	// round 33, N5): loading the policy still accepts it, so no other
	// command stops.
	policy, policyErr := (posemodel.ReviewSettings{Root: root}).GetReviewPolicy()
	if policyErr == nil {
		if why := posemodel.ReviewConvergenceContradiction(policy); why != "" {
			out.Failure("pose settings: review policy: " + why)
			return 1
		}
	}
	type listedSetting struct {
		cfg.SettingValue
		PolicyFloor string `json:"policy_floor"`
	}
	values := []listedSetting{}
	for _, def := range cfg.SettingDefinitions() {
		value, err := settings.Resolve(def.Key)
		if err != nil {
			out.Failure(fmt.Sprintf("pose settings: %v", err))
			return 1
		}
		floor := "none"
		if def.Key == cfg.SettingReviewIndependence {
			if policyErr != nil {
				floor = "unknown"
			} else if level := policy.StrongestPlannedReviewerFloor(); level != "" {
				floor = level
			}
		}
		values = append(values, listedSetting{SettingValue: value, PolicyFloor: floor})
	}
	unknown, _ := settings.Problems()
	gates, err := posemodel.SettingsReader(posemodel.Store{Root: root}).DeferredGates(settings)
	if err != nil {
		out.Failure(fmt.Sprintf("pose settings: %v", err))
		return 1
	}
	queue, err := posemodel.FlowFor(posemodel.Store{Root: root}).FlowQueue(settings, gates, core.SystemClock().Now())
	if err != nil {
		out.Failure(err.Error())
		return 1
	}
	if asJSON {
		return writeSettingsJSON(out, map[string]any{"flow": queue, "settings": values, "unknown_keys": unknown, "gates": gates})
	}
	for _, value := range values {
		out.ContractLine(fmt.Sprintf("%s = %s (%s; default %s) — %s", value.Key, value.Value, value.Source, value.Default, value.DescriptionEN))
	}
	for _, key := range unknown {
		out.Finding(cliout.Finding{State: cliout.StateWarning, Message: fmt.Sprintf("%s in %s is not a setting this engine knows", key, posemodel.InstanceRel(root, "policy/"+cfg.SettingsPolicyFile))})
	}
	age := "?"
	if queue.OldestDays != nil {
		age = fmt.Sprint(*queue.OldestDays)
	}
	out.ContractLine(fmt.Sprintf("flow.queue=%v oldest_days=%s unknown_age=%d wait_reasons=%v", queue.Waiting, age, queue.UnknownAge, queue.Reasons))
	if line := deferredGatesLine(gates); line != "" {
		out.ContractLine(line)
	}
	return 0
}

// deferredGatesLine is the status the deferred mode reports, or "" in full
// mode (R4).
func deferredGatesLine(gates cfg.DeferredGatesStatus) string {
	if gates.Mode != cfg.GateModeDeferred {
		return ""
	}
	line := fmt.Sprintf("deferred gates: %d in-progress spec(s) wait for their batch review and closeout (ceiling %d)", len(gates.Waiting), gates.Ceiling)
	if gates.Due {
		line += "; the batch closeout is due"
	}
	if r := gates.Review; r != nil && len(gates.Waiting) > 0 {
		line += fmt.Sprintf("; review mode %s (%s)", r.Mode, r.Reason)
		if r.Mode == cfg.ReviewModeBatch {
			if r.Grouping == cfg.BatchGroupingAuto {
				line += ": group with pose review groups, then pose delegate review --batch-head --group <name> <scope>..."
			} else {
				for i, g := range r.Groups {
					scopes := make([]string, 0, len(g))
					for _, slug := range g {
						scopes = append(scopes, "spec:"+slug)
					}
					line += fmt.Sprintf("; group %d: pose delegate review --batch-head --group <name> %s", i+1, strings.Join(scopes, " "))
				}
			}
		}
		if r.NeedsAcceptance {
			line += "; review.deferred_mode is auto: ask the person to accept this mode before dispatching"
		}
	}
	return line
}

func writeSettingsJSON(out *cliout.Renderer, value any) int {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		out.Failure(fmt.Sprintf("pose settings: %v", err))
		return 1
	}
	out.ContractLine(string(raw))
	return 0
}
