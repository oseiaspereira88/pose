package pose

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDelegationHistoryInventoryLifetime(t *testing.T) {
	store := ProjectRead{Root: t.TempDir()}
	history := Delegations(store)
	for i := 0; i < 2; i++ {
		before := reviewInventoryBudgetsMade.Load()
		if _, _, err := history.ListDelegationAttempts(); err != nil {
			t.Fatal(err)
		}
		if n := reviewInventoryBudgetsMade.Load() - before; n != 1 {
			t.Fatalf("listing %d created %d allowances, want one", i, n)
		}
	}
	var bound DelegationHistory
	var budget *reviewInventoryBudget
	if err := WithReviewOperationView(store, func(st ProjectRead) {
		bound = Delegations(st)
		budget = st.capture.inventory
		if budget == nil || bound.beginListing().inventory != budget {
			t.Error("listing lost the operation allowance")
		}
	}); err != nil {
		t.Fatal(err)
	}
	if next := bound.beginListing().inventory; next == nil || next == budget {
		t.Fatal("listing reused a retired allowance")
	}
}

func TestReviewReadersRespectPreviewLosses(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	files := NewPreviewFiles(time.Unix(10, 0))
	store := ProjectRead{Root: root, FS: files}
	settings, records := ReviewSettingsFor(store.Root, store.FS), ReviewRecordsFor(store.Root, store.FS)
	for _, rel := range []string{"policy/review.json", "reviews/incomplete.md"} {
		path := InstancePath(root, rel)
		if err := files.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := files.WriteFile(path, []byte("incomplete"), 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("unexpected disk entry %s: %v", path, err)
		}
	}
	if _, err := settings.GetReviewPolicy(); err == nil {
		t.Fatal("invalid preview policy was ignored")
	}
	const scope = "spec:sample"
	read, err := records.ReadReviewAttempts(scope)
	if err != nil || read.Coverage.CompleteFor(scope) || len(read.Coverage.Losses) != 1 {
		t.Fatalf("incomplete preview: %+v, %v", read, err)
	}
	if _, err := records.ListReviewAttempts(scope); err == nil {
		t.Fatal("listing hid incomplete coverage")
	}
	if list, err := (ReviewRecords{Root: root}).ListReviewAttempts(scope); err != nil || len(list) != 0 {
		t.Fatalf("native history: %+v, %v", list, err)
	}
}
