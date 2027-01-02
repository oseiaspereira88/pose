package pose

import (
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"time"

	cfg "github.com/harne8/pose-mcp/internal/settings"
)

// What makes a review due under each flow policy.
const (
	DispatchByCeiling  = "batch_ceiling"
	DispatchByAge      = "batch_max_age_days"
	DispatchByPriority = "priority"
	DispatchByQueue    = "queue"
)

// DispatchTrigger says whether the flow policy asks for a review now. It
// dispatches nothing and approves nothing.
type DispatchTrigger struct {
	Policy   string   `json:"policy"`
	Due      bool     `json:"due"`
	Triggers []string `json:"triggers"`
	// Ready are the finished specs that wait for a review.
	Ready []string `json:"ready"`
	// Held are finished specs a dispatch leaves out, with the reason.
	Held map[string]string `json:"held,omitempty"`
}

// RunLedger reads every recorded review run and what of them was lost.
type RunLedger func() ([]ReviewRun, []string, error)

// DispatchTrigger reads the policy over the specs whose implementation and
// requirement trace are complete. An unfinished spec never counts: its review
// could not close. hold names the specs something else already answers for.
func (s FlowReader) DispatchTrigger(settings cfg.ProjectSettings, now time.Time, hold func(slugs []string, runs RunLedger) (map[string]string, error)) (DispatchTrigger, error) {
	t := DispatchTrigger{Triggers: []string{}, Ready: []string{}}
	policy, err := settings.Resolve(cfg.SettingFlowPolicy)
	if err != nil {
		return t, err
	}
	t.Policy = policy.Value
	number := func(key string) (int, error) {
		value, err := settings.Resolve(key)
		if err != nil {
			return 0, err
		}
		return strconv.Atoi(value.Value)
	}
	ceiling, err := number(cfg.SettingGatesBatchCeiling)
	if err != nil {
		return t, err
	}
	days, err := number(cfg.SettingFlowAge)
	if err != nil {
		return t, err
	}
	urgent, err := number(cfg.SettingFlowPriority)
	if err != nil {
		return t, err
	}
	if _, err := s.files.Stat(InstancePath(s.root, "specs")); errors.Is(err, fs.ErrNotExist) {
		return t, nil
	}
	if s, err = s.prepare(); err != nil {
		return t, err
	}
	open, err := s.list("in-progress", "")
	if err != nil {
		return t, err
	}
	finished := map[string]Spec{}
	for _, sp := range open {
		full, err := s.spec(sp.Slug)
		if err != nil {
			return t, err
		}
		if workProgressOf(full.Body).Done && len(RequirementTraceCloseoutBlockers(full.Body)) == 0 {
			finished[sp.Slug] = sp
		}
	}
	if t.Held, err = hold(slices.Sorted(maps.Keys(finished)), s.runs); err != nil {
		return t, err
	}
	aged, prioritized := false, false
	for slug, sp := range finished {
		if _, held := t.Held[slug]; held {
			continue
		}
		t.Ready = append(t.Ready, slug)
		if created, err := time.Parse(time.DateOnly, sp.CreatedAt); err == nil && int(now.UTC().Sub(created)/(24*time.Hour)) > days {
			aged = true
		}
		prioritized = prioritized || sp.Priority != nil && *sp.Priority <= urgent
	}
	slices.Sort(t.Ready)
	fires := func(when bool, trigger string) {
		if when {
			t.Triggers = append(t.Triggers, trigger)
		}
	}
	// Under sequential flow each spec is reviewed by its own closeout.
	switch t.Policy {
	case "batched":
		fires(len(t.Ready) >= ceiling, DispatchByCeiling)
		fires(aged, DispatchByAge)
		fires(prioritized, DispatchByPriority)
	case "continuous":
		fires(len(t.Ready) > 0, DispatchByQueue)
	}
	t.Due = len(t.Triggers) > 0
	return t, nil
}
