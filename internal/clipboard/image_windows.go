// The formats and their order follow herdr (src/platform/windows.rs), Copyright
// herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package clipboard

import (
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

const (
	formatDIB, formatDIBV5 = 8, 17
	formatText             = 13 // CF_UNICODETEXT
	openTries              = 10
	openPause              = 5 * time.Millisecond // another program has it open
	// maxGlobal bounds what is copied from the clipboard, where pixels are not
	// compressed.
	maxGlobal = 64 << 20
)

var (
	user32         = windows.NewLazySystemDLL("user32.dll")
	kernel32       = windows.NewLazySystemDLL("kernel32.dll")
	openClipboard  = user32.NewProc("OpenClipboard")
	closeClipboard = user32.NewProc("CloseClipboard")
	clipboardData  = user32.NewProc("GetClipboardData")
	registerFormat = user32.NewProc("RegisterClipboardFormatW")
	globalLock     = kernel32.NewProc("GlobalLock")
	globalUnlock   = kernel32.NewProc("GlobalUnlock")
	globalSize     = kernel32.NewProc("GlobalSize")
)

// opened runs read while the clipboard is open, and reports whether it did.
func opened(read func()) bool {
	runtime.LockOSThread() // the clipboard belongs to the thread that opened it
	defer runtime.UnlockOSThread()
	for try := 1; ; try++ {
		if ok, _, _ := openClipboard.Call(0); ok != 0 {
			break
		}
		if try == openTries {
			return false
		}
		time.Sleep(openPause)
	}
	read()
	_, _, _ = closeClipboard.Call()
	return true
}

func readWindowsText() (text string) {
	opened(func() {
		if data := readFormat(formatText); len(data) >= 2 {
			text = windows.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&data[0])), len(data)/2))
		}
	})
	return text
}

func readWindows() ([]byte, error) {
	var data []byte
	var isPNG bool
	if !opened(func() { data, isPNG = readFormats() }) {
		return nil, ErrNoImage
	}
	switch {
	case data == nil:
		return nil, ErrNoImage
	case len(data) > maxGlobal:
		return nil, ErrTooLarge
	case isPNG:
		return checked(data, nil)
	}
	return dibToPNG(data)
}

// readFormats copies the best image. Other programs wait for the clipboard
// meanwhile, so nothing is converted here.
func readFormats() (data []byte, isPNG bool) {
	name, _ := windows.UTF16PtrFromString("PNG")
	if format, _, _ := registerFormat.Call(uintptr(unsafe.Pointer(name))); format != 0 {
		if data := trimPNG(readFormat(format)); api.ImageType(data) == "png" {
			return data, true
		}
	}
	for _, format := range []uintptr{formatDIBV5, formatDIB} {
		if data := readFormat(format); data != nil {
			return data, false
		}
	}
	return nil, false
}

// readFormat copies at most one byte more than maxGlobal.
func readFormat(format uintptr) []byte {
	handle, _, _ := clipboardData.Call(format)
	if handle == 0 {
		return nil
	}
	size, _, _ := globalSize.Call(handle)
	at, _, _ := globalLock.Call(handle)
	if at == 0 {
		return nil
	}
	defer func() { _, _, _ = globalUnlock.Call(handle) }()
	if size == 0 {
		return nil
	}
	// The memory is not Go's, so the address may be turned into a pointer.
	memory := *(*unsafe.Pointer)(unsafe.Pointer(&at))
	return append([]byte(nil), unsafe.Slice((*byte)(memory), min(size, maxGlobal+1))...)
}
