package pose

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

type failingPublishFiles struct{ Files }

func (failingPublishFiles) Publish(string, []byte, fs.FileMode, string, PublishExpectation) error {
	return errors.New("disk full")
}

// Batch round 14, ledger F3: a refusal that could not be republished over
// its unchanged predecessor fails, instead of replaying the predecessor as
// if a concurrent writer had won.
func TestAFailedRepublishIsNotAReplay(t *testing.T) {
	root := t.TempDir()
	old := ReviewConclusion{RunID: "rrn-0123456789abcdef", State: ReviewConclusionRefused, Reasons: []string{"the run could not be read"}}
	raw, _ := json.MarshalIndent(old, "", "  ")
	raw = append(raw, '\n')
	path := reviewConclusionPath(root, old.RunID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	store := Store{Root: root, FS: failingPublishFiles{NativeFiles()}}
	next := ReviewConclusion{RunID: old.RunID, State: ReviewConclusionRefused, Reasons: []string{"a later reason"}}
	got, err := publishReviewConclusion(store.Root, FilesOrNative(store.FS), Evidence(store).reviewConclusionRel, Conclusions(store).ReadReviewConclusion, next, true, raw)
	if err == nil || got.Replayed {
		t.Fatalf("the failed publication was hidden: %+v %v", got, err)
	}
}
