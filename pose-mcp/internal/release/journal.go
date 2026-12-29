package release

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Record revalidates a replay against the current projection too. Recheck
// mutable inputs immediately before publishing the complete journal by CAS.
func Record[E any](old []byte, events []E, candidate E, matches func(E) bool, gaps func([]E) []string, recheck func() error, publish func([]byte) error) (bool, error) {
	duplicate := false
	for _, event := range events {
		if matches(event) {
			duplicate = true
			break
		}
	}
	if !duplicate {
		events = append(events, candidate)
	}
	if problems := gaps(events); len(problems) > 0 {
		return false, fmt.Errorf("illegal transition: %v", problems)
	}
	if duplicate {
		return true, nil
	}
	line, err := json.Marshal(candidate)
	if err != nil {
		return false, err
	}
	if err := recheck(); err != nil {
		return false, err
	}
	return false, publish(append(append(bytes.Clone(old), line...), '\n'))
}

// JournalFault describes the first unreadable record. Bytes excludes the
// newline, including when the writer stopped before emitting one.
type JournalFault struct {
	Valid, Offset int
	Bytes         []byte
	Interrupted   bool
	Reason        string
}

// ReadJournal never exposes a valid prefix as a complete release history.
func ReadJournal[E any](raw []byte, decode func([]byte, *E) error) ([]E, *JournalFault) {
	events := []E{}
	for off := 0; off < len(raw); {
		line, _, ok := bytes.Cut(raw[off:], []byte("\n"))
		var event E
		if !ok {
			return nil, &JournalFault{Valid: len(events), Offset: off, Bytes: line, Interrupted: true, Reason: "missing newline"}
		}
		if err := decode(line, &event); err != nil {
			return nil, &JournalFault{Valid: len(events), Offset: off, Bytes: line, Reason: err.Error()}
		}
		events = append(events, event)
		off += len(line) + 1
	}
	return events, nil
}
