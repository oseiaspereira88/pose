package pose

import (
	"encoding/json"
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
// form the batch reads: the PID and the start time of that life.
func holdBatchReviewProcess(cmd *exec.Cmd) func() {
	dir := os.Getenv(BatchChildrenDirEnv)
	if dir == "" || !filepath.IsAbs(dir) || cmd.Process == nil {
		return func() {}
	}
	pid := cmd.Process.Pid
	raw, err := json.Marshal(struct {
		PID   int    `json:"pid"`
		Start string `json:"start,omitempty"`
	}{pid, batchProcessStart(pid)})
	if err != nil {
		return func() {}
	}
	path := filepath.Join(dir, strconv.Itoa(pid)+".json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return func() {}
	}
	return func() { _ = os.Remove(path) }
}
