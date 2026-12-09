package cli

import (
	"context"
	"errors"
	"testing"
)

// Batch round 20, attribution-follows-head F1: a log that failed for another
// reason than an unborn HEAD keeps its error, even when the confirmation
// itself cannot be read.
func TestAFailedTrailerLogIsNotAnEmptyHistory(t *testing.T) {
	_, err := specTrailerLog(func(int, ...string) ([]byte, error) { return nil, context.DeadlineExceeded })
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("F1: a timed-out history read became an empty one: %v", err)
	}
}
