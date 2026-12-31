package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
)

// drags holds the button on entries of the left pane and moves the pointer into the surface to, or to the first cell of
// the screen with "".
func (f *fleet) drags(to string, at ...api.FilesAt) (x, y int) {
	f.t.Helper()
	f.clickOn("filesbody")
	x, y = f.find("filesbody")
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y}, tea.MouseMotionMsg{Button: tea.MouseLeft, X: x + 1, Y: y})
	f.inTab(func(h Host) {
		h.DragFiles(at, "", Gesture{Kind: DragStart, Button: Left, X: x + 1, Y: y, StartX: x, StartY: y})
	})
	if x, y = 0, 0; to != "" {
		x, y = f.find(to)
		if x += 3; strings.HasPrefix(to, "filesbody") {
			y += 3 // below a notice
		}
	}
	f.dragTo(x, y)
	return x, y
}

func (f *fleet) puts(x, y int) {
	f.t.Helper()
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.settle()
	if f.model.filesDrag != nil {
		f.t.Error("the entries are still held")
	}
}

// copiesAsked is how many copies and moves the machine one was asked for since the last call.
func (f *fleet) copiesAsked() (n int) {
	for _, m := range f.got("one") {
		if strings.HasPrefix(m, api.MethodFilesCopy) || strings.HasPrefix(m, api.MethodTransferPut) {
			n++
		}
	}
	return n
}

func TestDraggingToTheOtherPane(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inPanes(t, "two")
		disk := f.disk("one")
		for p, content := range map[string]string{"a/x": "x", "a/y": "y", "a/b": "b", "b": clienttest.Folder, "b/y": "old"} {
			disk.Add("/srv/"+p, content)
		}
		at := func(p string) api.FilesAt { return api.FilesAt{Root: "/srv/a", Path: p} }
		x, y := f.drags("filesbody:right", at("x"), at("y"))
		f.sees("Move 2 entries to b", true)
		f.snapshot("files_drag")
		f.puts(x, y)
		f.says(`"y" is there already`)
		f.has("one", map[string]string{"/srv/a/x": "x", "/srv/a/y": "y", "/srv/b/y": "old"})
		f.presses("Cancel")
		f.has("one", map[string]string{"/srv/a/x": "x", "/srv/a/y": "y", "/srv/b/x": "", "/srv/b/y": "old"})

		f.puts(f.drags("filesbody:right", at("x"), at("y")))
		f.presses("Skip")
		f.has("one", map[string]string{"/srv/a/x": "", "/srv/b/x": "x", "/srv/a/y": "y", "/srv/b/y": "old"})
		f.inTab(func(h Host) { h.Undo() })
		f.has("one", map[string]string{"/srv/a/x": "x", "/srv/b/x": ""})

		// Of what is there already only the rest moves, which is what the pointer says.
		x, y = f.drags("filesbody:right", api.FilesAt{Root: "/srv", Path: "b/y"}, api.FilesAt{Root: "/srv", Path: "a/x"})
		f.sees("Move x to b", true)
		f.puts(x, y)
		f.has("one", map[string]string{"/srv/a/x": "", "/srv/b/x": "x", "/srv/b/y": "old"})

		// Another machine only gets copies.
		f.disk("two").Add("/home/me", clienttest.Folder)
		f.clickOn("filesbody:right")
		f.clickOn("place:machine:" + f.id("two"))
		x, y = f.drags("filesbody:right", at("y"))
		f.sees("Copy y to me on two", true)
		f.puts(x, y)
		f.has("two", map[string]string{"/home/me/y": "y"})
		f.has("one", map[string]string{"/srv/a/y": "y"})
		if f.job().Order.Move {
			t.Errorf("%+v", f.job().Order)
		}
		f.apart()
	})
}

func TestDraggingThatDoesNothing(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inPanes(t, "two")
		f.disk("one").Add("/srv/a/x", "x")
		f.disk("one").Add("/srv/b", clienttest.Folder)
		one := api.FilesAt{Root: "/srv/a", Path: "x"}
		f.copiesAsked()
		for _, tt := range []struct {
			to, says string
			at       api.FilesAt
		}{
			{"", noTarget, one},
			{"filestab:right:0", noTarget, one},
			{"place:home", noTarget, one},
			{"filesbody", "Already in this folder", one},
			{"filesbody:right", "A folder cannot go into itself", api.FilesAt{Root: "/srv", Path: "b"}},
			{"filesbody:right", "A folder cannot go into itself", api.FilesAt{Root: "/", Path: "srv"}},
		} {
			x, y := f.drags(tt.to, tt.at)
			f.sees(tt.says, true)
			f.puts(x, y)
			f.sees(tt.says, false)
		}
		f.nothingCopied()
	})
}

func (f *fleet) nothingCopied() {
	f.t.Helper()
	f.has("one", map[string]string{"/srv/a/x": "x", "/srv/b/x": ""})
	if n := f.copiesAsked(); n != 0 || len(f.model.transfers.jobs) != 0 {
		f.t.Errorf("asked for %d copies, %d transfers", n, len(f.model.transfers.jobs))
	}
}

func TestDraggingThatIsAbandoned(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inPanes(t, "two")
		f.disk("one").Add("/srv/a/x", "x")
		f.disk("one").Add("/srv/b", clienttest.Folder)
		one := api.FilesAt{Root: "/srv/a", Path: "x"}
		f.copiesAsked()
		x, y := f.drags("filesbody:right", one)
		f.sees("Move x to b", true)
		f.send(tea.KeyPressMsg{Code: tea.KeyEscape})
		f.sees("Move x to b", false)
		f.puts(x, y)

		f.drags("filesbody:right", one)
		f.send(tea.BlurMsg{})
		f.sees("Move x to b", false)
		f.puts(x, y)
		f.send(tea.FocusMsg{})

		// A click that slips to the next cell takes nothing along.
		x, y = f.find("filesbody")
		f.clickOn("filesbody:right")
		f.send(press(x-left, y-2), move(x-left, y-1))
		f.inTab(func(h Host) {
			h.DragFiles([]api.FilesAt{{Root: "/srv/a", Path: "x"}}, "", Gesture{Kind: DragStart, X: x, Y: y + 1, StartX: x, StartY: y})
		})
		f.sees(noTarget, false)
		f.puts(x, y+1)

		// A file takes nothing, nor does a machine that is away.
		f.clickOn("filesbody:right")
		f.inTab(func(h Host) { h.OpenFile(api.FilesAt{Root: "/srv", Path: "b/a.txt"}, FileSpot{}) })
		f.wantPanes(1, "a", "b a.txt")
		f.model.files.front().Area = &testArea{title: "File"}
		f.drags("filesbody:right", one)
		f.sees("No folder shows here", true)
		f.send(tea.KeyPressMsg{Code: tea.KeyEscape})
		f.clickOn("filestab:right:0")
		f.clickOn("place:machine:" + f.id("two"))
		f.lose("two", errors.New("no way there"))
		x, y = f.drags("filesbody:right", one)
		f.sees("There is no connection to two", true)
		f.puts(x, y)
		f.nothingCopied()
	})
}

// The entries go nowhere once their machine is lost, and stay whole if that happens on the way.
func TestLosingTheMachineOfDraggedFiles(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inPanes(t)
		disk := f.disk("one")
		disk.Add("/srv/a/x", "x")
		disk.Add("/srv/b", clienttest.Folder)
		at := api.FilesAt{Root: "/srv/a", Path: "x"}
		release := disk.Hold()
		f.puts(f.drags("filesbody:right", at))
		f.lose("one", errors.New("no way there"))
		release()
		f.settle()
		if got := disk.Has("/srv/a/x") + disk.Has("/srv/b/x"); got != "x" {
			t.Errorf("there is %q", got)
		}
	})
	inBubble(t, func(t *testing.T) {
		f := inPanes(t, "two")
		f.disk("one").Add("/srv/a/x", "x")
		f.disk("two").Add("/home/me", clienttest.Folder)
		at := api.FilesAt{Root: "/srv/a", Path: "x"}
		f.clickOn("filesbody:right")
		f.clickOn("place:machine:" + f.id("two"))
		release := f.disk("two").Hold()
		f.puts(f.drags("filesbody:right", at))
		if j := f.job(); j.State.Over() || j.Order.Move {
			t.Fatalf("%+v", j)
		}
		for _, c := range f.extras {
			_ = c.Close()
		}
		release()
		f.settle()
		if j := f.job(); j.State != transfer.Failed {
			t.Errorf("%+v", j)
		}
		f.has("one", map[string]string{"/srv/a/x": "x"})
		f.clickOn("filesbody:right")

		x, y := f.drags("filesbody:right", at)
		f.lose("one", errors.New("no way there"))
		f.sees("There is no connection to one", true)
		f.puts(x, y)
		f.has("one", map[string]string{"/srv/a/x": "x"})
	})
}

// A file of root, and a folder that only root may write to, are asked about.
func TestDraggingWithSudo(t *testing.T) {
	for _, guarded := range []string{"/srv/a/x", "/srv/b/x"} {
		inBubble(t, func(t *testing.T) {
			f := inPanes(t)
			f.disk("one").Add("/srv/a/x", "x")
			f.disk("one").Add("/srv/b", clienttest.Folder)
			f.guards(guarded)
			at := api.FilesAt{Root: "/srv/a", Path: "x"}
			f.puts(f.drags("filesbody:right", at))
			if s := f.model.secret; s == nil || !slices.Contains(s.lines, "Machine: one") {
				t.Fatalf("no question\n%s", f.screen())
			}
			f.send(tea.KeyPressMsg{Code: tea.KeyEscape})
			f.settle()
			f.has("one", map[string]string{"/srv/a/x": "x", "/srv/b/x": ""})
			f.puts(f.drags("filesbody:right", at))
			f.password(rightPassword)
			f.has("one", map[string]string{"/srv/a/x": "", "/srv/b/x": "x"})
			f.offers("x moved to b")
		})
	}
}

func TestTheNarrowViewHasNoDragging(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inPanes(t)
		f.sized(50)
		f.inTab(func(h Host) {
			h.DragFiles([]api.FilesAt{{Root: "/srv/a", Path: "x"}}, "", Gesture{Kind: DragStart, X: 9, Y: 9})
		})
		if f.model.filesDrag != nil {
			t.Error("the entries are held")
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
		{"/srv/a", "/srv/ab", "/srv", api.FilesAt{Root: "/srv/ab", Path: "x"}, "ab/x"},
		{"/home/me/in/a", "/home/me/out", "/home/me", api.FilesAt{Root: "/home/me/in/a", Path: "x"}, "in/a/x"},
		{`/srv/a\b`, `/srv/a\c`, "/srv", api.FilesAt{Root: `/srv/a\c`, Path: "x"}, `a\c/x`},
		{"/srv/a", "/var/a", "/", api.FilesAt{Root: "/var/a", Path: "x"}, "var/a/x"},
		{"/", "/srv", "/", api.FilesAt{Root: "/srv"}, "srv"},
		{`C:\Users`, `c:\Windows`, `C:\`, api.FilesAt{Root: `c:\Windows`, Path: "a/b"}, "Windows/a/b"},
		{`C:\Users\Me\in`, `c:\users\me\out`, `C:\Users\Me`, api.FilesAt{Root: `c:\users\me\out`, Path: "a/b"}, "out/a/b"},
		{`C:\`, `C:\Users`, `C:\`, api.FilesAt{Root: `C:\`, Path: "a"}, "a"},
		{`C:\Users`, `D:\Users`, "", api.FilesAt{}, ""},
		{`\\host\share\x\a`, `\\host\share\x\b`, `\\host\share\x`, api.FilesAt{Root: `\\host\share\x\b`, Path: "x"}, "b/x"},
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

func TestAFolderSwallowsWhatIsInIt(t *testing.T) {
	for _, tt := range []struct {
		root, path, in string
		want           bool
	}{
		{"/srv", "a", "/srv/a", true},
		{"/srv", "a", "/srv/a/b", true},
		{"/srv/a", "b", "/srv/a", false},
		{"/srv", "a", "/srv/ab", false},
		{`C:\Data`, "a/b", `c:\data\A\b\c`, true},
		{`C:\Data`, "a", `D:\Data\a`, false},
	} {
		c := &copiedFiles{machine: "m", root: tt.root, paths: []string{"other", tt.path}}
		if got := c.swallows("m", api.FilesAt{Root: tt.in}); got != tt.want {
			t.Errorf("%s in %s: %t", tt.path, tt.in, got)
		}
		if c.swallows("n", api.FilesAt{Root: tt.in}) {
			t.Errorf("%s on another machine", tt.path)
		}
	}
}
