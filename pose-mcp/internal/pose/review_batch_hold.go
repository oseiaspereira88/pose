package pose

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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
func holdBatchReviewProcess(cmd *exec.Cmd) (func(), error) {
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
	}{pid, batchProcessStart(pid), os.Getpid()})
	if err != nil {
		return func() {}, err
	}
	path := filepath.Join(dir, strconv.Itoa(pid)+".json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return func() {}, fmt.Errorf("the run could not be registered with its batch: %w", err)
	}
	return func() { _ = os.Remove(path) }, nil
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
	_, _ = f.Write([]byte("cleaned\n"))
	_ = f.Sync()
	_ = f.Close()
}
