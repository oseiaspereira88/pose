package pose

import (
	"encoding/json"
	"fmt"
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
		Shim   bool   `json:"shim,omitempty"`
	}{pid, batchProcessStart(pid), os.Getpid(), shim})
	if err != nil {
		return func() {}, err
	}
	path := filepath.Join(dir, strconv.Itoa(pid)+".json")
	// Published whole: a reader never sees a record half written (batch
	// round 36, runs Publish11).
	if err := WriteFileAtomic(path, raw, 0o644); err != nil {
		return func() {}, fmt.Errorf("the run could not be registered with its batch: %w", err)
	}
	start := batchProcessStart(pid)
	// The hold goes only with the shim's confirmation that its run's
	// processes ended, and the confirmation with it: a shim whose cleanup
	// failed keeps its record for the batch to find, and no stale
	// confirmation outlives its registration (batch round 36, runs
	// Release11 and Reuse11).
	return func() {
		if shim && !BatchShimCleanedFor(dir, pid, start) {
			return
		}
		_ = os.Remove(path)
		_ = os.Remove(filepath.Join(dir, BatchShimCleanedName(pid)))
	}, nil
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
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	// An empty start proves no identity: an old marker without one never
	// confirms a reused pid (batch round 37, runs Identity12).
	return start != "" && strings.TrimSpace(string(raw)) == "cleaned start="+start
}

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
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return
	}
	_, _ = f.Write([]byte("cleaned start=" + batchProcessStart(os.Getpid()) + "\n"))
	_ = f.Sync()
	_ = f.Close()
}
