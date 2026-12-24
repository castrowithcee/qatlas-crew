package ui

import (
	"errors"
	"runtime/debug"
	"strings"
	"testing"
)

func TestMainThreadServesCalls(t *testing.T) {
	m := newMainThread()
	served := func() (on bool) {
		m.call(func() { on = strings.Contains(string(debug.Stack()), "(*mainThread).serve(") })
		return on
	}
	failed := errors.New("failed")
	var during bool
	if err := m.serve(func() error {
		during = served()
		return failed
	}); !errors.Is(err, failed) {
		t.Errorf("error %v", err)
	}
	if !during {
		t.Error("the call of the program did not run on the serving goroutine")
	}
	if served() {
		t.Error("a call after the program did not run directly")
	}
}

func TestMainThreadPassesAPanicOn(t *testing.T) {
	m := newMainThread()
	defer func() {
		if got := recover(); got != "boom" {
			t.Errorf("recovered %v", got)
		}
		ran := false
		m.call(func() { ran = true })
		if !ran {
			t.Error("no call runs after the panic")
		}
	}()
	_ = m.serve(func() error { panic("boom") })
}
