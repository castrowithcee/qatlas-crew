//go:build windows

package proto

import (
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const pipePrefix = `\\.\pipe\`

// Listen creates a named pipe whose access list holds only this user's SID.
func Listen(name string) (Listener, error) {
	sid, err := currentSID()
	if err != nil {
		return nil, err
	}
	return listenPipe(name, sid)
}

// Dial connects to a pipe served by this user.
func Dial(name string) (io.ReadWriteCloser, error) {
	sid, err := currentSID()
	if err != nil {
		return nil, err
	}
	return dialPipe(name, sid)
}

func currentSID() (*windows.SID, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	return u.User.Sid, nil
}

// processSID returns the user of a process.
func processSID(pid uint32) (*windows.SID, error) {
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(p)
	var tok windows.Token
	if err := windows.OpenProcessToken(p, windows.TOKEN_QUERY, &tok); err != nil {
		return nil, err
	}
	defer tok.Close()
	u, err := tok.GetTokenUser()
	if err != nil {
		return nil, err
	}
	return u.User.Sid, nil
}

type pipeListener struct {
	name string
	sid  *windows.SID
	sa   *windows.SecurityAttributes

	mu      sync.Mutex
	pending windows.Handle // instance waiting for a client
	first   bool
	closed  bool
}

// listenPipe accepts only clients whose SID equals sid, and only sid may open the pipe.
func listenPipe(name string, sid *windows.SID) (Listener, error) {
	if name == "" || strings.ContainsAny(name, `\/`) {
		return nil, fmt.Errorf("proto: invalid pipe name %q", name)
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;;GA;;;" + sid.String() + ")")
	if err != nil {
		return nil, err
	}
	sa := &windows.SecurityAttributes{SecurityDescriptor: sd, Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{}))}
	l := &pipeListener{name: pipePrefix + name, sid: sid, sa: sa, first: true}
	h, err := l.newInstance()
	if err != nil {
		return nil, err
	}
	l.pending = h
	return l, nil
}

func (l *pipeListener) newInstance() (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(l.name)
	if err != nil {
		return 0, err
	}
	flags := uint32(windows.PIPE_ACCESS_DUPLEX | windows.FILE_FLAG_OVERLAPPED)
	if l.first {
		// Fails when another process already owns this pipe name.
		flags |= windows.FILE_FLAG_FIRST_PIPE_INSTANCE
	}
	h, err := windows.CreateNamedPipe(name, flags,
		windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_WAIT|windows.PIPE_REJECT_REMOTE_CLIENTS,
		windows.PIPE_UNLIMITED_INSTANCES, 64<<10, 64<<10, 0, l.sa)
	l.first = false
	return h, err
}

func (l *pipeListener) Accept() (io.ReadWriteCloser, error) {
	for {
		l.mu.Lock()
		if l.closed {
			l.mu.Unlock()
			return nil, net.ErrClosed
		}
		h := l.pending
		l.mu.Unlock()
		err := connectPipe(h)
		l.mu.Lock()
		closed := l.closed
		if err == nil && !closed {
			l.pending, err = l.newInstance()
		}
		l.mu.Unlock()
		if closed {
			return nil, net.ErrClosed
		}
		if err != nil {
			_ = windows.CloseHandle(h)
			return nil, err
		}
		if l.clientAllowed(h) {
			return &pipeConn{h: h}, nil
		}
		_ = windows.DisconnectNamedPipe(h)
		_ = windows.CloseHandle(h)
	}
}

// clientAllowed compares the user of the connected client process with the expected SID.
func (l *pipeListener) clientAllowed(h windows.Handle) bool {
	var pid uint32
	if windows.GetNamedPipeClientProcessId(h, &pid) != nil {
		return false
	}
	sid, err := processSID(pid)
	return err == nil && windows.EqualSid(sid, l.sid)
}

func (l *pipeListener) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	l.closed = true
	_ = windows.CancelIoEx(l.pending, nil)
	return windows.CloseHandle(l.pending)
}

// overlapped runs one overlapped call and waits for it.
func overlapped(h windows.Handle, start func(*windows.Overlapped) error) (uint32, error) {
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(ev)
	ov := &windows.Overlapped{HEvent: ev}
	if err := start(ov); err != nil && err != windows.ERROR_IO_PENDING {
		return 0, err
	}
	var n uint32
	err = windows.GetOverlappedResult(h, ov, &n, true)
	return n, err
}

func connectPipe(h windows.Handle) error {
	_, err := overlapped(h, func(ov *windows.Overlapped) error { return windows.ConnectNamedPipe(h, ov) })
	if err == windows.ERROR_PIPE_CONNECTED || err == windows.ERROR_NO_DATA {
		return nil // the client came, and may have left again, before we waited
	}
	return err
}

// pipeConn is one end of a connected pipe.
type pipeConn struct {
	h    windows.Handle
	once sync.Once
}

func (p *pipeConn) Read(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	n, err := overlapped(p.h, func(ov *windows.Overlapped) error { return windows.ReadFile(p.h, b, nil, ov) })
	return int(n), mapPipeErr(err)
}

func (p *pipeConn) Write(b []byte) (int, error) {
	total := 0
	for total < len(b) {
		chunk := b[total:]
		n, err := overlapped(p.h, func(ov *windows.Overlapped) error { return windows.WriteFile(p.h, chunk, nil, ov) })
		total += int(n)
		if err != nil {
			return total, mapPipeErr(err)
		}
	}
	return total, nil
}

func mapPipeErr(err error) error {
	switch {
	case errors.Is(err, windows.ERROR_BROKEN_PIPE), errors.Is(err, windows.ERROR_PIPE_NOT_CONNECTED), errors.Is(err, windows.ERROR_NO_DATA):
		return io.EOF
	case errors.Is(err, windows.ERROR_OPERATION_ABORTED):
		return net.ErrClosed
	}
	return err
}

func (p *pipeConn) Close() error {
	var err error
	p.once.Do(func() {
		_ = windows.CancelIoEx(p.h, nil) // wakes a blocked Read or Write
		err = windows.CloseHandle(p.h)
	})
	return err
}

func dialPipe(name string, sid *windows.SID) (io.ReadWriteCloser, error) {
	if name == "" || strings.ContainsAny(name, `\/`) {
		return nil, fmt.Errorf("proto: invalid pipe name %q", name)
	}
	full, err := windows.UTF16PtrFromString(pipePrefix + name)
	if err != nil {
		return nil, err
	}
	for try := 0; ; try++ {
		h, err := windows.CreateFile(full, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil,
			windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED|windows.SECURITY_SQOS_PRESENT|windows.SECURITY_ANONYMOUS, 0)
		if err == nil {
			return checkServer(h, sid)
		}
		if err != windows.ERROR_PIPE_BUSY || try >= 20 {
			return nil, err
		}
		waitNamedPipe(full, 500) // all instances busy: wait for a free one
	}
}

var procWaitNamedPipe = windows.NewLazySystemDLL("kernel32.dll").NewProc("WaitNamedPipeW")

// waitNamedPipe waits up to ms milliseconds for a free pipe instance.
func waitNamedPipe(name *uint16, ms uint32) {
	_, _, _ = procWaitNamedPipe.Call(uintptr(unsafe.Pointer(name)), uintptr(ms))
}

// checkServer makes sure the pipe server runs as the expected user.
func checkServer(h windows.Handle, sid *windows.SID) (io.ReadWriteCloser, error) {
	var pid uint32
	err := windows.GetNamedPipeServerProcessId(h, &pid)
	if err == nil {
		var got *windows.SID
		if got, err = processSID(pid); err == nil && !windows.EqualSid(got, sid) {
			err = errors.New("proto: pipe server belongs to another user")
		}
	}
	if err != nil {
		_ = windows.CloseHandle(h)
		return nil, err
	}
	return &pipeConn{h: h}, nil
}
