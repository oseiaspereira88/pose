package pose

import (
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"time"
)

const (
	SettingFlowPolicy = "flow.policy"
	SettingFlowAge    = "flow.batch_max_age_days"
	SettingFlowWIP    = "flow.review_wip"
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

type FlowQueue struct {
	Policy     string   `json:"policy"`
	Waiting    []string `json:"waiting"`
	OldestDays *int     `json:"oldest_days"`
	Reasons    []string `json:"wait_reasons"`
	UnknownAge int      `json:"unknown_age"`
}

func (s Store) FlowQueue(settings ProjectSettings, gates DeferredGatesStatus, now time.Time) (FlowQueue, error) {
	q := FlowQueue{Waiting: []string{}, Reasons: []string{}}
	policy, err := settings.Resolve(SettingFlowPolicy)
	if err != nil {
		return q, err
	}
	q.Policy = policy.Value
	limit, err := settings.Resolve(SettingFlowAge)
	if err != nil {
		return q, err
	}
	days, _ := strconv.Atoi(limit.Value)
	limit, err = settings.Resolve(SettingFlowWIP)
	if err != nil {
		return q, err
	}
	maxWIP, _ := strconv.Atoi(limit.Value)
	if _, err := s.fsys().Stat(InstancePath(s.Root, "specs")); errors.Is(err, fs.ErrNotExist) {
		return q, nil
	}
	s, err = s.prepareReviewOperationRead()
	if err != nil {
		return q, err
	}
	specs, err := s.ListSpecs("in-progress", "")
	if err != nil {
		return q, err
	}
	for _, sp := range specs {
		if q.Policy != "batched" {
			full, err := s.GetSpec(sp.Slug)
			if err != nil {
				return q, err
			}
			if !phaseTasksDone(full.Body) {
				continue
			}
		}
		q.Waiting = append(q.Waiting, sp.Slug)
		start, err := time.Parse(time.DateOnly, sp.CreatedAt)
		if err != nil || start.After(now) {
			q.UnknownAge++
			continue
		}
		age := int(now.UTC().Sub(start) / (24 * time.Hour))
		if q.OldestDays == nil || age > *q.OldestDays {
			q.OldestDays = &age
		}
	}
	sort.Strings(q.Waiting)
	if q.Policy == "batched" {
		if gates.Due {
			q.Reasons = append(q.Reasons, "batch_ceiling")
		}
		if q.OldestDays != nil && *q.OldestDays > days {
			q.Reasons = append(q.Reasons, "batch_max_age_days")
		}
	}
	if q.Policy == "continuous" && len(q.Waiting) > maxWIP {
		q.Reasons = append(q.Reasons, "review_wip")
	}
	if q.Policy == "sequential" && len(q.Waiting) > 0 {
		q.Reasons = append(q.Reasons, "sequential_review")
	}
	return q, nil
}
