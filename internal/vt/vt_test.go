package vt

import (
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func newEmulator(t testing.TB, cols, rows uint16) *Emulator {
	t.Helper()
	e, err := New(cols, rows)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	return e
}

func mustResize(t testing.TB, e *Emulator, cols, rows uint16, cellWidth, cellHeight uint32) []byte {
	t.Helper()
	replies, err := e.Resize(cols, rows, cellWidth, cellHeight)
	if err != nil {
		t.Fatal(err)
	}
	return replies
}

func mustTheme(t testing.TB, e *Emulator, theme Theme) {
	t.Helper()
	if err := e.SetTheme(theme); err != nil {
		t.Fatal(err)
	}
}

func screen(t testing.TB, e *Emulator) Screen {
	t.Helper()
	s, err := e.Screen()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// lineText joins a line's cells, blank cells as spaces, trailing spaces cut.
func lineText(line []Cell) string {
	var b strings.Builder
	for _, c := range line {
		switch {
		case c.Width == 0:
		case c.Text == "":
			b.WriteByte(' ')
		default:
			b.WriteString(c.Text)
		}
	}
	return strings.TrimRight(b.String(), " ")
}

// visibleText is the viewport as text, one "\n" after each line, without
// trailing blank lines.
func visibleText(t testing.TB, e *Emulator) string {
	t.Helper()
	var lines []string
	for _, l := range screen(t, e).Lines {
		lines = append(lines, lineText(l))
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

func wantReplies(t testing.TB, e *Emulator, in, want string) {
	t.Helper()
	if got := string(e.Write([]byte(in)).Replies); got != want {
		t.Errorf("replies to %q = %q, want %q", in, got, want)
	}
}

func wantEvents(t testing.TB, got []Event, want ...Event) {
	t.Helper()
	if len(got) != len(want) || (len(want) > 0 && !reflect.DeepEqual(got, want)) {
		t.Errorf("events = %v, want %v", got, want)
	}
}

func filepathFromSlash(p string) string { return filepath.FromSlash(p) }

func TestVersion(t *testing.T) {
	if Version() == "" {
		t.Fatal("empty version")
	}
}

func TestGridHasTextStyleCursorAndDirtyLines(t *testing.T) {
	e := newEmulator(t, 10, 3)
	e.Write([]byte("a\x1b[1;3;4:3;31;48;2;1;2;3mb\x1b[0m\x1b[38;5;200mc\r\n⚡\x1b[5 q"))
	s := screen(t, e)
	if s.Cols != 10 || s.Rows != 3 || len(s.Lines) != 3 || len(s.Lines[2]) != 10 {
		t.Fatalf("size %dx%d, lines %d", s.Cols, s.Rows, len(s.Lines))
	}
	want := Cell{Text: "b", Width: 1, Attr: AttrBold | AttrItalic, Underline: UnderlineCurly,
		Fg: Color{Kind: ColorPalette, Index: 1}, Bg: Color{Kind: ColorRGB, RGB: RGB{1, 2, 3}}}
	if got := s.Lines[0][1]; got != want {
		t.Errorf("styled cell = %+v, want %+v", got, want)
	}
	if got := s.Lines[0][2].Fg; got != (Color{Kind: ColorPalette, Index: 200}) {
		t.Errorf("256-color foreground = %+v", got)
	}
	if got := s.Lines[1][:2]; got[0].Text != "⚡" || got[0].Width != 2 || got[1].Width != 0 {
		t.Errorf("wide cell = %+v", got)
	}
	if want := (Cursor{X: 2, Y: 1, InView: true, Visible: true, Blinking: true, Shape: CursorBar}); s.Cursor != want {
		t.Errorf("cursor = %+v, want %+v", s.Cursor, want)
	}
	if len(s.Dirty) != 3 {
		t.Errorf("first screen dirty = %v, want all lines", s.Dirty)
	}
	if d := screen(t, e).Dirty; len(d) != 0 {
		t.Errorf("unchanged screen dirty = %v", d)
	}
	e.Write([]byte("\x1b[3;1Hz"))
	if d := screen(t, e).Dirty; !slices.Contains(d, 2) || slices.Contains(d, 0) {
		t.Errorf("dirty after writing line 2 = %v", d)
	}
}

func TestGraphemeModeSurvivesReset(t *testing.T) {
	e := newEmulator(t, 20, 2)
	e.Write([]byte("\x1bc🇧🇷"))
	if c := screen(t, e).Lines[0][0]; c.Text != "🇧🇷" || c.Width != 2 {
		t.Errorf("cell after reset = %+v", c)
	}
}

func TestSynchronizedOutput(t *testing.T) {
	e := newEmulator(t, 20, 2)
	if !e.Write([]byte("\x1b[?2026hframe")).Synchronized {
		t.Error("mode 2026 not reported as active")
	}
	if e.Write([]byte("\x1b[?2026l")).Synchronized {
		t.Error("mode 2026 still reported after reset")
	}
}

func TestMinimumSize(t *testing.T) {
	e := newEmulator(t, 1, 1)
	if s := screen(t, e); s.Cols != MinCols || s.Rows != MinRows {
		t.Errorf("new 1x1 = %dx%d", s.Cols, s.Rows)
	}
	mustResize(t, e, 0, 0, 0, 0)
	if s := screen(t, e); s.Cols != MinCols || s.Rows != MinRows {
		t.Errorf("resized 0x0 = %dx%d", s.Cols, s.Rows)
	}
}

func TestReportedDir(t *testing.T) {
	cases := map[string]string{
		"file://host/tmp/a%20b": filepath.FromSlash("/tmp/a b"),
		`"/tmp/quoted"`:         "/tmp/quoted",
		"  ":                    "",
		"file://host":           "",
	}
	for in, want := range cases {
		if got := reportedDir(in); got != want {
			t.Errorf("reportedDir(%q) = %q, want %q", in, got, want)
		}
	}
	if got := reportedDir("file:///C:/work"); got != filepath.FromSlash("C:/work") {
		t.Errorf("drive path = %q", got)
	}
}
