package pose

import (
	"io/fs"
	"testing"
	"time"
)

type identitylessInfo struct{ size int64 }

func (i identitylessInfo) Name() string       { return "record.json" }
func (i identitylessInfo) Size() int64        { return i.size }
func (i identitylessInfo) Mode() fs.FileMode  { return 0o644 }
func (i identitylessInfo) ModTime() time.Time { return time.Unix(1700000000, 0) }
func (i identitylessInfo) IsDir() bool        { return false }
func (i identitylessInfo) Sys() any           { return nil }

// Batch round 26, N704: where the stat carries no file identity (the non-Unix
// fallback, or a read view without one), equal size, time and mode do not
// make a memoized read reusable: a file replaced in place would be answered
// from stale bytes.
func TestAStatWithoutIdentityIsNotTheSameRecord(t *testing.T) {
	if sameInventoryRecord(identitylessInfo{10}, identitylessInfo{10}) {
		t.Fatal("two identityless stats with equal size, time and mode were taken as the same file")
	}
}
