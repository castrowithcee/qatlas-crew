package files

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// abroad is the user interface with the files of several machines. Every machine has the same ids and folders.
type abroad struct {
	*fixture
	layout  store.Layout
	all     *machines.Manager
	disks   map[string]*clienttest.Files // by target
	ids     map[string]string
	mu      sync.Mutex // for connections that are made at the same time
	servers map[string]*clienttest.Server
	again   func(*clienttest.Server) // sets up a server that takes the place of another, before it answers
}

func amongMachines(t *testing.T, targets ...string) *abroad {
	t.Helper()
	f := amongLater(t, nil, targets...)
	f.click("▱")
	return f
}

// amongLater is amongMachines without the list. The others connect only once the user interface shows, for which before
// sets up what is remembered.
func amongLater(t *testing.T, before func(f *abroad), targets ...string) *abroad {
	t.Helper() // without files.search, for the screens of Find of an older server
	return amongWith(t, []string{proto.CapFilesSearch}, before, targets...)
}

// amongSearching is amongMachines before its list, with machines that have files.search.
func amongSearching(t *testing.T, targets ...string) *abroad {
	t.Helper()
	return amongWith(t, nil, nil, targets...)
}

func amongWith(t *testing.T, lacks []string, before func(f *abroad), targets ...string) *abroad {
	t.Helper()
	const width, height = 180, 30
	f := &abroad{fixture: &fixture{t: t}, disks: map[string]*clienttest.Files{}, ids: map[string]string{}, servers: map[string]*clienttest.Server{},
		again: func(*clienttest.Server) {}}
	f.layout = store.Layout{Root: filepath.Join(t.TempDir(), "crew")}
	for _, target := range append([]string{""}, targets...) {
		f.disks[target] = clienttest.NewFiles("/srv", map[string]string{"/srv/docs/old.txt": "old"})
		if target != "" {
			one, err := remote.Add(f.layout, target, target, "")
			if err != nil {
				t.Fatal(err)
			}
			f.ids[target] = one.ID
		}
	}
	serve := func(target string) *proto.Conn {
		s, conn := clienttest.Start(t, func(s *state.Session) { s.NewSpace("demo "+target, "") }, lacks...)
		f.disks[target].Serve(s)
		s.Answer(api.MethodFilesMarks, func(json.RawMessage) (any, string) { return api.FileMarks{Root: "/srv"}, "" })
		f.mu.Lock()
		f.again(s)
		f.servers[target] = s
		f.mu.Unlock()
		return conn
	}
	quiet := config.Default().Notify
	quiet.Copied = false // a test would wait for the end of its hint
	side := &ui.Sidebar{Alerts: &ui.Alerts{Settings: func() config.Notify { return quiet }}, Dock: ui.Dock{Width: width - 70}}
	side.UndoAfter = func(time.Duration, func(time.Time) tea.Msg) tea.Cmd { return nil }
	f.side = side
	room := ui.PaneRoom(width, height, side)
	own, err := client.Attach(serve(""), room, "")
	if err != nil {
		t.Fatal(err)
	}
	shows := make(chan struct{})
	dial := func(_ context.Context, m remote.Machine, _ bool) (*proto.Conn, error) {
		<-shows
		return serve(m.Target), nil
	}
	if before != nil {
		before(f)
	}
	f.all = machines.New(machines.Options{Layout: f.layout, Own: own, Size: room, Dial: dial, DialExtra: dial})
	t.Cleanup(f.all.Close)
	f.model = ui.NewMachines(f.all, room, side, func(c *client.Client, tab *state.Tab) ui.Area {
		if tab.Kind == state.KindFile {
			return f.newFile(c, tab)
		}
		f.client, f.area = c, New(c)
		f.area.after = func(time.Duration, func(time.Time) tea.Msg) tea.Cmd { return nil }
		return paced{f.area, f.fixture}
	})
	f.client, f.area = own, New(own)
	f.send(tea.WindowSizeMsg{Width: width, Height: height})
	close(shows)
	f.allConnected()
	return f
}

func (f *abroad) allConnected() {
	f.t.Helper()
	f.until("all machines", func() bool {
		n := 0
		for _, one := range f.all.Machines() {
			if one.State == machines.Connected {
				n++
			}
		}
		return n == len(f.disks)
	})
}

// until takes in what comes until cond holds. The hints of the frame are left alone, their end would really wait.
func (f *abroad) until(what string, cond func() bool) {
	f.t.Helper()
	testutil.WaitFor(f.t, deadline, what, func() bool {
		f.model.Update(ui.Wake())
		f.model.Update(ui.TransferWake())
		return cond()
	})
}

// goTo shows the files of another machine.
func (f *abroad) goTo(target string) {
	f.t.Helper()
	f.click("demo " + target)
	f.until("the other machine", func() bool { return f.all.Selected().Target == target })
	row := f.screen()[1]
	f.tap(utf8.RuneCountInString(row[:strings.LastIndex(row, "Files")]), 1) // for the keyboard
	f.settle()
	f.see("docs/")
}

func (f *abroad) arrives(target, path, content string) {
	f.t.Helper()
	f.until(path+" on "+target, func() bool { return f.disks[target].Has(path) == content })
}

func TestCopyHereAndPasteThere(t *testing.T) {
	f := amongMachines(t, "one", "two")
	f.disks[""].Add("/srv/a.txt", "from here")
	f.refresh()
	f.click("a.txt")
	f.press(ctrl('c'))
	if f.clip != "/srv/a.txt" {
		t.Errorf("the clipboard has %q", f.clip)
	}
	f.goTo("one")
	f.click("docs/")
	f.press(ctrl('v'))
	f.arrives("one", "/srv/docs/a.txt", "from here") // into the marked folder

	// From there to another one, as text of the terminal, into the shown folder: a file is marked.
	f.open("docs/")
	f.ctrlClick("a.txt")
	f.ctrlClick("old.txt")
	f.press(ctrl('c'))
	f.see("2 selected")
	f.goTo("two")
	f.disks["two"].Add("/srv/z.txt", "z")
	f.refresh()
	f.click("z.txt")
	f.send(tea.PasteMsg{Content: "/srv/docs/a.txt\r/srv/docs/old.txt"})
	f.arrives("two", "/srv/a.txt", "from here")
	f.arrives("two", "/srv/old.txt", "old")
	f.until("the list to show it", func() bool { return f.shows("a.txt") && f.shows("old.txt") })
	if f.disks["one"].Has("/srv/a.txt")+f.disks[""].Has("/srv/old.txt") != "" {
		t.Error("something landed elsewhere")
	}
}

func TestPastedTextInFiles(t *testing.T) {
	f := amongMachines(t, "one")
	f.disks[""].Add("/srv/a.txt", "a")
	f.refresh()
	f.click("a.txt")
	f.press(ctrl('c'))
	f.goTo("one")
	paste := func(text string) {
		f.t.Helper()
		f.send(tea.PasteMsg{Content: text})
		f.settle()
	}
	leave := func() {
		for !f.shows("Select") {
			f.press(esc)
		}
	}
	for _, other := range []string{"/nowhere", "a.txt", ""} {
		paste(other)
	}
	f.send(tea.PasteMsg{Content: "/srv/none/b.txt"})
	f.until("the answer", func() bool { return f.shows("These files are not on this computer") })
	f.press(esc)
	f.press(ctrl('f')) // a field takes the text
	paste("/srv/a.txt")
	f.see("*/srv/a.txt")
	leave()
	f.click("Find")
	f.press(ctrl('v')) // and a key that the field does not have
	leave()
	if got := f.disks["one"].Has("/srv/docs/a.txt") + f.disks["one"].Has("/srv/a.txt"); got != "" {
		t.Fatalf("%q was copied", got)
	}
	f.click("docs/")
	paste("/srv/a.txt\n")
	f.arrives("one", "/srv/docs/a.txt", "a")
}

func TestPastingBesideTheEntryItself(t *testing.T) {
	f := amongMachines(t, "one")
	f.click("docs/")
	f.press(ctrl('c'), ctrl('v'))
	f.arrives("", "/srv/docs (2)/old.txt", "old")
	f.until("the list to show it", func() bool { return f.shows("docs (2)/") && f.shows("Undo") })
	f.press(ctrl('z'))
	f.arrives("", "/srv/docs (2)/old.txt", "")
	f.until("the list to show it", func() bool { return !f.shows("docs (2)/") && f.shows("docs/") })
}

func TestCopyPasteAndSendInMenus(t *testing.T) {
	f := amongMachines(t, "one")
	f.disks[""].Add("/srv/a.txt", "a")
	f.refresh()
	f.click("a.txt")
	f.press(tea.Key{Code: 'm', Text: "m"})
	f.see("Copy", "Send to", "Copy path")
	f.gone("Paste here")
	f.choose("Copy path")
	f.click("docs/")
	f.press(tea.Key{Code: 'm', Text: "m"})
	f.choose("Paste here") // also after copying the path alone
	f.arrives("", "/srv/docs/a.txt", "a")

	f.ctrlClick("a.txt")
	f.click("Send to")
	f.until("the folders", func() bool { return f.shows("Send into this folder") || f.shows("No folder matches") })
	f.see(`Send "a.txt"`, "To machine  one")
	f.press(esc)
	f.see("1 selected")
	f.goTo("one")
	f.click("docs/")
	f.gone("Send to")
	f.press(tea.Key{Code: 'm', Text: "m"})
	f.see("Paste here")
	f.gone("Send to")
}

func TestActionsAboutCopying(t *testing.T) {
	f := amongMachines(t, "one")
	has := func(want ...string) {
		t.Helper()
		var names []string
		for _, a := range f.area.Actions() {
			names = append(names, a.Label+" "+a.Key)
		}
		for _, e := range f.area.MenuEntries() {
			names = append(names, e.Label+" "+e.Key)
		}
		all := strings.Join(names, "\n") + "\n"
		for _, w := range want {
			if !strings.Contains(all, w+"\n") {
				t.Errorf("no %q in\n%s", w, all)
			}
		}
	}
	f.click("docs/")
	has("Send to ", "Copy ctrl+c", "Copy path ")
	f.ctrlClick("docs/")
	has("Send to ", "Copy ctrl+c", "Copy paths ", "Move ", "Cut ctrl+x")
	f.area.Update(ui.ActionMsg{ID: doCopyPaths})
	f.settle()
	has("Send to ")
}

// The session of --remote has one machine and gets its connections from the caller.
func TestCopyOnTheOnlyMachine(t *testing.T) {
	disk := clienttest.NewFiles("/work/demo", map[string]string{"/work/demo/a.txt": "a", "/work/demo/docs/b.txt": "b"})
	f := opened(t, 100, 30, demo())
	disk.Serve(f.server)
	f.side.Host = "example.com"
	f.side.Extra = func(context.Context) (*proto.Conn, error) {
		s, conn := clienttest.Start(t, nil)
		disk.Serve(s)
		return conn, nil
	}
	f.refresh()
	f.gone("Send to")
	f.click("a.txt")
	f.press(ctrl('c'))
	f.click("docs/")
	f.press(ctrl('v'))
	testutil.WaitFor(t, deadline, "the copy", func() bool {
		f.model.Update(ui.Wake())
		f.model.Update(ui.TransferWake())
		return disk.Has("/work/demo/docs/a.txt") == "a"
	})
}

func TestDroppedFilesAreAskedAbout(t *testing.T) {
	f := amongMachines(t, "one")
	dir := t.TempDir()
	first, second := filepath.Join(dir, "a b.txt"), filepath.Join(dir, "c.txt")
	for _, p := range []string{first, second} {
		if err := os.WriteFile(p, []byte("from here"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	text := first + "\r" + second
	f.goTo("one")
	f.click("docs/")

	f.send(tea.PasteMsg{Content: "just some text"})
	f.settle()
	f.press(ctrl('f')) // a field takes the text
	f.send(tea.PasteMsg{Content: text})
	f.settle()
	if f.shows("Copy 2 entries?") {
		t.Fatal("a text for a field counts as files")
	}
	for !f.shows("Select") {
		f.press(esc)
	}
	f.click("docs/")
	f.send(tea.PasteMsg{Content: text})
	f.until("the question", func() bool { return f.shows("Copy 2 entries?") })
	f.see("Into /srv/docs on one.")
	if f.disks["one"].Has("/srv/docs/c.txt") != "" {
		t.Fatal("it did not wait for an answer")
	}
	f.press(enter)
	f.arrives("one", "/srv/docs/a b.txt", "from here")
	f.arrives("one", "/srv/docs/c.txt", "from here")
}
