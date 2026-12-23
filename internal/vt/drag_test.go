package vt

import "testing"

func mustDrag(t *testing.T, e *Emulator, p ViewPos, words bool) {
	t.Helper()
	if err := e.DragAt(p, SelectChars, words, "one"); err != nil {
		t.Fatal(err)
	}
}

func TestDraggedSelectionTakesTheCurrentText(t *testing.T) {
	e := emulatorShowing(t, 20, 3, "\x1b[?1049htime 10:00")
	mustDrag(t, e, ViewPos{}, false)
	e.ExtendAt(ViewPos{Col: 9})
	put(e, "\x1b[Htime 10:01")
	wantSelected(t, e, "time 10:01")
	put(e, "\x1b[Htime 10:02")
	if !e.ExtendAt(ViewPos{Col: 9}) {
		t.Error("the selection ended while dragged")
	}
	wantSelected(t, e, "time 10:02")
}

func TestDraggedSelectionInScrolledOutput(t *testing.T) {
	e := emulatorShowing(t, 10, 3, numbered(0, 10))
	e.SetScrollOffset(5)
	mustDrag(t, e, ViewPos{}, false)
	e.ExtendAt(ViewPos{Col: 5, Row: 1})
	put(e, numbered(10, 20))
	wantSelected(t, e, "000003\n000004")
}

func TestDraggedSelectionOutlivesDroppedLines(t *testing.T) {
	const lines = 60000
	e := emulatorShowing(t, 80, 3, numbered(0, 100))
	mustDrag(t, e, ViewPos{}, false)
	e.ExtendAt(ViewPos{Col: 5, Row: 1})
	put(e, numbered(100, lines))
	if rows := e.ScrollInfo().MaxOffset; rows >= lines-100 {
		t.Fatalf("nothing was dropped, %d rows retained", rows)
	}
	e.ExtendAt(ViewPos{Col: 5})
	if text, ok := e.SelectedText(); !ok || text == "" {
		t.Errorf("selected %q (%v), want the text up to the pointer", text, ok)
	}
}

func TestDragByWordsTakesWholeWords(t *testing.T) {
	e := emulatorShowing(t, 30, 3, "one two three\r\nfour five")
	mustDrag(t, e, ViewPos{Col: 5}, true)
	wantSelected(t, e, "two")
	for _, step := range []struct {
		to   ViewPos
		want string
	}{
		{ViewPos{Col: 9}, "two three"},
		{ViewPos{Col: 1}, "one two"},
		{ViewPos{Col: 6, Row: 1}, "two three\nfour five"},
		{ViewPos{Col: 3}, " two"}, // no word under the pointer
		{ViewPos{Col: 4}, "two"},
	} {
		e.ExtendAt(step.to)
		wantSelected(t, e, step.want)
	}
}

func TestDragByWordsWithoutAWordIsByCharacters(t *testing.T) {
	e := emulatorShowing(t, 20, 3, "one two")
	mustDrag(t, e, ViewPos{Col: 3}, true)
	if _, ok := e.Selection(); ok {
		t.Error("a press alone selects a blank")
	}
	e.ExtendAt(ViewPos{Col: 5})
	wantSelected(t, e, " tw")
}

func TestEndDragOnlyDropsItsOwnSelection(t *testing.T) {
	e := emulatorShowing(t, 20, 3, "hello")
	mustDrag(t, e, ViewPos{}, true)
	e.EndDrag("other")
	wantSelected(t, e, "hello")
	mustSelect(t, e, SelectChars, Pos{}, Pos{0, 1})
	e.EndDrag("one")
	wantSelected(t, e, "he") // replaced by a finished one
	mustDrag(t, e, ViewPos{}, true)
	e.EndDrag("one")
	wantNoSelection(t, e)
}
