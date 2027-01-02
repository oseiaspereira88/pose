package cli

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestRuntimeControlValues(t *testing.T) {
	t.Parallel()
	values := map[string]string{"cpu-millis": "1500", "memory-mib": "128"}
	want := map[string]string{"cpu.max": "150000 100000", "memory.max": "134217728"}
	if got := controlValues(values); !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if applyControls(root, values) == nil {
		t.Fatal("missing controller accepted")
	}
	for name := range want {
		if err := root.WriteFile(name, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := applyControls(root, values); err != nil {
		t.Fatal(err)
	}
}

func TestRuntimeAffinityAndIOReadback(t *testing.T) {
	t.Parallel()
	want := "8:0 rbps=10000 wiops=40"
	actual := "8:1 rbps=1\n8:0 rbps=10000 wbps=max riops=max wiops=40\n"
	if !controlMatches("io.max", want, actual) || controlMatches("io.max", want, "8:0 rbps=10000 wiops=max") || controlMatches("io.max", want, "8:1 rbps=10000 wiops=40") {
		t.Fatal("wrong device or limit")
	}
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for k, v := range map[string]string{"cpuset.cpus": "", "cpuset.cpus.effective": "1", "io.max": ""} {
		if err := root.WriteFile(k, []byte(v), 0600); err != nil {
			t.Fatal(err)
		}
	}
	flags := map[string]string{"cpus": "1-2", "io-max": want}
	if applyControls(root, flags) == nil {
		t.Fatal("partial CPU grant accepted")
	}
	if err := root.WriteFile("cpuset.cpus.effective", []byte("1-2\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := applyControls(root, flags); err != nil {
		t.Fatal(err)
	}
}

func TestRuntimeChildOutputOverflow(t *testing.T) {
	t.Parallel()
	var b bytes.Buffer
	w := limitedChildOutput{&b, 4}
	for _, p := range []string{"abc", "def", "ghi"} {
		if n, err := w.Write([]byte(p)); err != nil || n != len(p) {
			t.Fatal(n, err)
		}
	}
	if b.String() != "abcd" {
		t.Fatal(b.String())
	}
}

// Run on a Linux host with a delegated cgroup and TMPDIR on the named
// device. Demand a full CPU under a 10% quota and verify throttling.
func TestMeasureRuntimeResourceLimits(t *testing.T) {
	t.Parallel()
	if os.Getenv("POSE_LIMIT_FIXTURE_CHILD") == "1" {
		f, err := os.CreateTemp(t.TempDir(), "write")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.Write(bytes.Repeat([]byte{42}, 2<<20)); err != nil {
			t.Fatal(err)
		}
		if err := f.Sync(); err != nil {
			t.Fatal(err)
		}
		end := time.Now().Add(time.Second)
		for time.Now().Before(end) {
		}
		return
	}
	parent := os.Getenv("POSE_TEST_CGROUP_PARENT")
	if parent == "" {
		t.Skip("needs a delegated cgroup v2 parent and POSE_TEST_IO_DEVICE")
	}
	device := os.Getenv("POSE_TEST_IO_DEVICE")
	config, why := parseRuntimeFlags([]string{"--cgroup-parent", parent, "--heavy-cpu-millis", "100", "--heavy-memory-mib", "256", "--heavy-io-max", device + " wbps=1048576"})
	if why != "" {
		t.Fatal(why)
	}
	lane := newHostedLanes(config.admission).heavy
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/proc/self/exe", "-test.run=^TestMeasureRuntimeResourceLimits$")
	cmd.Env = append(os.Environ(), "POSE_LIMIT_FIXTURE_CHILD=1")
	var log bytes.Buffer
	cmd.Stdout, cmd.Stderr = &log, &log
	code, err := lane.limits.execute(cmd, func(group *os.Root) {
		read := func(name string) string {
			b, err := group.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%s %s", name, b)
			return string(b)
		}
		cpu := read("cpu.stat")
		peak := read("memory.peak")
		stats := read("io.stat")
		if !resourceUsageObserved(cpu, peak, stats, device) {
			t.Error("missing CPU throttling, peak memory or charged device writes")
		}
	})
	if err != nil || code != 0 || !lane.limits.snapshot().Effective {
		t.Fatalf("code %d: %v %s", code, err, log.String())
	}
}

func resourceUsageObserved(cpu, peak, stats, device string) bool {
	positive := func(raw string) bool {
		n, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
		return err == nil && n > 0
	}
	values := map[string]string{}
	for _, line := range strings.Split(cpu, "\n") {
		if fields := strings.Fields(line); len(fields) == 2 {
			values[fields[0]] = fields[1]
		}
	}
	if !positive(values["usage_usec"]) || !positive(values["nr_throttled"]) || !positive(peak) {
		return false
	}
	for _, line := range strings.Split(stats, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] != device {
			continue
		}
		for _, field := range fields[1:] {
			if raw, ok := strings.CutPrefix(field, "wbytes="); ok && positive(raw) {
				return true
			}
		}
	}
	return false
}

func TestRuntimeMeasurementRequiresThrottlingAndDeviceWrites(t *testing.T) {
	t.Parallel()
	cpu := "usage_usec 100\nnr_throttled 3\n"
	io := "8:1 rbytes=0 wbytes=1234\n"
	if !resourceUsageObserved(cpu, "4096", io, "8:1") || resourceUsageObserved(cpu, "4096", io, "8:0") || resourceUsageObserved("usage_usec 100", "4096", io, "8:1") || resourceUsageObserved(cpu, "0", io, "8:1") {
		t.Fatal("invalid measurement disposition")
	}
}
