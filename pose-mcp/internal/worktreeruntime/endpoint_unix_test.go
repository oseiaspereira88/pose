//go:build !windows

package worktreeruntime

import (
	"context"
	"errors"
	"net"
	"os"
	"testing"
)

// R2: the directory and the endpoint are the user's alone; a link, a loose mode or a file
// that is not a socket is refused, and a stale socket is replaced.
func TestTheEndpointIsProtectedAndAStaleOneIsReplaced(t *testing.T) {
	skipUnsupported(t)
	id := identity(t, repo(t), "7.4.1")
	dir := shortDir(t)
	if err := EnsureDir(dir); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(dir); info.Mode().Perm() != 0o700 {
		t.Fatalf("the directory mode is %o", info.Mode().Perm())
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var unsafe *UnsafeError
	if err := EnsureDir(dir); !errors.As(err, &unsafe) {
		t.Fatalf("a directory open to others was accepted: %v", err)
	}
	_ = os.Chmod(dir, 0o700)
	link := dir + "-link"
	if err := os.Symlink(dir, link); err == nil {
		if err := EnsureDir(link); !errors.As(err, &unsafe) {
			t.Fatalf("a symlinked directory was accepted: %v", err)
		}
	}
	path := SocketPath(dir, id)
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Serve(context.Background(), Options{Identity: id, Dir: dir}); !errors.As(err, &unsafe) {
		t.Fatalf("a regular file where the socket goes was replaced: %v", err)
	}
	os.Remove(path)
	// A socket nobody answers on is stale: Serve takes the name over.
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	l.(*net.UnixListener).SetUnlinkOnClose(false)
	l.Close()
	if _, err := (Client{Identity: id, Dir: dir}).Status(context.Background()); !errors.Is(err, ErrNoRuntime) {
		t.Fatalf("a stale endpoint is not 'no runtime': %v", err)
	}
	cancel, done := start(t, id, dir, 0)
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the socket mode: %v %v", info, err)
	}
	if err := Serve(context.Background(), Options{Identity: id, Dir: dir}); !errors.Is(err, ErrAlreadyServed) {
		t.Fatalf("a second runtime for the same worktree started: %v", err)
	}
	cancel()
	<-done
	if _, err := os.Lstat(path); err == nil {
		t.Fatal("the endpoint was left behind")
	}
}

// G6: a runtime that exits after a successor took its name removes nothing: the endpoint it
// finds is not the inode it created.
func TestARuntimeThatOutlivesItsEndpointRemovesOnlyItsOwn(t *testing.T) {
	skipUnsupported(t)
	id := identity(t, repo(t), "7.4.1")
	dir := shortDir(t)
	cancel, done := start(t, id, dir, 0)
	path := SocketPath(dir, id)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	successor, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer successor.Close()
	cancel()
	<-done
	if _, err := os.Lstat(path); err != nil {
		t.Fatalf("the exiting runtime removed the endpoint of its successor: %v", err)
	}
}
