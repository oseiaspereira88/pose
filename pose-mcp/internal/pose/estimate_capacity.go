package pose

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/harne8/pose-mcp/internal/forecast"
	cfg "github.com/harne8/pose-mcp/internal/settings"
)

// CapacityQuery asks what the remaining graph does with a number of slots for
// each role. A zero slot count takes the concurrency usually observed.
type CapacityQuery struct {
	Implementers, Reviewers int
	// ReduceBy is a percentage of the time to the last acceptance.
	ReduceBy int
}

// A capacity the project has already worked at gives a forecast. Any other is
// a scenario, since nothing observed says the pace would hold.
const (
	CapacityForecast = "forecast"
	CapacityScenario = "scenario"
)

// Concurrency is how many of a role worked at once: Usual for half of the busy
// time or more, and Sustained for at least a twentieth of it. A higher moment
// is no history of that capacity.
type Concurrency struct {
	Usual     int `json:"usual"`
	Sustained int `json:"sustained"`
}

type CapacityDates struct {
	P50 *time.Time `json:"p50"`
	P85 *time.Time `json:"p85"`
}

type CapacitySamples struct {
	Implementation int `json:"implementation"`
	Review         int `json:"review"`
	Rework         int `json:"rework"`
	Rounds         int `json:"rounds"`
}

// CapacityReduction is the smallest capacity that reaches the target. Without
// one, Reached is false and the numbers are the best any capacity does.
type CapacityReduction struct {
	Percentile   int        `json:"percentile"`
	Target       *time.Time `json:"target"`
	Reached      bool       `json:"reached"`
	Kind         string     `json:"kind"`
	Implementers int        `json:"implementers"`
	Reviewers    int        `json:"reviewers"`
	Added        int        `json:"added"`
	Acceptance   *time.Time `json:"acceptance"`
}

type CapacityEstimate struct {
	Kind         string `json:"kind"`
	Policy       string `json:"policy"`
	Implementers int    `json:"implementers"`
	Reviewers    int    `json:"reviewers"`
	// Unavailable says which history is missing. No date is given then.
	Unavailable          string          `json:"unavailable,omitempty"`
	ObservedImplementers Concurrency     `json:"observed_implementers"`
	ObservedReviewers    Concurrency     `json:"observed_reviewers"`
	Samples              CapacitySamples `json:"samples"`
	Implementation       CapacityDates   `json:"implementation"`
	Acceptance           CapacityDates   `json:"acceptance"`
	// Drivers are the activities most often on the chain that set the last
	// acceptance, and Waits what its steps waited for.
	Drivers    []forecast.Driver   `json:"drivers"`
	Waits      map[string]float64  `json:"waits"`
	ReduceBy   int                 `json:"reduce_by_percent,omitempty"`
	Reductions []CapacityReduction `json:"reductions,omitempty"`
}

// workGraph is the remaining work and, for each spec, the remaining specs that
// come before it.
type workGraph struct {
	work  []string
	needs map[string][]string
}

// workOrder collects the declared order while a scope is walked. References
// stay as written until every group they name is known.
type workOrder struct {
	// specs are the dependencies of a spec, and members the specs of a
	// roadmap or milestone.
	specs, members map[string][]string
	groups         [][2]string
}

func (o *workOrder) after(group string, prior ...string) {
	for _, p := range prior {
		o.groups = append(o.groups, [2]string{group, p})
	}
}

func (s closeoutMembers) resolveOrder(work []string, o workOrder) workGraph {
	g := workGraph{work: work, needs: map[string][]string{}}
	open := map[string]bool{}
	for _, slug := range work {
		open[slug] = true
	}
	resolve := func(ref string) []string {
		raw, group := o.members[ref]
		if !group {
			raw = []string{ref}
		}
		var out []string
		for _, r := range raw {
			if slug, _ := s.canonicalMember(r); open[slug] {
				out = append(out, slug)
			}
		}
		return out
	}
	add := func(slug string, prior []string) {
		for _, p := range prior {
			if p != slug {
				g.needs[slug] = append(g.needs[slug], p)
			}
		}
	}
	for slug, deps := range o.specs {
		for _, d := range deps {
			add(slug, resolve(d))
		}
	}
	for _, pair := range o.groups {
		prior := resolve(pair[1])
		for _, slug := range resolve(pair[0]) {
			add(slug, prior)
		}
	}
	for slug, needs := range g.needs {
		g.needs[slug] = uniqueSorted(needs)
	}
	return g
}

type timeSpan struct{ from, to time.Time }

func (s timeSpan) hours() float64 { return s.to.Sub(s.from).Hours() }

// capacityHistory is what the last 52 weeks show about single activities.
type capacityHistory struct {
	samples                 forecast.Samples
	implementers, reviewers Concurrency
}

// readCapacityHistory times each activity by its own records. Rework runs from
// the end of a round to the start of the next, and both it and the
// implementation are elapsed time, idle hours included.
func readCapacityHistory(report PhaseReport, asOf time.Time) capacityHistory {
	since := asOf.Add(-52 * forecastWeek)
	inside := func(s timeSpan) bool { return !s.to.After(asOf) && s.to.After(since) && !s.to.Before(s.from) }
	var h capacityHistory
	// A spec may wait days for its correction, so only implementations show
	// how many were at work.
	var hands, reviews []timeSpan
	type between struct{ before, after string }
	reworked := map[between]bool{}
	for _, row := range report.Specs {
		var start, ready, accepted time.Time
		var rounds []PhasePoint
		for _, e := range row.Events {
			if e.At.After(asOf) {
				continue
			}
			switch e.Phase {
			case "start":
				start = e.At
			case "ready":
				ready = e.At
			case "accepted":
				accepted = e.At
			case "round":
				rounds = append(rounds, e)
			}
		}
		if done := (timeSpan{start, ready}); !start.IsZero() && !ready.IsZero() && inside(done) {
			h.samples.Implementation = append(h.samples.Implementation, done.hours())
			hands = append(hands, done)
		}
		until := 0
		for i, r := range rounds {
			if !accepted.IsZero() && !r.At.After(accepted) {
				until = i + 1
			}
			if i == 0 {
				continue
			}
			before, known := report.reviews[rounds[i-1].Run]
			after, timed := report.reviews[r.Run]
			// A group reviewed together is corrected once.
			pair := between{rounds[i-1].Run, r.Run}
			gap := timeSpan{before.to, after.from}
			if !known || !timed || reworked[pair] || !inside(gap) {
				continue
			}
			reworked[pair] = true
			h.samples.Rework = append(h.samples.Rework, gap.hours())
		}
		if until > 0 && accepted.After(since) {
			h.samples.Rounds = append(h.samples.Rounds, until)
		}
	}
	for _, run := range report.reviews {
		if inside(run) {
			h.samples.Review = append(h.samples.Review, run.hours())
			reviews = append(reviews, run)
		}
	}
	// The reviews come from a map, and a draw takes a position.
	sort.Float64s(h.samples.Review)
	h.implementers, h.reviewers = concurrency(hands), concurrency(reviews)
	return h
}

func concurrency(spans []timeSpan) Concurrency {
	type edge struct {
		at   time.Time
		step int
	}
	var edges []edge
	for _, s := range spans {
		if s.to.After(s.from) {
			edges = append(edges, edge{s.from, 1}, edge{s.to, -1})
		}
	}
	slices.SortFunc(edges, func(a, b edge) int {
		if c := a.at.Compare(b.at); c != 0 {
			return c
		}
		return a.step - b.step
	})
	busy := map[int]time.Duration{}
	var total time.Duration
	var c Concurrency
	level, peak := 0, 0
	for i, e := range edges {
		if i > 0 && level > 0 {
			d := e.at.Sub(edges[i-1].at)
			busy[level] += d
			total += d
		}
		level += e.step
		peak = max(peak, level)
	}
	var held time.Duration
	for n := peak; n > 0; n-- {
		held += busy[n]
		if c.Sustained == 0 && held*20 >= total {
			c.Sustained = n
		}
		if held*2 >= total {
			c.Usual = n
			break
		}
	}
	return c
}

func (s FlowReader) flowPolicy() (forecast.Policy, error) {
	settings, err := s.settings()
	if err != nil {
		return forecast.Policy{}, err
	}
	policy, err := settings.Resolve(cfg.SettingFlowPolicy)
	if err != nil {
		return forecast.Policy{}, err
	}
	out := forecast.Policy{Name: policy.Value}
	var days int
	for key, to := range map[string]*int{cfg.SettingFlowAge: &days, cfg.SettingFlowWIP: &out.WIP, cfg.SettingGatesBatchCeiling: &out.Ceiling} {
		value, err := settings.Resolve(key)
		if err != nil {
			return forecast.Policy{}, err
		}
		if *to, err = strconv.Atoi(value.Value); err != nil {
			return forecast.Policy{}, fmt.Errorf("%s: %w", key, err)
		}
	}
	out.MaxAge = float64(days) * 24
	return out, nil
}

func (s FlowReader) estimateCapacity(query CapacityQuery, graph workGraph, delivered deliveryHistory, report PhaseReport, asOf time.Time) (*CapacityEstimate, error) {
	policy, err := s.flowPolicy()
	if err != nil {
		return nil, err
	}
	h := readCapacityHistory(report, asOf)
	return capacityScenario(query, graph, delivered.implemented, h, report.Specs, policy, asOf)
}

func capacityScenario(query CapacityQuery, graph workGraph, implemented map[string]bool, h capacityHistory, rows []PhaseRow, policy forecast.Policy, asOf time.Time) (*CapacityEstimate, error) {
	c := forecast.Capacity{Implementers: query.Implementers, Reviewers: query.Reviewers}
	if c.Implementers == 0 {
		c.Implementers = max(h.implementers.Usual, 1)
	}
	if c.Reviewers == 0 {
		c.Reviewers = max(h.reviewers.Usual, 1)
	}
	kind := func(c forecast.Capacity) string {
		if c.Implementers > h.implementers.Sustained || c.Reviewers > h.reviewers.Sustained {
			return CapacityScenario
		}
		return CapacityForecast
	}
	e := &CapacityEstimate{Kind: kind(c), Policy: policy.Name, Implementers: c.Implementers, Reviewers: c.Reviewers,
		ObservedImplementers: h.implementers, ObservedReviewers: h.reviewers, ReduceBy: query.ReduceBy,
		Samples: CapacitySamples{len(h.samples.Implementation), len(h.samples.Review), len(h.samples.Rework), len(h.samples.Rounds)},
		Drivers: []forecast.Driver{}, Waits: map[string]float64{}}
	items := capacityItems(graph, implemented, rows, asOf)
	if e.Unavailable = missingCapacityHistory(items, h.samples); e.Unavailable != "" {
		return e, nil
	}
	plan, err := forecast.NewPlan(items, h.samples, policy)
	if err != nil {
		return nil, err
	}
	// Like the weekly forecast, a date past ten years is no date.
	date := func(hours float64) *time.Time {
		if hours > 520*forecastWeek.Hours() {
			return nil
		}
		at := asOf.Add(time.Duration(math.Round(hours*3600)) * time.Second)
		return &at
	}
	r := plan.Simulate(c)
	e.Implementation = CapacityDates{date(r.Implemented(50)), date(r.Implemented(85))}
	e.Acceptance = CapacityDates{date(r.Accepted(50)), date(r.Accepted(85))}
	e.Drivers, e.Waits = r.Drivers[:min(len(r.Drivers), 10)], r.Waits
	if query.ReduceBy > 0 {
		for _, percentile := range []int{50, 85} {
			found := plan.Reduce(c, percentile, float64(query.ReduceBy)/100)
			to := found.Capacity
			e.Reductions = append(e.Reductions, CapacityReduction{Percentile: percentile, Target: date(found.Goal), Reached: found.Reached, Kind: kind(to),
				Implementers: to.Implementers, Reviewers: to.Reviewers, Added: to.Implementers - c.Implementers + to.Reviewers - c.Reviewers, Acceptance: date(found.Accepted)})
		}
	}
	return e, nil
}

func capacityItems(graph workGraph, implemented map[string]bool, rows []PhaseRow, asOf time.Time) []forecast.Item {
	position := map[string]int{}
	items := make([]forecast.Item, len(graph.work))
	for i, slug := range graph.work {
		position[slug] = i
		items[i] = forecast.Item{Name: slug, Implemented: implemented[slug]}
	}
	for i, slug := range graph.work {
		for _, need := range graph.needs[slug] {
			items[i].Needs = append(items[i].Needs, position[need])
		}
	}
	for _, row := range rows {
		i, ok := position[row.Spec]
		if !ok || !items[i].Implemented {
			continue
		}
		for _, e := range row.Events {
			if e.At.After(asOf) {
				continue
			}
			switch e.Phase {
			case "round":
				items[i].Rounds++
				// A round after the acceptance asks for another.
				items[i].Accepted = false
			case "accepted":
				items[i].Accepted = true
			case "ready":
				items[i].ReadyAt = e.At.Sub(asOf).Hours()
			}
		}
	}
	return items
}

// missingCapacityHistory asks for two observations of each step, as the weekly
// forecast does.
func missingCapacityHistory(items []forecast.Item, s forecast.Samples) string {
	if len(items) == 0 {
		return ""
	}
	if len(s.Review) < 2 || len(s.Rounds) < 2 {
		return "fewer than two observed reviews"
	}
	rework := slices.Max(s.Rounds) > 1
	for _, it := range items {
		if !it.Implemented && len(s.Implementation) < 2 {
			return "fewer than two observed implementations"
		}
		rework = rework || it.Rounds > 0
	}
	if rework && len(s.Rework) < 2 {
		return "fewer than two observed corrections"
	}
	return ""
}
