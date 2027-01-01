package pose

import "github.com/harne8/pose-mcp/internal/delegation"

// Live events of a running delegated run (spec
// pose-delegated-review-completion-signal R9). The process running the
// attempt normalizes each complete line of the agent's stream as it arrives,
// redacts it with the run's credentials and every session reference the
// stream has declared so far, and appends the events to a private file that
// pose delegate watch follows. The file is removed when the run's record is
// published: from then on the events bound to the record are the ones read.
// A session reference printed before the line that declares it cannot be
// recognised yet; the published events are derived again from the whole
// transcript and redacted with it.

import (
	"os"
	"path/filepath"
)

const delegationLiveDir = reviewPrivateDir + "/live"

// delegationLive is a live file with the producer it belongs to.
type delegationLive struct {
	*delegation.DelegationLiveWriter
	producer ProducerOutput
}

// output describes the file as the result of its producer.
func (w *delegationLive) output() ProducerOutput {
	out := w.producer
	out.Size, out.Complete = w.Size, w.Complete
	return out
}

func delegationLivePath(root string, attempt string) string {
	return filepath.Join(root, filepath.FromSlash(delegationLiveDir), attempt+".ndjson")
}

// startDelegationLive opens the live file of attempt; nil when the agent's
// stream has no parser or the file cannot be made. The directory is reached
// without following a link. The file is created exclusively in the held
// directory, so an existing ordinary feed remains with its producer.
func startDelegationLive(projectRoot string, attempt, format string, secrets []string, sessionPattern, knownSession string, limit int64) *delegationLive {
	if format != DelegationEventsCodexJSONL && format != DelegationEventsClaudeStreamJSON || !validAttemptFileName(attempt) {
		return nil
	}
	if _, err := resolveDelegationActiveDir(projectRoot, true); err != nil {
		return nil
	}
	dir, err := ensureReviewArtifactDir(projectRoot, delegationLiveDir, true)
	if err != nil {
		return nil
	}
	output := ProducerOutput{Class: "ephemeral", Owner: "delegate-live/" + attempt, Recovery: "consult-run-record"}
	rel, err := filepath.Rel(projectRoot, dir)
	if err != nil {
		return nil
	}
	held, err := OpenInstanceDir(projectRoot, rel, false)
	if err != nil {
		return nil
	}
	defer held.Close()
	name := attempt + ".ndjson"
	// A linked leaf is a stale alias. Drop the link itself, never its
	// target. Exclusive creation refuses a second ordinary live writer.
	if prior, err := held.Lstat(name); err == nil && prior.Mode()&os.ModeSymlink != 0 {
		if err := held.Remove(name); err != nil {
			return nil
		}
	}
	file, err := held.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil
	}

	return &delegationLive{DelegationLiveWriter: delegation.NewLiveWriter(file, format, secrets, sessionPattern, knownSession, limit), producer: output}
}

// ReadDelegationLiveEvents reads the live events of a running attempt from
// the given byte offset, returning the complete events and the offset after
// them; a missing file reads as none.
func (s DelegationActivity) ReadDelegationLiveEvents(attempt string, offset int64) ([]DelegationEvent, int64, error) {
	if !validAttemptFileName(attempt) {
		return nil, offset, nil
	}
	dir, err := ensureReviewArtifactDir(s.Root, delegationLiveDir, false)
	if os.IsNotExist(err) {
		return nil, offset, nil
	}
	if err != nil {
		return nil, offset, err
	}
	// A regular file only, never through a link, and bounded as the writer is.
	raw, err := readBoundedRegular(filepath.Join(dir, attempt+".ndjson"), delegation.DelegationEventsMaxBytes)
	if os.IsNotExist(err) {
		return nil, offset, nil
	}
	if err != nil {
		return nil, offset, err
	}
	events, next := delegation.DecodeLiveEvents(raw, offset)
	return events, next, nil
}
