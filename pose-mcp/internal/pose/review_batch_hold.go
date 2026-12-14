package pose

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// BatchChildrenDirEnv names the directory where the review batch running
// this dispatch records its live children. A dispatch records there the
// review process it started, the shim with the adapter under it, for as
// long as that process runs: the dispatch can be lost while the shim still
// reaps the adapter, and the batch must not take the work for ended while
// it does (batch round 32, runs N1).
const BatchChildrenDirEnv = "POSE_BATCH_CHILDREN_DIR"

// holdBatchReviewProcess records cmd's process in the batch children
// directory, when a batch runs this dispatch, and returns the release that
// removes the record once the process was waited for. The record has the
// form the batch reads: the PID and the start time of that life. A record
// that cannot be written is an error: the run must not proceed unseen by
// the batch (batch round 33, runs N1).
//
// shim tells whether cmd is the review run shim: only then does the hold
// wait for its confirmation; a direct adapter's record goes when it ended
// (batch round 37, runs Darwin12).
func holdBatchReviewProcess(cmd *exec.Cmd, shim bool) (func(), error) {
	dir := os.Getenv(BatchChildrenDirEnv)
	if dir == "" || cmd.Process == nil {
		return func() {}, nil
	}
	if !filepath.IsAbs(dir) {
		return func() {}, fmt.Errorf("the batch children directory %q is not absolute; the run is not registered", dir)
	}
	pid := cmd.Process.Pid
	// The record names the dispatch that started the process: the batch
	// keeps that dispatch's slot while the process it left runs (batch
	// round 34, runs N2).
	raw, err := json.Marshal(struct {
		PID    int    `json:"pid"`
		Start  string `json:"start,omitempty"`
		Parent int    `json:"parent,omitempty"`
		Shim   bool   `json:"shim"`
	}{pid, batchProcessStart(pid), os.Getpid(), shim})
	if err != nil {
		return func() {}, err
	}
	start := batchProcessStart(pid)
	// Published whole, and never over another life's record: a reused PID
	// whose earlier shim still lacks its cleanup confirmation keeps that
	// record, and this run is refused rather than registered over it (batch
	// round 36, runs Publish11; batch round 39, runs N141).
	if err := publishBatchHold(dir, pid, start, raw); err != nil {
		return func() {}, fmt.Errorf("the run could not be registered with its batch: %w", err)
	}
	// The hold goes only with the shim's confirmation that its run's
	// processes ended, and the confirmation with it: a shim whose cleanup
	// failed keeps its record for the batch to find, and no stale
	// confirmation outlives its registration (batch round 36, runs
	// Release11 and Reuse11). Only this life's record and confirmation
	// go (batch round 39, runs N141).
	return func() {
		if shim && !BatchShimCleanedFor(dir, pid, start) {
			return
		}
		// Under the record lock, so a later life published meanwhile
		// keeps its record (batch round 40, runs N152).
		_ = RemoveBatchRecordOf(dir, pid, start, true)
	}, nil
}

// batchHoldRecord is the part of a hold the publication reads back.
type batchHoldRecord struct {
	PID   int    `json:"pid"`
	Start string `json:"start,omitempty"`
	Shim  bool   `json:"shim"`
}

// batchHoldStart is the start time path's record names, or "" when it
// cannot be read.
func batchHoldStart(path string) string {
	start, _, err := batchRecordStart(path)
	if err != nil {
		return ""
	}
	return start
}

// publishBatchHold publishes raw as pid's record in dir without replacing
// one: a record already there is an earlier life of the PID, removed only
// when that life is resolved — another start, and for a shim its cleanup
// confirmation.
//
// The earlier life is retired, and this one published, under the record
// lock: no release or retirement of another process falls between them
// (batch round 40, runs N152).
func publishBatchHold(dir string, pid int, start string, raw []byte) error {
	if len(raw) > BatchChildRecordMaxBytes {
		return fmt.Errorf("the record of %d exceeds %d bytes", pid, BatchChildRecordMaxBytes)
	}
	unlock, err := LockBatchRecords(dir)
	if err != nil {
		return err
	}
	defer unlock()
	path := filepath.Join(dir, strconv.Itoa(pid)+".json")
	for attempt := 0; ; attempt++ {
		tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
		if err != nil {
			return err
		}
		name := tmp.Name()
		_, werr := tmp.Write(raw)
		if werr == nil {
			werr = tmp.Chmod(0o644)
		}
		if cerr := tmp.Close(); werr == nil {
			werr = cerr
		}
		if werr == nil {
			werr = renameNoReplacePath(name, path)
		}
		if werr == nil {
			return nil
		}
		_ = os.Remove(name)
		if !errors.Is(werr, fs.ErrExist) || attempt > 0 {
			return werr
		}
		earlier, err := ReadBatchRecord(path)
		if err != nil {
			return err
		}
		var rec batchHoldRecord
		if json.Unmarshal(earlier, &rec) != nil || rec.PID != pid {
			return fmt.Errorf("the record %s of an earlier process cannot be read; check that process and remove the record", path)
		}
		if start == "" || rec.Start == "" || rec.Start == start {
			return fmt.Errorf("the record %s cannot be told from this process's life; check that process and remove the record", path)
		}
		if rec.Shim && !BatchShimCleanedFor(dir, pid, rec.Start) {
			return fmt.Errorf("an earlier review process %d ended without confirming that the processes of its run ended; check for a reviewer left running, then remove %s", pid, path)
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		_ = os.Remove(filepath.Join(dir, BatchShimCleanedName(pid)))
	}
}

// WriteFileAtomic publishes data at path through a staged file renamed
// into place.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// BatchShimCleanedFor reports whether dir holds the cleanup confirmation of
// the shim with pid in the life that started at start: a confirmation of
// an earlier life of the PID proves nothing (batch round 36, runs Reuse11).
func BatchShimCleanedFor(dir string, pid int, start string) bool {
	path := filepath.Join(dir, BatchShimCleanedName(pid))
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 256 {
		return false
	}
	beforeShimCleanedRead(path)
	// The checked file is the one read, without waiting: a FIFO swapped in
	// after the check never stalls the holder of the record lock (batch
	// round 41, runs N162).
	raw, err := ReadRegularFileBounded(path, info, 256)
	if err != nil {
		return false
	}
	// An empty start proves no identity: an old marker without one never
	// confirms a reused pid (batch round 37, runs Identity12).
	return start != "" && strings.TrimSpace(string(raw)) == "cleaned start="+start
}

// beforeShimCleanedRead runs between the check of a confirmation and its
// read; tests replace the file there.
var beforeShimCleanedRead = func(string) {}

// ReviewShimCleanupDirEnv names the batch children directory to a review
// shim: once it verified every process of its run ended, it writes its
// cleanup confirmation there. A shim that ended without one proves nothing
// about a process it left, so the batch keeps its record unresolved (batch
// round 35, runs Proof10).
const ReviewShimCleanupDirEnv = "POSE_REVIEW_SHIM_CLEANUP_DIR"

// BatchShimCleanedName is the confirmation a shim with pid writes once its
// run's processes are verified ended.
func BatchShimCleanedName(pid int) string { return strconv.Itoa(pid) + ".cleaned" }

// writeShimCleaned records, durably, that this shim verified its run's
// processes ended.
func writeShimCleaned(dir string) {
	if dir == "" || !filepath.IsAbs(dir) {
		return
	}
	path := filepath.Join(dir, BatchShimCleanedName(os.Getpid()))
	// A staged file of its own is renamed over the name: whatever stands
	// there, a link to another file or a FIFO, is replaced, never opened
	// (batch round 41, runs N161).
	f, err := os.CreateTemp(dir, "."+BatchShimCleanedName(os.Getpid())+".*")
	if err != nil {
		return
	}
	staged := f.Name()
	_, werr := f.Write([]byte("cleaned start=" + batchProcessStart(os.Getpid()) + "\n"))
	serr := f.Sync()
	cerr := f.Close()
	if werr != nil || serr != nil || cerr != nil || os.Rename(staged, path) != nil {
		_ = os.Remove(staged)
		return
	}
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
}
