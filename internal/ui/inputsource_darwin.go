//go:build darwin && cgo

package ui

/*
#cgo LDFLAGS: -framework Carbon
#include <Carbon/Carbon.h>

// Selects the ASCII capable layout and returns the previous source, which the
// caller owns, or NULL if nothing changed.
static void *qcrewSelectASCII(void) {
	// The current source is only up to date after the run loop has run.
	CFRunLoopRunInMode(kCFRunLoopDefaultMode, 0, false);
	TISInputSourceRef current = TISCopyCurrentKeyboardInputSource();
	TISInputSourceRef ascii = TISCopyCurrentASCIICapableKeyboardLayoutInputSource();
	int switched = 0;
	if (current != NULL && ascii != NULL) {
		CFTypeRef a = TISGetInputSourceProperty(current, kTISPropertyInputSourceID);
		CFTypeRef b = TISGetInputSourceProperty(ascii, kTISPropertyInputSourceID);
		if (!(a != NULL && b != NULL && CFEqual(a, b))) {
			switched = TISSelectInputSource(ascii) == noErr;
		}
	}
	if (ascii != NULL) CFRelease(ascii);
	if (!switched && current != NULL) {
		CFRelease(current);
		current = NULL;
	}
	return (void *)current;
}

static void qcrewSelectSource(void *source) {
	CFRunLoopRunInMode(kCFRunLoopDefaultMode, 0, false);
	TISSelectInputSource((TISInputSourceRef)source);
	CFRelease((TISInputSourceRef)source);
}
*/
import "C"

import (
	"runtime"
	"unsafe"
)

// The text input services want the main thread: init keeps the goroutine of
// main there, and Run has it serve these calls while the program runs beside it.
// The background processes unlock it again.
func init() { runtime.LockOSThread() }

var onMain = newMainThread()

// runProgram runs the program of the user interface.
func runProgram(program func() error) error { return onMain.serve(program) }

func switchASCIIInput() func() {
	var previous unsafe.Pointer
	onMain.call(func() { previous = C.qcrewSelectASCII() })
	if previous == nil {
		return nil
	}
	return func() { onMain.call(func() { C.qcrewSelectSource(previous) }) }
}
