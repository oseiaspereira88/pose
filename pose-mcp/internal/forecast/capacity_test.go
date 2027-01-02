package forecast

import (
	"reflect"
	"strings"
	"testing"
)

// fixed makes every implementation take 10 hours, every review 1 and every
// correction 2, so a date can be worked out by hand.
func fixed(rounds int) Samples {
	return Samples{Implementation: []float64{10}, Review: []float64{1}, Rework: []float64{2}, Rounds: []int{rounds}}
}

func plan(t *testing.T, items []Item, s Samples, p Policy) *Plan {
	t.Helper()
	out, err := NewPlan(items, s, p)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSimulateByHand(t *testing.T) {
	t.Parallel()
	two := []Item{{Name: "a"}, {Name: "b"}}
	chain := []Item{{Name: "a"}, {Name: "b", Needs: []int{0}}}
	batch := Policy{Name: Batched, MaxAge: 5, Ceiling: 9}
	wide := Policy{Name: Continuous, WIP: 9}
	for _, c := range []struct {
		name                  string
		items                 []Item
		rounds                int
		policy                Policy
		capacity              Capacity
		implemented, accepted float64
	}{
		{"nothing left", nil, 1, wide, Capacity{1, 1}, 0, 0},
		{"one spec, one round", two[:1], 1, wide, Capacity{1, 1}, 10, 11},
		// 10 to implement, then review 1, correct 2, review 1.
		{"a second round", two[:1], 2, wide, Capacity{1, 1}, 10, 14},
		{"one implementer", two, 1, wide, Capacity{1, 2}, 20, 21},
		{"two implementers share a reviewer", two, 1, wide, Capacity{2, 1}, 10, 12},
		{"two of each", two, 1, wide, Capacity{2, 2}, 10, 11},
		// The dependent waits for the acceptance at 11.
		{"a dependency is accepted first", chain, 1, wide, Capacity{2, 2}, 21, 22},
		// Deferred gates ask only for the implementation. a is reviewed once the
		// batch is 5 hours old, b when nothing is left to wait for.
		{"a batched dependency is implemented first", chain, 1, batch, Capacity{2, 2}, 20, 21},
		// A review in course holds the next start, whoever is free.
		{"sequential", two, 1, Policy{Name: Sequential}, Capacity{1, 1}, 21, 22},
		// Nobody may start while more than one spec waits for its review.
		{"over the review limit", []Item{{Name: "a", Implemented: true}, {Name: "b", Implemented: true}, {Name: "c"}}, 1, Policy{Name: Continuous, WIP: 1}, Capacity{1, 1}, 11, 12},
		{"in review already", []Item{{Name: "a", Implemented: true}}, 1, wide, Capacity{1, 1}, 0, 1},
		// An accepted spec has no work left and holds nobody.
		{"accepted already", []Item{{Name: "a", Implemented: true, Accepted: true, Rounds: 1}, {Name: "b", Needs: []int{0}}}, 1, Policy{Name: Sequential}, Capacity{1, 1}, 10, 11},
		// One round was had: correct 2, then the second review.
		{"corrected already", []Item{{Name: "a", Implemented: true, Rounds: 1}}, 2, wide, Capacity{1, 1}, 0, 3},
		// No spec went past the rounds it had, so one more is expected.
		{"past every observed round", []Item{{Name: "a", Implemented: true, Rounds: 4}}, 2, wide, Capacity{1, 1}, 0, 3},
	} {
		r := plan(t, c.items, fixed(c.rounds), c.policy).Simulate(c.capacity)
		for _, percentile := range []int{50, 85} {
			if r.Implemented(percentile) != c.implemented || r.Accepted(percentile) != c.accepted {
				t.Errorf("%s: P%d implemented %v and accepted %v, want %v and %v", c.name, percentile, r.Implemented(percentile), r.Accepted(percentile), c.implemented, c.accepted)
			}
		}
	}
}

func TestBatchReleasedByAgeAndCeiling(t *testing.T) {
	t.Parallel()
	// a was implemented 3 hours ago and b takes 10 more: a leaves at age 5.
	items := []Item{{Name: "a", Implemented: true, ReadyAt: -3}, {Name: "b"}}
	long := Samples{Implementation: []float64{10}, Review: []float64{20}, Rework: []float64{1}, Rounds: []int{1}}
	for _, c := range []struct {
		policy Policy
		want   float64
	}{
		{Policy{Name: Batched, MaxAge: 5, Ceiling: 9}, 42},   // 2 + 20 + 20
		{Policy{Name: Batched, MaxAge: 500, Ceiling: 1}, 40}, // full at once
		{Policy{Name: Batched, MaxAge: 500, Ceiling: 9}, 50}, // b completes it
	} {
		if got := plan(t, items, long, c.policy).Simulate(Capacity{1, 1}).Accepted(50); got != c.want {
			t.Errorf("%+v: %v, want %v", c.policy, got, c.want)
		}
	}
}

func varied() ([]Item, Samples) {
	items := []Item{{Name: "a"}, {Name: "b", Needs: []int{0}}, {Name: "c"}, {Name: "d", Implemented: true, Rounds: 1}, {Name: "e", Needs: []int{2}}}
	return items, Samples{Implementation: []float64{2, 8, 30}, Review: []float64{1, 4, 12}, Rework: []float64{1, 5}, Rounds: []int{3, 1, 2}}
}

func TestSimulationIsReproducible(t *testing.T) {
	t.Parallel()
	items, samples := varied()
	p := plan(t, items, samples, Policy{Name: Continuous, WIP: 3})
	first := p.Simulate(Capacity{2, 1})
	if !reflect.DeepEqual(first, p.Simulate(Capacity{2, 1})) {
		t.Fatal("two runs of one capacity differ")
	}
	if first.Accepted(85) <= first.Accepted(50) || !reflect.DeepEqual(samples.Rounds, []int{3, 1, 2}) {
		t.Fatal(first.Accepted(50), first.Accepted(85), samples.Rounds)
	}
}

func TestReduceMatchesEnumeration(t *testing.T) {
	t.Parallel()
	items, samples := varied()
	reached, missed := 0, 0
	for _, policy := range []Policy{{Name: Continuous, WIP: 3}, {Name: Sequential}, {Name: Batched, MaxAge: 24, Ceiling: 2}} {
		p := plan(t, items, samples, policy)
		for _, percentile := range []int{50, 85} {
			for _, fraction := range []float64{.05, .2, .35, .9} {
				from := Capacity{1, 1}
				got := p.Reduce(from, percentile, fraction)
				goal := p.Simulate(from).Accepted(percentile) * (1 - fraction)
				best := -1
				var at float64
				for i := 1; i <= len(items); i++ {
					for v := 1; v <= len(items); v++ {
						accepted := p.Simulate(Capacity{i, v}).Accepted(percentile)
						if added := i + v - 2; accepted <= goal && (best < 0 || added < best || added == best && accepted < at) {
							best, at = added, accepted
						}
					}
				}
				if got.Goal != goal || got.Reached != (best >= 0) {
					t.Fatal(policy, percentile, fraction, got, best)
				}
				if !got.Reached {
					missed++
					if got.Accepted <= goal {
						t.Fatal("a target within reach was refused", got)
					}
					continue
				}
				reached++
				if got.Capacity.Implementers+got.Capacity.Reviewers-2 != best || got.Accepted != at {
					t.Errorf("%s P%d -%v: %+v, want %d more slots and %v", policy.Name, percentile, fraction, got, best, at)
				}
			}
		}
	}
	if reached == 0 || missed == 0 {
		t.Fatal("the cases cover one answer only", reached, missed)
	}
}

func TestDriversNameTheChain(t *testing.T) {
	t.Parallel()
	// The long chain a, b decides. c ends early and never does.
	items := []Item{{Name: "a"}, {Name: "b", Needs: []int{0}}, {Name: "c"}}
	r := plan(t, items, fixed(1), Policy{Name: Continuous, WIP: 9}).Simulate(Capacity{3, 3})
	want := []Driver{{"a", Implementation, 1}, {"a", Review, 1}, {"b", Implementation, 1}, {"b", Review, 1}}
	if !reflect.DeepEqual(r.Drivers, want) {
		t.Fatal(r.Drivers)
	}
	if r.Waits[WaitDependency] != 1./3 || r.Waits[WaitPrevious] != 2./3 || len(r.Waits) != 2 {
		t.Fatal(r.Waits)
	}
	for _, c := range []struct {
		policy   Policy
		capacity Capacity
		wait     string
	}{
		{Policy{Name: Continuous, WIP: 9}, Capacity{1, 3}, WaitImplementer},
		{Policy{Name: Continuous, WIP: 9}, Capacity{3, 1}, WaitReviewer},
		{Policy{Name: Sequential}, Capacity{1, 1}, WaitPolicy},
	} {
		free := []Item{{Name: "a"}, {Name: "b"}}
		if w := plan(t, free, fixed(1), c.policy).Simulate(c.capacity).Waits; w[c.wait] == 0 {
			t.Errorf("%+v: %v does not name %s", c, w, c.wait)
		}
	}
}

func TestPlanRefusals(t *testing.T) {
	t.Parallel()
	open := []Item{{Name: "a"}}
	for want, c := range map[string]struct {
		items   []Item
		samples Samples
	}{
		"cycle":                      {[]Item{{Name: "a", Needs: []int{1}}, {Name: "b", Needs: []int{0}}}, fixed(1)},
		"unknown dependency":         {[]Item{{Name: "a", Needs: []int{4}}}, fixed(1)},
		"no observed review":         {open, Samples{Implementation: []float64{1}}},
		"no observed implementation": {open, Samples{Review: []float64{1}, Rounds: []int{1}}},
		"no observed rework":         {open, Samples{Implementation: []float64{1}, Review: []float64{1}, Rounds: []int{1, 2}}},
	} {
		if _, err := NewPlan(c.items, c.samples, Policy{Name: Continuous}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
}
