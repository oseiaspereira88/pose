package pose

import (
	"encoding/json"
	"time"
)

// The review run shim (spec pose-review-run-reaps-lingering-reviewer-processes,
// review rounds 6 and 8): a descendant of the reviewer that leaves the
// adapter's process group, starts its own session and clears its environment
// matches neither the group kill nor the sealed-checkout entry. Making the
// dispatcher a child subreaper caught it, but a subreaper is process-wide:
// in the dispatching process it also adopted and ended children other code
// started there (a detached delegation), and reaped processes another
// goroutine was waiting for. The dispatcher therefore starts the adapter
// through a shim, the same executable re-entered with ReviewShimArg, which
// makes itself the subreaper, runs the adapter, and, once it exits, ends
// every process left in its subtree. The shim has no other children, so
// everything it adopts is the run's. A timeout asks the shim to stop with
// SIGTERM, and the death of the dispatcher delivers it the same signal: in
// both cases it ends the subtree before it exits (review round 8, N3, N4).

// reviewReapWait bounds how long ending the run's leftover processes takes.
const reviewReapWait = 5 * time.Second

// ReviewShimArg is the first argument that runs the executable as a review
// run shim instead of the CLI.
const ReviewShimArg = "__pose-review-run-shim"

// ReviewShimReportEnv tells the shim that the dispatcher passed it a report
// pipe as file descriptor 3, and names the dispatcher's pid. The report never
// goes to a path the reviewer can write (review round 8, N2).
const ReviewShimReportEnv = "POSE_REVIEW_SHIM_REPORT"

// ReviewShimGateEnv tells the shim that the dispatcher passed it a gate
// pipe as file descriptor 4: the shim starts the adapter only after one
// byte comes through it, which the dispatcher sends once the run is
// registered with the batch that runs it (batch round 33, runs N1).
const ReviewShimGateEnv = "POSE_REVIEW_SHIM_GATE"

// ReviewShimAvailable says the running executable handles ReviewShimArg. It
// is set by the pose command and by the test binaries that dispatch; any
// other embedder starts the adapter directly, without the shim.
var ReviewShimAvailable = false

// reviewShimReport is what the shim found after the adapter exited.
type reviewShimReport struct {
	Ended      []string `json:"ended"`
	EndedTotal int      `json:"ended_total"`
	Error      string   `json:"error,omitempty"`
}

// reviewShimReportMaxPids bounds the pids a report lists; EndedTotal counts
// them all. A full report stays far below the dispatcher's read bound.
const reviewShimReportMaxPids = 1000

// boundedReviewShimReport encodes r within the dispatcher's read bound, so
// the dispatcher always reads it whole (review round 9, N2).
func boundedReviewShimReport(r reviewShimReport) []byte {
	r.EndedTotal = len(r.Ended)
	if len(r.Ended) > reviewShimReportMaxPids {
		r.Ended = r.Ended[:reviewShimReportMaxPids]
	}
	if len(r.Error) > 4096 {
		r.Error = r.Error[:4096]
	}
	raw, _ := json.Marshal(r)
	return raw
}
