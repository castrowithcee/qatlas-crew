//go:build windows

package pty

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/castrowithcee/qatlas-crew/internal/pty/conptyfiles"
	"github.com/castrowithcee/qatlas-crew/internal/store"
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
	dir                   string // directory of a bundled runtime, empty for the system's
}

// conptyDirEnv names an absolute directory with a runtime that replaces the
// embedded one.
const conptyDirEnv = "QCREW_CONPTY_DIR"

var (
	systemConpty = sync.OnceValues(loadSystemConpty)

	bundledMu sync.Mutex
	bundled   = map[string]*conptyAPI{} // nil: the directory holds no usable runtime
)

// conpty returns the bundled ConPTY runtime if it is complete and every file
// has its checksum, else the one of the system. The bundled runtime knows
// newer keyboard sequences than older systems.
func conpty() (*conptyAPI, error) {
	files := conptyfiles.Runtime[runtime.GOARCH]
	dir, unpack := os.Getenv(conptyDirEnv), false
	if dir == "" {
		home, err := store.Home()
		if err != nil {
			return systemConpty()
		}
		dir, unpack = conptyfiles.CacheDir(home.Cache(), files), true
	}
	bundledMu.Lock()
	api, seen := bundled[dir]
	if !seen {
		api = bundledConpty(dir, files, unpack) // nil falls back to the system
		bundled[dir] = api
	}
	bundledMu.Unlock()
	if api != nil {
		return api, nil
	}
	return systemConpty()
}

// bundledConpty loads the runtime in dir, writing the embedded files there
// first if unpack is set. It returns nil on any failure.
func bundledConpty(dir string, files []conptyfiles.File, unpack bool) *conptyAPI {
	if unpack {
		src, err := fs.Sub(conptyEmbedded, conptyEmbeddedRoot)
		if err != nil || conptyfiles.Unpack(src, dir, files) != nil {
			return nil
		}
	}
	api, err := loadBundledConpty(dir, files)
	if err != nil {
		return nil
	}
	return api
}

// loadBundledConpty verifies the runtime in dir and loads its conpty.dll by
// absolute path. The DLL resolves its own imports from its directory and
// System32 only. It stays loaded for the life of the process.
func loadBundledConpty(dir string, files []conptyfiles.File) (*conptyAPI, error) {
	dll, err := conptyfiles.Verify(dir, files)
	if err != nil {
		return nil, err
	}
	h, err := windows.LoadLibraryEx(dll, 0, windows.LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR|windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	if err != nil {
		return nil, fmt.Errorf("pty: load %s: %w", dll, err)
	}
	api, err := newConptyAPI(func(name string) (uintptr, error) { return windows.GetProcAddress(h, name) })
	if err != nil {
		_ = windows.FreeLibrary(h)
		return nil, err
	}
	api.dir = dir
	return api, nil
}

func loadSystemConpty() (*conptyAPI, error) {
	api, err := newConptyAPI(func(name string) (uintptr, error) {
		p := kernel32.NewProc(name)
		if err := p.Find(); err != nil {
			return 0, err
		}
		return p.Addr(), nil
	})
	if err != nil {
		return nil, fmt.Errorf("%w (ConPTY needs Windows 10 1809 or later)", err)
	}
	return api, nil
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
			return nil, fmt.Errorf("pty: ConPTY entry point %s: %w", e.name, err)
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
