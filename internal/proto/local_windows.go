//go:build windows

package proto

import (
	"errors"
	"fmt"
	"io"
	"net"
	"runtime"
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
	pending *pipeConn // instance waiting for a client, nil if the last could not be made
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
	if l.pending, err = l.newInstance(); err != nil {
		return nil, err
	}
	return l, nil
}

func (l *pipeListener) newInstance() (*pipeConn, error) {
	name, err := windows.UTF16PtrFromString(l.name)
	if err != nil {
		return nil, err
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
	if err != nil {
		return nil, err
	}
	return newPipeConn(h), nil
}

func (l *pipeListener) Accept() (io.ReadWriteCloser, error) {
	for {
		p, err := l.waiting()
		if err != nil {
			return nil, err
		}
		err = p.connect()
		l.mu.Lock()
		closed := l.closed
		if !closed {
			l.pending = nil
			if err == nil {
				l.pending, err = l.newInstance()
			}
		}
		l.mu.Unlock()
		if closed {
			_ = p.Close()
			return nil, net.ErrClosed
		}
		if err != nil {
			_ = p.Close()
			return nil, err
		}
		if l.clientAllowed(p.h) {
			return p, nil
		}
		_ = windows.DisconnectNamedPipe(p.h)
		_ = p.Close()
	}
}

// waiting returns the instance for the next client.
func (l *pipeListener) waiting() (*pipeConn, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil, net.ErrClosed
	}
	var err error
	if l.pending == nil {
		l.pending, err = l.newInstance()
	}
	return l.pending, err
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
	if l.pending == nil {
		return nil
	}
	return l.pending.Close()
}

// pipeConn is one end of a pipe.
type pipeConn struct {
	h windows.Handle

	mu     sync.Mutex
	idle   *sync.Cond
	calls  int // begun and not yet over
	closed bool
}

func newPipeConn(h windows.Handle) *pipeConn {
	p := &pipeConn{h: h}
	p.idle = sync.NewCond(&p.mu)
	return p
}

// overlapped runs one overlapped call and waits for it.
func (p *pipeConn) overlapped(start func(*windows.Overlapped) error) (uint32, error) {
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(ev)
	ov := &windows.Overlapped{HEvent: ev}
	// Windows cancels a call when the thread that began it ends, as one does with a goroutine that was tied to it.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := p.begin(ov, start); err != nil {
		return 0, err
	}
	var n uint32
	err = windows.GetOverlappedResult(p.h, ov, &n, true)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls--
	p.idle.Broadcast()
	return n, err
}

// begin starts a call under the lock, so that Close either cancels it or
// prevents it.
func (p *pipeConn) begin(ov *windows.Overlapped, start func(*windows.Overlapped) error) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return net.ErrClosed
	}
	if err := start(ov); err != nil && err != windows.ERROR_IO_PENDING {
		return err
	}
	p.calls++
	return nil
}

func (p *pipeConn) connect() error {
	_, err := p.overlapped(func(ov *windows.Overlapped) error { return windows.ConnectNamedPipe(p.h, ov) })
	if err == windows.ERROR_PIPE_CONNECTED || err == windows.ERROR_NO_DATA {
		return nil // the client came, and may have left again, before we waited
	}
	return err
}

func (p *pipeConn) Read(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	n, err := p.overlapped(func(ov *windows.Overlapped) error { return windows.ReadFile(p.h, b, nil, ov) })
	return int(n), mapPipeErr(err)
}

func (p *pipeConn) Write(b []byte) (int, error) {
	total := 0
	for total < len(b) {
		chunk := b[total:]
		n, err := p.overlapped(func(ov *windows.Overlapped) error { return windows.WriteFile(p.h, chunk, nil, ov) })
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

// Close wakes a blocked Read or Write. The handle is only released when no
// call uses it any more: Windows gives its number to the next connection, from
// which a late Read would take the data.
func (p *pipeConn) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil
	}
	p.closed = true
	_ = windows.CancelIoEx(p.h, nil)
	for p.calls > 0 {
		p.idle.Wait()
	}
	return windows.CloseHandle(p.h)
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
	return newPipeConn(h), nil
}
