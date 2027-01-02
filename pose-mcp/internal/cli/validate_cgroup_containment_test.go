package cli

import (
	valcap "github.com/harne8/pose-mcp/internal/validate"

	"os"
	"testing"
)

// Batch round 15, machine-use CgroupMembershipContainment: a membership that
// climbs out of the mounted hierarchy leaves the budget unresolved, and the
// path outside it is never read.
func TestACgroupMembershipOutsideTheMountIsUnresolved(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"/proc/meminfo":              "MemAvailable: 67108864 kB\n",
		"/proc/self/mountinfo":       "30 20 0:26 / /sys/fs/cgroup rw - cgroup2 cgroup2 rw\n",
		"/proc/self/cgroup":          "0::/../outside\n",
		"/sys/fs/outside/memory.max": "1073741824",
	}
	readOutside := false
	read := func(path string) ([]byte, error) {
		if path == "/sys/fs/cgroup/../outside/memory.max" || path == "/sys/fs/outside/memory.max" {
			readOutside = true
		}
		if v, ok := files[path]; ok {
			return []byte(v), nil
		}
		return nil, os.ErrNotExist
	}
	got := valcap.EffectiveResources(read, 64)
	if !got.Unresolved || readOutside {
		t.Fatalf("a membership outside the hierarchy was joined onto the mount: unresolved=%v read=%v", got.Unresolved, readOutside)
	}
}
