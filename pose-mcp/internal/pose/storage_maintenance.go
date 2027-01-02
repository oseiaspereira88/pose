package pose

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"time"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

const maintenanceState = "maintenance-last.json"

// MaintenanceReport is advisory. It never confers removal authority.
type MaintenanceReport struct {
	ExpiredClaims int       `json:"expired_claims,omitempty"`
	Scope         string    `json:"scope"`
	Cursor        string    `json:"cursor,omitempty"`
	At            time.Time `json:"at"`
	ElapsedMS     int64     `json:"elapsed_ms"`
	Entries       int       `json:"entries"`
	FreeDelta     *int64    `json:"observed_free_bytes_delta,omitempty"`
	LogicalBytes  int64     `json:"logical_bytes_removed"`
	// Allocated is the disk space the removed files held alone. Absent where
	// the platform does not say, never an estimate.
	Allocated *int64 `json:"allocated_bytes_released,omitempty"`
	Partial   string `json:"partial,omitempty"`
}

type MaintenanceRound struct {
	Mode              string
	cache             *os.Root
	release           func()
	report            MaintenanceReport
	started, deadline time.Time
	remaining         int64
	entries           int
	inspected         int
	listingLimit      int
	treeLimit         int
	spaceUnknown      bool
	allocated         int64
	allocationUnknown bool
	releaseUnknown    bool
}

func maintenanceLimit(name string, fallback, ceiling int64) (int64, error) {
	raw, ok := os.LookupEnv("POSE_MAINTENANCE_" + name)
	if !ok {
		return fallback, nil
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 1 || n > ceiling {
		return 0, fmt.Errorf("invalid maintenance limit %s", name)
	}
	return n, nil
}

func maintenanceKey(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }

func readMaintenance(cache *os.Root) (MaintenanceReport, error) {
	var report MaintenanceReport
	raw, _, exists, err := ReadRegularIn(cache, maintenanceState, 4096)
	if err == nil && exists {
		if rejectDuplicateJSONKeys(raw, false, true) != nil || json.Unmarshal(raw, &report) != nil ||
			len(report.Scope) != 64 || !isLowerHex(report.Scope) ||
			report.Cursor != "" && (len(report.Cursor) != 64 || !isLowerHex(report.Cursor)) ||
			report.At.IsZero() || report.ExpiredClaims < 0 || report.Entries < 0 || report.ElapsedMS < 0 || report.LogicalBytes < 0 || report.Allocated != nil && *report.Allocated < 0 {
			return MaintenanceReport{}, fmt.Errorf("invalid maintenance state")
		}
		switch report.Partial {
		case "", "time", "entries", "bytes", "inspection":
		default:
			return MaintenanceReport{}, fmt.Errorf("invalid maintenance outcome")
		}
	}
	return report, err
}

func LastMaintenance(root string) MaintenanceReport {
	cache, err := OpenInstanceDir(root, InstanceRel(root, "cache"), false)
	if err != nil {
		return MaintenanceReport{}
	}
	defer cache.Close()
	r, err := readMaintenance(cache)
	if err != nil || r.Scope != maintenanceKey(root+"\x00"+os.TempDir()) {
		return MaintenanceReport{}
	}
	return r
}

// BeginMaintenance is only for automatic rounds. Zero minimum spacing
// preserves existing per-batch collection unless a cadence is requested.
func BeginMaintenance(root string) (*MaintenanceRound, error) {
	mode, err := HousekeepingAutoCleanupMode(root)
	if err != nil || mode == settingapi.AutoCleanupOff {
		return nil, err
	}
	if _, err = HousekeepingRetentionHours(root); err != nil {
		return nil, err
	}
	ms, err := maintenanceLimit("MS", 2000, 60000)
	if err != nil {
		return nil, err
	}
	count, err := maintenanceLimit("ENTRIES", 128, 10000)
	if err != nil {
		return nil, err
	}
	listing, err := maintenanceLimit("LISTING_ENTRIES", 32768, 100000)
	if err != nil {
		return nil, err
	}
	// What a round may read inside the directories it judges. Apart from the
	// number it admits: one review runtime holds more files than that.
	trees, err := maintenanceLimit("TREE_ENTRIES", 32768, 1000000)
	if err != nil {
		return nil, err
	}
	size, err := maintenanceLimit("BYTES", 1<<30, 1<<40)
	if err != nil {
		return nil, err
	}
	gap, err := maintenanceLimit("INTERVAL_SECONDS", 0, 86400)
	if err != nil {
		return nil, err
	}
	_, cache, err := OpenInstanceCache(root)
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			cache.Close()
		}
	}()
	const lock = "maintenance.lock"
	f, _, exists, err := OpenRegularIn(cache, lock, 0)
	if err != nil {
		return nil, err
	}
	if !exists {
		f, err = cache.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		if err != nil {
			return nil, err
		}
	}
	release, err := lockSpecTransferFile(f)
	if err != nil {
		f.Close()
		return nil, err
	}
	defer func() {
		if !ok {
			release()
			f.Close()
		}
	}()
	prev, err := readMaintenance(cache)
	if err != nil {
		return nil, err
	}
	now := engineEffects().Now()
	r := &MaintenanceRound{Mode: mode, cache: cache, release: func() { release(); f.Close() }, started: now, deadline: now.Add(time.Duration(ms) * time.Millisecond), remaining: size, entries: int(count), listingLimit: int(listing), treeLimit: int(trees)}
	r.report = MaintenanceReport{At: now.UTC(), Scope: maintenanceKey(root + "\x00" + os.TempDir())}
	if prev.Scope == r.report.Scope {
		if gap > 0 && now.Sub(prev.At) < time.Duration(gap)*time.Second {
			return nil, nil
		}
		r.report.Cursor = prev.Cursor
	}
	ok = true
	return r, nil
}

// Keep the lexical cursor order of os.ReadDir without materializing an
// unbounded TMPDIR. Unrelated names count towards this separate ceiling.
// A truncated directory cannot establish the next item in lexical order.
func (r *MaintenanceRound) listTop(dir string) ([]os.DirEntry, error) {
	if r == nil {
		return os.ReadDir(dir)
	}
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var candidates []os.DirEntry
	remaining := r.listingLimit
	for {
		if !engineEffects().Now().Before(r.deadline) {
			r.report.Partial = "time"
			return nil, nil
		}
		batch, err := f.ReadDir(min(64, remaining+1))
		if err != nil && err != io.EOF {
			return nil, err
		}
		if len(batch) > remaining {
			r.report.Partial = "entries"
			return nil, nil
		}
		remaining -= len(batch)
		for _, entry := range batch {
			if leftoverFamilyOf(entry.Name()) != "" {
				candidates = append(candidates, entry)
			}
		}
		if err == io.EOF {
			break
		}
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].Name() < candidates[j].Name() })
	if !engineEffects().Now().Before(r.deadline) {
		r.report.Partial = "time"
		return nil, nil
	}
	return candidates, nil
}

func (r *MaintenanceRound) Admit() bool {
	if r == nil {
		return true
	}
	if engineEffects().Now().After(r.deadline) {
		r.report.Partial = "time"
		return false
	}
	if r.report.Entries >= r.entries {
		r.report.Partial = "entries"
		return false
	}
	r.report.Entries++
	return true
}

func (r *MaintenanceRound) Reserve(bytes int64) bool {
	if r == nil {
		return true
	}
	if engineEffects().Now().After(r.deadline) {
		r.report.Partial = "time"
		return false
	}
	if bytes < 0 || bytes > r.remaining {
		r.report.Partial = "bytes"
		return false
	}
	r.remaining -= bytes
	return true
}

func (r *MaintenanceRound) Finish(result *AutoCleanup) {
	defer r.cache.Close()
	defer r.release()
	r.report.ElapsedMS = time.Since(r.started).Milliseconds()
	r.report.LogicalBytes = result.Freed
	if len(result.Failed)+len(result.Problems) > 0 || result.Note != "" {
		r.report.Partial = "inspection"
	}
	if r.report.Partial != "" {
		result.Note += " maintenance incomplete: " + r.report.Partial
	}
	raw, err := json.Marshal(r.report)
	if err != nil || publishResidueDiagnostic(r.cache, maintenanceState, raw, nil, 4096) != nil {
		result.Note += " maintenance diagnostic unavailable"
	}
}

// inspectTree shares one descendant budget across the round. Read small
// batches rather than materializing an entire directory before checking
// the limit. Only a complete observation can reach the removal checks.
func (r *MaintenanceRound) inspectTree(name string, expected os.FileInfo) (time.Time, int64, bool) {
	latest := expected.ModTime()
	r.allocated, r.allocationUnknown = 0, false
	var size int64
	var walk func(*os.Root, os.FileInfo, int) bool
	walk = func(dir *os.Root, expected os.FileInfo, depth int) bool {
		defer dir.Close()
		if depth > 64 {
			return false
		}
		f, err := dir.Open(".")
		if err != nil {
			return false
		}
		defer f.Close()
		opened, err := f.Stat()
		if err != nil || !os.SameFile(opened, expected) {
			return false
		}
		for {
			if engineEffects().Now().After(r.deadline) {
				r.report.Partial = "time"
				return false
			}
			children, err := f.ReadDir(min(64, r.treeLimit-r.inspected+1))
			if err != nil && err != io.EOF {
				return false
			}
			for _, child := range children {
				if engineEffects().Now().After(r.deadline) {
					r.report.Partial = "time"
					return false
				}
				if r.inspected >= r.treeLimit {
					r.report.Partial = "entries"
					return false
				}
				r.inspected++
				info, e := dir.Lstat(child.Name())
				if e != nil {
					return false
				}
				if info.ModTime().After(latest) {
					latest = info.ModTime()
				}
				if info.Mode().IsRegular() {
					if info.Size() < 0 || info.Size() > r.remaining-size {
						r.report.Partial = "bytes"
						return false
					}
					size += info.Size()
					blocks, known := releasedBlocks(info)
					r.allocated += blocks
					r.allocationUnknown = r.allocationUnknown || !known
				} else if info.IsDir() {
					sub, e := dir.OpenRoot(child.Name())
					if e != nil || !walk(sub, info, depth+1) {
						return false
					}
				}
			}
			if err == io.EOF {
				after, e := f.Stat()
				return e == nil && after.ModTime().Equal(expected.ModTime())
			}
		}
	}
	dir, err := os.OpenRoot(name)
	if err != nil || !walk(dir, expected, 0) {
		if r.report.Partial == "" {
			r.report.Partial = "inspection"
		}
		return time.Time{}, 0, false
	}
	return latest, size, true
}

// beforeMaintenanceScan is a test seam run where the scan reads.
var beforeMaintenanceScan func()

// maintenanceGrace lets a scan that saw the deadline itself hand over its
// cursor, so the next round goes on from there.
const maintenanceGrace = 250 * time.Millisecond

// scanWithin keeps a blocked read from holding the command: the scan runs
// apart, on its own copy of the round, and is left behind once the deadline
// passes. It only reads, so nothing it does later takes effect. A removal
// already started is never abandoned.
func (r *MaintenanceRound) scanWithin(scan func(*MaintenanceRound) (LeftoverScan, error)) (LeftoverScan, error) {
	if r == nil {
		return scan(nil)
	}
	left := r.deadline.Sub(engineEffects().Now())
	if left <= 0 {
		r.report.Partial = "time"
		return LeftoverScan{}, nil
	}
	type outcome struct {
		scan  LeftoverScan
		err   error
		round MaintenanceRound
	}
	done := make(chan outcome, 1)
	own := *r
	blocked := beforeMaintenanceScan
	go func() {
		if blocked != nil {
			blocked()
		}
		found, err := scan(&own)
		done <- outcome{found, err, own}
	}()
	timer := time.NewTimer(left + maintenanceGrace)
	defer timer.Stop()
	select {
	case o := <-done:
		*r = o.round
		return o.scan, o.err
	case <-timer.C:
		r.report.Partial = "time"
		return LeftoverScan{}, nil
	}
}

// recordReleased adds what one confirmed removal freed on disk. One unknown
// file leaves the whole round unknown.
func (r *MaintenanceRound) recordReleased(e Leftover) {
	if r == nil || r.releaseUnknown {
		return
	}
	if e.allocated == nil {
		r.releaseUnknown, r.report.Allocated = true, nil
		return
	}
	total := *e.allocated
	if r.report.Allocated != nil {
		total += *r.report.Allocated
	}
	r.report.Allocated = &total
}

// Free space is a volume-wide observation. Other writers, open handles
// and shared blocks prevent attributing it to individual logical files.
func (r *MaintenanceRound) recordSpace(before, after uint64, ok bool) {
	if r.spaceUnknown {
		return
	}
	const maxDelta = 1<<63 - 1
	if !ok || before > maxDelta || after > maxDelta {
		r.spaceUnknown = true
		r.report.FreeDelta = nil
		return
	}
	delta := int64(after) - int64(before)
	if prior := r.report.FreeDelta; prior != nil {
		sum := *prior + delta
		if delta > 0 && sum < *prior || delta < 0 && sum > *prior {
			r.spaceUnknown = true
			r.report.FreeDelta = nil
			return
		}
		delta = sum
	}
	r.report.FreeDelta = &delta
}

// Compact only the queue's own bounded local ledger, under its writer
// lease. Recovery slots, unknown files and live reservations stay intact.
func (r *MaintenanceRound) compactWorkLedger(root string) error {
	if r == nil || r.report.Partial != "" || r.report.Scope != maintenanceKey(root+"\x00"+os.TempDir()) {
		return nil
	}
	dir, name, err := openQueueDir(root, false)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer dir.Close()
	info, err := dir.Lstat(name)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > nextReservationLimit {
		return ErrInstanceFileChanged
	}
	if !r.Admit() || !r.Reserve(info.Size()) {
		return nil
	}
	return withGovernanceWriteGuard(ProjectRead{Root: root}, "maintenance.queue", GuardedFiles(func(root string, _ Files) error {
		return withQueueLock(root, func() error {
			f, current, exists, err := OpenRegularIn(dir, name, nextReservationLimit)
			if err != nil || !exists {
				return ErrInstanceFileChanged
			}
			defer f.Close()
			if !os.SameFile(info, current) || !ExclusiveResidueFile(f) || current.Mode().Perm()&0077 != 0 {
				return ErrInstanceFileChanged
			}
			ledger, expect, err := readWorkLedger(root, engineEffects().Now().UTC())
			if err != nil {
				return err
			}
			raw, err := json.Marshal(ledger)
			if err != nil {
				return err
			}
			if int64(len(raw)) >= current.Size() || !r.Reserve(0) {
				return nil
			}
			prior, _, ok, err := ReadRegularIn(dir, name, nextReservationLimit)
			if err != nil || !ok || ExpectBytes(prior, true) != expect {
				return ErrInstanceFileChanged
			}
			var original workLedger
			if json.Unmarshal(prior, &original) != nil || len(original.Members) <= len(ledger.Members) {
				return nil
			}
			if !r.Reserve(0) {
				return nil
			}
			if err := PublishInExpecting(dir, name, raw, 0600, expect); err != nil {
				return err
			}
			r.report.ExpiredClaims = len(original.Members) - len(ledger.Members)
			return nil
		})
	}))
}
