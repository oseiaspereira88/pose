package settings

import (
	"fmt"
)

const (
	SettingFlowPolicy = "flow.policy"
	SettingFlowAge    = "flow.batch_max_age_days"
	SettingFlowWIP    = "flow.review_wip"
	// SettingFlowPriority is the spec priority that makes a batch due.
	SettingFlowPriority = "flow.dispatch_priority"
)

func flowAlias(key string) string {
	switch key {
	case SettingFlowPolicy:
		return SettingGatesMode
	case SettingGatesMode:
		return SettingFlowPolicy
	}
	return ""
}

func gateForPolicy(name string) string {
	if name == "batched" {
		return GateModeDeferred
	}
	return GateModeFull
}

// Both spellings are understood on disk. A hand-edited conflict must not
// silently relax a gate.
func (settings ProjectSettings) resolveFlow(key string) (SettingValue, error) {
	policy, pErr := settings.resolveDirect(SettingFlowPolicy)
	gates, gErr := settings.resolveDirect(SettingGatesMode)
	if pErr != nil {
		return SettingValue{}, pErr
	}
	if gErr != nil {
		return SettingValue{}, gErr
	}
	_, p := settings.Values[SettingFlowPolicy]
	_, g := settings.Values[SettingGatesMode]
	if p && g && gates.Value != gateForPolicy(policy.Value) {
		return SettingValue{}, fmt.Errorf("flow.policy conflicts with gates.mode")
	}
	if p {
		gates.Value = gateForPolicy(policy.Value)
		gates.Source = policy.Source
	} else if g {
		policy.Source = gates.Source
		if gates.Value == GateModeDeferred {
			policy.Value = "batched"
		}
	}
	if key == SettingFlowPolicy {
		return policy, nil
	}
	return gates, nil
}
