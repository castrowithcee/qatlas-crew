package menu

import (
	"slices"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

func shown(m *Menu, w, h int) (out []int) {
	m.Rows(w, h, func(i int, _ Rect) { out = append(out, i) })
	return out
}

func TestMenuStaysOnTheScreenAndScrolls(t *testing.T) {
	m := &Menu{Labels: []string{"one", "two", "three", "four"}, X: 78, Y: 23}
	if got, want := m.Box(80, 24), (Rect{71, 18, 9, 6}); got != want {
		t.Errorf("box at the corner = %v, want %v", got, want)
	}
	if got := shown(m, 80, 4); !slices.Equal(got, []int{0, 1}) {
		t.Errorf("low screen shows %v", got)
	}
	m.Move(9)
	if got := shown(m, 80, 4); m.At != 3 || !slices.Equal(got, []int{2, 3}) {
		t.Errorf("after moving down: at %d, shows %v", m.At, got)
	}
	m.Move(-9)
	if got := shown(m, 2, 1); m.At != 0 || !slices.Equal(got, []int{0}) {
		t.Errorf("tiny screen: at %d, shows %v", m.At, got)
	}
	for w := range 6 {
		for h := range 6 {
			if b := m.Box(w, h); b.X < 0 || b.Y < 0 || b.X+b.Width > w || b.Y+b.Height > h {
				t.Errorf("box %v outside %dx%d", b, w, h)
			}
		}
	}
}

func TestLabelsBeyondASCII(t *testing.T) {
	m := &Menu{Labels: []string{"Größe", "漢字 x"}, Method: ansi.GraphemeWidth}
	if b := m.Box(80, 24); b.Width != 10 {
		t.Fatalf("width %d", b.Width)
	}
	screen := uv.NewScreenBuffer(10, 4)
	m.Draw(screen, 10, 4, Styles{})
	for y, want := range map[int]string{1: "│ Größe  │", 2: "│ 漢字 x │"} {
		if got := row(screen, y, 10); got != want {
			t.Errorf("row %d = %q, want %q", y, got, want)
		}
	}
}

func row(screen uv.ScreenBuffer, y, width int) (out string) {
	for x := range width {
		if c := screen.CellAt(x, y); c != nil && c.Width > 0 {
			out += c.Content
		}
	}
	return out
}

func grouped() *Menu {
	return &Menu{Labels: []string{"Copy", "Rename", "Close"}, Icons: []string{"❐", "", "✕"}, Keys: []string{"", "f2", "ctrl+w"},
		Cuts: []bool{false, false, true}, Method: ansi.GraphemeWidth}
}

func TestIconsKeysAndLines(t *testing.T) {
	m := grouped()
	if b := m.Box(80, 24); b.Width != 20 || b.Height != 6 {
		t.Fatalf("box %v", b)
	}
	screen := uv.NewScreenBuffer(20, 6)
	m.Draw(screen, 20, 6, Styles{})
	for y, want := range []string{
		"┌──────────────────┐",
		"│ ❐ Copy           │",
		"│   Rename      f2 │",
		"├──────────────────┤",
		"│ ✕ Close   ctrl+w │",
		"└──────────────────┘",
	} {
		if got := row(screen, y, 20); got != want {
			t.Errorf("row %d = %q, want %q", y, got, want)
		}
	}
}

func TestNarrowScreenDropsTheKeys(t *testing.T) {
	m := grouped()
	if b := m.Box(19, 24); b.Width != 12 {
		t.Fatalf("width %d", b.Width)
	}
	screen := uv.NewScreenBuffer(12, 6)
	m.Draw(screen, 19, 6, Styles{})
	if got, want := row(screen, 4, 12), "│ ✕ Close  │"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestSelectionAndScrollingPassOverLines(t *testing.T) {
	m := grouped()
	m.Move(1)
	m.Move(1)
	if m.At != 2 {
		t.Fatalf("at %d", m.At)
	}
	// Two rows: the line and the last choice.
	if got := shown(m, 80, 4); !slices.Equal(got, []int{2}) || m.First() != 2 || m.Len() != 4 {
		t.Errorf("shows %v from %d of %d", got, m.First(), m.Len())
	}
	m.Move(-1)
	if got := shown(m, 80, 4); m.At != 1 || !slices.Equal(got, []int{1}) {
		t.Errorf("at %d, shows %v", m.At, got)
	}
	m.Scroll(0, 2)
	if got := shown(m, 80, 4); m.At != 1 || !slices.Equal(got, []int{0, 1}) {
		t.Errorf("scrolled up: at %d, shows %v", m.At, got)
	}
	m.Scroll(2, 2)
	if got := shown(m, 80, 4); m.At != 2 || !slices.Equal(got, []int{2}) {
		t.Errorf("scrolled down: at %d, shows %v", m.At, got)
	}
}
