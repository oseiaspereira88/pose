package pose

import (
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"
	"time"
)

const forecastWeek = 7 * 24 * time.Hour

type Forecast struct {
	WeeklyDigest   string            `json:"weekly_distribution_digest,omitempty"`
	EffortDigest   string            `json:"effort_distribution_digest,omitempty"`
	Prior          *PriorObservation `json:"prior_observation,omitempty"`
	P50            *time.Time        `json:"p50"`
	P85            *time.Time        `json:"p85"`
	Samples        int               `json:"samples"`
	Weeks          int               `json:"weeks"`
	MeanEffort     float64           `json:"mean_rounds_or_units"`
	Unobserved     int               `json:"unobserved_origins"`
	Unforecastable int               `json:"unforecastable_origins"`
	Backtests      int               `json:"backtests"`
	Within50       int               `json:"within_p50"`
	Within85       int               `json:"within_p85"`
}
type Estimate struct {
	Reconstructed  *HistoricalEstimate `json:"reconstructed,omitempty"`
	Scope          string              `json:"scope"`
	Project        string              `json:"project"`
	AsOf           time.Time           `json:"as_of"`
	Work           []string            `json:"work"`
	History        int                 `json:"historical_specs"`
	Fallback       string              `json:"distribution"`
	Implementation Forecast            `json:"implementation"`
	Acceptance     Forecast            `json:"acceptance"`
	Changes        []string            `json:"changes"`
	// Comparison says how the previous forecast was compared: by the whole
	// distribution, or by averages when its file kept no more than that.
	Comparison  string       `json:"comparison,omitempty"`
	Calibration *Calibration `json:"calibration,omitempty"`
	// Capacity answers a question about slots per role, when one was asked.
	Capacity *CapacityEstimate `json:"capacity,omitempty"`
}

// EstimateOptions asks for more than the weekly forecast.
type EstimateOptions struct {
	Calibrate bool
	Capacity  *CapacityQuery
}

type deliverySample struct {
	at     time.Time
	effort int
}

// Each draw samples a whole week (including idle weeks). For acceptance,
// throughput and remaining work are both expressed in observed review rounds.
func simulateDelivery(samples []deliverySample, asOf time.Time, count int) Forecast {
	f := Forecast{}
	capacity := make([]int, 52)
	var efforts []int
	for _, s := range samples {
		if s.at.After(asOf) || s.effort < 1 {
			continue
		}
		week := int(asOf.Sub(s.at) / forecastWeek)
		if week >= len(capacity) {
			continue
		}
		capacity[week] += s.effort
		f.Weeks = max(f.Weeks, week+1)
		f.MeanEffort += float64(s.effort)
		efforts = append(efforts, s.effort)
	}
	f.Samples = len(efforts)
	if f.Samples > 0 {
		f.MeanEffort /= float64(f.Samples)
	}
	if len(efforts) > 0 {
		sort.Ints(efforts)
		weekly := append([]int(nil), capacity[:f.Weeks]...)
		sort.Ints(weekly)
		f.WeeklyDigest = storageDigest(weekly)
		f.EffortDigest = storageDigest(efforts)
	}
	if count == 0 {
		f.P50 = &asOf
		f.P85 = &asOf
		return f
	}
	if f.Samples < 2 || count > 100000 {
		return f
	}
	rng := rand.New(rand.NewPCG(17, 43))
	const trials = 1000
	var forecast []int
	for range trials {
		left := 0
		for range count {
			left += efforts[rng.IntN(len(efforts))]
		}
		for w := 1; w <= 520; w++ {
			left -= capacity[rng.IntN(f.Weeks)]
			if left <= 0 {
				forecast = append(forecast, w)
				break
			}
		}
	}
	sort.Ints(forecast)
	date := func(k int) *time.Time {
		if k > len(forecast) {
			return nil
		}
		at := asOf.Add(time.Duration(forecast[k-1]) * forecastWeek)
		return &at
	}
	f.P50 = date(500)
	f.P85 = date(850)
	return f
}

func calibratedDelivery(samples []deliverySample, asOf time.Time, count int) Forecast {
	f := simulateDelivery(samples, asOf, count)
	// Reconstruct one-item forecasts at prior weekly origins. The first
	// subsequent completion is the observation, never a training point.
	for i := 1; i <= 12; i++ {
		origin := asOf.Add(-time.Duration(i) * forecastWeek)
		var observed time.Time
		for _, s := range samples {
			if s.effort > 0 && s.at.After(origin) && !s.at.After(asOf) && (observed.IsZero() || s.at.Before(observed)) {
				observed = s.at
			}
		}
		// Partition all origins. A valid forecast awaiting an observation
		// cannot be scored as a success or a failure.
		past := simulateDelivery(samples, origin, 1)
		if past.P85 == nil {
			f.Unforecastable++
			continue
		}
		if observed.IsZero() {
			f.Unobserved++
			continue
		}
		f.Backtests++
		if !observed.After(*past.P50) {
			f.Within50++
		}
		if !observed.After(*past.P85) {
			f.Within85++
		}
	}
	return f
}

func (s closeoutMembers) estimateWork(scope string, all map[string]Spec) ([]string, error) {
	g, err := s.estimateGraph(scope, all)
	return g.work, err
}

// estimateGraph is the remaining work of a scope and, for each spec of it,
// the remaining specs it comes after.
func (s closeoutMembers) estimateGraph(scope string, all map[string]Spec) (workGraph, error) {
	needs := workOrder{specs: map[string][]string{}, members: map[string][]string{}}
	seen := map[string]bool{}
	work := []string{}
	queue := []string{scope}
	for len(queue) > 0 {
		raw := queue[0]
		queue = queue[1:]
		if seen[raw] {
			continue
		}
		seen[raw] = true
		if raw == "project" {
			for slug, sp := range all {
				if sp.Status == "in-progress" {
					queue = append(queue, "spec:"+slug)
				}
			}
			continue
		}
		if strings.HasPrefix(raw, "roadmap:") || strings.HasPrefix(raw, "milestone:") {
			ref, err := ParseScopeRef(raw)
			if err != nil {
				return workGraph{}, err
			}
			name := ref.Roadmap
			if ref.Kind == "roadmap" {
				name = ref.Slug
			}
			rm, err := s.roadmap(name)
			if err != nil {
				return workGraph{}, err
			}
			queue = append(queue, rm.DependsOn...)
			needs.after(raw, rm.DependsOn...)
			found := false
			for _, m := range rm.Milestones {
				if ref.Kind == "milestone" && m.ID != ref.Milestone {
					continue
				}
				found = true
				queue = append(queue, m.Specs...)
				own := "milestone:" + name + "/" + m.ID
				needs.members[raw] = append(needs.members[raw], m.Specs...)
				needs.members[own] = m.Specs
				for _, prior := range m.After {
					if strings.Contains(prior, ":") {
						queue = append(queue, prior)
						needs.after(own, prior)
						continue
					}
					queue = append(queue, "milestone:"+name+"/"+prior)
					needs.after(own, "milestone:"+name+"/"+prior)
				}
			}
			if !found {
				return workGraph{}, fmt.Errorf("unknown or empty scope %s", raw)
			}
			continue
		}
		slug, external := s.canonicalMember(raw)
		sp, ok := all[slug]
		if external || !ok {
			return workGraph{}, fmt.Errorf("unresolved dependency %s", raw)
		}
		if sp.Status == "done" || sp.Status == "cancelled" {
			continue
		}
		work = append(work, slug)
		queue = append(queue, sp.DependsOn...)
		needs.specs[slug] = sp.DependsOn
	}
	return s.resolveOrder(uniqueSorted(work), needs), nil
}

// deliveryHistory is what the recorded phases show up to an instant.
type deliveryHistory struct {
	ready, accepted []deliverySample
	implemented     map[string]bool
	done            int
}

func (h deliveryHistory) remaining(work []string) int {
	n := 0
	for _, slug := range work {
		if !h.implemented[slug] {
			n++
		}
	}
	return n
}

// withUndated adds the specs implemented at no known date. It holds only for
// a forecast made now: an earlier one could not tell.
func (h deliveryHistory) withUndated(rows []PhaseRow) deliveryHistory {
	for _, row := range rows {
		h.implemented[row.Spec] = h.implemented[row.Spec] || row.undated
	}
	return h
}

// throughputHistory trains on the specs done in the catalogue given.
func throughputHistory(rows []PhaseRow, all map[string]Spec, asOf time.Time) deliveryHistory {
	h := deliveryHistory{implemented: map[string]bool{}}
	for _, row := range rows {
		var r, a time.Time
		for _, event := range row.Events {
			if event.At.After(asOf) {
				continue
			}
			if event.Phase == "ready" {
				r = event.At
			}
			if event.Phase == "accepted" {
				a = event.At
			}
		}
		if all[row.Spec].Status != "done" {
			h.implemented[row.Spec] = !r.IsZero()
			continue
		}
		h.done++
		if !r.IsZero() {
			h.ready = append(h.ready, deliverySample{r, 1})
		}
		if !a.IsZero() {
			rounds := 0
			for _, p := range row.Events {
				if p.Phase == "round" && !p.At.After(a) {
					rounds++
				}
			}
			if rounds > 0 {
				h.accepted = append(h.accepted, deliverySample{a, rounds})
			}
		}
	}
	return h
}

// restoreDigests fills the distribution digests of a forecast saved without
// them, when the evidence up to its date gives the same sample. It reports
// whether the forecast can be compared by distribution.
func restoreDigests(prior *Forecast, samples []deliverySample, asOf time.Time) bool {
	if prior.Samples == 0 || prior.WeeklyDigest != "" && prior.EffortDigest != "" {
		return true
	}
	f := simulateDelivery(samples, asOf, 0)
	if f.Samples != prior.Samples || f.Weeks != prior.Weeks || f.MeanEffort != prior.MeanEffort {
		return false
	}
	prior.WeeklyDigest, prior.EffortDigest = f.WeeklyDigest, f.EffortDigest
	return true
}

func (s FlowReader) EstimateThroughput(scope string, asOf time.Time, prior *Estimate, options EstimateOptions) (Estimate, error) {
	e := Estimate{Scope: scope, AsOf: asOf.UTC(), Fallback: "project", Changes: []string{}}
	if scope != "project" && !strings.HasPrefix(scope, "roadmap:") && !strings.HasPrefix(scope, "milestone:") {
		return e, fmt.Errorf("unsupported forecast scope")
	}
	id, err := s.projectID()
	if err != nil {
		return e, err
	}
	e.Project = id
	if prior != nil && (prior.Project != id || prior.Scope != scope || prior.AsOf.IsZero() || !prior.AsOf.Before(asOf)) {
		return e, fmt.Errorf("incompatible prior forecast")
	}
	specs, err := s.list("", "")
	if err != nil {
		return e, err
	}
	all := map[string]Spec{}
	for _, sp := range specs {
		all[sp.Slug] = sp
	}
	graph, err := s.estimate(scope, all)
	if err != nil {
		return e, err
	}
	e.Work = graph.work
	history, err := s.phases("project")
	if err != nil {
		return e, err
	}
	h := throughputHistory(history.Specs, all, asOf).withUndated(history.Specs)
	e.History = h.done
	e.Implementation = calibratedDelivery(h.ready, e.AsOf, h.remaining(e.Work))
	e.Acceptance = calibratedDelivery(h.accepted, e.AsOf, len(e.Work))
	if options.Calibrate {
		if e.Calibration, err = s.calibrate(scope, e.AsOf, history.Specs, all); err != nil {
			return e, err
		}
	}
	if options.Capacity != nil {
		if e.Capacity, err = s.estimateCapacity(*options.Capacity, graph, h, history, e.AsOf); err != nil {
			return e, err
		}
	}
	if prior != nil {
		e.Implementation.Prior = priorObservation(prior.Work, prior.Implementation, history.Specs, "ready", asOf)
		e.Acceptance.Prior = priorObservation(prior.Work, prior.Acceptance, history.Specs, "accepted", asOf)
	}
	if prior == nil {
		e.Changes = append(e.Changes, "no_previous_forecast")
	} else {
		if strings.Join(prior.Work, "\n") != strings.Join(e.Work, "\n") {
			e.Changes = append(e.Changes, "scope")
		}
		// A forecast saved before the digests existed is compared by shape only
		// when today's evidence reproduces its own numbers.
		e.Comparison = "distribution"
		priorImplementation, priorAcceptance := prior.Implementation, prior.Acceptance
		was := throughputHistory(history.Specs, all, prior.AsOf)
		implementation := restoreDigests(&priorImplementation, was.ready, prior.AsOf)
		acceptance := restoreDigests(&priorAcceptance, was.accepted, prior.AsOf)
		if !implementation || !acceptance {
			e.Comparison = "average"
		}
		if paceChanged(priorImplementation, e.Implementation) || paceChanged(priorAcceptance, e.Acceptance) {
			e.Changes = append(e.Changes, "throughput")
		}
		if priorAcceptance.MeanEffort != e.Acceptance.MeanEffort || priorAcceptance.EffortDigest != "" && priorAcceptance.EffortDigest != e.Acceptance.EffortDigest {
			e.Changes = append(e.Changes, "rounds")
		}
	}
	return e, nil
}

// PriorObservation scores the exact supplied scope. A missing member or
// milestone leaves both percentile comparisons unknown.
type PriorObservation struct {
	Members   int        `json:"members"`
	Observed  int        `json:"observed"`
	Completed *time.Time `json:"completed_at,omitempty"`
	Within50  *bool      `json:"within_p50,omitempty"`
	Within85  *bool      `json:"within_p85,omitempty"`
}

func priorObservation(work []string, prior Forecast, rows []PhaseRow, phase string, asOf time.Time) *PriorObservation {
	if len(work) == 0 {
		return nil
	}
	p := &PriorObservation{Members: len(work)}
	dates := map[string]time.Time{}
	for _, row := range rows {
		for _, event := range row.Events {
			if event.Phase == phase && !event.At.After(asOf) && event.At.After(dates[row.Spec]) {
				dates[row.Spec] = event.At
			}
		}
	}
	var end time.Time
	for _, slug := range work {
		if at := dates[slug]; !at.IsZero() {
			p.Observed++
			if at.After(end) {
				end = at
			}
			delete(dates, slug)
		}
	}
	if p.Observed == p.Members {
		p.Completed = &end
		if prior.P50 != nil {
			v := !end.After(*prior.P50)
			p.Within50 = &v
		}
		if prior.P85 != nil {
			v := !end.After(*prior.P85)
			p.Within85 = &v
		}
	}
	return p
}

func paceChanged(before, after Forecast) bool {
	if before.WeeklyDigest != "" {
		return before.WeeklyDigest != after.WeeklyDigest
	}
	return (before.Samples == 0) != (after.Samples == 0) || before.Samples*after.Weeks != after.Samples*before.Weeks
}

// EstimateFromCheckout reconstructs the previous membership and training set
// in a separate, caller-selected checkout. Never reuse today's dependency
// graph to score an earlier week. Neither checkout is switched or updated.
func EstimateFromCheckout[S readInput](input S, scope, previousRoot string, now time.Time, options EstimateOptions) (Estimate, error) {
	s := projectRead(input)
	old := ProjectRead{Root: previousRoot}
	project, declared, err := ReadProjectFileIn(FilesOrNative(old.FS), old.Root)
	if err != nil || !declared {
		return Estimate{}, fmt.Errorf("historical project identity required")
	}
	current, err := ProjectFor(s.Root, s.FS).WriteProjectID()
	if err != nil || current != project {
		return Estimate{}, fmt.Errorf("historical project mismatch")
	}
	revision, err := ReadGitHead(old.Root)
	if err != nil {
		return Estimate{}, err
	}
	head, err := ReadGitHead(s.Root)
	if err != nil || head == revision {
		return Estimate{}, fmt.Errorf("a previous revision is required")
	}
	check := func() error {
		changes, err := ReadGitStatus(old.Root)
		if err != nil || len(changes) != 0 {
			return fmt.Errorf("historical checkout must be clean")
		}
		other, err := ReadGitHead(old.Root)
		if err != nil || other != revision {
			return fmt.Errorf("historical revision changed")
		}
		latest, err := ReadGitHead(s.Root)
		if err != nil || latest != head {
			return fmt.Errorf("current revision changed")
		}
		return nil
	}
	if err = check(); err != nil {
		return Estimate{}, err
	}
	if _, err = CaptureGovernanceRawHistoryGitIn(FilesOrNative(s.FS), s.Root, "estimate-ancestor", 1024, "merge-base", "--is-ancestor", revision, head); err != nil {
		return Estimate{}, fmt.Errorf("historical revision is not a verified ancestor: %w", err)
	}
	stamp, err := CaptureGovernanceRawHistoryGitIn(FilesOrNative(old.FS), old.Root, "estimate-origin", 1024, "log", "-1", "--format=%cI", revision, "--")
	if err != nil {
		return Estimate{}, err
	}
	origin, err := time.Parse(time.RFC3339, strings.TrimSpace(string(stamp)))
	if err != nil || !origin.Before(now) {
		return Estimate{}, fmt.Errorf("invalid historical cutoff")
	}
	prior, err := FlowFor(old).EstimateThroughput(scope, origin, nil, EstimateOptions{})
	if err != nil {
		return Estimate{}, err
	}
	result, err := FlowFor(s).EstimateThroughput(scope, now, &prior, options)
	if err != nil {
		return Estimate{}, err
	}
	if err = check(); err != nil {
		return Estimate{}, err
	}
	result.Reconstructed = &HistoricalEstimate{Revision: revision, AsOf: prior.AsOf, Work: prior.Work, Implementation: prior.Implementation, Acceptance: prior.Acceptance}
	return result, nil
}

type HistoricalEstimate struct {
	Revision       string    `json:"revision"`
	AsOf           time.Time `json:"as_of"`
	Work           []string  `json:"work"`
	Implementation Forecast  `json:"implementation"`
	Acceptance     Forecast  `json:"acceptance"`
}
