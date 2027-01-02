package cli

import (
	valcap "github.com/harne8/pose-mcp/internal/validate"

	"os"
	"runtime"
	"testing"
)

func TestCheckWorkerCountDefaultsToCoresAndClamps(t *testing.T) {
	t.Setenv("POSE_CHECK_WORKERS", "")
	cores := runtime.NumCPU()
	ampleCheckMemory(t)
	if got := checkWorkerCount(cores * 4); got != cores {
		t.Errorf("default = %d, want the core count %d", got, cores)
	}
	// Never more workers than items, and never fewer than one.
	if got := checkWorkerCount(3); got != min(3, cores) {
		t.Errorf("with 3 items = %d, want %d", got, min(3, cores))
	}
	if got := checkWorkerCount(1); got != 1 {
		t.Errorf("with 1 item = %d, want 1", got)
	}
}

func TestCheckWorkerCountOverride(t *testing.T) {
	for _, tc := range []struct {
		value string
		items int
		want  int
	}{
		{"1", 100, 1},
		{"4", 100, 4},
		{"64", 100, 64},
		{"64", 5, 5}, // still clamped by the item count
	} {
		t.Run(tc.value+"/"+itoaForTest(tc.items), func(t *testing.T) {
			t.Setenv("POSE_CHECK_WORKERS", tc.value)
			if got := checkWorkerCount(tc.items); got != tc.want {
				t.Errorf("POSE_CHECK_WORKERS=%s with %d items = %d, want %d", tc.value, tc.items, got, tc.want)
			}
		})
	}
}

// A gate is the wrong place to fail over an environment variable, so a value that
// makes no sense is ignored and the default stands.
func TestCheckWorkerCountIgnoresUnusableValues(t *testing.T) {
	cores := runtime.NumCPU()
	ampleCheckMemory(t)
	for _, value := range []string{"0", "-4", "many", "8.5", " ", "1e3"} {
		t.Setenv("POSE_CHECK_WORKERS", value)
		if got := checkWorkerCount(cores * 4); got != cores {
			t.Errorf("POSE_CHECK_WORKERS=%q = %d, want the default %d", value, got, cores)
		}
	}
	// A value with surrounding whitespace is still a number.
	t.Setenv("POSE_CHECK_WORKERS", "  6 ")
	if got := checkWorkerCount(100); got != 6 {
		t.Errorf("padded value = %d, want 6", got)
	}
}

func itoaForTest(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	return digits
}

// Spec pose-machine-use-settings R3: a fixed machine.jobs bounds the check's
// workers; POSE_CHECK_WORKERS still wins.
func TestCheckWorkersFollowAFixedMachineJobs(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(root+"/.pose/policy", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root+"/.pose/policy/settings.json", []byte(`{"schema_version":1,"values":{"machine.jobs":2}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("POSE_CHECK_WORKERS", "")
	if got := checkWorkerCountIn(root, 100); got != 2 {
		t.Fatalf("machine.jobs=2 gave %d workers", got)
	}
	t.Setenv("POSE_CHECK_WORKERS", "3")
	if got := checkWorkerCountIn(root, 100); got != 3 {
		t.Fatalf("POSE_CHECK_WORKERS did not win: %d", got)
	}
}

func TestAllValidationJobsUsesEveryCoreTheMemoryAllows(t *testing.T) {
	t.Parallel()
	gib := uint64(1 << 30)
	if got := valcap.AllJobs(valcap.Resources{CPUs: 16, Memory: 30 * gib, MemoryKnown: true}); got != 16 {
		t.Fatalf("16 cores and 30 GiB: %d", got)
	}
	if got := valcap.AllJobs(valcap.Resources{CPUs: 16, Memory: 6 * gib, MemoryKnown: true}); got != 4 {
		t.Fatalf("memory bound: %d", got)
	}
	// Unknown memory is as conservative as auto (batch review F1).
	if got := valcap.AllJobs(valcap.Resources{CPUs: 16}); got != 4 {
		t.Fatalf("unknown memory: %d", got)
	}
}

// ampleCheckMemory gives the check memory for every core, so the default is
// the core count (spec pose-check-workers-fit-memory bounds it by memory).
func ampleCheckMemory(t *testing.T) {
	t.Helper()
	old := checkResources
	checkResources = func() valcap.Resources {
		// Enough for every core whatever the host (batch round 34, F3).
		return valcap.Resources{CPUs: float64(runtime.NumCPU()), Memory: uint64(runtime.NumCPU()+1) * checkWorkerMemory, MemoryKnown: true}
	}
	t.Cleanup(func() { checkResources = old })
}
