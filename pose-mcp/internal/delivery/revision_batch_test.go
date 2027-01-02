package delivery_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/harne8/pose-mcp/internal/delivery"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

func TestIndexRevisionBatchEqualsIndividual(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string { return rawHistoryGit(t, root, args...) }
	git("init", "-q")
	git("commit", "--allow-empty", "-qm", "start")
	sets := map[string][]string{}
	for i := 0; i < 12; i++ {
		name := fmt.Sprint(i)
		mustWrite(t, root+"/"+name, name)
		git("add", name)
		git("commit", "-qm", name)
		sets[name] = []string{git("rev-parse", "HEAD")}
	}
	calls := 0
	output := func(n int, args ...string) ([]byte, error) { calls++; return delivery.DirectOutput(root, n, args...) }
	start := time.Now()
	wants := map[string]string{}
	for name, ids := range sets {
		for _, rev := range []string{ids[0] + "^", ids[0]} {
			raw, err := output(1024, "rev-parse", "--verify", rev+"^{commit}")
			if err != nil {
				t.Fatal(err)
			}
			wants[rev] = strings.TrimSpace(string(raw))
		}
		wants[name] = delivery.MaterialSetDigestAt(repository(nil, root), output, "HEAD", posemodel.MaterialInputs{Names: []string{name, "gone"}})
	}
	t.Log("individual", calls, time.Since(start))
	calls = 0
	start = time.Now()
	b := delivery.ReadIndexRevisions(output, sets)
	for name, ids := range sets {
		for _, rev := range []string{ids[0] + "^", ids[0]} {
			if b.Resolved(rev) != wants[rev] {
				t.Fatalf("revision %s: %q", rev, b.Resolved(rev))
			}
		}
		if got := delivery.MaterialSetDigestFromBatch(repository(nil, root), output, "HEAD", posemodel.MaterialInputs{Names: []string{name, "gone"}}, b); got != wants[name] {
			t.Fatal(name, got)
		}
	}
	t.Log("batch", calls, time.Since(start))
	if calls > 3 {
		t.Fatal(calls)
	}
}
