package vt

import (
	"errors"
	"strings"
	"testing"
)

func clearScreen(t *testing.T, e *Emulator, want bool) {
	t.Helper()
	got, err := e.Clear()
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("Clear() = %v, want %v", got, want)
	}
}

func allText(t *testing.T, e *Emulator) string {
	t.Helper()
	text, err := e.Text(true, true)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// The binding keeps the handle to itself. A change there must show here.
func TestTerminalHandle(t *testing.T) {
	e := newEmulator(t, 10, 5)
	h, err := handle(e.term)
	if err != nil || h == nil {
		t.Fatalf("handle %v: %v", h, err)
	}
}

// Adapted from herdr's clear_pane_preserves_wrapped_input_and_unfinished_vt_sequence
// (src/pane.rs), Copyright herdr contributors, Apache-2.0, see THIRD_PARTY_NOTICES.md.
func TestClearPreservesWrappedInputAndUnfinishedSequence(t *testing.T) {
	e := newEmulator(t, 10, 5)
	out := e.Write([]byte("old\r\nold\r\nold\r\nold\r\nold\r\n\x1b[32m$ abcdefghijklmnop\x1b[1A\x1b[4G\x1b["))
	e.ScrollBy(-1)
	clearScreen(t, e, true)
	if s := e.ScrollInfo(); s.MaxOffset != 0 || s.OffsetFromBottom != 0 {
		t.Errorf("scroll %+v", s)
	}
	if text := allText(t, e); !strings.Contains(text, "$ abcdefghijklmnop") || strings.Contains(text, "old") {
		t.Errorf("text %q", text)
	}
	if _, err := e.Save(); !errors.Is(err, ErrUnfinished) {
		t.Errorf("the sequence is gone: %v", err)
	}
	after := e.Write([]byte("5 q"))
	if text := allText(t, e); strings.Contains(text, "5 q") {
		t.Errorf("the sequence is gone: %q", text)
	}
	if len(out.Replies)+len(after.Replies) != 0 {
		t.Error("the program got input")
	}
}

// Adapted from herdr's clear_pane_preserves_alternate_screen_and_primary_history
// (src/pane.rs), Copyright herdr contributors, Apache-2.0, see THIRD_PARTY_NOTICES.md.
func TestClearPreservesAlternateScreenAndPrimaryHistory(t *testing.T) {
	e := newEmulator(t, 20, 4)
	e.Write([]byte("one\r\ntwo\r\nthree\r\nfour\r\nfive\x1b[?1049halt app"))
	if err := e.Select(SelectLines, Pos{}, Pos{}); err != nil {
		t.Fatal(err)
	}
	before := allText(t, e)
	clearScreen(t, e, false)
	if got := allText(t, e); got != before {
		t.Errorf("text %q, want %q", got, before)
	}
	if _, ok := e.Selection(); !ok {
		t.Error("the selection is gone")
	}
	e.Write([]byte("\x1b[?1049l"))
	if text := allText(t, e); !strings.Contains(text, "one") {
		t.Errorf("text %q", text)
	}
	clearScreen(t, e, true)
	if text := allText(t, e); strings.Contains(text, "one") || !strings.Contains(text, "five") {
		t.Errorf("text %q", text)
	}
}

func TestClearDropsSelectionCopyModeAndImages(t *testing.T) {
	e := imageEmulator(t)
	e.Write([]byte("old\r\n" + kitty("a=T,f=24,s=1,v=1,i=1", []byte{1, 2, 3}) + "\r\nprompt"))
	if len(images(t, e).Placements) == 0 {
		t.Fatal("no image to clear")
	}
	e.CopyStart()
	e.CopySelect(SelectLines)
	clearScreen(t, e, true)
	if _, ok := e.Selection(); ok {
		t.Error("the selection is left")
	}
	if _, ok := e.CopyCursor(); ok {
		t.Error("copy mode is left")
	}
	if got := images(t, e); len(got.Placements) != 0 {
		t.Errorf("placements %v", got.Placements)
	}
}
