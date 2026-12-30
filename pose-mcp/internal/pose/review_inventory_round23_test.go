package pose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 23, Allowance4Lifecycle: a Store that escaped a finished
// operation does not carry its consumed allowance into the next read.
func TestARetiredOperationsAllowanceIsNotCarried(t *testing.T) {
	var escaped ProjectRead
	if err := WithReviewOperationView(ProjectRead{Root: t.TempDir()}, func(st ProjectRead) { escaped = st }); err != nil {
		t.Fatal(err)
	}
	if escaped.capture.inventory == nil {
		t.Fatal("the operation set no allowance")
	}
	next, err := prepareReviewOperationRead(escaped)
	if err != nil {
		t.Fatal(err)
	}
	if next.capture.inventory != nil {
		t.Fatal("Allowance4Lifecycle: the retired operation's allowance was carried")
	}
}

// Batch round 24, N506: the retired allowance is dropped by the entrypoint
// that binds one, not only by the operation read preparation.
func TestWithReviewInventoryDropsARetiredAllowance(t *testing.T) {
	var escaped ProjectRead
	if err := WithReviewOperationView(ProjectRead{Root: t.TempDir()}, func(st ProjectRead) { escaped = st }); err != nil {
		t.Fatal(err)
	}
	if escaped.capture.inventory == nil || WithReviewInventory(escaped).capture.inventory == escaped.capture.inventory {
		t.Fatal("N506: WithReviewInventory kept the retired operation's allowance")
	}
}

// Batch round 24, N503: outside a governed view, one read of the ledger makes
// one allowance, shared by the record read and the transcript stage.
func TestAStandaloneLedgerReadMakesOneAllowance(t *testing.T) {
	root := t.TempDir()
	for name, read := range map[string]func(ProjectRead) error{
		"scope":   func(s ProjectRead) error { _, _, err := ReviewRuns(s).ReadReviewRunsOfScope("spec:x"); return err },
		"bundle":  func(s ProjectRead) error { _, _, err := ReviewRuns(s).ReadReviewRuns(""); return err },
		"records": func(s ProjectRead) error { _, _, err := ReviewRuns(s).reviewRunRecords(); return err },
	} {
		before := reviewInventoryBudgetsMade.Load()
		if err := read(ProjectRead{Root: root}); err != nil {
			t.Fatal(err)
		}
		if made := reviewInventoryBudgetsMade.Load() - before; made != 1 {
			t.Fatalf("N503 (%s): one standalone read made %d allowances", name, made)
		}
	}
}

// Batch round 24, N501: a replay inside an operation draws from the
// operation's one inventory allowance, not from a counter of its own.
func TestAReplayDrawsFromTheOperationAllowance(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.json"), []byte(`{"k":"v"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WithReviewOperationView(ProjectRead{Root: root}, func(shared ProjectRead) {
		budget := reviewInventory(FilesOrNative(shared.FS), shared.capture.inventory)
		r := ReadClosures(shared).NewInventoryReadClosureReplayer(root)
		defer r.Close()
		before := budget.remaining
		if got := r.replay(ReadClosureItem{Kind: "directory", Path: root}); got == readClosureUnreplayable || got == "error" {
			t.Fatalf("control: %q", got)
		}
		if budget.remaining >= before {
			t.Fatal("N501: the replay was not charged to the operation allowance")
		}
		if r.budget != readClosureReplayBudget {
			t.Fatal("N501: the replay also kept a counter of its own")
		}
	}); err != nil {
		t.Fatal(err)
	}
}

// Batch round 24, N504: the exhaustion message states the effective
// allowance.
func TestTheExhaustionMessageStatesTheSharedAllowance(t *testing.T) {
	if want := "2304 MiB"; reviewInventoryAllowance>>20 != 2304 || !strings.Contains(errReviewLedgerBudget.Error(), want) {
		t.Fatalf("N504: %q does not state %s", errReviewLedgerBudget, want)
	}
}
