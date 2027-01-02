package delegation

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/harne8/pose-mcp/internal/core"
)

const (
	DelegationEventsMaxBytes = 8 << 20
)

// DecodeRecordedEvents reads the normalized events of run from raw, which must
// be the bytes its record binds.
func DecodeRecordedEvents(raw []byte, run ReviewRun) ([]DelegationEvent, error) {
	if core.DigestBytes(raw) != run.EventsDigest {
		return nil, fmt.Errorf("pose: the events of run %s are not the ones its record binds", run.RunID)
	}
	events := []DelegationEvent{}
	for _, line := range bytes.Split(bytes.TrimRight(raw, "\n"), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var e DelegationEvent
		if err := json.Unmarshal(line, &e); err != nil || e.Version != DelegationEventSchemaVersion {
			return nil, fmt.Errorf("pose: run %s has an event this engine does not read", run.RunID)
		}
		events = append(events, e)
	}
	return events, nil
}
