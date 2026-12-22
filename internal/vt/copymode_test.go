package vt

import (
	"strings"
	"testing"
)

func wantCursor(t testing.TB, e *Emulator, want Pos) {
	t.Helper()
	if got, ok := e.CopyCursor(); !ok || got != want {
		t.Errorf("cursor %v (%v), want %v", got, ok, want)
	}
}

// copyAt enters copy mode with the cursor at p.
func copyAt(t testing.TB, e *Emulator, p Pos) {
	t.Helper()
	e.CopyStart()
	e.CopyMove(MoveTop)
	e.CopyMove(MoveLineStart)
	for range p.Row {
		e.CopyMove(MoveDown)
	}
	for range p.Col {
		e.CopyMove(MoveRight)
	}
	wantCursor(t, e, p)
}

func TestCopyModeStartsAtTheCursorAndRestoresTheViewport(t *testing.T) {
	e := emulatorShowing(t, 20, 4, numbered(0, 10)+"ab")
	if _, ok := e.CopyCursor(); ok {
		t.Fatal("cursor outside copy mode")
	}
	e.CopyMove(MoveUp)
	e.CopyStart()
	wantCursor(t, e, Pos{10, 2})
	e.CopyMove(MoveTop)
	if got := e.ScrollInfo().OffsetFromBottom; got != 7 {
		t.Errorf("offset %d, want 7", got)
	}
	e.CopyStop()
	if got := e.ScrollInfo().OffsetFromBottom; got != 0 {
		t.Errorf("offset %d after stop, want 0", got)
	}
}

func TestCopyModeMotionsAndPages(t *testing.T) {
	e := emulatorShowing(t, 20, 6, numbered(0, 30)+"  indented 界 ")
	e.CopyStart()
	for _, step := range []struct {
		motion Motion
		want   Pos
	}{
		{MoveLineStart, Pos{30, 0}},
		{MoveFirstNonBlank, Pos{30, 2}},
		{MoveLineEnd, Pos{30, 11}},
		{MovePageUp, Pos{26, 11}},
		{MoveHalfPageUp, Pos{23, 11}},
		{MoveHalfPageDown, Pos{26, 11}},
		{MovePageDown, Pos{30, 11}},
		{MoveTop, Pos{0, 11}},
		{MoveUp, Pos{0, 11}},
		{MoveBottom, Pos{30, 11}},
		{MoveDown, Pos{30, 11}},
		{MoveLeft, Pos{30, 10}},
	} {
		e.CopyMove(step.motion)
		wantCursor(t, e, step.want)
	}
}

func TestCopyModeFollowsOutput(t *testing.T) {
	e := emulatorShowing(t, 20, 3, "one two\r\n"+numbered(0, 10))
	copyAt(t, e, Pos{})
	e.CopySelect(SelectChars)
	put(e, numbered(10, 500))
	e.CopyMove(MoveNextWord)
	wantCursor(t, e, Pos{0, 4})
	wantSelected(t, e, "one t")
	e.CopySelect(SelectLines)
	e.CopyMove(MoveDown)
	wantSelected(t, e, "one two\n000000")
	e.CopyStop()
	wantNoSelection(t, e)
}

func TestCopyCursorAfterItsTextIsGone(t *testing.T) {
	e := emulatorShowing(t, 80, 3, numbered(0, 100))
	copyAt(t, e, Pos{})
	e.CopySelect(SelectChars)
	put(e, numbered(100, 60000))
	wantNoSelection(t, e)
	wantCursor(t, e, Pos{})
	put(e, "\x1b[?1049h\x1b[Halt")
	wantCursor(t, e, Pos{0, 3})
}

func TestCopySearchWraps(t *testing.T) {
	e := emulatorShowing(t, 20, 3, "alpha beta alpha\r\n"+strings.Repeat("\r\n", 5))
	copyAt(t, e, Pos{})
	for _, step := range []struct {
		backward bool
		want     Pos
	}{
		{false, Pos{0, 11}},
		{false, Pos{0, 0}},
		{true, Pos{0, 11}},
		{true, Pos{0, 0}},
	} {
		m, ok := e.CopySearch("alpha", step.backward)
		if !ok || m.Start != step.want {
			t.Errorf("backward %v: %v (%v), want %v", step.backward, m, ok, step.want)
		}
		wantCursor(t, e, step.want)
	}
	if _, ok := e.CopySearch("gamma", false); ok {
		t.Error("found what is not there")
	}
}
