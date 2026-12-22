package vt

import (
	"fmt"
	"strings"
	"testing"
)

func put(e *Emulator, s string) { e.Write([]byte(s)) }

func emulatorShowing(t testing.TB, cols, rows uint16, text string) *Emulator {
	t.Helper()
	e := newEmulator(t, cols, rows)
	put(e, text)
	return e
}

func mustSelect(t testing.TB, e *Emulator, kind SelectionKind, anchor, head Pos) {
	t.Helper()
	if err := e.Select(kind, anchor, head); err != nil {
		t.Fatal(err)
	}
}

func wantSelected(t testing.TB, e *Emulator, want string) {
	t.Helper()
	if got, ok := e.SelectedText(); !ok || got != want {
		t.Errorf("selected %q (%v), want %q", got, ok, want)
	}
}

func wantNoSelection(t testing.TB, e *Emulator) {
	t.Helper()
	if got, ok := e.SelectedText(); ok {
		t.Errorf("selected %q, want no selection", got)
	}
	if s, ok := e.Selection(); ok {
		t.Errorf("selection %+v, want none", s)
	}
}

func numbered(from, to int) string {
	var b strings.Builder
	for i := from; i < to; i++ {
		fmt.Fprintf(&b, "%06d\r\n", i)
	}
	return b.String()
}

func TestSelectionKeepsItsTextUnderNewOutput(t *testing.T) {
	e := emulatorShowing(t, 20, 3, numbered(0, 10))
	mustSelect(t, e, SelectChars, Pos{2, 0}, Pos{3, 5})
	put(e, numbered(10, 10010))
	e.SetScrollOffset(500)
	wantSelected(t, e, "000002\n000003")
}

func TestSelectionNeverCoversOtherTextAfterTrimming(t *testing.T) {
	const lines = 60000
	for _, tc := range []struct {
		name string
		head func(last int) Pos
	}{
		{"all of it dropped", func(int) Pos { return Pos{1, 5} }},
		{"its start dropped", func(last int) Pos { return Pos{last, 5} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := emulatorShowing(t, 80, 3, numbered(0, 100))
			mustSelect(t, e, SelectChars, Pos{0, 0}, tc.head(99))
			put(e, numbered(100, lines))
			if rows := e.ScrollInfo().MaxOffset; rows >= lines-100 {
				t.Fatalf("nothing was dropped, %d rows retained", rows)
			}
			wantNoSelection(t, e)
		})
	}
}

func TestSelectionEndsWithErasedScrollback(t *testing.T) {
	e := emulatorShowing(t, 20, 3, numbered(0, 10))
	mustSelect(t, e, SelectChars, Pos{1, 0}, Pos{2, 5})
	put(e, "\x1b[3J")
	wantNoSelection(t, e)
}

// The program can move text away under a selection without any line reaching
// the scrollback.
func TestSelectionEndsWhenItsTextIsMovedOrOverwritten(t *testing.T) {
	changes := map[string]string{
		"alternate screen scrolls": "\r\nddd\r\neee",
		"scroll region":            "\x1b[1;2r\x1b[2;1H\r\n\r\n",
		"deleted line":             "\x1b[H\x1b[M",
		"scroll up":                "\x1b[5S",
		"cleared and rewritten":    "\x1b[2J\x1b[Hzzz",
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			e := emulatorShowing(t, 10, 3, "\x1b[?1049haaa\r\nbbb\r\nccc")
			mustSelect(t, e, SelectChars, Pos{}, Pos{0, 2})
			put(e, change)
			wantNoSelection(t, e)
		})
	}
}

func TestWrappedLinesAreCopiedAsOne(t *testing.T) {
	e := emulatorShowing(t, 8, 4, "abcdefg hijklmnopqrs   \r\nnext")
	mustSelect(t, e, SelectLines, Pos{Row: 3}, Pos{})
	wantSelected(t, e, "abcdefg hijklmnopqrs\nnext")
}

func TestWideCharactersAreNeverSplit(t *testing.T) {
	// The emoji does not fit at the end of the first row and wraps.
	e := emulatorShowing(t, 6, 4, "a界b \U0001F600é👩‍👩‍👧z")
	mustSelect(t, e, SelectChars, Pos{0, 2}, Pos{0, 2})
	wantSelected(t, e, "界")
	s, _ := e.Selection()
	if s.Start != (Pos{0, 1}) || s.End != (Pos{0, 2}) {
		t.Errorf("selection %+v, want columns 1 to 2", s)
	}
	mustSelect(t, e, SelectChars, Pos{1, 1}, Pos{1, 4})
	wantSelected(t, e, "\U0001F600é👩‍👩‍👧")
	mustSelect(t, e, SelectChars, Pos{0, 3}, Pos{1, 0})
	wantSelected(t, e, "b \U0001F600")
}

func TestResizeAndScreenSwitchClearTheSelection(t *testing.T) {
	changes := map[string]func(e *Emulator){
		"columns": func(e *Emulator) { mustResize(t, e, 30, 3, 0, 0) },
		"rows":    func(e *Emulator) { mustResize(t, e, 20, 5, 0, 0) },
		"mode 47": func(e *Emulator) { put(e, "\x1b[?47h") },
		"mode 1047": func(e *Emulator) {
			put(e, "\x1b[?1047h")
		},
		"mode 1049": func(e *Emulator) { put(e, "\x1b[?1049h") },
		"reset":     func(e *Emulator) { put(e, "\x1bc") },
		"there and back in one write": func(e *Emulator) {
			put(e, "a\x1b[?1049hb\x1b[?1049lc")
		},
		"split across writes": func(e *Emulator) {
			put(e, "\x1b[?10")
			put(e, "49h\x1b]0;x\x1b")
			put(e, "\\\x1b[?1049l")
		},
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			e := emulatorShowing(t, 20, 3, "hello\r\n")
			mustSelect(t, e, SelectChars, Pos{}, Pos{0, 4})
			change(e)
			wantNoSelection(t, e)
		})
	}
}

func TestSelectionSurvivesOtherChanges(t *testing.T) {
	e := emulatorShowing(t, 20, 3, "hello\r\n")
	mustSelect(t, e, SelectChars, Pos{}, Pos{0, 4})
	mustResize(t, e, 20, 3, 8, 16)
	put(e, "\x1b[31mred\x1b[0m \x1b]0;title\x1b\\é")
	put(e, "\xc3")
	put(e, "\xa9")
	wantSelected(t, e, "hello")
	if !strings.Contains(visibleText(t, e), "red é") {
		t.Errorf("output lost: %q", visibleText(t, e))
	}
}

func TestExtendAndReplaceSelection(t *testing.T) {
	e := emulatorShowing(t, 20, 3, "one two")
	if e.ExtendSelection(Pos{0, 2}) {
		t.Error("extended a selection that does not exist")
	}
	mustSelect(t, e, SelectChars, Pos{0, 4}, Pos{0, 4})
	e.ExtendSelection(Pos{0, 0})
	wantSelected(t, e, "one t")
	mustSelect(t, e, SelectChars, Pos{0, 4}, Pos{99, 99})
	e.ClearSelection()
	wantNoSelection(t, e)
}

func TestCloseReleasesPositionsInAnyOrder(t *testing.T) {
	e := emulatorShowing(t, 20, 3, numbered(0, 10))
	e.CopyStart()
	e.CopySelect(SelectChars)
	mustSelect(t, e, SelectLines, Pos{}, Pos{})
	e.ClearSelection()
	e.CopySelect(SelectLines)
	put(e, "\x1b[?1049h")
	e.CopyMove(MoveUp)
	e.CopySelect(SelectChars)
	e.Close()
	e.Close()
}
