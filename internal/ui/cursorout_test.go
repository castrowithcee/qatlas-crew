package ui

import (
	"bytes"
	"strings"
	"testing"
)

// The blit_frame_parks cases follow herdr (src/protocol/render_ansi.rs, Apache-2.0).
func TestBlitFrameParksTheHiddenCursor(t *testing.T) {
	var w bytes.Buffer
	out := newCursorOutput(nil, &w, false)
	out.park(&hostPlace{x: 1, y: 1}, true)
	if w.Len() != 0 {
		t.Fatalf("written before the frame: %q", w.String())
	}
	_, _ = out.Write([]byte(syncStart + "cells" + syncEnd))
	got := w.String()
	want := syncStart + "cells\x1b7\x1b[2;2H\x1b[?25l" + syncEnd
	if got != want {
		t.Errorf("first frame %q, want %q", got, want)
	}
	w.Reset()
	_, _ = out.WriteString(syncStart + "more" + syncEnd)
	want = syncStart + "\x1b[?25l\x1b8more\x1b7\x1b[2;2H\x1b[?25l" + syncEnd
	if w.String() != want {
		t.Errorf("next frame %q, want %q", w.String(), want)
	}
}

func TestCursorOutputMovesAndReleases(t *testing.T) {
	var w bytes.Buffer
	out := newCursorOutput(nil, &w, true)
	out.park(&hostPlace{x: 2, y: 3, visible: true, style: 6}, false)
	if got, want := w.String(), "\x1b7\x1b[4;3H\x1b[6 q\x1b[?25h"; got != want {
		t.Errorf("park %q, want %q", got, want)
	}
	w.Reset()
	out.park(&hostPlace{x: 2, y: 3, visible: true, style: 6}, false)
	if w.Len() != 0 {
		t.Errorf("the same place was written again: %q", w.String())
	}
	_, _ = out.Write([]byte(syncStart + "x" + syncEnd))
	if !strings.HasSuffix(w.String(), syncEnd+"\x1b[4;3H\x1b[?25h") {
		t.Errorf("not repeated after the synchronized update: %q", w.String())
	}
	w.Reset()
	out.park(nil, true)
	if got, want := w.String(), "\x1b[?25l\x1b8\x1b[0 q"; got != want {
		t.Errorf("release %q, want %q", got, want)
	}
	w.Reset()
	_, _ = out.Write([]byte("y"))
	if w.String() != "y" {
		t.Errorf("released, but %q", w.String())
	}
}

// A program without a shape of its own leaves that of the terminal.
func TestCursorOutputLeavesTheShape(t *testing.T) {
	var w bytes.Buffer
	out := newCursorOutput(nil, &w, false)
	out.park(&hostPlace{visible: true}, false)
	out.park(nil, false)
	if strings.Contains(w.String(), " q") {
		t.Errorf("the shape was set: %q", w.String())
	}
}
