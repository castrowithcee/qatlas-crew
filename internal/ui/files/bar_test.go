package files

import (
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// barRows are the rows of the screen that hold the bar in its last column.
func (f *fixture) barRows() (x, top, bottom int) {
	f.t.Helper()
	lines := f.screen()
	top = -1
	for y, line := range lines {
		r := []rune(line)
		if len(r) == 0 {
			continue
		}
		if last := r[len(r)-1]; last == '▐' || last == '▕' {
			if top < 0 {
				x, top = len(r)-1, y
			}
			bottom = y
		}
	}
	if top < 0 {
		f.t.Fatalf("no scroll bar\n%s", strings.Join(lines, "\n"))
	}
	return x, top, bottom
}

// drag takes the thumb at the row from to the row to.
func (f *fixture) dragBar(x, from, to int) {
	f.t.Helper()
	f.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: from})
	f.send(tea.MouseMotionMsg{Button: tea.MouseLeft, X: x, Y: from + 1})
	f.send(tea.MouseMotionMsg{Button: tea.MouseLeft, X: x, Y: to})
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: to})
	f.settle()
}

func (f *fixture) wheel(x, y int, button tea.MouseButton) {
	f.send(tea.MouseWheelMsg{Button: button, X: x, Y: y})
	f.settle()
}

func longDisk() *disk {
	d := newDisk()
	var entries []api.FileEntry
	for i := range 60 {
		entries = append(entries, file("entry"+strconv.Itoa(100+i)))
	}
	d.folders[key(d.root, "")] = entries
	var b strings.Builder
	for i := range 80 {
		b.WriteString("line " + strconv.Itoa(100+i) + "\n")
	}
	d.files[key(d.root, "entry100")] = text(b.String())
	return d
}

// scrolls drags the bar to both ends, clicks beside the thumb and turns the
// wheel.
func (f *fixture) scrolls(first, last string) {
	f.t.Helper()
	x, top, bottom := f.barRows()
	f.dragBar(x, top, bottom+5)
	f.see(last)
	f.gone(first)
	f.dragBar(x, bottom, 0)
	f.see(first)
	f.tap(x, bottom)
	f.settle()
	f.see(last)
	f.tap(x, top)
	f.settle()
	f.see(first)
	f.wheel(x-3, top+2, tea.MouseWheelDown)
	f.wheel(x-3, top+2, tea.MouseWheelDown)
	f.wheel(x-3, top+2, tea.MouseWheelDown)
	f.wheel(x-3, top+2, tea.MouseWheelDown)
}

func TestScrollBarOfTheListTheViewAndTheEditor(t *testing.T) {
	f := start(t, 90, 20, longDisk())
	f.click("Files")
	f.scrolls("entry100", "entry159")
	f.wheel(50, 10, tea.MouseWheelUp)

	f.open("entry100")
	f.see("line 100")
	f.scrolls("line 100", "line 179")

	x, top, _ := f.barRows()
	f.tap(x, top)
	f.settle()
	f.click("Edit")
	f.see("line 100")
	f.scrolls("line 100", "line 179")
	if f.area.at.edit == nil || f.area.at.edit.editor.Modified() {
		t.Fatal("the bar changed the text")
	}
}

func TestNoScrollBarWhereAllFits(t *testing.T) {
	d := newDisk()
	d.folders[key(d.root, "")] = []api.FileEntry{file("one")}
	f := start(t, 90, 20, d)
	f.click("Files")
	for _, line := range f.screen() {
		if strings.HasSuffix(line, "▐") {
			t.Fatalf("a bar beside a short list: %q", line)
		}
	}
}

func TestOneClickOpensTheMarkedEntry(t *testing.T) {
	f := start(t, 90, 20, longDisk())
	f.click("Files")
	f.click("entry102")
	if f.area.at.file != nil {
		t.Fatal("the first click opened")
	}
	f.click("entry102")
	if f.area.at.file == nil {
		t.Fatal("the second click did not open")
	}
}

func TestScrollBarsOfTheMatchesAndTheComparison(t *testing.T) {
	d := longDisk()
	for i := range 60 {
		d.matches.Matches = append(d.matches.Matches, api.FileMatch{Path: "entry100", Line: i + 1, Text: "hit" + strconv.Itoa(100+i)})
	}
	f := start(t, 90, 20, d)
	f.click("Files")
	f.click("Find text")
	f.type_("hit")
	f.press(enter)
	f.scrolls("hit100", "hit159")

	p := f.area.at
	p.grep = nil
	c := &compare{}
	for i := range 60 {
		c.lines = append(c.lines, diffLine{sign: '+', text: "new" + strconv.Itoa(100+i) + "\n"})
	}
	p.edit = &buffer{root: d.root, path: "entry100", compare: c}
	p.edit.editor, _ = f.area.newEditor("entry100", "")
	f.send(ui.Wake())
	f.scrolls("new100", "new159")
}
