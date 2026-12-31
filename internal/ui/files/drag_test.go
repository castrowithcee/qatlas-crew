package files

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// inFolders shows /srv of this machine in the left pane of the Files window and /srv/docs in the right one.
func inFolders(t *testing.T, targets ...string) (f *abroad, left, right *Area) {
	t.Helper()
	f = amongMachines(t, targets...)
	for target, s := range f.servers {
		s.SetDirs(api.Dirs{Path: "/srv"})
		for p, content := range map[string]string{"a.txt": "a", "b.txt": "b", "sub": clienttest.Folder, "sub/deep": clienttest.Folder,
			"sub/in.txt": "in"} {
			if target == "" {
				f.disks[target].Add("/srv/"+p, content)
			}
		}
	}
	f.window()
	left = f.area
	f.click("Two panes")
	right = f.area
	right.ShowFolder(api.FilesAt{Root: "/srv/docs"})
	f.settle()
	f.see("old.txt", "a.txt")
	return f, left, right
}

// last is the last place on the screen with the text, that in the right pane.
func (f *fixture) last(text string) (x, y int) {
	f.t.Helper()
	x = -1
	for i, line := range f.screen() {
		if at := strings.LastIndex(line, text); at >= 0 {
			if n := utf8.RuneCountInString(line[:at]); n >= x {
				x, y = n, i
			}
		}
	}
	if x < 0 {
		f.t.Fatalf("no %q\n%s", text, strings.Join(f.screen(), "\n"))
	}
	return x, y
}

// takes holds the button on a text of the left pane and moves the pointer to x, y.
func (f *fixture) takes(text string, x, y int) {
	f.t.Helper()
	fromX, fromY := f.at(text)
	f.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: fromX, Y: fromY})
	f.send(tea.MouseMotionMsg{Button: tea.MouseLeft, X: fromX + 1, Y: fromY}, tea.MouseMotionMsg{Button: tea.MouseLeft, X: x, Y: y})
}

// letsGo drops what is held, after the pointer has said what that does.
func (f *fixture) letsGo(x, y int, says string) {
	f.t.Helper()
	f.see(says)
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.gone(" " + says + " ")
}

func (f *abroad) onDisk(target string, want map[string]string) {
	f.t.Helper()
	for p, content := range want {
		f.until(p, func() bool { return f.disks[target].Has(p) == content })
	}
}

// marksWithAllInIt checks what is highlighted over any of the rows from first to last, which show a folder with all in it.
func (f *fixture) marksWithAllInIt(folder, first, last string) {
	f.t.Helper()
	left, above := f.at("▱ Files  ×") // the tab, whose row is right above the area
	x, top := f.at(first)
	_, bottom := f.at(last)
	want := ui.Rect{Y: top - above - 1, Width: f.area.width, Height: bottom - top + 1}
	for y := top; y <= bottom; y++ {
		at := f.area.FilesDropAt(x-left+1, y-above-1)
		if under(at.In.Root, at.In.Path) != folder || at.At != want {
			f.t.Errorf("row %d: %+v, want %+v", y, at, want)
		}
	}
}

// copies is what the server of this machine was asked to copy or move since the last call.
func (f *abroad) copies() (out []api.FilesCopy) {
	f.t.Helper()
	f.settle()
	for _, r := range f.servers[""].Requests() {
		if r.Method == api.MethodFilesCopy {
			out = append(out, decode[api.FilesCopy](json.RawMessage(r.Params)))
		}
	}
	return out
}

func TestDraggingFromPaneToPane(t *testing.T) {
	f, left, _ := inFolders(t, "one")
	x, y := f.last("old.txt")
	f.takes("a.txt", x, y+3) // where the list has no more rows
	f.snapshot("window_drag")
	f.letsGo(x, y+3, "Move a.txt to docs")
	f.onDisk("", map[string]string{"/srv/docs/a.txt": "a", "/srv/a.txt": ""})
	f.until("the hint", func() bool { return f.shows("a.txt moved to docs") })
	f.area = left
	f.press(ctrl('z'))
	f.onDisk("", map[string]string{"/srv/docs/a.txt": "", "/srv/a.txt": "a"})
	f.until("both in the list", func() bool { f.refresh(); return f.shows("a.txt") })

	// All selected ones go if one of them is taken, into the folder of the row.
	f.ctrlClick("a.txt")
	f.ctrlClick("b.txt")
	f.see("2 selected")
	f.takes("a.txt", x, y)
	f.letsGo(x, y, "Move 2 entries to docs")
	f.onDisk("", map[string]string{"/srv/docs/a.txt": "a", "/srv/docs/b.txt": "b", "/srv/a.txt": "", "/srv/b.txt": ""})
	f.until("the list without them", func() bool { f.refresh(); return !f.shows("2 selected") })

	// To another machine they are copied.
	f.send(tea.KeyPressMsg(f6))
	f.click("● one")
	f.until("the other machine", func() bool { return f.shows("one: srv") })
	x, y = f.last("docs/")
	f.takes("sub/", x, y)
	f.letsGo(x, y, "Copy sub to docs on one")
	f.onDisk("one", map[string]string{"/srv/docs/sub/in.txt": "in"})
	f.onDisk("", map[string]string{"/srv/sub/in.txt": "in"})
}

func TestDraggingInTheListOfASpace(t *testing.T) {
	f := amongMachines(t)
	f.disks[""].Add("/srv/a.txt", "a")
	f.disks[""].Add("/srv/b.txt", "b")
	f.disks[""].Add("/srv/docs/a.txt", "old")
	f.refresh()
	f.ctrlClick("b.txt")
	x, y := f.at("docs/")
	f.takes("a.txt", x+2, y) // which is not selected, so it goes alone
	f.letsGo(x+2, y, "Move a.txt to docs")
	f.until("the question", func() bool { return f.shows(`"a.txt" is there already`) })
	f.onDisk("", map[string]string{"/srv/a.txt": "a", "/srv/docs/a.txt": "old"})
	f.click("Keep both")
	f.onDisk("", map[string]string{"/srv/a.txt": "", "/srv/docs/a.txt": "old", "/srv/docs/a.txt (2)": "a"})
	f.until("the hint", func() bool { return f.shows("moved to docs") }) // only then it can be undone
	f.press(ctrl('z'))
	f.onDisk("", map[string]string{"/srv/a.txt": "a", "/srv/docs/a.txt (2)": ""})

	// Out of an open folder to the one above, and over the way up to the one above that.
	f.press(esc)
	f.click("▸ ▱ docs")
	f.see("old.txt")
	f.marksWithAllInIt("/srv/docs", "docs/", "old.txt")
	x, y = f.at("b.txt")
	f.takes("old.txt", x, y)
	f.letsGo(x, y, "Move old.txt to srv")
	f.onDisk("", map[string]string{"/srv/docs/old.txt": "", "/srv/old.txt": "old"})
	x, y = f.at(" ..")
	f.takes("b.txt", x+1, y)
	f.letsGo(x+1, y, "Move b.txt to Whole disk")
	f.onDisk("", map[string]string{"/srv/b.txt": "", "/b.txt": "b"})
}

func TestNothingComesOfADragWithoutAPlace(t *testing.T) {
	f, left, right := inFolders(t)
	f.click("▸ ▱ sub")
	f.see("in.txt")
	f.copies()
	for _, tt := range []struct{ from, to, says string }{
		{"a.txt", "b.txt", "Already in this folder"}, {"in.txt", "sub/", "Already in this folder"},
		{"sub/", "sub/", "A folder cannot go into itself"}, {"sub/", "in.txt", "A folder cannot go into itself"},
		{"sub/", "deep/", "A folder cannot go into itself"}, {"a.txt", "Places", "Let go to cancel"},
	} {
		x, y := f.at(tt.to)
		f.takes(tt.from, x+4, y)
		f.letsGo(x+4, y, tt.says)
	}

	rightX, rightY := f.last("old.txt")
	f.takes("a.txt", rightX, rightY)
	f.see("Move a.txt to docs")
	f.press(esc)
	f.gone("Move a.txt")
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: rightX, Y: rightY})

	// A click that slips to the row of a folder beside it is no drag.
	x, y := f.at("deep/")
	f.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y + 1})
	f.send(tea.MouseMotionMsg{Button: tea.MouseLeft, X: x, Y: y}, tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})

	// Neither does a pane without a list take anything, nor is anything but an entry taken.
	right.findText(right.at)
	f.takes("a.txt", rightX, rightY)
	f.letsGo(rightX, rightY, "No folder shows here")
	f.takes("NAME", rightX, rightY)
	f.gone("Move", "Let go", "No folder shows here")
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: rightX, Y: rightY})
	if got := f.copies(); len(got) != 0 || left.at.count() != 0 {
		t.Errorf("asked for %+v, %d selected", got, left.at.count())
	}
	f.onDisk("", map[string]string{"/srv/a.txt": "a", "/srv/b.txt": "b", "/srv/sub/in.txt": "in", "/srv/docs/old.txt": "old"})
}

func TestDraggingAroundAnArchive(t *testing.T) {
	f := opened(t, 100, 30, packed())
	f.goAt("back.tar.gz")
	f.press(right)
	f.see("dump.sql")
	f.requests()
	x, y := f.at("same.txt")
	f.takes("dump.sql", x, y)
	f.letsGo(x, y, "An archive is read only")
	x, y = f.at("dump.sql")
	f.takes("same.txt", x, y)
	f.letsGo(x, y, "An archive is read only")
	if got := f.requests(); slices.Contains(got, api.MethodFilesCopy) {
		t.Errorf("asked for %q", got)
	}
}

// Folders apart move below the folder that holds both, not from the top of the disk, where a link may be on the way.
func TestTheRootOfAMoveByDragging(t *testing.T) {
	f, left, _ := inFolders(t)
	left.ShowFolder(api.FilesAt{Root: "/srv/sub"})
	f.settle()
	f.copies()
	x, y := f.last("old.txt")
	f.takes("in.txt", x, y)
	f.letsGo(x, y, "Move in.txt to docs")
	f.onDisk("", map[string]string{"/srv/docs/in.txt": "in", "/srv/sub/in.txt": ""})
	got := f.copies()
	if len(got) != 1 || !got[0].Move || got[0].Root != "/srv" || got[0].From.Root != "/srv" || got[0].Path != "docs" ||
		!slices.Equal(got[0].Paths, []string{"sub/in.txt"}) {
		t.Errorf("asked for %+v", got)
	}
}
