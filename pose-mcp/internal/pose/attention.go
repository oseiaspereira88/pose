package pose

import "sort"

// Attention groups an obligation report for a reader (spec
// pose-state-attention). Grouping is presentation: it never changes an
// obligation, merges ids or decides what blocks — the effects already say
// that. Ordering inside a group is by id, not by urgency.
type Attention struct {
	Filter         string                     `json:"actor_matching"`
	Steps          []ProportionalStep         `json:"actions,omitempty"`
	Advisory       []string                   `json:"advisory,omitempty"`
	Batches        map[string][]string        `json:"related_by_origin_and_phase,omitempty"`
	Guidance       []string                   `json:"guidance"`
	Timings        map[string]ConditionTiming `json:"condition_timings,omitempty"`
	ResidualGroups *ResidualGroups            `json:"residual_groups,omitempty"`
	NextSteps      map[string]ActionNextStep  `json:"next_steps,omitempty"`
	// Incomplete is true when any producer was not current; the reader sees
	// this before anything that suggests continuing.
	Incomplete bool               `json:"incomplete"`
	Coverage   []ProducerCoverage `json:"coverage_limits,omitempty"`
	// NotUsed names the sources this project does not have, which no producer
	// needs to read (spec pose-fresh-install-doctor-is-clean).
	NotUsed []string `json:"not_used,omitempty"`
	// ForActor holds what still requires the queried actor or role, or,
	// without a query, what still waits on any person or role.
	ForActor []string `json:"for_actor"`
	// Blocking maps each phase to the obligations that restrict it.
	Blocking map[string][]string `json:"blocking"`
	// Gates are open mandatory, non-actor obligations (evidence, dependency,
	// reconciliation) that restrict a phase.
	Gates []string `json:"gates"`
	// Residual is advisory debt; it never restricts a phase by default.
	Residual []string `json:"residual"`
}

// BuildAttention groups report for actor ("" for anyone).
func BuildAttention(report ObligationReport, actor string) Attention {
	a := Attention{Blocking: map[string][]string{}, ForActor: []string{}, Gates: []string{}, Residual: []string{}}
	a.Filter = "literal"
	if report.Query.Holder != "" {
		a.Filter = "configured-holder"
	}
	a.Guidance = []string{"Grouping by origin and phase suggests joint reading only. Keep each decision independent.", "This projection reports configured recipients and observed outcomes. It grants no authority and does not measure adoption or effectiveness."}
	for _, c := range report.Coverage {
		if c.NotUsed {
			// A source this project does not have owes nothing; it is listed
			// apart, never as a coverage gap.
			a.NotUsed = append(a.NotUsed, c.Producer)
			continue
		}
		if c.State != CoverageStateCurrent {
			a.Incomplete = true
			a.Coverage = append(a.Coverage, c)
		}
	}
	if !report.Snapshot.Coherent {
		a.Incomplete = true
	}
	for _, o := range report.Obligations {
		if o.Timing != nil {
			if a.Timings == nil {
				a.Timings = map[string]ConditionTiming{}
			}
			a.Timings[o.ID] = *o.Timing
		}
		if d := o.Observation.Dimensions; d != nil {
			if a.ResidualGroups == nil {
				a.ResidualGroups = &ResidualGroups{}
			}
			a.ResidualGroups.add(o.ID, *d, o.Observation.Residual)
		}
		restricted := false
		for _, phase := range []string{PhaseStart, PhaseExecution, PhaseReview, PhaseCloseout, PhaseRelease} {
			if o.Restricts(phase) {
				restricted = true
				a.Blocking[phase] = append(a.Blocking[phase], o.ID)
			}
		}
		if o.Category == ObligationResidualDebt {
			if !restricted {
				a.Residual = append(a.Residual, o.ID)
			}
			continue
		}
		// What waits is what is still open: a satisfied, waived or cancelled
		// obligation stays in the report but asks nothing of anyone, as it
		// already restricts no phase; an invalidated one is open again (spec
		// pose-attention-lists-only-open-obligations).
		if o.Satisfaction != SatisfactionPending && o.Satisfaction != SatisfactionInvalidated {
			continue
		}
		p := proportionalStep(o, report.Query.Phase)
		a.Steps = append(a.Steps, p)
		if h := p.Handoff; h != nil {
			if a.Batches == nil {
				a.Batches = map[string][]string{}
			}
			key := h.Origin + "|" + p.Phase
			a.Batches[key] = append(a.Batches[key], h.ID)
		}
		if p.Step != nil {
			if a.NextSteps == nil {
				a.NextSteps = map[string]ActionNextStep{}
			}
			step := *p.Step
			step.Required = append([]string(nil), step.Required...)
			a.NextSteps[o.ID] = step
		}

		forActor := false
		if holder := report.Query.Holder; holder != "" {
			forActor = o.Handoff != nil && o.Handoff.HolderMatch || o.Handoff == nil && o.Recipient.Principal == holder
		} else if actor == "" {
			forActor = o.Waiting == WaitingActor || o.Recipient.Principal != "" || o.Recipient.Role != ""
		} else {
			forActor = o.Recipient.Principal == actor || o.Recipient.Role == actor
		}
		if !restricted {
			a.Advisory = append(a.Advisory, o.ID)
		} else if forActor {
			a.ForActor = append(a.ForActor, o.ID)
		} else if o.Waiting != WaitingActor && o.Recipient.Role == "" && o.Recipient.Principal == "" {
			a.Gates = append(a.Gates, o.ID)
		}
	}
	for _, list := range a.Batches {
		sort.Strings(list)
	}
	sort.Slice(a.Steps, func(i, j int) bool { return a.Steps[i].ID < a.Steps[j].ID })
	for _, list := range [][]string{a.Advisory, a.ForActor, a.Gates, a.Residual} {
		sort.Strings(list)
	}
	for phase := range a.Blocking {
		sort.Strings(a.Blocking[phase])
	}
	return a
}
