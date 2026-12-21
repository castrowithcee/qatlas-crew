//go:build windows

package pty

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Undocumented but stable flags of CreatePseudoConsole, as Windows Terminal
// uses them. PSEUDOCONSOLE_INHERIT_CURSOR is left out on purpose: with it
// the console waits for the host to answer a cursor position request.
const (
	pseudoconsoleResizeQuirk    = 0x2 // no reflow repaint on resize
	pseudoconsoleWin32InputMode = 0x4 // accept keys as Win32 input records
)

// kernel32 is loaded from System32 only, never through the search path.
var kernel32 = windows.NewLazySystemDLL("kernel32.dll")

// conptyAPI holds the ConPTY entry points of one runtime.
type conptyAPI struct {
	create, resize, close uintptr
}

// conpty returns the ConPTY runtime, loaded once.
var conpty = sync.OnceValues(loadConpty)

// loadConpty chooses the runtime. Only the one of the system exists so far;
// a bundled runtime is another loader that resolves the same entry points
// from a DLL loaded by absolute path.
func loadConpty() (*conptyAPI, error) { return systemConpty() }

func systemConpty() (*conptyAPI, error) {
	return newConptyAPI(func(name string) (uintptr, error) {
		p := kernel32.NewProc(name)
		if err := p.Find(); err != nil {
			return 0, err
		}
		return p.Addr(), nil
	})
}

// newConptyAPI resolves the entry points with find.
func newConptyAPI(find func(name string) (uintptr, error)) (*conptyAPI, error) {
	var api conptyAPI
	for _, e := range []struct {
		name string
		addr *uintptr
	}{
		{"CreatePseudoConsole", &api.create},
		{"ResizePseudoConsole", &api.resize},
		{"ClosePseudoConsole", &api.close},
	} {
		addr, err := find(e.name)
		if err != nil {
			return nil, fmt.Errorf("pty: ConPTY needs Windows 10 1809 or later: %w", err)
		}
		*e.addr = addr
	}
	return &api, nil
}

// coord packs a size into the COORD that the API takes by value: X in the
// low 16 bits, Y in the high ones.
func coord(s Size) (uintptr, error) {
	if s.Cols == 0 || s.Rows == 0 || s.Cols > math.MaxInt16 || s.Rows > math.MaxInt16 {
		return 0, errors.New("pty: invalid size")
	}
	return uintptr(s.Cols) | uintptr(s.Rows)<<16, nil
}

// createConsole creates a pseudoconsole that reads input from in and writes
// output to out. The console holds duplicates of both handles.
func (a *conptyAPI) createConsole(s Size, in, out windows.Handle) (windows.Handle, error) {
	size, err := coord(s)
	if err != nil {
		return 0, err
	}
	var con windows.Handle
	hr, _, _ := syscall.SyscallN(a.create, size, uintptr(in), uintptr(out),
		pseudoconsoleResizeQuirk|pseudoconsoleWin32InputMode, uintptr(unsafe.Pointer(&con)))
	if int32(hr) < 0 {
		return 0, fmt.Errorf("pty: CreatePseudoConsole: HRESULT %#x", uint32(hr))
	}
	return con, nil
}

func (a *conptyAPI) resizeConsole(con windows.Handle, s Size) error {
	size, err := coord(s)
	if err != nil {
		return err
	}
	if hr, _, _ := syscall.SyscallN(a.resize, uintptr(con), size); int32(hr) < 0 {
		return fmt.Errorf("pty: ResizePseudoConsole: HRESULT %#x", uint32(hr))
	}
	return nil
}

// closeConsole ends the console and the programs attached to it. Before
// Windows 11 24H2 it blocks until the console's output has been read.
func (a *conptyAPI) closeConsole(con windows.Handle) {
	_, _, _ = syscall.SyscallN(a.close, uintptr(con))
}
