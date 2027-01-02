package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 27, parallel N3: a member's record commit takes its runs'
// records only, so another group's records wait for their own group's
// commit, in group order.
func TestAMembersRecordsAreItsRunsOnly(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	files := map[string]string{
		".pose/review-runs/rrn-aaaaaaaaaaaaaaaa.json":          "{}",
		".pose/review-run-ledger/rrn-aaaaaaaaaaaaaaaa.json":    "{}",
		".pose/review-continuations/rrn-cccccccccccccccc.json": "{}",
		".pose/review-attempts/0aa0/000001.json":               "{}",
		".pose/review-attempts/0aa0/000001.result.json":        `{"run":"rrn-aaaaaaaaaaaaaaaa"}`,
		".pose/review-attestations/rva-1111111111111111.json":  `{"run_id":"rrn-aaaaaaaaaaaaaaaa"}`,
		".pose/review-bundles/rvb-aaaa000000000000.json":       "{}",
		".pose/review-runs/rrn-bbbbbbbbbbbbbbbb.json":          "{}",
		".pose/review-attempts/0bb0/000001.json":               "{}",
		".pose/review-attempts/0bb0/000001.result.json":        `{"run":"rrn-bbbbbbbbbbbbbbbb"}`,
		".pose/review-attestations/rva-2222222222222222.json":  `{"run_id":"rrn-bbbbbbbbbbbbbbbb"}`,
	}
	records := []string{}
	for p, body := range files {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		records = append(records, p)
	}
	slices.Sort(records)
	run := posemodel.ReviewRun{RunID: "rrn-aaaaaaaaaaaaaaaa", BundleID: "rvb-aaaa000000000000", Resumes: "rrn-cccccccccccccccc"}
	got := recordsOfRuns(dir, records, []posemodel.ReviewRun{run})
	want := []string{
		".pose/review-attempts/0aa0/000001.json",
		".pose/review-attempts/0aa0/000001.result.json",
		".pose/review-attestations/rva-1111111111111111.json",
		".pose/review-bundles/rvb-aaaa000000000000.json",
		".pose/review-continuations/rrn-cccccccccccccccc.json",
		".pose/review-run-ledger/rrn-aaaaaaaaaaaaaaaa.json",
		".pose/review-runs/rrn-aaaaaaaaaaaaaaaa.json",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("N3: the member's records are %v, want %v", got, want)
	}
}

// Batch round 28, Round3BoundedRead: a record named by no run that is a
// link or larger than the bound is reported as unresolved, never read
// whole nor left out silently.
func TestARecordWhoseOwnerCannotBeToldIsReported(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runs := filepath.Join(dir, ".pose", "review-runs")
	if err := os.MkdirAll(runs, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "secret.json")
	if err := os.WriteFile(outside, []byte(`{"run_id":"rrn-aaaaaaaaaaaaaaaa"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(runs, "linked.json")); err != nil {
		t.Fatal(err)
	}
	big := make([]byte, 4<<20+1)
	if err := os.WriteFile(filepath.Join(runs, "big.json"), big, 0o644); err != nil {
		t.Fatal(err)
	}
	records := []string{".pose/review-runs/big.json", ".pose/review-runs/linked.json"}
	kept, unresolved := recordsOfRunsChecked(dir, records, []posemodel.ReviewRun{{RunID: "rrn-aaaaaaaaaaaaaaaa"}})
	if len(kept) != 0 || !slices.Equal(unresolved, records) {
		t.Fatalf("Round3BoundedRead: kept %v, unresolved %v", kept, unresolved)
	}
}

// N3: the member's commit holds its run's records and leaves another
// group's for that group's commit.
func TestAMembersRecordCommitLeavesTheOtherGroups(t *testing.T) {
	t.Parallel()
	root := commitFixtureRepo(t)
	for _, p := range []string{".pose/review-runs/rrn-aaaaaaaaaaaaaaaa.json", ".pose/review-runs/rrn-bbbbbbbbbbbbbbbb.json"} {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		run := strings.TrimSuffix(filepath.Base(p), ".json")
		if err := os.WriteFile(full, []byte(`{"run_id":"`+run+`"}`+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := commitRecordsUnder(root, "record a", "batch", posemodel.ReviewRun{RunID: "rrn-aaaaaaaaaaaaaaaa"}); err != nil {
		t.Fatal(err)
	}
	if got := fixtureGit(t, root, "show", "--name-only", "--format=", "HEAD"); got != ".pose/review-runs/rrn-aaaaaaaaaaaaaaaa.json" {
		t.Fatalf("N3: the member's commit holds %q", got)
	}
}

// Batch round 31, Read6: the batch's split does not decode a JSON record
// past the 4 MiB owner-match bound; it stays a candidate the match judges
// by its run's name.
func TestTheBatchSplitDoesNotDecodeAnOversizedRecord(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root reads unreadable files")
	}
	dir := commitFixtureRepo(t)
	rel := ".pose/review-runs/rrn-cccccccccccccccc.json"
	full := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, make([]byte, batchRecordMatchLimit+1), 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(full, 0o644) })
	// Unreadable on purpose: a decode would fail and leave it out.
	records, _ := splitReviewRecordsWithin(dir, []string{rel}, batchRecordMatchLimit)
	if !slices.Equal(records, []string{rel}) {
		t.Fatalf("Read6: the oversized record was read before the owner match: %v", records)
	}
	kept, unresolved := recordsOfRunsChecked(dir, records, []posemodel.ReviewRun{{RunID: "rrn-cccccccccccccccc"}})
	if !slices.Equal(kept, []string{rel}) || len(unresolved) != 0 {
		t.Fatalf("a record named by its run was not kept by name: %v %v", kept, unresolved)
	}
}

// Batch round 32, N10: a member's record commit decodes no record past the
// 4 MiB owner-match bound, not even in a first, wider split.
func TestAMembersRecordCommitDoesNotDecodeAnOversizedRecord(t *testing.T) {
	root := commitFixtureRepo(t)
	rel := ".pose/review-runs/rrn-dddddddddddddddd.json"
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	pad := strings.Repeat(" ", batchRecordMatchLimit)
	if err := os.WriteFile(full, []byte(`{"run_id":"rrn-dddddddddddddddd"`+pad+"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	decoded := []string{}
	previous := reviewRecordDecoded
	reviewRecordDecoded = func(p string) { decoded = append(decoded, p) }
	t.Cleanup(func() { reviewRecordDecoded = previous })
	if _, err := commitRecordsUnder(root, "record d", "batch", posemodel.ReviewRun{RunID: "rrn-dddddddddddddddd"}); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(decoded, rel) {
		t.Fatalf("N10: the oversized record was decoded before the owner match: %v", decoded)
	}
	if got := fixtureGit(t, root, "show", "--name-only", "--format=", "HEAD"); got != rel {
		t.Fatalf("the member's record was not committed by its run's name: %q", got)
	}
}

// Batch round 32, runs N12: an oversized record kept by its run's name is
// still decoded, after the match, before it is committed: one cut short,
// one that is not an object, or one holding two documents is refused.
func TestAnOversizedRecordIsValidatedBeforeItsCommit(t *testing.T) {
	t.Parallel()
	root := commitFixtureRepo(t)
	rel := ".pose/review-runs/rrn-eeeeeeeeeeeeeeee.json"
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	pad := strings.Repeat(" ", batchRecordMatchLimit)
	for _, body := range []string{`{"run_id":"rrn-eeeeeeeeeeeeeeee"` + pad, `["rrn-eeeeeeeeeeeeeeee"` + pad + "]\n", `{"run_id":"rrn-eeeeeeeeeeeeeeee"}` + pad + "{}\n"} {
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := commitRecordsUnder(root, "record e", "batch", posemodel.ReviewRun{RunID: "rrn-eeeeeeeeeeeeeeee"}); err == nil {
			t.Fatalf("N12: a malformed oversized record was committed: %.40q", body)
		}
	}
}
