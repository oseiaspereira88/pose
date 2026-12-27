//go:build !windows

package worktreeruntime

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"time"
)

// EnsureDir creates dir (one level, mode 0700) when it is absent and checks it is a real
// directory, owned by the user and closed to group and others.
func EnsureDir(dir string) error {
	if !Supported() {
		return ErrUnsupported
	}
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
		info, err = os.Lstat(dir)
	}
	if err != nil {
		return err
	}
	return checkDir(dir, info)
}

func checkDir(dir string, info os.FileInfo) error {
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		return &UnsafeError{dir, "it is a symbolic link"}
	case !info.IsDir():
		return &UnsafeError{dir, "it is not a directory"}
	case info.Mode().Perm()&0o077 != 0:
		return &UnsafeError{dir, fmt.Sprintf("its mode %o lets group or others in", info.Mode().Perm())}
	}
	if uid, ok := fileOwnerUID(info); ok && int(uid) != os.Getuid() {
		return &UnsafeError{dir, fmt.Sprintf("it is owned by uid %d, not %d", uid, os.Getuid())}
	}
	return nil
}

// checkSocket is the check of an endpoint before it is dialled or replaced: a socket owned
// by the user, not a link or a file someone put there.
func checkSocket(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSocket == 0 {
		return nil, &UnsafeError{path, "it is not a socket"}
	}
	if uid, ok := fileOwnerUID(info); ok && int(uid) != os.Getuid() {
		return nil, &UnsafeError{path, fmt.Sprintf("it is owned by uid %d, not %d", uid, os.Getuid())}
	}
	return info, nil
}

func serveEndpoint(ctx context.Context, opts Options) error {
	if err := EnsureDir(opts.Dir); err != nil {
		return err
	}
	path := SocketPath(opts.Dir, opts.Identity)
	// One lock per endpoint, held for the life of the runtime: of two concurrent starts only
	// one holds it, so only the holder checks for, replaces or removes the socket.
	unlock, err := lockEndpoint(path + ".lock")
	if err != nil {
		return err
	}
	defer unlock()
	if err := clearStale(path); err != nil {
		return err
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	// The listener would unlink the path on close whatever is there by then; the guard below
	// removes it only if it is still ours.
	if ul, ok := listener.(*net.UnixListener); ok {
		ul.SetUnlinkOnClose(false)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		listener.Close()
		return err
	}
	ours, _ := os.Lstat(path)
	// The endpoint is removed only if it is still the one this process created.
	defer func() {
		if now, err := os.Lstat(path); err == nil && ours != nil && os.SameFile(ours, now) {
			os.Remove(path)
		}
	}()
	return serveListener(ctx, opts, listener)
}

// clearStale removes an endpoint nobody answers on, and refuses one somebody does or one
// that is not a socket of the user.
func clearStale(path string) error {
	if _, err := checkSocket(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	conn, err := net.DialTimeout("unix", path, time.Second)
	if err == nil {
		conn.Close()
		return ErrAlreadyServed
	}
	return os.Remove(path)
}

func (c Client) dialEndpoint(ctx context.Context) (net.Conn, error) {
	if info, err := os.Lstat(c.Dir); err == nil {
		if err := checkDir(c.Dir, info); err != nil {
			return nil, err
		}
	} else if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNoRuntime
	} else {
		return nil, err
	}
	path := SocketPath(c.Dir, c.Identity)
	if _, err := checkSocket(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNoRuntime
		}
		return nil, err
	}
	dialer := net.Dialer{Timeout: 2 * time.Second}
	conn, err := dialer.DialContext(ctx, "unix", path)
	if err != nil {
		// Nobody answers: a stale endpoint is no runtime.
		return nil, ErrNoRuntime
	}

	if !trustedPeer(conn) {
		conn.Close()
		return nil, &UnsafeError{path, "the process that answers is not the user's"}
	}
	return conn, nil
}
func trustedPeer(conn net.Conn) bool {
	uc, ok := conn.(*net.UnixConn)
	if !ok {
		return false
	}
	uid, err := peerUID(uc)
	return err == nil && int(uid) == os.Getuid()
}
