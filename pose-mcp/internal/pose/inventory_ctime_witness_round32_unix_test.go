//go:build unix

package pose

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// Batch round 32, N1301: where a file identity has no status-change time
// (AIX), an observation is not reused: the key is refused and the audit
// treats the stat as changed.
func TestNoChangeTimeMeansNoReuse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "transcript.jsonl")
	if err := os.WriteFile(path, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := transcriptObjectKey(path, info); !ok {
		t.Fatal("a key is refused with a change time")
	}
	if !sameObservedStat(info, info) {
		t.Fatal("the same stat differs with a change time")
	}
	saved := inventoryChangeTimeOf
	inventoryChangeTimeOf = func(fs.FileInfo) (int64, bool) { return 0, false }
	defer func() { inventoryChangeTimeOf = saved }()
	if _, ok := transcriptObjectKey(path, info); ok {
		t.Error("N1301: a key without a change time lets a verdict be reused")
	}
	if sameObservedStat(info, info) {
		t.Error("N1301: an identified stat without a change time passes the audit")
	}
}
