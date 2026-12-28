package validate

import (
	"encoding/json"
	"io"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
	"syscall"
	"time"
)

const CacheKeep = 8
const orderMax = 64

// Cache keeps whole results under the worktrees' common lock. Open and
// OrderPath bind the cache and its retention order to the current project.
type Cache struct {
	Schema                  int
	Open                    func() (*os.Root, error)
	Common                  func() (string, error)
	Lock                    func(string) (func(), error)
	Publish                 func(*os.Root, string, []byte, os.FileMode) error
	OrderPath               func(string) (string, error)
	WriteOrder              func(string, []byte, os.FileMode) error
	ReadOrder               func(string, os.FileInfo, int64) ([]byte, error)
	BeforeList, BeforePrune func()
}

// cacheName is a kept run's file name: a full commit id and
// a mode. Nothing else in the cache directory is the cache's (batch round
// 30, N3 and N4).
var cacheName = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})-([a-z0-9][a-z0-9_-]*)\.json$`)

// CacheMaxBytes bounds a kept run read back.
const CacheMaxBytes = 64 << 20

// keptValidationOf is run as the cache keeps it: without any check's
// output. A check's output can print an inherited value only the
// configured ones are redacted from; the cache serves the carry, which
// needs the outcomes, never the output, and a cached run without it stays
// within the reader's bound (batch round 36, prepare N808 and N807).
func keptValidationOf(run RunResult) RunResult {
	checks := make([]CheckResult, len(run.Checks))
	for i, c := range run.Checks {
		c.Output = ""
		checks[i] = c
	}
	run.Checks = checks
	return run
}

// Keep stores run under its head and mode, keeping the
// newest few; a failure to keep it changes nothing about the run. The entry
// is published whole, never through a link, and only the cache's own
// regular entries are pruned (batch round 30, N2 and N4).
func (c Cache) Keep(run RunResult) {
	name := run.GitHead + "-" + run.Mode + ".json"
	if !cacheName.MatchString(name) {
		return
	}
	cache, err := c.Open()
	if err != nil {
		return
	}
	defer cache.Close()
	// Publication and retention are one step across the worktrees: a keep
	// that listed the oldest entry never removes one another keep just
	// published under that name (batch round 31, Prune3).
	common, err := c.Common()
	if err != nil {
		return
	}
	release, err := c.Lock(common + ".lock")
	if err != nil {
		return
	}
	defer release()
	payload, err := MarshalResult(keptValidationOf(run))
	// What the reader refuses is never kept, so it never takes a slot of
	// the newest runs (batch round 36, prepare N807).
	if err != nil || len(payload) > CacheMaxBytes || c.Publish(cache, name, payload, 0o600) != nil {
		return
	}
	// The publication order is kept under the lock beside the entries: a
	// run that started earlier but was kept later is newer, whatever time
	// it records or the clock stamps (batch round 36, prepare N801).
	// Each project's cache keeps its own order: a nested project sharing
	// the Git directory never reorders the root's entries (batch round 37,
	// prepare N901).
	orderPath, err := c.OrderPath(common)
	if err != nil {
		return
	}
	order := c.readCarryPublicationOrder(orderPath)
	order = append(slices.DeleteFunc(order, func(n string) bool { return n == name }), name)
	if len(order) > orderMax {
		order = order[len(order)-orderMax:]
	}
	_ = c.WriteOrder(orderPath, []byte(strings.Join(order, "\n")+"\n"), 0o600)
	position := map[string]int{}
	for i, n := range order {
		position[n] = i + 1
	}
	if c.BeforeList != nil {
		c.BeforeList()
	}
	dir, err := cache.Open(".")
	if err != nil {
		return
	}
	entries, err := dir.ReadDir(-1)
	dir.Close()
	if err != nil {
		return
	}
	type aged struct {
		name      string
		mod       time.Time
		generated string
	}
	files := []aged{}
	for _, e := range entries {
		if !cacheName.MatchString(e.Name()) {
			continue
		}
		if info, err := cache.Lstat(e.Name()); err == nil && info.Mode().IsRegular() {
			files = append(files, aged{name: e.Name(), mod: info.ModTime()})
		}
	}
	if c.BeforePrune != nil {
		c.BeforePrune()
	}
	if len(files) <= CacheKeep {
		return
	}
	// The newest eight are kept: the entry just published always, then by
	// time; entries a coarse clock stamps alike are ordered by the time
	// their run records, never by listing order (batch round 35, prepare
	// N706).
	for i := range files {
		if head, mode, ok := strings.Cut(strings.TrimSuffix(files[i].name, ".json"), "-"); ok {
			if kept, ok := ReadKept(cache, head, mode, c.Schema); ok {
				files[i].generated = kept.GeneratedAt
			}
		}
	}
	sort.SliceStable(files, func(i, j int) bool {
		if (files[i].name == name) != (files[j].name == name) {
			return files[i].name == name
		}
		if position[files[i].name] != position[files[j].name] {
			return position[files[i].name] > position[files[j].name]
		}
		if !files[i].mod.Equal(files[j].mod) {
			return files[i].mod.After(files[j].mod)
		}
		return files[i].generated > files[j].generated
	})
	for _, f := range files[CacheKeep:] {
		_ = cache.Remove(f.name)
	}
}

// readCarryPublicationOrder reads the cache's publication order, bounded,
// keeping only entry names; an unreadable order is none.
func (c Cache) readCarryPublicationOrder(path string) []string {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	raw, err := c.ReadOrder(path, info, 64<<10)
	if err != nil {
		return nil
	}
	order := []string{}
	for _, line := range strings.Split(string(raw), "\n") {
		if cacheName.MatchString(line) && !slices.Contains(order, line) {
			order = append(order, line)
		}
	}
	return order
}

// ReadKept reads a kept run, bounded, from a regular entry, and
// only when it records the head and mode its name gives (batch round 30,
// N3 and N4).
func ReadKept(cache *os.Root, head, mode string, schema int) (RunResult, bool) {
	var run RunResult
	name := head + "-" + mode + ".json"
	info, err := cache.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > CacheMaxBytes {
		return run, false
	}
	f, err := cache.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return run, false
	}
	defer f.Close()
	if opened, err := f.Stat(); err != nil || !os.SameFile(opened, info) {
		return run, false
	}
	raw, err := io.ReadAll(io.LimitReader(f, CacheMaxBytes+1))
	if err != nil || len(raw) > CacheMaxBytes || json.Unmarshal(raw, &run) != nil {
		return run, false
	}
	// A cache file kept by an earlier engine may still hold check output:
	// it is stripped on read, before anything publishes the run (batch
	// round 37, prepare N902).
	run = keptValidationOf(run)
	return run, run.GitHead == head && run.Mode == mode && keptRunWhole(run, schema)
}

// keptRunWhole reports whether a kept run is one the carry can use: of the
// current schema, unfiltered, not cancelled and over a clean working copy. A
// closer file that is not is skipped for the next candidate, rather than
// published as the seed the carry would then refuse (batch round 32,
// Base4).
func keptRunWhole(run RunResult, schema int) bool {
	if run.SchemaVersion != schema || run.ModuleFilter != "" || run.StackFilter != "" || run.Cancelled || !run.MaterialClean {
		return false
	}
	// The fields its producer always writes are there too: a nearer object
	// without its matrix, engine, time or checks is skipped for a run the
	// carry can compare, not published as a seed it then refuses (batch
	// round 33, Whole5).
	if run.MatrixSHA256 == "" || run.EngineVersion == "" || len(run.Checks) == 0 {
		return false
	}
	if _, err := time.Parse(time.RFC3339Nano, run.GeneratedAt); err != nil {
		return false
	}
	// Every check is named once: a duplicate or empty id, which the carry
	// refuses, makes the run no seed, and the search goes on to a farther
	// one (batch round 34, prepare N601).
	seen := map[string]bool{}
	for _, check := range run.Checks {
		if check.LimitState == "cancelled" || strings.TrimSpace(check.ID) == "" || seen[check.ID] {
			return false
		}
		seen[check.ID] = true
	}
	return true
}

// ParentDistance walks the parent graph breadth first, counting merge edges.
func ParentDistance(start, head string, out []byte) (int, bool) {
	if start == head {
		return 0, true
	}
	parents := map[string][]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 0 {
			parents[fields[0]] = fields[1:]
		}
	}
	dist := map[string]int{start: 0}
	queue := []string{start}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		for _, p := range parents[c] {
			if p == head {
				return dist[c] + 1, true
			}
			if _, seen := dist[p]; !seen {
				if _, inRange := parents[p]; inRange {
					dist[p] = dist[c] + 1
					queue = append(queue, p)
				}
			}
		}
	}
	return 0, false
}

// Seed promotes the nearest whole, readable result. A publication error
// must not trigger another publication from a more distant ancestor.
func Seed(cache *os.Root, mode string, schema int, ancestor func(string) bool, measure func(string) (int, bool), publish func(RunResult) error) string {
	dir, err := cache.Open(".")
	if err != nil {
		return ""
	}
	entries, err := dir.ReadDir(-1)
	dir.Close()
	if err != nil {
		return ""
	}
	// Every applicable run is a candidate, nearest first: a closer name
	// that is malformed, of another run or not a file gives way to the next
	// valid one (batch round 31, Base3).
	type candidate struct {
		head     string
		distance int
	}
	var candidates []candidate
	for _, e := range entries {
		m := cacheName.FindStringSubmatch(e.Name())
		if m == nil || m[2] != mode {
			continue
		}
		head := m[1]
		if !ancestor(head) {
			continue
		}
		distance, ok := measure(head)
		if !ok {
			continue
		}
		candidates = append(candidates, candidate{head, distance})
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].distance < candidates[j].distance })
	for _, c := range candidates {
		run, ok := ReadKept(cache, c.head, mode, schema)
		if !ok {
			continue
		}
		if publish(run) != nil {
			return ""
		}
		return c.head
	}
	return ""
}
