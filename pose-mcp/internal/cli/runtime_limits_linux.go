package cli

import (
	"crypto/rand"
	"errors"
	"fmt"
	"github.com/harne8/pose-mcp/internal/cli/cliout"
	"github.com/harne8/pose-mcp/internal/core"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

func openCgroup(path string) (*os.Root, error) {
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	f, err := root.Open(".")
	if err == nil {
		defer f.Close()
		var stat syscall.Statfs_t
		err = syscall.Fstatfs(int(f.Fd()), &stat)
		if err == nil && stat.Type != 0x63677270 {
			err = errors.New("not a cgroup v2 filesystem")
		}
	}
	if err != nil {
		root.Close()
		return nil, err
	}
	return root, nil
}
func cgroupSupported(path string) bool {
	r, err := openCgroup(path)
	if err != nil {
		return false
	}
	r.Close()
	return true
}

func controlValues(values map[string]string) map[string]string {
	result := map[string]string{}
	if s := values["cpu-millis"]; s != "" {
		n, _ := strconv.ParseInt(s, 10, 64)
		result["cpu.max"] = fmt.Sprintf("%d 100000", n*100)
	}
	if s := values["memory-mib"]; s != "" {
		n, _ := strconv.ParseInt(s, 10, 64)
		result["memory.max"] = strconv.FormatInt(n<<20, 10)
	}
	if s := values["cpus"]; s != "" {
		result["cpuset.cpus"] = s
	}
	if s := values["io-max"]; s != "" {
		result["io.max"] = s
	}
	return result
}

func applyControls(group *os.Root, values map[string]string) error {
	for key, value := range controlValues(values) {
		f, err := group.OpenFile(key, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		_, err = io.WriteString(f, value)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		readKey := key
		if key == "cpuset.cpus" {
			readKey = "cpuset.cpus.effective"
		}
		actual, err := group.ReadFile(readKey)
		if err != nil {
			return err
		}
		if !controlMatches(key, value, string(actual)) {
			return fmt.Errorf("%s did not retain the requested limit", key)
		}
	}
	return nil
}

// clone3 with CLONE_INTO_CGROUP starts the child under the limits. Moving
// a running PID would let startup and its first descendants escape them.
func (l *laneLimits) runChild(args []string, out, errb io.Writer) (int, error) {
	cmd := core.SystemProcesses().NewProcess("/proc/self/exe", args...)
	cmd.Env = append(os.Environ(), "POSE_RUNTIME_CHILD=1", "POSE_CHILD_OUT_TTY="+strconv.FormatBool(cliout.IsTerminal(out)), "POSE_CHILD_ERR_TTY="+strconv.FormatBool(cliout.IsTerminal(errb)))
	cmd.Stdout, cmd.Stderr = &limitedChildOutput{out, maxHostedOutput + 1}, &limitedChildOutput{errb, maxHostedOutput + 1}
	return l.execute(cmd, nil)
}

func (l *laneLimits) execute(cmd *exec.Cmd, measure func(*os.Root)) (code int, failure error) {
	parent, err := openCgroup(l.parent)
	if err != nil {
		return 1, err
	}
	defer parent.Close()
	name := "pose-" + rand.Text()
	if err = parent.Mkdir(name, 0700); err != nil {
		return 1, err
	}
	defer func() {
		if err := parent.Remove(name); err != nil && failure == nil {
			l.record(true, "child ran but its cgroup could not be removed: "+err.Error())
		}
	}()
	group, err := parent.OpenRoot(name)
	if err != nil {
		return 1, err
	}
	defer group.Close()
	if err = applyControls(group, l.status.Configured); err != nil {
		return 1, err
	}
	fd, err := group.Open(".")
	if err != nil {
		return 1, err
	}
	defer fd.Close()
	cmd.SysProcAttr = &syscall.SysProcAttr{UseCgroupFD: true, CgroupFD: int(fd.Fd()), Pdeathsig: syscall.SIGKILL}
	if err = core.SystemProcesses().Start(cmd); err != nil {
		return 1, err
	}
	l.record(true, "last command started in a verified cgroup")
	err = core.SystemProcesses().Wait(cmd)
	if measure != nil {
		measure(group)
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			if exit.ExitCode() >= 0 {
				return exit.ExitCode(), nil
			}
			if cmd.Stderr != nil {
				writeContractLine(cmd.Stderr, fmt.Sprintf("pose: limited child: %v", exit))
			}
			return 1, nil
		}
		return 1, err
	}
	return 0, nil
}

// Keep the overflow sentinel for the transport while draining the child's
// pipes. Its memory limit does not cover the parent's reply buffers.
type limitedChildOutput struct {
	dst       io.Writer
	remaining int
}

func (w *limitedChildOutput) Write(p []byte) (int, error) {
	n := min(len(p), w.remaining)
	if n > 0 {
		if _, err := w.dst.Write(p[:n]); err != nil {
			return 0, err
		}
		w.remaining -= n
	}
	return len(p), nil
}

func controlMatches(key, want, actual string) bool {
	if key != "io.max" {
		return strings.TrimSpace(actual) == want
	}
	// io.max also lists unspecified controls (usually "max") and other devices.
	fields := strings.Fields(want)
	for _, line := range strings.Split(actual, "\n") {
		got := strings.Fields(line)
		if len(got) == 0 || got[0] != fields[0] {
			continue
		}
		values := map[string]string{}
		for _, field := range got[1:] {
			k, v, _ := strings.Cut(field, "=")
			values[k] = v
		}
		for _, field := range fields[1:] {
			k, v, _ := strings.Cut(field, "=")
			if values[k] != v {
				return false
			}
		}
		return true
	}
	return false
}
