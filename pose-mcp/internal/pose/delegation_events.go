package pose

import "github.com/harne8/pose-mcp/internal/delegation"

// Normalized delegation events (spec pose-delegation-surface R9).
//
// An agent's `events` field selects the parser that turns its stream into one
// versioned event schema, the same for every vendor, kept beside the raw
// transcript and bound to the run record by digest. The parsers read the raw
// stream, where a JSON escape no longer hides a value once decoded; every
// decoded value is redacted whole before a parser trims, unquotes or joins it,
// and every field again before it is cut to its bound, so an event never holds
// what the transcript withheld, nor a part of it.

import (
	"fmt"
	"path/filepath"
)

func delegationEventsPath(runID string) string {
	return filepath.ToSlash(filepath.Join(reviewRunsDir, runID+".events.ndjson"))
}

// ReadDelegationEvents reads the normalized events of run, verified against
// the digest its record binds.
func (s DelegationActivity) ReadDelegationEvents(run ReviewRun) ([]DelegationEvent, error) {
	if run.EventsDigest == "" {
		return nil, nil
	}
	path := InstancePath(s.Root, reviewRunPlaceOf(run).Events)
	if run.EventsDir != "" {
		path = filepath.Join(run.EventsDir, run.RunID+".events.ndjson")
	}
	raw, err := readBoundedRegular(path, delegation.DelegationEventsMaxBytes)
	if err != nil {
		return nil, err
	}
	return delegation.DecodeRecordedEvents(raw, run)
}

func publishDelegationEvents(dir, runID string, events []byte) error {
	return publishDelegationEventsAt(filepath.Join(dir, runID+".events.ndjson"), events)
}

// publishDelegationEventsAt publishes the normalized events at file.
func publishDelegationEventsAt(file string, events []byte) error {
	if len(events) > delegation.DelegationEventsMaxBytes {
		return fmt.Errorf("normalized events exceed %d-byte bound; nothing published", delegation.DelegationEventsMaxBytes)
	}
	return publishPrivateProof("delegation-events", file, events)
}
