//go:build linux || darwin

package pose

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Batch round 31, N1201: a file observed by its stat and rewritten in place,
// equal in length and with its modification time set back, before the audit
// is a change the audit finds: the status-change time moved.
func TestAnEqualLengthRewriteWithRestoredTimeIsAChange(t *testing.T) {
	root := snapshotRepo(t, map[string]string{"transcript.ndjson": "version A\n"})
	path := filepath.Join(root, "transcript.ndjson")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	err = WithGovernanceReadView(ProjectRead{Root: root}, "index.generate", func(view ProjectRead) error {
		calls++
		if _, err := FilesOrNative(view.FS).Lstat(path); err != nil {
			return err
		}
		if calls == 1 {
			time.Sleep(20 * time.Millisecond)
			if err := os.WriteFile(path, []byte("version B\n"), 0o644); err != nil {
				return err
			}
			return os.Chtimes(path, info.ModTime(), info.ModTime())
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("N1201: the rewrite between the observation and the audit was not found (calls=%d)", calls)
	}
}
