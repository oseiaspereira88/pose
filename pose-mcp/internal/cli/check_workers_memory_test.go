package cli

import (
	valcap "github.com/harne8/pose-mcp/internal/validate"

	"os"
	"path/filepath"
	"testing"
)

// The check's default pool fits the memory available: each closeout scope
// keeps the review ledger it judges, and sixteen of them exhausted a 31 GB
// machine, and never below the floor of 8 workers the operator set (spec
// pose-check-workers-fit-memory R1).
func TestTheCheckWorkersFitTheAvailableMemory(t *testing.T) {
	t.Setenv("POSE_CHECK_WORKERS", "")
	cases := []struct {
		name      string
		resources valcap.Resources
		want      int
	}{
		{"memory bounds the cores", valcap.Resources{CPUs: 16, Memory: 21 << 30, MemoryKnown: true}, 10},
		{"the floor is eight workers", valcap.Resources{CPUs: 16, Memory: 9 << 30, MemoryKnown: true}, 8},
		{"fewer cores than the floor", valcap.Resources{CPUs: 4, Memory: 1 << 30, MemoryKnown: true}, 4},
		{"cores bound ample memory", valcap.Resources{CPUs: 16, Memory: 64 << 30, MemoryKnown: true}, 16},
		{"never below the floor", valcap.Resources{CPUs: 16, Memory: 1 << 30, MemoryKnown: true}, 8},
		{"an unknown budget gets the floor", valcap.Resources{CPUs: 16}, 8},
		{"an unresolved cgroup gets the floor", valcap.Resources{CPUs: 16, Memory: 64 << 30, MemoryKnown: true, Unresolved: true}, 8},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			old := checkResources
			checkResources = func() valcap.Resources { return c.resources }
			defer func() { checkResources = old }()
			if got, source := checkWorkerChoice(nil, ""); got != c.want {
				t.Fatalf("workers = %d (%s), want %d", got, source, c.want)
			}
		})
	}
}

// An explicit choice is the operator's: POSE_CHECK_WORKERS and a fixed
// machine.jobs are used as given, past the memory bound (R2).
func TestAnExplicitCheckWorkerChoiceIsKept(t *testing.T) {
	old := checkResources
	checkResources = func() valcap.Resources {
		return valcap.Resources{CPUs: 16, Memory: 1 << 30, MemoryKnown: true}
	}
	defer func() { checkResources = old }()
	t.Setenv("POSE_CHECK_WORKERS", "6")
	if got, source := checkWorkerChoice(nil, ""); got != 6 || source != "POSE_CHECK_WORKERS" {
		t.Fatalf("override: %d %s", got, source)
	}
	t.Setenv("POSE_CHECK_WORKERS", "")
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".pose", "policy"), 0o755); err != nil {
		t.Fatal(err)
	}
	settings := `{"schema_version":1,"values":{"machine.jobs":5}}`
	if err := os.WriteFile(filepath.Join(root, ".pose", "policy", "settings.json"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, source := checkWorkerChoice(nil, root); got != 5 || source != "setting machine.jobs" {
		t.Fatalf("fixed setting: %d %s", got, source)
	}
}

// Batch round 34, F1: the source names the floor whenever the floor raised
// the count, with the floor it applied: a memory that affords no worker
// included, and the core count where it is below 8.
func TestTheWorkerSourceNamesTheFloorItApplied(t *testing.T) {
	t.Parallel()
	const gib = 1 << 30
	if n, source := memoryBoundCheckWorkers(valcap.Resources{CPUs: 16, Memory: 1 * gib, MemoryKnown: true}); n != 8 || source != "default: floor of 8 workers" {
		t.Fatalf("F1: 16 CPUs, 1 GiB: %d %q", n, source)
	}
	if n, source := memoryBoundCheckWorkers(valcap.Resources{CPUs: 4, Memory: 4 * gib, MemoryKnown: true}); n != 4 || source != "default: floor of 4 workers" {
		t.Fatalf("F1: 4 CPUs, 4 GiB: %d %q", n, source)
	}
	if n, source := memoryBoundCheckWorkers(valcap.Resources{CPUs: 4}); n != 4 || source != "default: memory budget unknown" {
		t.Fatalf("F2: 4 CPUs, unknown memory: %d %q", n, source)
	}
}
