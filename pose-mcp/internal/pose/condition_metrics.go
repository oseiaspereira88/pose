package pose

import (
	"sort"
	"time"
)

type ConditionTiming struct {
	ID            string         `json:"request_id"`
	ObservedAt    string         `json:"observed_at"`
	Coverage      string         `json:"coverage"`
	Age           *float64       `json:"age_seconds"`
	Response      *float64       `json:"first_response_seconds"`
	ResponseState string         `json:"response_state"`
	Pending       *float64       `json:"pending_seconds"`
	Lower         *float64       `json:"pending_lower_seconds"`
	Upper         *float64       `json:"pending_upper_seconds"`
	Intervals     [][2]time.Time `json:"known_pending_intervals_utc"`
}

type RestrictionScope struct {
	Project string  `json:"project_id"`
	Phase   string  `json:"phase"`
	Node    NodeRef `json:"scope"`
}

type RestrictionUnion struct {
	RestrictionScope
	Seconds float64 `json:"known_seconds"`
}

func seconds(a, b time.Time) *float64 { v := b.Sub(a).Seconds(); return &v }

// conditionTiming accepts only events admitted by LoadActionRequest. The
// second return preserves v1 time to the first response or retirement.
func conditionTiming(v ActionRequestView, now time.Time) (ConditionTiming, *float64, bool) {
	now = now.UTC()
	unknown := ConditionTiming{ID: v.Request.ID, ObservedAt: now.Format(time.RFC3339Nano), Coverage: "unknown-history", ResponseState: "unknown"}
	start, err := time.Parse(time.RFC3339, v.Request.RequestedAt)
	if err != nil || start.After(now) || len(v.Events) == 0 || v.Events[0].Type != ActionEventOpened {
		return unknown, nil, false
	}
	start = start.UTC()
	t := unknown
	t.Age = seconds(start, now)
	t.Coverage = "complete"
	t.ResponseState = "not-observed"
	last, opened := start, start
	pending := true
	var first *float64
	for i, e := range v.Events {
		at, err := time.Parse(time.RFC3339, e.At)
		at = at.UTC()
		if err != nil || at.Before(last) || at.After(now) || e.Seq != i+1 || i == 0 && !at.Equal(start) {
			return unknown, nil, false
		}
		last = at
		closeCondition := false
		switch e.Type {
		case ActionEventOpened:
			if i != 0 {
				return unknown, nil, false
			}
			continue
		case ActionEventInvalidated:
			if !pending {
				opened = at
				pending = true
			}
			continue
		case ActionEventFulfilled, ActionEventAnswered:
			if e.Type == ActionEventFulfilled && e.Seq != v.FulfilledSeq {
				continue
			}
			if t.Response == nil {
				t.Response = seconds(start, at)
				t.ResponseState = "observed"
			}
			closeCondition = e.Type == ActionEventFulfilled || actionAnswerSatisfies(v.Request, e.Answer)
		case ActionEventCancelled, ActionEventWaived, ActionEventSuperseded:
			closeCondition = true
		default:
			return unknown, nil, false
		}
		if first == nil {
			first = seconds(start, at)
		}
		if pending && closeCondition {
			t.Intervals = append(t.Intervals, [2]time.Time{opened, at})
			pending = false
		}
	}
	if pending {
		t.Intervals = append(t.Intervals, [2]time.Time{opened, now})
	}
	known := unionSeconds(t.Intervals)
	t.Lower = &known
	t.Upper = &known
	t.Pending = &known
	if !pending && (v.State == ActionStateInvalidated || v.SubjectUnknown || v.Satisfaction == SatisfactionInvalidated || v.Satisfaction == SatisfactionPending) {
		t.Coverage = "unknown-reopening"
		t.Pending = nil
		upper := known + now.Sub(last).Seconds()
		t.Upper = &upper
	}
	if first == nil {
		return t, t.Age, false
	}
	return t, first, true
}

func governanceWaitsFrom(report GovernanceWaitReport, views []ActionRequestView, now time.Time) GovernanceWaitReport {
	report.SchemaVersion = 2
	report.ObservedAt = now.UTC().Format(time.RFC3339Nano)
	report.Limitations = append(report.Limitations, "Legacy age and attribution end at first response or retirement, censored at observation. Each condition uses UTC seconds since opening. Unknowns are excluded from distributions. Known blocking is a lower bound, union per project, phase and node. Only whole-spec execution unions enter the total.")
	if report.ByCause == nil {
		report.ByCause = map[string]float64{}
	}
	var ages []float64
	blocking := map[RestrictionScope][][2]time.Time{}
	for _, v := range views {
		report.Requests++
		t, legacy, closed := conditionTiming(v, now)
		report.Conditions = append(report.Conditions, t)
		if t.Coverage != "complete" {
			report.Unknown++
		}
		if legacy == nil {
			continue
		}
		if closed {
			report.Resolved++
		} else {
			report.Open++
		}
		ages = append(ages, *legacy)
		cause := "actor"
		if v.Request.Kind == ActionExternalOperation {
			cause = "external"
		}
		report.ByCause[cause] += *legacy
		for _, e := range v.Request.Effects {
			if e.Mode != EffectBlock {
				continue
			}
			nodes := e.Scope
			if len(nodes) == 0 {
				nodes = []NodeRef{{Artifact: v.Request.Origin}}
			}
			for _, n := range nodes {
				key := RestrictionScope{v.Request.Project, e.Phase, n}
				blocking[key] = append(blocking[key], t.Intervals...)
			}
		}
	}
	report.AgeSeconds = distribution(ages)
	for k, ranges := range blocking {
		report.Restrictions = append(report.Restrictions, RestrictionUnion{k, unionSeconds(ranges)})
	}
	sort.Slice(report.Restrictions, func(i, j int) bool {
		a, b := report.Restrictions[i], report.Restrictions[j]
		if a.Project != b.Project {
			return a.Project < b.Project
		}
		if a.Phase != b.Phase {
			return a.Phase < b.Phase
		}
		return a.Node.String() < b.Node.String()
	})
	for _, u := range report.Restrictions {
		ref, err := ParseArtifactRef(u.Node.Artifact)
		if err == nil && ref.Kind == "spec" && u.Node.Kind == "" && u.Node.ID == "" && u.Phase == PhaseExecution {
			report.KnownBlockingSeconds += u.Seconds
		}
	}
	return report
}

type WorkVolume struct {
	Occurrences      int             `json:"followup_occurrences"`
	Open             int             `json:"open_occurrences"`
	Tracked          int             `json:"distinct_tracked_intents"`
	Untracked        int             `json:"untracked_occurrences"`
	Routed           int             `json:"routed_occurrences"`
	Candidates       int             `json:"route_candidates"`
	Due              int             `json:"observed_due_portions"`
	Followups        SourceCoverage  `json:"followup_coverage"`
	Markers          *int            `json:"marker_occurrences"`
	Covered          *int            `json:"covered_markers"`
	MarkerCandidates int             `json:"markers_with_candidates"`
	MarkerCoverage   *SourceCoverage `json:"marker_coverage"`
	Complete         bool            `json:"complete"`
	Rule             string          `json:"rule"`
}

func workVolume(projectRoot string, sourceFS Files, analyzeDebt func() (*TechDebtReportState, error)) WorkVolume {
	read := ReadSpecFollowupsIn(sourceFS, projectRoot)
	w := WorkVolume{Occurrences: len(read.Items), Followups: read.Coverage, Rule: "Current scan only. Count all occurrences and distinct canonical IDs separately. Due counts unique active requirement and portion pairs declared as incomplete commitments. Coverage is source evidence. Neither candidates nor volume measure productivity or adoption."}
	ids := map[string]bool{}
	due := map[[2]string]bool{}
	add := func(d ResidualDimensions) {
		if d.Nature == "incomplete-commitment" && d.Requirement != "" && d.Portion != "" && d.Limit == "" {
			due[[2]string{d.Requirement, d.Portion}] = true
		}
	}
	for _, f := range read.Items {
		if f.TrackedID != "" {
			ids[f.TrackedID] = true
		} else {
			w.Untracked++
		}
		if f.Unresolved() {
			w.Open++
			add(f.Dimensions)
		}
		if f.Route != nil {
			w.Routed++
			if f.Route.Candidate {
				w.Candidates++
			}
		}
	}
	w.Tracked = len(ids)
	if debt, err := analyzeDebt(); err == nil {
		w.Markers = &debt.Summary.TotalMarkers
		w.Covered = &debt.Summary.CoveredCount
		w.MarkerCoverage = &debt.Coverage
		w.Complete = debt.Complete && read.Coverage.Complete()
		for _, m := range debt.Items {
			if len(m.CandidateRefs) > 0 {
				w.MarkerCandidates++
			}
			if m.Dimensions != nil {
				add(*m.Dimensions)
			}
		}
	}
	w.Due = len(due)
	return w
}
