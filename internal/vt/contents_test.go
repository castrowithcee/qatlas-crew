package vt

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const contentsLimit = 1 << 20

func contentsOf(t *testing.T, e *Emulator) []byte {
	t.Helper()
	b, err := e.Contents(contentsLimit)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// cells are the lines of the screen without the links, which are not kept.
func cells(t *testing.T, e *Emulator) [][]Cell {
	t.Helper()
	lines := screen(t, e).Lines
	for _, line := range lines {
		for x := range line {
			line[x].Link = ""
			if line[x].Text == " " {
				line[x].Text = "" // a gap can come back as spaces
			}
		}
	}
	return lines
}

// colorful is what the main screen may hold, with an empty line at the end of
// the first part Contents reads.
func colorful() string {
	var b strings.Builder
	b.WriteString("\x1b]4;1;rgb:01/02/03\x07\x1b[?2004h")
	for i := range 2*contentsRows + 30 {
		fmt.Fprintf(&b, "\x1b[3%d;1mline %d\x1b[m   x\r\n\r\n", i%8, i)
	}
	b.WriteString("\x1b[41mfilled\x1b[K\x1b[m\r\n" +
		"\x1b[38;2;9;8;7;4:3;58;5;3mstyled\x1b[m \x1b]8;;http://example.com/\x07link\x1b]8;;\x07\r\n" +
		strings.Repeat("long line ", 9) + "\r\n\x1b[20Gfar\r\n" +
		"\u00e4\u4e2d e\u0301 \x1b[7m end \x1b[m\r\n$ ")
	return b.String()
}

func TestContentsAndReprint(t *testing.T) {
	want := newEmulator(t, 40, 10)
	want.Write([]byte(colorful()))
	wantText, _ := want.Text(true, false)
	contents := contentsOf(t, want)
	if strings.Contains(string(contents), "example.com") {
		t.Error("the contents hold a link")
	}
	for _, alternate := range []string{"", "\x1b[?1049h", "\x1b[?1047h", "\x1b[?47h"} {
		want.Write([]byte(alternate))
		if alternate != "" {
			want.Write([]byte("\x1b[2J\x1b[Hin front"))
		}
		if got := contentsOf(t, want); string(got) != string(contents) {
			t.Errorf("behind %q: %d bytes, want %d", alternate, len(got), len(contents))
		}
		want.Write([]byte("\x1b[?1049l\x1b[?1047l\x1b[?47l"))
	}
	e := newEmulator(t, 40, 11) // one more for the line of the program
	e.Reprint(contents, contentsLimit, false)
	if text, _ := e.Text(true, false); text != wantText {
		t.Errorf("text of %d bytes, want %d", len(text), len(wantText))
	}
	want.Write([]byte("\x1b]104\x07")) // the colors of the program go with it
	want.Resize(40, 11, 0, 0)
	want.Write([]byte("\r\n"))
	if g, w := cells(t, e)[2:10], cells(t, want)[2:10]; !reflect.DeepEqual(g, w) {
		t.Errorf("cells differ:\n%v\nwant\n%v", g, w)
	}
	if e.Modes() != (Modes{}) {
		t.Errorf("modes %+v", e.Modes())
	}
	if got := contentsOf(t, e); string(got) != string(contents) {
		t.Errorf("the second time %d bytes, want %d", len(got), len(contents))
	}
}

func TestContentsLimit(t *testing.T) {
	e := newEmulator(t, 40, 10)
	e.Write([]byte(colorful()))
	all := string(contentsOf(t, e))
	b, err := e.Contents(500)
	if err != nil || len(b) > 500 || len(b) < 400 || !strings.HasSuffix(all, "\n"+string(b)) {
		t.Errorf("%v, %d bytes: %q", err, len(b), b)
	}
}

func TestContentsOfUnfinishedOutput(t *testing.T) {
	e := newEmulator(t, 40, 10)
	e.Write([]byte("text\x1b[3"))
	if got := contentsOf(t, e); string(got) != "text" {
		t.Errorf("contents %q", got)
	}
	e.Write([]byte("m\x1b[?1049h\x1b[3"))
	if _, err := e.Contents(contentsLimit); !errors.Is(err, ErrUnfinished) {
		t.Errorf("error %v", err)
	}
	e.Close()
	if _, err := e.Contents(contentsLimit); err == nil {
		t.Error("a closed emulator has contents")
	}
}

// Whatever a file holds, reprinting it has no effect but text and colors.
func TestReprintIsHarmless(t *testing.T) {
	hostile := "\x1b]0;title\x07\x1b]52;c;Y29weQ==\x07\x1b]7;file:///tmp\x07\x1b]9;message\x07\x1b[6n\x1b[c\x1bP+q544e\x1b\\\a" +
		"\x1b[?1049h\x1b[?2004h\x1b[?1000h\x1b[>4;1m\x1b[>1u\x1b[2;3r\x1b[4h\x1b(0\x1b[!p\x9b6n\u009b6n" +
		"\x1b_Gi=1,a=T,f=24,s=1,v=1;AAAA\x1b\\\U0010EEEE\u0305\u0305\x1b]4;1;?\x07\x1b[31mred\x1b[m\x1b[99999999C.\x1b]0;open"
	e := newEmulator(t, 40, 10)
	if err := e.EnableImages(); err != nil {
		t.Fatal(err)
	}
	var reports int
	e.OnProgramStatus(func(ProgramStatus) { reports++ })
	e.Reprint([]byte(hostile), contentsLimit, false)
	out := e.Write(nil)
	if len(out.Replies) > 0 || len(out.Events) > 0 || reports > 0 {
		t.Errorf("output %+v, %d reports", out, reports)
	}
	if e.Modes() != (Modes{}) {
		t.Errorf("modes %+v", e.Modes())
	}
	if title, _ := e.term.Title(); title != "" {
		t.Errorf("title %q", title)
	}
	if text, _ := e.Text(true, true); !slices.Equal(strings.Fields(text), []string{"6n6n", "red", "."}) {
		t.Errorf("text %q", text)
	}
	bomb := strings.Repeat("\x1b[1000C.\x1b[41m\x1b[1000C\x1b[m", 5000)
	if got := cleanContents(bomb, contentsLimit); len(got) > contentsLimit {
		t.Errorf("%d bytes", len(got))
	}
}

func TestEarlierRows(t *testing.T) {
	const before = "one\r\ntwo\r\nthree\r\n$"
	for name, tt := range map[string]struct {
		out  string
		want int
		text string
	}{
		"nothing":                {"", 4, ""},
		"output below":           {"new", 4, "new"},
		"scrolled a bit":         {"1\r\n2\r\n3\r\n4\r\n5\r\n6\r\n7", 3, "1\n2\n3\n4\n5\n6\n7"},
		"scrolled out":           {strings.Repeat("x\r\n", 20) + "y", 0, "x\nx\nx\nx\nx\nx\nx\nx\nx\ny"},
		"redrawn":                {"\x1b[H\x1b[2Jfull\r\nscreen", 0, "full\nscreen"},
		"redrawn over it":        {"\x1b[Hfull", 0, "full\ntwo\nthree\n$"},
		"cleared, the same line": {"\x1b[H\x1b[2J$", 0, "$"},
		"drawn again":            {"\x1b[H\x1b[2J" + before, 0, strings.ReplaceAll(before, "\r", "")},
		"reset":                  {"\x1bcnew", 0, "new"},
		"alternate":              {"\x1b[?1049h\x1b[Hfront", 0, "front"},
	} {
		e := newEmulator(t, 20, 10)
		e.Reprint([]byte(before), contentsLimit, false)
		e.Write([]byte(tt.out))
		if got := e.EarlierRows(); got != tt.want {
			t.Errorf("%s: %d rows, want %d", name, got, tt.want)
		}
		if text, err := e.NewText(true); err != nil || strings.TrimRight(text, "\n") != tt.text {
			t.Errorf("%s: %q, %v, want %q", name, text, err, tt.text)
		}
	}
}

func TestEarlierRowsFollowSizeAndCheckpoint(t *testing.T) {
	e := newEmulator(t, 20, 10)
	e.Reprint([]byte("a line that wraps on a narrow screen\r\n$"), contentsLimit, false)
	e.Write([]byte("new"))
	for _, size := range []struct{ cols, rows uint16 }{{10, 10}, {30, 4}, {12, 12}, {20, 10}} {
		mustResize(t, e, size.cols, size.rows, 0, 0)
		r, _ := restore(t, save(t, e, testLimit))
		for what, e := range map[string]*Emulator{"resized": e, "restored": r} {
			if text, _ := e.NewText(false); text != "new" || e.EarlierRows() == 0 {
				t.Errorf("%s to %v: %q after %d rows", what, size, text, e.EarlierRows())
			}
		}
	}
}

func TestReprintScrolledOut(t *testing.T) {
	for _, lines := range []int{1, 9, 10, 30} {
		e := newEmulator(t, 20, 10)
		contents := strings.TrimSuffix(strings.Repeat("line\r\n", lines), "\r\n")
		e.Reprint([]byte(contents), contentsLimit, true)
		s := screen(t, e)
		if visibleText(t, e) != "" || s.Cursor.X != 0 || s.Cursor.Y != 0 || s.Scroll.MaxOffset != lines {
			t.Errorf("%d lines: %q, cursor %+v, scroll %+v", lines, visibleText(t, e), s.Cursor, s.Scroll)
		}
		if got := contentsOf(t, e); string(got) != contents {
			t.Errorf("contents %q", got)
		}
		mustResize(t, e, 20, 12, 0, 0) // pulls lines back
		e.Write([]byte("new"))
		if text, _ := e.NewText(true); text != "new" {
			t.Errorf("%d lines: new text %q", lines, text)
		}
	}
}

// Output, sizes and resets may come between the parts that Contents reads.
func TestContentsWhileOutputGoesOn(t *testing.T) {
	e, err := New(40, 10, 3*contentsRows)
	if err != nil {
		t.Fatal(err)
	}
	fill := []byte(strings.Repeat("\x1b[32mline\x1b[m\r\n", 5*contentsRows))
	e.Write(fill)
	stop, ended := make(chan struct{}), make(chan struct{})
	defer func() {
		close(stop)
		<-ended
		e.Close()
	}()
	go func() {
		defer close(ended)
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			switch {
			case i%50 == 49:
				e.Write([]byte("\x1b[3J"))
				e.Write(fill)
			case i%20 == 19:
				_, _ = e.Resize(uint16(30+i%7), 10, 0, 0)
			case i%30 == 7:
				e.Write([]byte("\x1b[?1049hfront\x1b[?1049l"))
			default:
				e.Write(fill[:len(fill)/100])
			}
		}
	}()
	read := 0
	for range 200 {
		b, err := e.Contents(contentsLimit)
		if err != nil && !errors.Is(err, ErrMoved) {
			t.Fatal(err)
		}
		if err != nil {
			continue
		}
		read++
		for _, line := range strings.Split(string(b), "\r\n") {
			if got := strings.NewReplacer("\x1b[38;5;2m", "", "\x1b[0m", "").Replace(line); !strings.HasPrefix("line", got) {
				t.Fatalf("a line %q", line)
			}
		}
	}
	if read == 0 {
		t.Error("nothing was read")
	}
}
