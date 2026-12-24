package ui

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// Input methods live in the process of the terminal, so the switch is the one a
// user makes: the toggle key of the language, sent as input. Only the Korean one
// is known. This follows herdr (src/platform/windows.rs, Apache-2.0).
const (
	wmIMEControl     = 0x0283
	imcGetOpenStatus = 0x0005
	smtoAbortIfHung  = 0x0002
	imeReadTimeout   = 200 // milliseconds
	vkHangul         = 0x15
	langKorean       = 0x12
	inputKeyboard    = 1
	keyUp            = 0x0002
)

var (
	user32             = windows.NewLazySystemDLL("user32.dll")
	procKeyboardLayout = user32.NewProc("GetKeyboardLayout")
	procSendTimeout    = user32.NewProc("SendMessageTimeoutW")
	procSendInput      = user32.NewProc("SendInput")
	procDefaultIME     = windows.NewLazySystemDLL("imm32.dll").NewProc("ImmGetDefaultIMEWnd")
)

// keyInput is an INPUT of the keyboard, padded to the size of the union.
type keyInput struct {
	kind  uint32
	_     uint32 // the union starts at 8 on the 64 bit systems, the only ones built
	vk    uint16
	scan  uint16
	flags uint32
	time  uint32
	extra uintptr
	_     [8]byte
}

// toggleKey is the key that switches the input method of a language id to
// ASCII and back, false if it is not known.
func toggleKey(langid uint16) (uint16, bool) {
	return vkHangul, langid&0x3ff == langKorean
}

// tapKey presses and releases vk. It reports whether the press was queued, after
// which the input method may have switched.
func tapKey(vk uint16, send func([]keyInput) int) bool {
	inputs := []keyInput{{kind: inputKeyboard, vk: vk}, {kind: inputKeyboard, vk: vk, flags: keyUp}}
	switch send(inputs) {
	case len(inputs):
		return true
	case 1:
		send(inputs[1:]) // or the key stays down
		return true
	}
	return false
}

func sendInput(inputs []keyInput) int {
	n, _, _ := procSendInput.Call(uintptr(len(inputs)), uintptr(unsafe.Pointer(&inputs[0])),
		unsafe.Sizeof(inputs[0]))
	return int(n)
}

// imeOpen reads whether the input method of window composes native characters.
func imeOpen(window windows.HWND) (open, ok bool) {
	ime, _, _ := procDefaultIME.Call(uintptr(window))
	if ime == 0 {
		return false, false
	}
	var status uintptr
	done, _, _ := procSendTimeout.Call(ime, wmIMEControl, imcGetOpenStatus, 0, smtoAbortIfHung, imeReadTimeout,
		uintptr(unsafe.Pointer(&status)))
	return status != 0, done != 0
}

func switchASCIIInput() func() {
	window := windows.GetForegroundWindow()
	if window == 0 {
		return nil
	}
	thread, err := windows.GetWindowThreadProcessId(window, nil)
	if err != nil {
		return nil
	}
	layout, _, _ := procKeyboardLayout.Call(uintptr(thread))
	vk, known := toggleKey(uint16(layout))
	if !known {
		return nil
	}
	// The read can take long enough for the focus to move.
	if open, ok := imeOpen(window); !ok || !open || windows.GetForegroundWindow() != window ||
		!tapKey(vk, sendInput) {
		return nil
	}
	return func() {
		// Not into another window, and not over what the user has switched back.
		if windows.GetForegroundWindow() != window {
			return
		}
		if open, ok := imeOpen(window); ok && !open {
			tapKey(vk, sendInput)
		}
	}
}
