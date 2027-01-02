package delivery_test

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/harne8/pose-mcp/internal/delivery"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-index-batched-reads-keep-the-individual-allowance R1–R4: under a
// streamed ceiling the per-commit reads fit and the batch does not (its
// markers make it larger), the batch gives back what it took, and the
// per-commit reads give every commit's patch, as a sequential run would; the
// read view stays complete.
func TestABatchCutByTheCeilingLeavesThePerCommitReadsTheirBudget(t *testing.T) {
	root, commits := batchedFixture(t)
	sequential := map[string][32]byte{}
	need := int64(0)
	for _, sha := range commits {
		one, err := delivery.DirectOutput(root, 1<<20, delivery.PatchShowArgs("--format=", sha, "--")...)
		if err != nil {
			t.Fatal(err)
		}
		sequential[sha] = sha256.Sum256(one)
		need += int64(len(one))
	}
	// The whole batch is one byte over the ceiling: before this spec it was
	// cut by the shared budget and the view became unknown.
	whole, err := delivery.DirectOutput(root, 1<<20, append(delivery.PatchShowArgs("--format=%x00POSE-COMMIT %H%x00"), append(commits, "--")...)...)
	if err != nil {
		t.Fatal(err)
	}
	ceiling := int64(len(whole)) - 1
	if ceiling < need {
		t.Fatalf("fixture: the per-commit reads need %d bytes, more than %d", need, ceiling)
	}
	defer posemodel.SetGovernanceReadCeilings(posemodel.GovernanceReadViewMaxInputBytes, ceiling)()
	err = posemodel.WithGovernanceReadView(posemodel.ProjectRead{Root: root}, "index.delivery-integrity", func(s posemodel.ProjectRead) error {
		batched := delivery.BatchedCommitPatches(gitStream(repository(s.FS, root), true), commits)
		// The whole batch does not fit; the patches before its cut are
		// kept (batch round 29, History132), and each must be the one a
		// sequential read gives.
		for sha, patch := range batched {
			if sha256.Sum256(patch) != sequential[sha] {
				t.Fatalf("History132: the kept patch of %s differs from its sequential read", sha)
			}
		}
		stream := gitStream(repository(s.FS, root), false)
		for _, sha := range commits {
			if _, ok := batched[sha]; ok {
				continue
			}
			var buf bytes.Buffer
			if err := stream(16<<20, &buf, delivery.PatchShowArgs("--format=", sha, "--")...); err != nil {
				return err
			}
			if sha256.Sum256(buf.Bytes()) != sequential[sha] {
				t.Fatalf("R4: the patch of %s differs from its sequential read", sha)
			}
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, posemodel.ErrGovernanceReadViewUnknown) {
			t.Fatalf("R1/R3: the batch spent the budget the per-commit reads needed: %v", err)
		}
		t.Fatal(err)
	}
}

// R2: the name-status prefetch is a captured read; cut by the captured
// ceiling it gives back what it took, and the per-commit lists still fit.
func TestAPrefetchCutByTheCeilingLeavesThePerCommitListsTheirBudget(t *testing.T) {
	root, commits := batchedFixture(t)
	nameStatus := func(sha string) []string {
		return []string{"diff-tree", "--root", "--no-commit-id", "--name-status", "-z", "-M", "-r", sha, "--"}
	}
	run := func(ceiling int64, prefetch bool) (int, error) {
		defer posemodel.SetGovernanceReadCeilings(ceiling, 1<<30)()
		prefetched := 0
		err := posemodel.WithGovernanceReadView(posemodel.ProjectRead{Root: root}, "index.delivery-integrity", func(s posemodel.ProjectRead) error {
			if prefetch {
				prefetched = len(delivery.BatchedCommitNameStatus(gitBatch(repository(s.FS, root)), commits))
			}
			for _, sha := range commits {
				if _, err := posemodel.DeliveryGit(s.FS, root, 1<<20, nameStatus(sha)...); err != nil {
					return err
				}
			}
			return nil
		})
		return prefetched, err
	}
	// The smallest captured ceiling under which the per-commit lists, and
	// what the view reads itself, fit: the sequential run's need.
	low, high := int64(1), int64(1<<20)
	for low < high {
		mid := (low + high) / 2
		if _, err := run(mid, false); err == nil {
			high = mid
		} else {
			low = mid + 1
		}
	}
	prefetched, err := run(low, true)
	if prefetched == len(commits) {
		t.Fatalf("fixture: the prefetch fit under the sequential need of %d bytes", low)
	}
	if errors.Is(err, posemodel.ErrGovernanceReadViewUnknown) {
		t.Fatalf("R2/R3: the prefetch spent the budget the per-commit lists needed: %v", err)
	} else if err != nil {
		t.Fatal(err)
	}
}

// Batch round 30, Refund11 and Audit14: a read cut at its limit was
// speculative, so the read view gave its bytes back and observed nothing;
// every patch kept must come from a read that completed, never from the cut
// one.
func TestNoPatchIsKeptFromACutRead(t *testing.T) {
	shas := []string{strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40)}
	body := func(sha string) string { return "\x00POSE-COMMIT " + sha + "\x00\n\n" + strings.Repeat(sha[:1], 100) }
	completed := map[string]string{}
	cut := 0
	stream := func(limit int, sink io.Writer, args ...string) error {
		var out strings.Builder
		var asked []string
		for _, a := range args {
			if len(a) == 40 && strings.Trim(a, "abc") == "" {
				asked = append(asked, a)
				out.WriteString(body(a))
			}
		}
		// The fixture's limit lets two patches through and cuts the third.
		if len(asked) == 3 {
			cut++
			_, _ = io.WriteString(sink, out.String()[:2*len(body(shas[0]))+10])
			return posemodel.ErrStreamReadLimit
		}
		for _, a := range asked {
			completed[a] = body(a)[len("\x00POSE-COMMIT ")+40+3:]
		}
		_, _ = io.WriteString(sink, out.String())
		return nil
	}
	patches := map[string][]byte{}
	wasted := int64(0)
	delivery.ReadBatchedPatches(stream, shas, patches, &wasted)
	if cut != 1 || len(patches) != 3 {
		t.Fatalf("fixture: %d cut reads, %d patches", cut, len(patches))
	}
	for sha, patch := range patches {
		if want, ok := completed[sha]; !ok || string(patch) != want {
			t.Fatalf("Refund11/Audit14: the patch of %s came from the cut read, not a completed one", sha)
		}
	}
}

// Even a successful speculative read is unsafe when its bytes would
// displace a required read. Exercise both budgets with small ceilings.
func TestISB10Budget(t *testing.T) {
	root, commits := batchedFixture(t)
	sha := commits[0]
	args := delivery.PatchShowArgs("--format=", sha, "--")
	patch, err := delivery.DirectOutput(root, 1<<20, args...)
	if err != nil || len(patch) == 0 {
		t.Fatalf("fixture: %v", err)
	}
	defer posemodel.SetGovernanceReadCeilings(1<<20, int64(len(patch)))()
	err = posemodel.WithGovernanceReadView(posemodel.ProjectRead{Root: root}, "index.delivery-integrity", func(s posemodel.ProjectRead) error {
		if lists := delivery.BatchedCommitNameStatus(gitBatch(repository(s.FS, root)), commits); len(lists) > 0 {
			t.Errorf("admitted unused prefetch despite tight captured budget")
		}
		// A small speculative command fits alone but the patch needs the entire allowance.
		if err := delivery.StreamGitBatch(repository(s.FS, root), 1<<20, io.Discard, "rev-parse", "HEAD"); !errors.Is(err, posemodel.ErrSpeculativeBudget) {
			t.Errorf("speculation was admitted: %v", err)
		}
		return delivery.StreamGit(repository(s.FS, root), 1<<20, io.Discard, args...)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A refunded prefix is no observation. Under a shared-budget refusal even
// its audit would compete with the individual reads, so do not bisect it.
func TestISB10BudgetRefundedPrefix(t *testing.T) {
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	calls := 0
	stream := func(limit int, sink io.Writer, args ...string) error {
		calls++
		_, err := io.WriteString(sink, delivery.CommitMarker+a+"\x00\n\nfirst"+delivery.CommitMarker+b+"\x00\n\ncut")
		if err != nil {
			return err
		}
		return posemodel.ErrSpeculativeBudget
	}
	patches := delivery.BatchedCommitPatches(stream, []string{a, b})
	if calls != 1 || len(patches) != 0 {
		t.Fatalf("shared refusal: %d attempts and %d patches", calls, len(patches))
	}
}
