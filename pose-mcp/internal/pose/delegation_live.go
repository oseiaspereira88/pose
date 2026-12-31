package pose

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
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

const delegationLiveDir = reviewPrivateDir + "/live"

// delegationLiveWriter is a sink beside the bounded capture; it never fails
// the run, it only stops writing.
type delegationLiveWriter struct {
	mu       sync.Mutex
	file     *os.File
	format   string
	secrets  []string
	sessions []string
	pattern  *regexp.Regexp
	tools    map[string]string
	started  map[string]bool
	calls    map[string]string // call identifiers to their ordinals
	pending  []byte
	seq      int
	output   ProducerOutput
	// limit is the capture's stream budget: the live events read exactly the
	// bytes the transcript keeps, so their numbering is the record's.
	limit int64
	read  int64
}

func delegationLivePath(root string, attempt string) string {
	return filepath.Join(root, filepath.FromSlash(delegationLiveDir), attempt+".ndjson")
}

// startDelegationLive opens the live file of attempt; nil when the agent's
// stream has no parser or the file cannot be made. The directory is reached
// without following a link. The file is created exclusively in the held
// directory, so an existing ordinary feed remains with its producer.
func startDelegationLive(projectRoot string, attempt, format string, secrets []string, sessionPattern, knownSession string, limit int64) *delegationLiveWriter {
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

	w := &delegationLiveWriter{file: file, output: output, format: format, secrets: secrets, tools: map[string]string{}, started: map[string]bool{}, calls: map[string]string{}, limit: limit}
	if knownSession != "" {
		w.sessions = append(w.sessions, knownSession)
	}
	if sessionPattern != "" {
		w.pattern, _ = regexp.Compile(sessionPattern)
	}
	return w
}

func (w *delegationLiveWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return len(p), nil
	}
	// Past the stream budget the transcript keeps nothing more, and neither
	// do the live events.
	take := p
	if w.limit > 0 {
		if w.read >= w.limit {
			return len(p), nil
		}
		if int64(len(take)) > w.limit-w.read {
			take = take[:w.limit-w.read]
		}
	}
	w.read += int64(len(take))
	w.pending = append(w.pending, take...)
	for {
		// A line is read whole, whatever its length, as the record reads it:
		// dropping one would renumber what follows and skip a session it
		// declares.
		i := bytes.IndexByte(w.pending, '\n')
		if i < 0 {
			return len(p), nil
		}
		line := w.pending[:i+1]
		w.pending = w.pending[i+1:]
		w.feed(line)
		if w.file == nil {
			return len(p), nil
		}
	}
}

func (w *delegationLiveWriter) feed(line []byte) {
	if w.pattern != nil {
		if m := w.pattern.FindSubmatch(line); len(m) == 2 && len(m[1]) > 0 {
			w.sessions = append(w.sessions, string(m[1]))
		}
	}
	clean := func(v string) (string, error) {
		out := []byte(v)
		var err error
		for _, session := range append([]string{""}, w.sessions...) {
			if out, err = redactReviewCapture(out, w.secrets, session, 17*int64(len(out))+1); err != nil {
				return "", err
			}
		}
		return string(out), nil
	}
	var cleanErr error
	field := func(v any) string {
		cleaned, err := clean(str(v))
		if err != nil {
			cleanErr = err
		}
		return cleaned
	}
	var events []DelegationEvent
	switch w.format {
	case DelegationEventsCodexJSONL:
		events = codexEventsWith(line, field, w.started)
	case DelegationEventsClaudeStreamJSON:
		events = claudeEventsWith(line, field, w.tools)
	}
	if cleanErr != nil || len(events) == 0 {
		return
	}
	events, err := finishDelegationEvents(events, w.seq+1, clean, w.calls)
	if err != nil {
		return
	}
	w.seq += len(events)
	raw := EncodeDelegationEvents(events)
	if w.output.Size+int64(len(raw)) > delegationEventsMaxBytes {
		w.closeLocked(false)
		return
	}
	n, err := w.file.Write(raw)
	w.output.Size += int64(n)
	if err != nil || n != len(raw) {
		w.closeLocked(false)
	}
}

func (w *delegationLiveWriter) closeLocked(complete bool) {
	if w.file != nil {
		w.output.Complete = w.file.Close() == nil && complete
		w.file = nil
	}
}

// Close stops writing; the file stays until the run's record is published.
func (w *delegationLiveWriter) Close() {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closeLocked(true)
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
	raw, err := readBoundedRegular(filepath.Join(dir, attempt+".ndjson"), delegationEventsMaxBytes)
	if os.IsNotExist(err) {
		return nil, offset, nil
	}
	if err != nil {
		return nil, offset, err
	}
	if int64(len(raw)) < offset {
		offset = 0 // a continuation of the attempt started the file again
	}
	buf := raw[offset:]
	end := bytes.LastIndexByte(buf, '\n')
	if end < 0 {
		return nil, offset, nil
	}
	var events []DelegationEvent
	for _, line := range strings.Split(string(buf[:end]), "\n") {
		var e DelegationEvent
		if json.Unmarshal([]byte(line), &e) == nil && e.Version == DelegationEventSchemaVersion {
			events = append(events, e)
		}
	}
	return events, offset + int64(end) + 1, nil
}
