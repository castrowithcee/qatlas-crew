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
	m.Draw(screen, 10, 4, uv.Style{}, uv.Style{})
	for y, want := range map[int]string{1: "│ Größe  │", 2: "│ 漢字 x │"} {
		got := ""
		for x := range 10 {
			if c := screen.CellAt(x, y); c != nil && c.Width > 0 {
				got += c.Content
			}
		}
		if got != want {
			t.Errorf("row %d = %q, want %q", y, got, want)
		}
	}
}
