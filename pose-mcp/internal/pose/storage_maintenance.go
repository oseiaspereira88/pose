package pose

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"
)

const maintenanceState = "maintenance-last.json"

// MaintenanceReport is advisory. It never confers removal authority.
type MaintenanceReport struct {
	Scope        string    `json:"scope"`
	Cursor       string    `json:"cursor,omitempty"`
	At           time.Time `json:"at"`
	ElapsedMS    int64     `json:"elapsed_ms"`
	Entries      int       `json:"entries"`
	LogicalBytes int64     `json:"logical_bytes_removed"`
	Partial      string    `json:"partial,omitempty"`
}

type MaintenanceRound struct {
	Mode              string
	cache             *os.Root
	release           func()
	report            MaintenanceReport
	started, deadline time.Time
	remaining         int64
	entries           int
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
		err = json.Unmarshal(raw, &report)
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
	if err != nil || mode == AutoCleanupOff {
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
	now := time.Now()
	r := &MaintenanceRound{Mode: mode, cache: cache, release: func() { release(); f.Close() }, started: now, deadline: now.Add(time.Duration(ms) * time.Millisecond), remaining: size, entries: int(count)}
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

func (r *MaintenanceRound) Admit() bool {
	if r == nil {
		return true
	}
	if time.Now().After(r.deadline) {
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
	if time.Now().After(r.deadline) {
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
	if err != nil || PublishIn(r.cache, maintenanceState, raw, 0600) != nil {
		result.Note += " maintenance diagnostic unavailable"
	}
}
