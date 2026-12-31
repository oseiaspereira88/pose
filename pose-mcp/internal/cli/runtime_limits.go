package cli

import (
	"fmt"
	"github.com/harne8/pose-mcp/internal/worktreeruntime"
	"io"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Resource controls are opt-in. Each lane supplies the template for one
// fresh child cgroup per command, including any Git processes it starts.
type resourceConfig struct {
	parent       string
	heavy, short map[string]string
}

func (c *resourceConfig) parse(flag, value string) error {
	if flag == "--cgroup-parent" {
		if !filepath.IsAbs(value) || c.parent != "" {
			return fmt.Errorf("expected one absolute cgroup parent")
		}
		c.parent = value
		return nil
	}
	lane, key, ok := strings.Cut(strings.TrimPrefix(flag, "--"), "-")
	if !ok || !strings.HasPrefix(flag, "--") || lane != "heavy" && lane != "short" {
		return fmt.Errorf("unknown argument %s", flag)
	}
	target := &c.heavy
	if lane == "short" {
		target = &c.short
	}
	if *target == nil {
		*target = map[string]string{}
	}
	if (*target)[key] != "" {
		return fmt.Errorf("duplicate %s", flag)
	}
	switch key {
	case "cpus":
		if !validCPUList(value) {
			return fmt.Errorf("invalid CPU list for %s", flag)
		}
	case "io-max":
		if !validIOMax(value) {
			return fmt.Errorf("invalid io.max for %s", flag)
		}
	case "cpu-millis", "memory-mib":
		n, e := strconv.ParseUint(value, 10, 32)
		if e != nil || n == 0 || n > 1<<20 || key == "cpu-millis" && n < 10 {
			return fmt.Errorf("invalid limit for %s", flag)
		}
	default:
		return fmt.Errorf("unknown argument %s", flag)
	}
	(*target)[key] = value
	return nil
}

func (c resourceConfig) flags() []string {
	var args []string
	if c.parent != "" {
		args = append(args, "--cgroup-parent", c.parent)
	}
	for _, lane := range []string{"heavy", "short"} {
		values := c.heavy
		if lane == "short" {
			values = c.short
		}
		keys := []string{}
		for k := range values {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			args = append(args, "--"+lane+"-"+k, values[k])
		}
	}
	return args
}

type laneLimits struct {
	parent string
	mu     sync.Mutex
	status worktreeruntime.ResourceStatus
}

func (l *laneLimits) init(parent string, values map[string]string) {
	if parent == "" {
		parent = "/sys/fs/cgroup"
	}
	l.parent = parent
	l.status = worktreeruntime.ResourceStatus{Configured: values, Supported: cgroupSupported(parent)}
	if l.configured() {
		l.status.Detail = "no command started with these limits"
	}
}
func (l *laneLimits) configured() bool { return len(l.status.Configured) > 0 }
func (l *laneLimits) snapshot() worktreeruntime.ResourceStatus {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.status
}
func (h *hostedLanes) resources() map[string]worktreeruntime.ResourceStatus {
	return map[string]worktreeruntime.ResourceStatus{"heavy": h.heavy.limits.snapshot(), "short": h.short.limits.snapshot()}
}
func (l *laneLimits) record(effective bool, detail string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.status.Effective = effective
	l.status.Detail = detail
}

func (l *laneLimits) run(args []string, out, errb io.Writer) int {
	code, err := l.runChild(args, out, errb)
	if err != nil {
		l.record(false, err.Error())
		writeContractLine(errb, fmt.Sprintf("pose: cannot enforce hosted command limits: %v", err))
		return 1
	}
	return code
}

// Require canonical, disjoint ranges so the effective mask returned by the
// kernel can be compared exactly without expanding a user-supplied range.
func validCPUList(value string) bool {
	if len(value) > 1024 {
		return false
	}
	previous := -2
	for _, part := range strings.Split(value, ",") {
		left, right, rangeSet := strings.Cut(part, "-")
		start, err := strconv.Atoi(left)
		if err != nil || start <= previous+1 || start > 1<<20 || strconv.Itoa(start) != left {
			return false
		}
		previous = start
		if rangeSet {
			end, err := strconv.Atoi(right)
			if err != nil || end <= start || end > 1<<20 || strconv.Itoa(end) != right {
				return false
			}
			previous = end
		}
	}
	return true
}

func validIOMax(value string) bool {
	if len(value) > 256 {
		return false
	}
	fields := strings.Split(value, " ")
	if len(fields) < 2 {
		return false
	}
	major, minor, ok := strings.Cut(fields[0], ":")
	if !ok {
		return false
	}
	for _, part := range []string{major, minor} {
		n, e := strconv.ParseUint(part, 10, 32)
		if e != nil || strconv.FormatUint(n, 10) != part {
			return false
		}
	}
	seen := map[string]bool{}
	for _, field := range fields[1:] {
		key, raw, _ := strings.Cut(field, "=")
		switch key {
		case "rbps", "wbps", "riops", "wiops":
		default:
			return false
		}
		n, e := strconv.ParseUint(raw, 10, 63)
		if e != nil || n == 0 || strconv.FormatUint(n, 10) != raw || seen[key] {
			return false
		}
		seen[key] = true
	}
	return true
}
