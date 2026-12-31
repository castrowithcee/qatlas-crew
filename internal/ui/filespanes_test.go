package ui

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// inPanes shows /srv/a of one on the left and /srv/b on the right, which has the keyboard.
func inPanes(t *testing.T, targets ...string) *fleet {
	t.Helper()
	f := withRealFiles(t, targets...)
	f.goes("/srv/a")
	f.clickOn("filespanes")
	f.shown("one", "/home/me")
	f.goes("/srv/b")
	f.wantPanes(1, "a", "b")
	return f
}

// wantPanes checks the names of the tabs of each pane and which one has the keyboard.
func (f *fleet) wantPanes(cur int, want ...string) {
	f.t.Helper()
	var got []string
	for _, p := range f.model.files.panes {
		var names []string
		for _, a := range p.tabs {
			_, name := f.model.filesWhere(a)
			names = append(names, name)
		}
		got = append(got, strings.Join(names, " "))
	}
	if !slices.Equal(got, want) || f.model.files.cur != cur {
		f.t.Errorf("panes %q with the keyboard at %d, want %q at %d", got, f.model.files.cur, want, cur)
	}
}

// restarts goes on with a new client that has what this one remembered.
func (f *fleet) restarts() {
	f.t.Helper()
	side, err := LoadSidebar(f.model.side.file)
	if err != nil {
		f.t.Fatal(err)
	}
	side.Alerts, side.Prompts = f.model.side.Alerts, f.model.side.Prompts
	next := NewMachines(f.all, PaneRoom(wide, 24, side), side, f.model.areas.make)
	next.after, next.copy = f.model.after, f.model.copy
	f.model.transfers.all.Close()
	f.model = next
	f.t.Cleanup(next.transfers.all.Close)
	f.readKeys(ownBindings)
	f.sized(wide)
}

func (f *fleet) sized(width int) {
	f.send(tea.WindowSizeMsg{Width: width, Height: 24})
	f.settle()
}

func TestTwoPanes(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inPanes(t, "two")
		left, right := f.model.files.panes[0].front().Area.(*testKeeper), f.model.files.front().Area.(*testKeeper)
		f.snapshot("files_panes")
		left.take()
		right.take()

		// Keys go to one pane, a click or a key makes the other one that.
		f.types("x")
		f.clickOn("filesbody")
		f.shown("one", "/srv/a")
		f.types("y")
		f.types("f6", "z")
		if l, r := strings.Join(left.take(), "\n"), strings.Join(right.take(), "\n"); strings.Contains(l, "key x") ||
			!strings.Contains(l, "key y") || strings.Contains(l, "key z") || !strings.Contains(r, "key x") || !strings.Contains(r, "key z") {
			t.Errorf("the left one got %q, the right one %q", l, r)
		}
		for _, one := range []struct {
			action string
			cur    int
		}{{"focus_pane_left", 0}, {"focus_pane_left", 0}, {"focus_pane_right", 1}, {"cycle_pane_next", 0}, {"last_pane", 1}} {
			f.send(does(func(m *Model) { m.do(one.action) }))
			f.settle()
			f.wantPanes(one.cur, "a", "b")
		}
		f.rightClick("filesbody")
		f.wantPanes(0, "a", "b")

		// The places are about the pane with the keyboard, also another machine and more tabs.
		f.clickOn("place:disk")
		f.wantPanes(0, "Whole disk", "b")
		f.clickOn("filesnew:right")
		f.wantPanes(1, "Whole disk", "b b")
		f.clickOn("place:machine:" + f.id("two"))
		f.shown("two", "/home/me")
		f.wantPanes(1, "Whole disk", "b me")
		f.clickOn("filestab:right:0")
		f.shown("one", "/srv/b")
		f.clickOn("filestab:0")
		f.shown("one", "/")
		f.clickOn("filesclose:0") // the last tab takes the pane with it
		f.wantPanes(0, "b me")
		f.shown("one", "/srv/b")
	})
}

func TestTheLineBetweenThePanes(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inPanes(t)
		f.model.side.file = filepath.Join(t.TempDir(), "client.json")
		widths := func() (int, int) {
			boxes := f.model.layout().files
			return boxes[0].at.Width, boxes[1].at.Width
		}
		even, _ := widths()
		x, y := f.find("filesline")
		drag := func(to int) {
			f.send(press(x-left, y), move(x+1-left, y), move(to-left, y), release(to-left, y))
			f.settle()
			x, _ = f.find("filesline")
		}
		drag(x + 3)
		if l, r := widths(); l != even+3 || l+r+1 != 80 {
			t.Errorf("%d and %d columns", l, r)
		}
		drag(5)
		if l, _ := widths(); l != minFilesPane {
			t.Errorf("%d columns, less than there may be", l)
		}
		f.restarts()
		if l, _ := widths(); l != minFilesPane {
			t.Errorf("%d columns after a restart", l)
		}
		f.pass(time.Second)
		f.on("filesline")
		f.on("filesline")
		f.settle()
		if l, _ := widths(); l != even {
			t.Errorf("%d columns after a double click", l)
		}
	})
}

// In little room only the pane with the keyboard shows. The other one stays as it is and can be reached.
func TestPanesWithoutRoom(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inPanes(t)
		file := f.model.files.panes[0].front()
		f.sized(90)
		f.shown("one", "/srv/b")
		if file.told {
			t.Error("the hidden pane takes itself as shown")
		}
		f.snapshot("files_panes_narrow")
		f.clickOn("filesother")
		f.shown("one", "/srv/a")
		f.types("f6")
		f.shown("one", "/srv/b")
		f.sized(50)
		if n := len(f.model.layout().files); n != 1 {
			t.Errorf("the narrow view has %d panes", n)
		}
		f.clickOn("filesother")
		f.shown("one", "/srv/a")
		f.clickOn("filesother")
		f.shown("one", "/srv/b")
		f.sized(wide)
		f.wantPanes(1, "a", "b")
		if !file.told {
			t.Error("the other pane does not show again")
		}

		f.clickOn("filespanes")
		f.wantPanes(0, "a b")
		f.sized(90)
		f.clickOn("filespanes")
		f.wantPanes(0, "a b")
		if !strings.Contains(f.model.hint.text, "Not enough room") {
			t.Errorf("says %q", f.model.hint.text)
		}
	})
}

func TestPanesOutliveTheClient(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inPanes(t, "two")
		f.model.side.file = filepath.Join(t.TempDir(), "client.json")
		f.clickOn("filesnew:right")
		f.clickOn("place:machine:" + f.id("two"))
		f.clickOn("filestab:right:0")
		f.restarts()
		f.wantPanes(1, "a", "b me")
		f.shown("one", "/srv/b")
		f.clickOn("filesbody")
		f.restarts()
		f.wantPanes(0, "a", "b me")

		// What an earlier version has written has one pane.
		old := `{"files":{"open":true,"tabs":[{"root":"/x"},{"machine":"` + f.id("one") + `","root":"/y"}],"at":1}}`
		if err := store.WriteState(f.model.side.file, sidebarFormat, json.RawMessage(old)); err != nil {
			t.Fatal(err)
		}
		f.restarts()
		f.wantPanes(0, "x y")
		f.shown("one", "/y")

		// Without a machine its tabs go, and a pane that had no others.
		f.model.side.Files.Tabs[1].Machine, f.model.side.Files.Tabs[0].Machine = "gone", "gone"
		f.model.side.Files.Right = &filesRight{Tabs: []filesPlace{{FilesAt: api.FilesAt{Root: "/z"}}}, Keys: true}
		f.model.side.save()
		f.restarts()
		f.wantPanes(0, "z")
	})
}

// Text of either pane that is not saved is asked about by whatever ends its tab, and stays when the panes become one.
func TestUnsavedTextInTheOtherPane(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inPanes(t)
		refusesDrafts(f.servers["one"])
		f.inTab(func(h Host) { h.OpenFile(api.FilesAt{Root: "/srv", Path: "b/a.txt"}, FileSpot{}) })
		f.wantPanes(1, "a", "b a.txt")
		file := f.model.files.front().Area.(*testFile)
		file.editing, file.work = true, WorkAtRisk
		f.clickOn("filesbody")

		f.inTab(func(h Host) { h.OpenFile(api.FilesAt{Root: "/srv/b", Path: "a.txt"}, FileSpot{Edit: true}) })
		f.wantPanes(1, "a", "b a.txt")
		if n := len(file.spots); n != 2 || f.model.files.front().Area != Area(file) {
			t.Errorf("opened %d times", n)
		}
		f.clickOn("filesbody")
		f.clickOn("filesclose:right:1")
		f.says("Close tab?", "Unsaved changes will be lost.")
		f.presses("Cancel")

		f.clickOn("filesbody")
		f.send(does((*Model).detach))
		f.settle()
		f.wantsAnAnswer(file)
		f.presses("Cancel")

		f.clickOn("filesbody:right")
		f.clickOn("filespanes")
		f.wantPanes(0, "a b a.txt")
		if f.model.files.front().Area != Area(file) || file.work != WorkAtRisk || f.model.pop != nil {
			t.Errorf("state %d\n%s", file.work, f.screen())
		}
		f.types("esc") // to the folder it was opened from last, which is beside it now
		f.shown("one", "/srv/a")
	})
}

// Each pane goes on without the machine of the other one.
func TestAPaneWithoutItsMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inPanes(t, "two")
		f.clickOn("place:machine:" + f.id("two"))
		f.wantPanes(1, "a", "me")
		left := f.model.files.panes[0].front().Area.(*testKeeper)
		f.lose("one", errors.New("no way there"))
		left.take()
		f.sees("No connection to one, trying again.", true)
		f.clickOn("filesbody")
		f.wantPanes(0, "a", "me")
		f.types("x")
		if got := left.take(); slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, "key") }) {
			t.Errorf("the area got %q", got)
		}
		f.types("f6")
		f.shown("two", "/home/me")
	})
}

func (f *fleet) cuts(at ...api.FilesAt) {
	f.t.Helper()
	f.inTab(func(h Host) { h.CutFiles(at) })
}

func (f *fleet) putsIn(folder string) {
	f.t.Helper()
	f.inTab(func(h Host) { h.PasteFiles(api.FilesAt{Root: folder}, "") })
}

func TestCuttingBetweenThePanes(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inPanes(t)
		disk := f.disk("one")
		for p, content := range map[string]string{"a/x": "x", "a/y": "y", "b": clienttest.Folder, "b/y": "old"} {
			disk.Add("/srv/"+p, content)
		}
		f.clickOn("filesbody")
		f.cuts(api.FilesAt{Root: "/srv/a", Path: "x"}, api.FilesAt{Root: "/srv/a", Path: "y"})
		f.putsIn("/srv/a")
		f.has("one", map[string]string{"/srv/a/x": "x"})
		if f.model.hint.text != "They are in that folder already" {
			t.Errorf("says %q", f.model.hint.text)
		}
		f.types("f6")
		f.putsIn("/srv/b")
		f.says(`"y" is there already`)
		f.has("one", map[string]string{"/srv/a/x": "x", "/srv/b/y": "old"})
		f.presses("Keep both")
		f.has("one", map[string]string{"/srv/a/x": "", "/srv/a/y": "", "/srv/b/x": "x", "/srv/b/y": "old", "/srv/b/y (2)": "y"})
		f.offers("2 entries moved to b")
		if j := f.job(); j.Order.Work != transfer.WorkWithin || len(f.extras) != 0 || f.model.transfers.copied != nil {
			t.Errorf("%+v, %d more connections, still cut %v", j.Order, len(f.extras), f.model.transfers.copied)
		}
		f.inTab(func(h Host) { h.Undo() })
		f.has("one", map[string]string{"/srv/a/x": "x", "/srv/a/y": "y", "/srv/b/x": "", "/srv/b/y": "old"})
	})
}

func TestCopyingBetweenThePanes(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inPanes(t, "two")
		f.disk("one").Add("/srv/a/x", "x")
		f.disk("one").Add("/srv/b", clienttest.Folder)
		f.disk("two").Add("/home/me", clienttest.Folder)
		copies := func() { f.inTab(func(h Host) { h.CopyFiles([]api.FilesAt{{Root: "/srv/a", Path: "x"}}) }) }
		f.clickOn("filesbody")
		copies()
		f.types("f6")
		f.putsIn("/srv/b")
		f.has("one", map[string]string{"/srv/a/x": "x", "/srv/b/x": "x"})
		// The same folder below another root: the copy goes beside the original.
		f.inTab(func(h Host) { h.PasteFiles(api.FilesAt{Root: "/srv", Path: "a"}, "x") })
		f.has("one", map[string]string{"/srv/a/x (2)": "x"})

		// To another machine files are only copied, also those that were cut.
		f.clickOn("place:machine:" + f.id("two"))
		f.wantPanes(1, "a", "me")
		f.clickOn("filesbody")
		f.cuts(api.FilesAt{Root: "/srv/a", Path: "x"})
		f.types("f6")
		f.putsIn("/home/me")
		f.has("two", map[string]string{"/home/me/x": "x"})
		f.has("one", map[string]string{"/srv/a/x": "x"})
		if f.job().Order.Move || f.model.transfers.copied == nil {
			t.Errorf("%+v", f.job().Order)
		}
		f.apart()
	})
}

// What does not move stays where it was, also if the machine is lost meanwhile.
func TestACutThatFails(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inPanes(t)
		disk := f.disk("one")
		disk.Add("/srv/a/x", "x")
		disk.Add("/srv/b", clienttest.Folder)
		disk.Refuse("/srv/b/x", "no permission")
		at := api.FilesAt{Root: "/srv/a", Path: "x"}
		f.cuts(at)
		f.putsIn("/srv/b")
		f.has("one", map[string]string{"/srv/a/x": "x", "/srv/b/x": ""})
		if f.job().Trouble != 1 {
			t.Errorf("%+v", f.job())
		}
		disk.Refuse("/srv/b/x", "")

		release := disk.Hold()
		f.cuts(at)
		f.putsIn("/srv/b")
		f.lose("one", errors.New("no way there"))
		release()
		f.settle()
		if got := disk.Has("/srv/a/x") + disk.Has("/srv/b/x"); got != "x" {
			t.Errorf("there is %q", got)
		}
	})
}

func TestCommonRoot(t *testing.T) {
	for _, tt := range []struct {
		a, b, want string
		at         api.FilesAt
		below      string
	}{
		{"/srv/a", "/srv/a", "/srv/a", api.FilesAt{Root: "/srv/a", Path: "x/y"}, "x/y"},
		{"/srv", "/srv/a", "/srv", api.FilesAt{Root: "/srv/a", Path: "x"}, "a/x"},
		{"/srv/a", "/srv", "/srv", api.FilesAt{Root: "/srv/a"}, "a"},
		{"/srv/a", "/srv/ab", "/", api.FilesAt{Root: "/srv/ab", Path: "x"}, "srv/ab/x"},
		{"/", "/srv", "/", api.FilesAt{Root: "/srv"}, "srv"},
		{`C:\Users`, `c:\Windows`, `C:\`, api.FilesAt{Root: `c:\Windows`, Path: "a/b"}, "Windows/a/b"},
		{`C:\`, `C:\Users`, `C:\`, api.FilesAt{Root: `C:\`, Path: "a"}, "a"},
		{`C:\Users`, `D:\Users`, "", api.FilesAt{}, ""},
		{`\\host\share\a`, `\\host\share\b`, `\\host\share\`, api.FilesAt{Root: `\\host\share\b`, Path: "x"}, "b/x"},
		{`\\host\one\a`, `\\host\two\a`, "", api.FilesAt{}, ""},
		{"", "/srv", "", api.FilesAt{}, ""},
	} {
		got, ok := commonRoot(tt.a, tt.b)
		if got != tt.want || ok != (tt.want != "") {
			t.Errorf("%s and %s: %q, %t", tt.a, tt.b, got, ok)
		}
		if ok && belowRoot(got, tt.at) != tt.below {
			t.Errorf("%+v is %q below %s", tt.at, belowRoot(got, tt.at), got)
		}
	}
}

// A saved window without a second pane says nothing about one, so that an earlier version reads it as before.
func TestOnePaneIsSavedAsBefore(t *testing.T) {
	b, err := json.Marshal(filesSaved{Open: true, Tabs: []filesPlace{{FilesAt: api.FilesAt{Root: "/srv"}}}})
	if want := `{"open":true,"tabs":[{"root":"/srv"}]}`; err != nil || string(b) != want {
		t.Errorf("%s, %v, want %s", b, err, want)
	}
}
