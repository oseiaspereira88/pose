package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/harne8/pose-mcp/internal/pose"
)

// Bound only the diagnostic stream created for this detached invocation.
// Never reopen a previous log for writing or touch a session, continuation
// or review transcript. Keep the prefix live and rotate the tail in memory
// until the owner returns, including error exits.
const supervisorLogLimit = 1 << 20
const supervisorGap = "\n[pose: supervisor log truncated]\n"

type supervisorLog struct {
	mu      sync.Mutex
	out     *os.File
	path    string
	prefix  int
	written int64
	tail    []byte
	next    int
	skipped bool
	ended   bool
}

func ownedSupervisorLog(stdout, stderr io.Writer) *supervisorLog {
	handback := os.Getenv(delegateHandback)
	if !strings.HasSuffix(handback, ".handback") {
		return nil
	}
	name := strings.TrimSuffix(handback, ".handback") + ".log"
	if !filepath.IsAbs(name) {
		return nil
	}
	info, err := os.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() != 0 {
		return nil
	}
	for _, w := range []io.Writer{stdout, stderr} {
		f, ok := w.(*os.File)
		if !ok {
			return nil
		}
		st, err := f.Stat()
		if err != nil || !os.SameFile(st, info) || !pose.ExclusiveResidueFile(f) {
			return nil
		}
	}
	return &supervisorLog{out: stdout.(*os.File), path: name, prefix: supervisorLogLimit / 2}
}

// The descriptor can still be exclusive after a rename. Stop as soon as
// its original private name no longer designates the same file.
func (l *supervisorLog) ownsLog() bool {
	named, err := os.Lstat(l.path)
	if err != nil || !named.Mode().IsRegular() || named.Mode().Perm()&0077 != 0 {
		return false
	}
	opened, err := l.out.Stat()
	return err == nil && opened.Size() == l.written && os.SameFile(named, opened) && pose.ExclusiveResidueFile(l.out)
}

func (l *supervisorLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.ended {
		return 0, io.ErrClosedPipe
	}
	total := len(p)
	if n := min(l.prefix, total); n > 0 {
		if !l.ownsLog() {
			l.ended = true
			l.tail = nil
			return 0, os.ErrPermission
		}
		wrote, err := l.out.Write(p[:n])
		l.prefix -= wrote
		l.written += int64(wrote)
		if err != nil {
			return wrote, err
		}
		if wrote != n {
			return wrote, io.ErrShortWrite
		}
		p = p[n:]
	}
	const size = supervisorLogLimit / 2
	if len(l.tail) < size {
		n := min(size-len(l.tail), len(p))
		l.tail = append(l.tail, p[:n]...)
		p = p[n:]
	}
	if len(p) > 0 {
		l.skipped = true
		if len(p) >= size {
			l.next = 0
			p = p[len(p)-size:]
		}
		n := copy(l.tail[l.next:], p)
		copy(l.tail, p[n:])
		l.next = (l.next + len(p)) % size
	}
	return total, nil
}

func (l *supervisorLog) finish() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.ended {
		return
	}
	l.ended = true
	// A second name can appear while the supervisor is running. Do not
	// publish the buffered tail into a file that has become shared.
	if !l.ownsLog() {
		l.tail = nil
		return
	}
	// Reserve the marker only when bytes were actually dropped.
	// The oldest bytes can straddle the wrap point of the ring.
	first, second := l.tail[l.next:], l.tail[:l.next]
	if l.skipped {
		skip := min(len(first), len(supervisorGap))
		first, second = first[skip:], second[len(supervisorGap)-skip:]
	}
	defer func() { l.tail = nil }()
	parts := [][]byte{first, second}
	if l.skipped {
		parts = append([][]byte{[]byte(supervisorGap)}, parts...)
	}
	for _, part := range parts {
		if len(part) == 0 {
			continue
		}
		if !l.ownsLog() {
			return
		}
		n, err := l.out.Write(part)
		l.written += int64(n)
		if err != nil || n != len(part) {
			return
		}
	}
}
