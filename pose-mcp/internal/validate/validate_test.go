package validate

import (
	"context"
	"encoding/json"
	"os"
	"sync/atomic"
	"testing"
)

func TestMatrixSelectionBoundaries(t *testing.T) {
	m, err := Parse[struct{}, struct{}]([]byte(`{"stacks":{"go":{"checks":[{"name":"base"}]}},"moduleOverrides":{"app":{"stack":"go","checks":[{"name":"extra"}]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	mod := Module{Rel: "app", Stack: "node"}
	if _, _, ok := Select(mod, m, "node", ""); ok {
		t.Fatal("selected wrong stack")
	}
	stack, checks, ok := Select(mod, m, "go", "app")
	if !ok || stack != "go" || len(checks) != 2 || checks[1].Name != "extra" {
		t.Fatal(stack, checks)
	}
	checks[0].Name = "changed"
	if m.Stacks["go"].Checks[0].Name != "base" {
		t.Fatal("mutated matrix")
	}
	if SkipReason(t.TempDir(), When{FileExists: "../unsafe"}) == "" {
		t.Fatal("escaped module")
	}
}
func TestDispatchDeferredAndCancelled(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		ctx, cancel := context.WithCancel(context.Background())
		if cancelled {
			cancel()
		}
		var finished, executed, refused atomic.Int32
		Dispatch(ctx, []int{1, 2, 3}, 2, Hooks[int, int]{
			Eligible: func(int) bool { return true }, Plain: func(i int) bool { return i == 3 },
			SetRecord: func(int, string, *os.Root) {}, Exclusive: func(i int) bool { return i == 2 },
			Ready: func(int) bool { return true }, Execute: func(int) { executed.Add(1) },
			Finish: func(int) { finished.Add(1) }, Cancel: func(int) { refused.Add(1) },
			Coverage: func([]int) int { return int(executed.Load()) }, Derived: func(i, n int) bool { return i == 3 && n == 2 },
		})
		cancel()
		if finished.Load() != 3 || (cancelled && (refused.Load() != 3 || executed.Load() != 0)) || (!cancelled && (refused.Load() != 0 || executed.Load() != 2)) {
			t.Fatal(finished.Load(), refused.Load(), executed.Load())
		}
	}
}

func TestMutationTestWireName(t *testing.T) {
	type selector struct {
		Program string `json:"program"`
	}
	matrix, err := Parse[selector, struct{}]([]byte(`{"moduleOverrides":{"app":{"mutationTest":{"program":"go"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if test := matrix.ModuleOverrides["app"].MutationTest; test == nil || test.Program != "go" {
		t.Fatalf("mutationTest missing from override: %+v", test)
	}
	raw, err := json.Marshal(matrix.ModuleOverrides["app"])
	if err != nil {
		t.Fatal(err)
	}
	var encoded map[string]json.RawMessage
	if err := json.Unmarshal(raw, &encoded); err != nil || encoded["mutationTest"] == nil || encoded["M"] != nil {
		t.Fatalf("unexpected override %s (%v)", raw, err)
	}
}
