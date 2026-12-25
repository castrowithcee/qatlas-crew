package ui

import (
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/rivo/uniseg"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/news"
)

// cellOf is the cell of the first text of the screen that reads as label.
func (f *fixture) cellOf(label string) (x, y int) {
	f.t.Helper()
	screen := f.screen()
	for y, l := range strings.Split(screen, "\n") {
		if i := strings.Index(l, label); i >= 0 {
			return utf8.RuneCountInString(l[:i]), y
		}
	}
	f.t.Fatalf("no %q\n%s", label, screen)
	return 0, 0
}

// down, to and up are the mouse in cells of the screen.
func cellDown(x, y int) tea.Msg { return tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y} }
func cellTo(x, y int) tea.Msg   { return tea.MouseMotionMsg{Button: tea.MouseLeft, X: x, Y: y} }
func cellUp(x, y int) tea.Msg   { return tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y} }

func (f *fixture) pull(x, y, toX, toY int) { f.drag(x, y, [2]int{toX, toY}) }

func (f *fixture) copiedIs(want string) {
	f.t.Helper()
	if len(f.copies) == 0 || f.copies[len(f.copies)-1] != want {
		f.t.Fatalf("copied %q, want %q\n%s", f.copies, want, f.screen())
	}
	f.copies = nil
}

func asked(t *testing.T, lines ...string) (*fixture, *bool) {
	t.Helper()
	f, _ := shown(t, nil)
	f.model.copy = func(string) {}
	ran := new(bool)
	f.model.show(&dialog{title: "Ask", lines: lines, buttons: []string{"Go", "Cancel"}, accept: func(*Model) { *ran = true }})
	return f, ran
}

func TestDragInAWindowCopiesItsText(t *testing.T) {
	f, ran := asked(t, "alpha beta", outstand("gamma")+" delta")
	x, y := f.cellOf("alpha")
	gx, gy := f.cellOf("gamma")
	f.pull(x+6, y, gx+4, gy)
	f.copiedIs("beta\ngamma")
	if f.model.pop == nil || *ran {
		t.Error("the drag closed the window")
	}

	bx, by := f.cellOf(" Go ")
	f.pull(x, y, bx+1, by) // over a button and let go there
	if f.model.pop == nil || *ran {
		t.Error("a drag pressed a button")
	}
	f.copies = nil
	f.pull(bx+1, by, x, y) // and from a button
	f.pull(x, y, x, y)     // no motion
	if len(f.copies) != 0 || f.model.pop == nil || *ran {
		t.Errorf("copied %q", f.copies)
	}
	f.tap(bx+1, by)
	if !*ran {
		t.Error("a click presses the button still")
	}
}

func TestWrappedAndWideTextOfAWindow(t *testing.T) {
	long := strings.Repeat("lorem ipsum ", 8) + "end"
	f, _ := asked(t, long, "界界 wide")
	x, y := f.cellOf("lorem")
	_, wy := f.cellOf("wide")
	if wy-y < 2 {
		t.Fatalf("the line does not wrap\n%s", f.screen())
	}
	f.pull(x, y, x+51, wy-1)
	f.copiedIs(long)
	f.pull(x+1, wy, x+2, wy) // the second half of a wide character counts as it
	f.copiedIs("界界")
}

func TestDoubleClickInAWindowCopiesAWord(t *testing.T) {
	f, _ := asked(t, "alpha beta")
	x, y := f.cellOf("beta")
	f.tap(x+1, y)
	f.tap(x+1, y)
	f.copiedIs("beta")
}

func TestDragBeyondAWindowScrolls(t *testing.T) {
	var lines []string
	for i := range 60 {
		lines = append(lines, "line"+strings.Repeat("i", i%5)+"!")
	}
	lines[0], lines[59] = "first", "last"
	f, _ := asked(t, lines...)
	x, y := f.cellOf("first")
	f.send(cellDown(x, y), cellTo(x+1, y), cellTo(x+20, 40))
	d := f.model.pop.(*dialog)
	if d.first == 0 || !d.EdgeHeld() {
		t.Fatalf("did not scroll: %d", d.first)
	}
	for range 100 {
		f.send(textScrollMsg{})
	}
	f.send(cellUp(x+20, 40))
	f.copiedIs(strings.Join(lines, "\n"))
}

func TestWithoutCopyOnSelectCtrlCCopiesFromAWindow(t *testing.T) {
	f, ran := asked(t, "alpha beta")
	withMouse(f, func(m *config.Mouse) { m.CopyOnSelect = false })
	f.press("ctrl+c")
	x, y := f.cellOf("alpha")
	f.pull(x, y, x+4, y)
	if len(f.copies) != 0 {
		t.Fatalf("letting go copied %q", f.copies)
	}
	f.press("ctrl+c")
	f.copiedIs("alpha")
	f.press("ctrl+c") // it stays
	f.copiedIs("alpha")
	if f.model.done || *ran || f.model.pop == nil {
		t.Error("ctrl+c did more than copy")
	}
}

func TestSelectingInTheKeyList(t *testing.T) {
	f, _ := shown(t, nil)
	f.model.copy = func(string) {}
	f.model.showKeys()
	s := f.model.pop.(*searchList)
	first, second := f.model.keyHelps()[0], f.model.keyHelps()[1]
	x, y := f.cellOf(first.text)
	f.pull(x, y, x+uniseg.StringWidth(first.text)-1, y)
	f.copiedIs(first.text)
	_, y2 := f.cellOf(second.text)
	f.pull(x, y, x+uniseg.StringWidth(second.text)-1, y2)
	got := strings.Split(f.copies[len(f.copies)-1], "\n")
	if len(got) != 2 || !strings.HasSuffix(got[1], second.text) || strings.HasPrefix(got[1], " ") {
		t.Errorf("copied %q", got)
	}
	f.copies = nil
	f.tap(x+1, y)
	f.tap(x+1, y)
	if f.model.pop != s || len(f.copies) != 1 {
		t.Errorf("a double click selects a word here: %q", f.copies)
	}
}

func TestWrappedRowsOfAListCopyAsOne(t *testing.T) {
	f, _ := shown(t, nil)
	f.model.copy = func(string) {}
	f.model.show(&searchList{title: "List", rows: func(*Model, []string, int, int) []listRow {
		return []listRow{{spans: []span{{text: "  a long"}}}, {spans: []span{{text: "    sentence"}}, more: true}}
	}})
	x, y := f.cellOf("a long")
	sx, sy := f.cellOf("sentence")
	f.send(cellDown(x, y), cellTo(sx+7, sy), cellUp(sx+7, sy))
	f.copiedIs("a long sentence")
}

func TestDragBeyondTheKeyListScrolls(t *testing.T) {
	f, _ := shown(t, nil)
	f.model.copy = func(string) {}
	f.model.showKeys()
	s := f.model.pop.(*searchList)
	first := f.model.keyHelps()[0].text
	x, y := f.cellOf(first)
	f.send(cellDown(x, y), cellTo(x+1, y), cellTo(x+1, 40), cellTo(x+2, 40))
	if s.first == 0 {
		t.Fatal("did not scroll")
	}
	f.send(cellUp(x+2, 40))
	if len(f.copies) != 1 || !strings.HasPrefix(f.copies[0], first+" ") || strings.Count(f.copies[0], "\n") < 25 {
		t.Errorf("copied %q", f.copies)
	}
}

func TestSelectingInOneColumnOfTheKeyList(t *testing.T) {
	f, _ := shown(t, nil)
	f.model.copy = func(string) {}
	f.model.showKeys()
	x, y := f.cellOf(inFiles)
	f.pull(x, y, x+20, y+2) // over the line below the heading
	got := f.copies[len(f.copies)-1]
	right := f.model.pop.(*searchList).onRight
	if !right || !strings.HasPrefix(got, inFiles+"\nNew file") || strings.Count(got, "\n") != 1 {
		t.Errorf("copied %q", got)
	}
}

func TestSelectingNewsLeavesTheLinesOut(t *testing.T) {
	f, _ := shown(t, nil)
	f.model.copy = func(string) {}
	opened := ""
	f.model.open = func(url string) error { opened = url; return nil }
	f.model.show(newsWindow("1.0.0", newsLines([]news.Release{{Version: "v1.0.0", Lines: []string{"### Title", "A sentence."}}})))
	x, y := f.cellOf("Title")
	ex, ey := f.cellOf(allNews)
	f.pull(x, y, ex+3, ey)
	f.copiedIs("Title\nA sentence.\n\nAll ")
	if opened != "" {
		t.Errorf("a drag opens %q", opened)
	}
}
