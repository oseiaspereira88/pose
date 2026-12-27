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
		fmt.Fprintln(errb, "pose: cannot enforce hosted command limits:", err)
		return 1
	}
	return code
}
