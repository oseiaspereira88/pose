//go:build !linux

package cli

import (
	"errors"
	"io"
)

func cgroupSupported(string) bool { return false }
func (*laneLimits) runChild([]string, io.Writer, io.Writer) (int, error) {
	return 1, errors.New("resource limits require delegated Linux cgroup v2")
}
