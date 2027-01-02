package delegation

import (
	"bytes"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"sync"
)

// DelegationLiveWriter is a sink beside the bounded capture; it never fails
// the run, it only stops writing.
type DelegationLiveWriter struct {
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
	// Size is what the file holds; Complete, that it was closed whole.
	Size     int64
	Complete bool
	// limit is the capture's stream budget: the live events read exactly the
	// bytes the transcript keeps, so their numbering is the record's.
	limit int64
	read  int64
}

// NewLiveWriter normalizes and redacts a stream into file as it arrives.
func NewLiveWriter(file *os.File, format string, secrets []string, sessionPattern, knownSession string, limit int64) *DelegationLiveWriter {
	w := &DelegationLiveWriter{file: file, format: format, secrets: secrets, tools: map[string]string{}, started: map[string]bool{}, calls: map[string]string{}, limit: limit}
	if knownSession != "" {
		w.sessions = append(w.sessions, knownSession)
	}
	if sessionPattern != "" {
		w.pattern, _ = regexp.Compile(sessionPattern)
	}
	return w
}

func (w *DelegationLiveWriter) Write(p []byte) (int, error) {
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

func (w *DelegationLiveWriter) feed(line []byte) {
	if w.pattern != nil {
		if m := w.pattern.FindSubmatch(line); len(m) == 2 && len(m[1]) > 0 {
			w.sessions = append(w.sessions, string(m[1]))
		}
	}
	clean := func(v string) (string, error) {
		out := []byte(v)
		var err error
		for _, session := range append([]string{""}, w.sessions...) {
			if out, err = RedactReviewCapture(out, w.secrets, session, 17*int64(len(out))+1); err != nil {
				return "", err
			}
		}
		return string(out), nil
	}
	var cleanErr error
	field := func(v any) string {
		cleaned, err := clean(Str(v))
		if err != nil {
			cleanErr = err
		}
		return cleaned
	}
	var events []DelegationEvent
	switch w.format {
	case DelegationEventsCodexJSONL:
		events = CodexEventsWith(line, field, w.started)
	case DelegationEventsClaudeStreamJSON:
		events = ClaudeEventsWith(line, field, w.tools)
	}
	if cleanErr != nil || len(events) == 0 {
		return
	}
	events, err := FinishDelegationEvents(events, w.seq+1, clean, w.calls)
	if err != nil {
		return
	}
	w.seq += len(events)
	raw := EncodeDelegationEvents(events)
	if w.Size+int64(len(raw)) > DelegationEventsMaxBytes {
		w.closeLocked(false)
		return
	}
	n, err := w.file.Write(raw)
	w.Size += int64(n)
	if err != nil || n != len(raw) {
		w.closeLocked(false)
	}
}

func (w *DelegationLiveWriter) closeLocked(complete bool) {
	if w.file != nil {
		w.Complete = w.file.Close() == nil && complete
		w.file = nil
	}
}

// Close stops writing; the file stays until the run's record is published.
func (w *DelegationLiveWriter) Close() {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closeLocked(true)
}

// DecodeLiveEvents returns the complete events of a live file from offset on,
// and the offset after them.
func DecodeLiveEvents(raw []byte, offset int64) ([]DelegationEvent, int64) {
	if int64(len(raw)) < offset {
		offset = 0 // a continuation of the attempt started the file again
	}
	buf := raw[offset:]
	end := bytes.LastIndexByte(buf, '\n')
	if end < 0 {
		return nil, offset
	}
	var events []DelegationEvent
	for _, line := range strings.Split(string(buf[:end]), "\n") {
		var e DelegationEvent
		if json.Unmarshal([]byte(line), &e) == nil && e.Version == DelegationEventSchemaVersion {
			events = append(events, e)
		}
	}
	return events, offset + int64(end) + 1
}
