package vt

/*
#cgo pkg-config: --static libghostty-vt-static
#cgo CFLAGS: -DGHOSTTY_STATIC
#include <ghostty/vt.h>
*/
import "C"

import (
	"errors"
	"reflect"
	"unsafe"

	"go.mitchellh.com/libghostty"
)

// The function of the clear patch has no binding, so it is called here with
// the handle that libghostty.Terminal keeps to itself.
var errBinding = errors.New("vt: libghostty.Terminal has no usable handle")

func handle(t *libghostty.Terminal) (C.GhosttyTerminal, error) {
	f := reflect.ValueOf(t).Elem().FieldByName("ptr")
	want := reflect.TypeOf(C.GhosttyTerminal(nil))
	// The type of the binding's handle is its own cgo type, so only the name
	// of the C struct can be compared.
	if !f.IsValid() || f.Kind() != reflect.Pointer || f.Type().Elem().Name() != want.Elem().Name() {
		return nil, errBinding
	}
	return C.GhosttyTerminal(unsafe.Pointer(f.Pointer())), nil
}

// Clear empties the scrollback and the screen but the line of the cursor, with
// the rows it wraps to, which moves to the top. The program gets no input and
// an unfinished sequence stays. Selection, copy mode and images are dropped
// and the view follows the output again. On the alternate screen nothing
// happens and Clear reports false.
func (e *Emulator) Clear() (bool, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	ptr, err := handle(e.term)
	if err != nil {
		return false, err
	}
	if !bool(C.ghostty_terminal_clear_screen(ptr)) {
		return false, nil
	}
	e.releaseMarks()
	e.dropEarlier()
	e.setOffset(0)
	return true, nil
}
