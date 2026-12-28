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
