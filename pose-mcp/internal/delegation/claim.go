package delegation

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
)

// ClaimContinuation reserves one predecessor. Release only removes our
// own marker, and only if no continuation record was published.
func ClaimContinuation(recordPath, id, started string, create func(string, []byte) error) (release func(bool), err error) {
	claim := filepath.Join(filepath.Dir(recordPath), id+".continued")
	mark := []byte(started + "\n")
	if err := create(claim, mark); err != nil {
		return nil, fmt.Errorf("pose: run %s is already being continued", id)
	}
	return func(recorded bool) {
		if !recorded {
			if raw, err := os.ReadFile(claim); err == nil && bytes.Equal(raw, mark) {
				_ = os.Remove(claim)
			}
		}
	}, nil
}
