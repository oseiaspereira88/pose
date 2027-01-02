package forecast

import "sort"

// Reduction is the smallest added capacity that brings the acceptance at one
// percentile down to the goal, or the best any capacity reaches.
type Reduction struct {
	Percentile int
	Goal       float64
	Reached    bool
	Capacity   Capacity
	// Accepted is the percentile at Capacity, in hours from now.
	Accepted float64
}

// Reduce looks for the fewest slots added to from that cut the acceptance at
// percentile by the fraction given. Among equal additions the earliest date
// wins. Each role is searched by halves, which takes one more slot never to
// delay the percentile. An answer is always a capacity that was simulated.
func (p *Plan) Reduce(from Capacity, percentile int, fraction float64) Reduction {
	known := map[Capacity]float64{}
	accepted := func(c Capacity) float64 {
		v, ok := known[c]
		if !ok {
			v = p.Simulate(c).Accepted(percentile)
			known[c] = v
		}
		return v
	}
	most := Capacity{max(from.Implementers, p.Size()), max(from.Reviewers, p.Size())}
	r := Reduction{Percentile: percentile, Goal: accepted(from) * (1 - fraction), Capacity: most}
	meets := func(c Capacity) bool { return accepted(c) <= r.Goal }
	r.Accepted = accepted(most)
	if !meets(most) {
		return r
	}
	r.Reached = true
	added := func(c Capacity) int { return c.Implementers - from.Implementers + c.Reviewers - from.Reviewers }
	reviewers := most.Reviewers
	first := from.Implementers + sort.Search(most.Implementers-from.Implementers, func(k int) bool {
		return meets(Capacity{from.Implementers + k, most.Reviewers})
	})
	for i := first; i <= most.Implementers && i-from.Implementers <= added(r.Capacity); i++ {
		// More implementers never need more reviewers than fewer did.
		c := Capacity{i, from.Reviewers + sort.Search(reviewers-from.Reviewers, func(k int) bool {
			return meets(Capacity{i, from.Reviewers + k})
		})}
		if !meets(c) {
			continue
		}
		reviewers = c.Reviewers
		if better := added(c) - added(r.Capacity); better < 0 || better == 0 && accepted(c) < r.Accepted {
			r.Capacity, r.Accepted = c, accepted(c)
		}
	}
	return r
}
