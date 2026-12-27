package pose

import (
	"errors"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// A run owns its observations. Cancellation can overlap failed admission.
// Report membership immediately before termination, never process-controlled
// names, and never claim that a particular signal caused an exit.
type reviewTermination struct {
	mu      sync.Mutex
	members map[int]bool
	err     error
}

func (r *reviewTermination) observe(cmd *exec.Cmd, stop func() error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if cmd.Process != nil {
		ids, err := reviewTerminationMembers(cmd)
		r.err = errors.Join(r.err, err)
		if r.members == nil {
			r.members = make(map[int]bool)
		}
		for _, pid := range ids {
			r.members[pid] = true
		}
	}
	return stop()
}

func (r *reviewTermination) watch(cmd *exec.Cmd) {
	cancel := cmd.Cancel
	cmd.Cancel = func() error { return r.observe(cmd, cancel) }
}

func (r *reviewTermination) finish(cmd *exec.Cmd) error {
	err := r.observe(cmd, func() error { return errors.Join(killProcessGroup(cmd), releaseReviewProcessTree(cmd)) })
	return errors.Join(err, r.err)
}

// Called after Wait and final termination.
func (r *reviewTermination) description() string {
	ids := make([]int, 0, len(r.members))
	for id := range r.members {
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return ""
	}
	slices.Sort(ids)
	labels := make([]string, len(ids))
	for i, id := range ids {
		labels[i] = strconv.Itoa(id)
	}
	return "processes observed at termination: " + strings.Join(labels, ", ")
}
