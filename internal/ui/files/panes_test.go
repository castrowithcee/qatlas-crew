package files

import (
	"encoding/json"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

var f6 = tea.Key{Code: tea.KeyF6}

// inPanes is the Files window with two panes. The right one has the keyboard.
func inPanes(t *testing.T, lacks ...string) (f *fixture, left, right *Area) {
	t.Helper()
	d := demo()
	f = startOn(t, "", 110, 24, d, lacks...)
	f.server.SetDirs(api.Dirs{Path: d.root})
	f.window()
	left = f.area
	f.click("Two panes")
	right = f.area
	if left == right {
		t.Fatal("no other pane")
	}
	f.server.Requests()
	return f, left, right
}

// awaits takes in what comes until it is so, for requests that get no answer.
func (f *fixture) awaits(what string, so func() bool) {
	f.t.Helper()
	testutil.WaitFor(f.t, deadline, what, func() bool { f.wake(); f.send(ui.TransferWake()); return so() })
}

// searches are the queries the server got since the last call, each behind the name of its search.
func (f *fixture) searches() (out []string) {
	f.t.Helper()
	for _, r := range f.server.Requests() {
		if r.Method == api.MethodFilesFind || r.Method == api.MethodFilesGrep {
			p := decode[api.FilesSearch](json.RawMessage(r.Params))
			out = append(out, p.Search+":"+p.Query)
		}
	}
	return out
}

// searched waits for as many searches as wanted, since a search shows here before the server has it.
func (f *fixture) searched(want ...string) {
	f.t.Helper()
	var got []string
	f.awaits("the searches", func() bool { got = append(got, f.searches()...); return len(got) >= len(want) })
	if !slices.Equal(got, want) {
		f.t.Errorf("searches %q, want %q", got, want)
	}
}

func (f *fixture) finds(text string) {
	f.press(ctrl('f'))
	for _, r := range text {
		f.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	f.wake()
}

func TestBothPanesShowTheirFolder(t *testing.T) {
	f, left, right := inPanes(t)
	f.see("One pane")
	f.snapshot("window_panes")
	f.open("docs/") // the first one from the left
	if a, b := folderAt(left), folderAt(right); a != "/work/demo/docs" || b != "/work/demo" {
		t.Errorf("shows %s and %s", a, b)
	}
}

func folderAt(a *Area) string {
	at := a.Folder()
	if at.Path == "" {
		return at.Root
	}
	return at.Root + "/" + at.Path
}

// A search of one pane leaves that of the other one alone, and closing a pane ends only its own.
func TestBothPanesSearch(t *testing.T) {
	f, left, right := inPanes(t)
	f.server.Answer(api.MethodFilesFind, func(raw json.RawMessage) (any, string) {
		if decode[api.FilesSearch](raw).Query == "" {
			return api.FileMatches{}, ""
		}
		return clienttest.Silent, ""
	})
	f.finds("g")
	f.send(tea.KeyPressMsg(f6))
	f.area = left
	f.finds("m")
	f.awaits("both searches", func() bool { return left.at.finding && right.at.finding })
	if left.name == right.name {
		t.Errorf("both are named %q", left.name)
	}
	f.searched(right.name+":g", left.name+":m")
	f.tapOn("×") // of the left one
	f.awaits("one pane", func() bool { return f.shows("Two panes") })
	f.searched(left.name + ":")
	if !right.at.finding {
		t.Error("the other one has ended")
	}
}

func TestSearchesHaveNoNameForAnOlderServer(t *testing.T) {
	f, _, _ := inPanes(t, proto.CapFilesSearches)
	f.finds("g")
	f.settle()
	if got := f.searches(); !slices.Equal(got, []string{":g"}) {
		t.Errorf("searches %q", got)
	}
}

// Going up from the counted folder ends the count before it, as nothing else does while another pane counts too.
func TestACountEndsItsOwn(t *testing.T) {
	f, c := usageOf(t, 100, 24)
	f.rightClick("docs/")
	f.click("Disk usage")
	f.click("Up")
	f.see("7 smaller")
	if !slices.Equal(c.started, []string{"docs", ""}) || !slices.Equal(c.ended, []string{"1"}) {
		t.Errorf("started %q, ended %q", c.started, c.ended)
	}
}

func TestCuttingInOnePaneAndPastingInTheOther(t *testing.T) {
	f, left, right := inPanes(t)
	var got api.FilesCopy
	f.server.Answer(api.MethodFilesCopy, func(raw json.RawMessage) (any, string) {
		got = decode[api.FilesCopy](raw)
		return nil, api.CodeInvalid
	})
	f.send(tea.KeyPressMsg(f6))
	f.area = left
	f.click("main.go")
	f.press(ctrl('x'))
	if f.clip != "/work/demo/main.go" {
		t.Errorf("the clipboard has %q", f.clip)
	}
	f.send(tea.KeyPressMsg(f6))
	f.area = right
	f.press(ctrl('v'))
	if got.Paths != nil {
		t.Errorf("moves into the same folder: %+v", got)
	}
	right.ShowFolder(api.FilesAt{Root: right.at.root, Path: "docs"})
	f.settle()
	f.press(ctrl('v'))
	f.awaits("the move", func() bool { return got.Paths != nil })
	if !got.Move || got.Root != "/work/demo" || got.Path != "docs" || !slices.Equal(got.Paths, []string{"main.go"}) {
		t.Errorf("asks for %+v", got)
	}
}
