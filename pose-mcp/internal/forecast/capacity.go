// Package forecast simulates the remaining delivery graph with a number of
// slots for each role. It knows nothing of specs on disk, Git or settings: the
// caller gives the work, the observed durations and the review policy.
package forecast

import (
	"fmt"
	"math/rand/v2"
	"runtime"
	"slices"
	"sort"
	"sync"
)

// Trials is how many reproducible draws one simulation makes.
const Trials = 1000

// The review policies of the project, as its flow.policy setting names them.
const (
	Sequential = "sequential"
	Batched    = "batched"
	Continuous = "continuous"
)

// The activities of a spec, and what an activity waited for before it began.
const (
	Implementation = "implementation"
	Review         = "review"
	Rework         = "rework"

	WaitImplementer = "implementer"
	WaitReviewer    = "reviewer"
	WaitDependency  = "dependency"
	WaitPolicy      = "policy"
	// WaitPrevious is the spec's own previous step: nothing held it back.
	WaitPrevious = "previous_step"
)

var (
	activityNames = [...]string{Implementation, Review, Rework}
	waitNames     = [...]string{WaitPrevious, WaitDependency, WaitImplementer, WaitReviewer, WaitPolicy}
)

// Item is one spec still open. Times are hours from now.
type Item struct {
	Name        string
	Implemented bool
	// Accepted leaves it no work, whatever its close still needs.
	Accepted bool
	// ReadyAt is when it was implemented, zero or negative.
	ReadyAt float64
	// Rounds are the review rounds it already had.
	Rounds int
	// Needs are the positions of the specs it depends on.
	Needs []int
}

// Samples are the observed durations, in hours, and rounds per accepted spec.
type Samples struct {
	Implementation, Review, Rework []float64
	Rounds                         []int
}

// Policy says when a review may begin and when a start should wait.
type Policy struct {
	Name string
	// MaxAge, in hours, and Ceiling release a batch.
	MaxAge  float64
	Ceiling int
	// WIP is how many implemented specs may wait before a start does.
	WIP int
}

type Capacity struct{ Implementers, Reviewers int }

// Plan is a validated graph ready to be simulated at any capacity. Every
// capacity sees the same draws, so two results differ only by the capacity.
type Plan struct {
	items    []Item
	samples  Samples
	policy   Policy
	needed   [][]int
	priority []int
}

// NewPlan refuses a graph that cannot finish and evidence that cannot be drawn.
func NewPlan(items []Item, samples Samples, policy Policy) (*Plan, error) {
	samples.Rounds = slices.Sorted(slices.Values(samples.Rounds))
	if err := drawable(items, samples); err != nil {
		return nil, err
	}
	p := &Plan{items: items, samples: samples, policy: policy, needed: make([][]int, len(items)), priority: make([]int, len(items))}
	left := make([]int, len(items))
	for i, it := range items {
		for _, n := range it.Needs {
			if n < 0 || n >= len(items) {
				return nil, fmt.Errorf("unknown dependency of %s", it.Name)
			}
			p.needed[n] = append(p.needed[n], i)
			left[i]++
		}
	}
	var order []int
	for i := range items {
		if left[i] == 0 {
			order = append(order, i)
		}
	}
	for at := 0; at < len(order); at++ {
		for _, next := range p.needed[order[at]] {
			if left[next]--; left[next] == 0 {
				order = append(order, next)
			}
		}
	}
	if len(order) != len(items) {
		for i := range items {
			if left[i] > 0 {
				return nil, fmt.Errorf("dependency cycle through %s", items[i].Name)
			}
		}
	}
	// The longest chain of work behind an item decides which goes first.
	for _, i := range slices.Backward(order) {
		for _, next := range p.needed[i] {
			p.priority[i] = max(p.priority[i], p.priority[next]+1)
		}
	}
	return p, nil
}

// drawable says whether every step a trial can need has an observation.
func drawable(items []Item, samples Samples) error {
	if len(items) == 0 {
		return nil
	}
	if len(samples.Review) == 0 || len(samples.Rounds) == 0 {
		return fmt.Errorf("no observed review")
	}
	rework := slices.Max(samples.Rounds) > 1
	for _, it := range items {
		if !it.Accepted && !it.Implemented && len(samples.Implementation) == 0 {
			return fmt.Errorf("no observed implementation")
		}
		rework = rework || it.Rounds > 0
	}
	if rework && len(samples.Rework) == 0 {
		return fmt.Errorf("no observed rework")
	}
	return nil
}

// Size is the number of specs, above which one more slot changes nothing.
func (p *Plan) Size() int { return len(p.items) }

// Result is the distribution of both milestones, in hours from now.
type Result struct {
	implemented, accepted []float64
	Drivers               []Driver
	Waits                 map[string]float64
}

// Driver is an activity and the share of trials in which it was on the chain
// that set the last acceptance.
type Driver struct {
	Name     string  `json:"spec"`
	Activity string  `json:"activity"`
	Share    float64 `json:"share"`
}

func at(sorted []float64, percentile int) float64 {
	return sorted[len(sorted)*percentile/100-1]
}

func (r Result) Implemented(percentile int) float64 { return at(r.implemented, percentile) }
func (r Result) Accepted(percentile int) float64    { return at(r.accepted, percentile) }

// Simulate runs every trial at one capacity.
func (p *Plan) Simulate(c Capacity) Result {
	r := Result{implemented: make([]float64, Trials), accepted: make([]float64, Trials)}
	workers := min(max(runtime.GOMAXPROCS(0), 1), 8)
	onChain := make([][]int, workers)
	waits := make([][len(waitNames)]int, workers)
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() {
			t := newTrial(p, c)
			for n := w; n < Trials; n += workers {
				r.implemented[n], r.accepted[n] = t.run(uint64(n))
				t.follow()
			}
			onChain[w], waits[w] = t.onChain, t.waits
		})
	}
	wg.Wait()
	sort.Float64s(r.implemented)
	sort.Float64s(r.accepted)
	links := 0
	var total [len(waitNames)]int
	for _, w := range waits {
		for i, n := range w {
			total[i] += n
			links += n
		}
	}
	r.Waits = map[string]float64{}
	for i, n := range total {
		if n > 0 {
			r.Waits[waitNames[i]] = float64(n) / float64(links)
		}
	}
	r.Drivers = []Driver{}
	for key := range len(p.items) * len(activityNames) {
		n := 0
		for _, part := range onChain {
			n += part[key]
		}
		if n > 0 {
			r.Drivers = append(r.Drivers, Driver{p.items[key/len(activityNames)].Name, activityNames[key%len(activityNames)], float64(n) / Trials})
		}
	}
	sort.SliceStable(r.Drivers, func(i, j int) bool { return r.Drivers[i].Share > r.Drivers[j].Share })
	return r
}

// Positions in activityNames and waitNames.
const (
	implementing = iota
	reviewing
	reworking
)
const (
	byPrevious = iota
	byDependency
	byImplementer
	byReviewer
	byPolicy
)

// activity is one executed step. prev is the one whose end let it begin.
type activity struct{ item, kind, prev, wait int }

// pending is a step that can begin, and what made it possible.
type pending struct {
	item, kind  int
	since       float64
	prev, cause int
}

type running struct {
	end      float64
	activity int
}

// trial holds the buffers of one worker; run resets them.
type trial struct {
	p        *Plan
	c        Capacity
	rng      *rand.PCG
	draw     *rand.Rand
	duration []float64
	rounds   []int
	reviews  [][]float64
	reworks  [][]float64
	round    []int
	waiting  []int
	last     []int
	steps    []activity
	active   []running
	// starts and fixes wait for an implementer, queue for a reviewer and held
	// for the batch.
	starts, fixes, queue, held []pending
	unimplemented, inReview    int
	freeImplementers           int
	freeReviewers              int
	final                      int
	onChain                    []int
	seen                       []int
	mark                       int
	waits                      [len(waitNames)]int
}

func newTrial(p *Plan, c Capacity) *trial {
	n := len(p.items)
	rng := rand.NewPCG(0, 0)
	return &trial{p: p, c: c, rng: rng, draw: rand.New(rng), duration: make([]float64, n), rounds: make([]int, n),
		reviews: make([][]float64, n), reworks: make([][]float64, n), round: make([]int, n), waiting: make([]int, n), last: make([]int, n),
		onChain: make([]int, n*len(activityNames)), seen: make([]int, n*len(activityNames))}
}

func pick[T any](r *rand.Rand, from []T) T { return from[r.IntN(len(from))] }

// sample draws the whole trial before it runs, in an order no capacity changes.
func (t *trial) sample(n uint64) {
	t.rng.Seed(17, n)
	for i, it := range t.p.items {
		if !it.Implemented {
			t.duration[i] = pick(t.draw, t.p.samples.Implementation)
		}
		// A spec already in its third round had at least three: it draws from
		// those that went further, and needs one more when none did.
		t.rounds[i] = it.Rounds + 1
		rounds := t.p.samples.Rounds
		further := rounds[sort.SearchInts(rounds, it.Rounds+1):]
		if len(further) > 0 {
			t.rounds[i] = pick(t.draw, further)
		}
		t.reviews[i], t.reworks[i] = t.reviews[i][:0], t.reworks[i][:0]
		for k := it.Rounds; k < t.rounds[i]; k++ {
			if k > 0 {
				t.reworks[i] = append(t.reworks[i], pick(t.draw, t.p.samples.Rework))
			}
			t.reviews[i] = append(t.reviews[i], pick(t.draw, t.p.samples.Review))
		}
	}
}

func (t *trial) run(n uint64) (implemented, accepted float64) {
	t.sample(n)
	t.steps, t.active = t.steps[:0], t.active[:0]
	t.starts, t.fixes, t.queue, t.held = t.starts[:0], t.fixes[:0], t.queue[:0], t.held[:0]
	t.unimplemented, t.inReview, t.final = 0, 0, -1
	t.freeImplementers, t.freeReviewers = t.c.Implementers, t.c.Reviewers
	// What a dependency must reach, and so what the work done already settles.
	for i, it := range t.p.items {
		t.round[i], t.last[i], t.waiting[i] = 0, -1, 0
		for _, need := range it.Needs {
			prior := t.p.items[need]
			if !prior.Accepted && (t.p.policy.Name != Batched || !prior.Implemented) {
				t.waiting[i]++
			}
		}
		switch {
		case it.Accepted:
		case !it.Implemented:
			t.unimplemented++
			if t.waiting[i] == 0 {
				t.addStart(pending{item: i, prev: -1})
			}
		case it.Rounds > 0:
			t.inReview++
			t.fixes = append(t.fixes, pending{item: i, kind: reworking, prev: -1})
		default:
			t.inReview++
			t.offer(pending{item: i, kind: reviewing, since: it.ReadyAt, prev: -1})
		}
	}
	now := 0.0
	t.release(now)
	t.dispatch(now, -1, t.freeImplementers, t.freeReviewers)
	for len(t.active) > 0 || len(t.held) > 0 {
		if due, ok := t.batchDue(); ok && (len(t.active) == 0 || due < t.active[0].end) {
			now = max(now, due)
			t.release(now)
			t.dispatch(now, -1, t.freeImplementers, t.freeReviewers)
			continue
		}
		done := t.pop()
		now = done.end
		implementers, reviewers := t.freeImplementers, t.freeReviewers
		step := t.steps[done.activity]
		i := step.item
		t.last[i] = done.activity
		switch step.kind {
		case implementing:
			t.freeImplementers++
			t.unimplemented--
			t.inReview++
			implemented = now
			t.offer(pending{item: i, kind: reviewing, since: now, prev: done.activity})
			if t.p.policy.Name == Batched {
				t.settle(i, now, done.activity)
			}
			t.release(now)
		case reworking:
			t.freeImplementers++
			t.queue = append(t.queue, pending{item: i, kind: reviewing, since: now, prev: done.activity})
		case reviewing:
			t.freeReviewers++
			t.round[i]++
			if t.round[i] < len(t.reviews[i]) {
				t.fixes = append(t.fixes, pending{item: i, kind: reworking, since: now, prev: done.activity})
				break
			}
			t.inReview--
			accepted, t.final = now, done.activity
			if t.p.policy.Name != Batched {
				t.settle(i, now, done.activity)
			}
		}
		t.dispatch(now, done.activity, implementers, reviewers)
	}
	return implemented, accepted
}

// settle counts a dependency of every spec that needs item.
func (t *trial) settle(item int, now float64, by int) {
	for _, next := range t.p.needed[item] {
		if t.waiting[next]--; t.waiting[next] == 0 && !t.p.items[next].Implemented {
			t.addStart(pending{item: next, since: now, prev: by, cause: byDependency})
		}
	}
}

// addStart keeps the longest chain of dependents first.
func (t *trial) addStart(s pending) {
	before := func(a, b int) bool {
		if t.p.priority[a] != t.p.priority[b] {
			return t.p.priority[a] > t.p.priority[b]
		}
		return a < b
	}
	at := sort.Search(len(t.starts), func(k int) bool { return before(s.item, t.starts[k].item) })
	t.starts = slices.Insert(t.starts, at, s)
}

// offer puts a first review in the queue, or in the batch that will hold it.
func (t *trial) offer(s pending) {
	if t.p.policy.Name == Batched {
		t.held = append(t.held, s)
		return
	}
	t.queue = append(t.queue, s)
}

func (t *trial) batchDue() (float64, bool) {
	if len(t.held) == 0 {
		return 0, false
	}
	oldest := t.held[0].since
	for _, s := range t.held[1:] {
		oldest = min(oldest, s.since)
	}
	return oldest + t.p.policy.MaxAge, true
}

// release sends the batch to review once it is due: by size, by age, or
// because nothing is left to join it.
func (t *trial) release(now float64) {
	due, ok := t.batchDue()
	if !ok || len(t.held) < t.p.policy.Ceiling && due > now && t.unimplemented > 0 {
		return
	}
	for _, s := range t.held {
		if s.since < now {
			s.cause = byPolicy
		}
		s.since = now
		t.queue = append(t.queue, s)
	}
	t.held = t.held[:0]
}

// startsHeld says the policy asks a new start to wait for the reviews.
func (t *trial) startsHeld() bool {
	switch t.p.policy.Name {
	case Sequential:
		return t.inReview > 0
	case Continuous:
		return t.inReview > t.p.policy.WIP
	}
	return false
}

// dispatch fills the free slots. Corrections go before new work. by is the
// activity that just ended, and the counts are the slots free before it did.
func (t *trial) dispatch(now float64, by, implementersBefore, reviewersBefore int) {
	for t.freeImplementers > 0 && len(t.fixes) > 0 {
		s := t.fixes[0]
		t.fixes = t.fixes[1:]
		t.freeImplementers--
		t.begin(s, now, by, byImplementer, t.reworks[s.item][t.fixed(s.item)])
	}
	for t.freeImplementers > 0 && len(t.starts) > 0 && !t.startsHeld() {
		s := t.starts[0]
		t.starts = t.starts[1:]
		t.freeImplementers--
		held := byImplementer
		if implementersBefore > 0 {
			held = byPolicy
		}
		t.begin(s, now, by, held, t.duration[s.item])
	}
	for t.freeReviewers > 0 && len(t.queue) > 0 {
		s := t.queue[0]
		t.queue = t.queue[1:]
		t.freeReviewers--
		t.begin(s, now, by, byReviewer, t.reviews[s.item][t.round[s.item]])
	}
}

// fixed is the position of the correction that precedes the current round. A
// spec not reviewed yet has none before its first.
func (t *trial) fixed(item int) int {
	if t.p.items[item].Rounds > 0 {
		return t.round[item]
	}
	return t.round[item] - 1
}

func (t *trial) begin(s pending, now float64, by, held int, duration float64) {
	step := activity{s.item, s.kind, s.prev, s.cause}
	// It could begin before now: what ended now is what it waited for.
	if s.since < now && by >= 0 {
		step.prev, step.wait = by, held
	}
	t.steps = append(t.steps, step)
	t.push(running{now + duration, len(t.steps) - 1})
}

func (t *trial) push(r running) {
	// Equal ends are taken in the order they began.
	at := sort.Search(len(t.active), func(k int) bool { return t.active[k].end > r.end })
	t.active = slices.Insert(t.active, at, r)
}

func (t *trial) pop() running {
	r := t.active[0]
	t.active = slices.Delete(t.active, 0, 1)
	return r
}

// follow walks back from the last acceptance and counts each activity once.
func (t *trial) follow() {
	t.mark++
	for k := t.final; k >= 0; k = t.steps[k].prev {
		s := t.steps[k]
		if s.prev >= 0 {
			t.waits[s.wait]++
		}
		key := s.item*len(activityNames) + s.kind
		if t.seen[key] != t.mark {
			t.seen[key] = t.mark
			t.onChain[key]++
		}
	}
}
