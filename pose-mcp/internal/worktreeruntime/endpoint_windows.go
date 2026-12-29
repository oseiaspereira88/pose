package worktreeruntime

import (
	"github.com/harne8/pose-mcp/internal/core"

	"context"
	"errors"
	"net"
	"os"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func Supported() bool { return true }

func ownerSID() (string, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	return u.User.Sid.String(), nil
}

func ownerAttributes(owner string) (*windows.SecurityAttributes, error) {
	sd, err := windows.SecurityDescriptorFromString(pipeSecurity(owner))
	if err != nil {
		return nil, err
	}
	return &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}, nil
}

func lockEndpoint(path string) (func(), error) {
	owner, err := ownerSID()
	if err != nil {
		return nil, err
	}
	sa, err := ownerAttributes(owner)
	if err != nil {
		return nil, err
	}
	name := windows.StringToUTF16Ptr(`Local\` + strings.TrimPrefix(pipeName(owner, path), `\\.\pipe\`))
	h, err := windows.CreateMutex(sa, false, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		windows.CloseHandle(h)
		return nil, ErrAlreadyServed
	}
	if err != nil {
		return nil, err
	}
	return func() { windows.CloseHandle(h) }, nil
}

// Query the process identified by the kernel at the other end. A client
// additionally checks the pipe's owner before writing any command data.
func verifyPipePeer(h windows.Handle, owner string, server bool) error {
	var pid uint32
	var err error
	if server {
		err = windows.GetNamedPipeClientProcessId(h, &pid)
	} else {
		sd, e := windows.GetSecurityInfo(h, windows.SE_KERNEL_OBJECT, windows.OWNER_SECURITY_INFORMATION)
		if e != nil {
			return e
		}
		sid, _, e := sd.Owner()
		if e != nil || sid == nil || !samePipePrincipal(owner, sid.String()) {
			return errors.New("unexpected pipe owner")
		}
		err = windows.GetNamedPipeServerProcessId(h, &pid)
	}
	if err != nil {
		return err
	}
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(p)
	var token windows.Token
	if err = windows.OpenProcessToken(p, windows.TOKEN_QUERY, &token); err != nil {
		return err
	}
	defer token.Close()
	u, err := token.GetTokenUser()
	if err != nil {
		return err
	}
	if !samePipePrincipal(owner, u.User.Sid.String()) {
		return errors.New("unexpected pipe peer SID")
	}
	return nil
}

type pipeAddress string

func (pipeAddress) Network() string  { return "pipe" }
func (a pipeAddress) String() string { return string(a) }

type pipeConn struct {
	*os.File
	addr pipeAddress
}

func (c *pipeConn) LocalAddr() net.Addr  { return c.addr }
func (c *pipeConn) RemoteAddr() net.Addr { return c.addr }
func trustedPeer(conn net.Conn) bool     { _, ok := conn.(*pipeConn); return ok }

// Only authenticated handles are wrapped. NewFile registers an overlapped
// handle with the Go poller. Refuse a handle without deadline support.
func authenticatedPipe(h windows.Handle, path, owner string, server bool) (net.Conn, error) {
	if err := verifyPipePeer(h, owner, server); err != nil {
		windows.CloseHandle(h)
		return nil, &UnsafeError{path, err.Error()}
	}
	f := os.NewFile(uintptr(h), path)
	if err := f.SetDeadline(time.Time{}); err != nil {
		f.Close()
		return nil, err
	}
	return &pipeConn{f, pipeAddress(path)}, nil
}

func (c Client) dialEndpoint(ctx context.Context) (net.Conn, error) {
	owner, err := ownerSID()
	if err != nil {
		return nil, err
	}
	path := pipeName(owner, SocketPath(c.Dir, c.Identity))
	deadline := core.SystemClock().Now().Add(2 * time.Second)
	for {
		h, err := windows.CreateFile(windows.StringToUTF16Ptr(path), windows.GENERIC_READ|windows.GENERIC_WRITE|windows.READ_CONTROL, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED|windows.SECURITY_SQOS_PRESENT|windows.SECURITY_IDENTIFICATION, 0)
		if err == nil {
			return authenticatedPipe(h, path, owner, false)
		}
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			return nil, ErrNoRuntime
		}
		if !errors.Is(err, windows.ERROR_PIPE_BUSY) || core.SystemClock().Now().After(deadline) {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}

type pipeListener struct {
	owner, path string
	mu          sync.Mutex
	closed      bool
	next        windows.Handle
	pending     *windows.Overlapped
}

func (l *pipeListener) Addr() net.Addr { return pipeAddress(l.path) }

func (l *pipeListener) instance(first bool) (windows.Handle, error) {
	sa, err := ownerAttributes(l.owner)
	if err != nil {
		return 0, err
	}
	flags := uint32(windows.PIPE_ACCESS_DUPLEX | windows.FILE_FLAG_OVERLAPPED)
	if first {
		flags |= windows.FILE_FLAG_FIRST_PIPE_INSTANCE
	}
	return windows.CreateNamedPipe(windows.StringToUTF16Ptr(l.path), flags, windows.PIPE_TYPE_BYTE|windows.PIPE_REJECT_REMOTE_CLIENTS, windows.PIPE_UNLIMITED_INSTANCES, 65536, 65536, 0, sa)
}

func (l *pipeListener) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	l.closed = true
	if l.pending != nil {
		// Accept owns the handle until the overlapped call completes.
		return windows.CancelIoEx(l.next, l.pending)
	}
	return windows.CloseHandle(l.next)
}

func (l *pipeListener) acceptOne() (windows.Handle, error) {
	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(event)
	op := &windows.Overlapped{HEvent: event}
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return 0, net.ErrClosed
	}
	h := l.next
	err = windows.ConnectNamedPipe(h, op)
	if errors.Is(err, windows.ERROR_IO_PENDING) {
		l.pending = op
		l.mu.Unlock()
		var n uint32
		err = windows.GetOverlappedResult(h, op, &n, true)
		l.mu.Lock()
		l.pending = nil
	}
	defer l.mu.Unlock()
	if l.closed {
		windows.CloseHandle(h)
		return 0, net.ErrClosed
	}
	// Create the successor while the previous instance still pins the
	// name. Even a disconnected client must not open a name-reuse window.
	next, e := l.instance(false)
	if e != nil {
		return 0, e
	}
	l.next = next
	if err != nil && !errors.Is(err, windows.ERROR_PIPE_CONNECTED) {
		windows.CloseHandle(h)
		return 0, err
	}
	return h, nil
}

func (l *pipeListener) Accept() (net.Conn, error) {
	for {
		h, err := l.acceptOne()
		if errors.Is(err, windows.ERROR_NO_DATA) || errors.Is(err, windows.ERROR_BROKEN_PIPE) {
			continue
		}
		if err != nil {
			return nil, err
		}
		conn, err := authenticatedPipe(h, l.path, l.owner, true)
		var unsafePeer *UnsafeError
		if errors.As(err, &unsafePeer) {
			continue
		}
		return conn, err
	}
}

func serveEndpoint(ctx context.Context, opts Options) error {
	path := SocketPath(opts.Dir, opts.Identity)
	unlock, err := lockEndpoint(path + ".lock")
	if err != nil {
		return err
	}
	defer unlock()
	owner, err := ownerSID()
	if err != nil {
		return err
	}
	listener := &pipeListener{owner: owner, path: pipeName(owner, path)}
	listener.next, err = listener.instance(true)
	if err != nil {
		return err
	}
	defer listener.Close()
	return serveListener(ctx, opts, listener)
}
