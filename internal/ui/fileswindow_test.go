package ui

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// withHomes gives each machine a home folder. That of two has no Downloads.
func (f *fleet) withHomes() {
	for target, s := range f.servers {
		dirs := api.Dirs{Path: "/home/me", Dirs: []api.Dir{{Name: "Downloads", Path: "/home/me/Downloads"}}}
		if target == "two" {
			dirs.Dirs = nil
		}
		s.SetDirs(dirs)
	}
}

// inWindow is a fleet whose Files window shows the home of the machine one, while this one is chosen.
func inWindow(t *testing.T, targets ...string) *fleet {
	t.Helper()
	f := newFleet(t, append([]string{"one"}, targets...)...)
	f.withHomes()
	f.clickOn("files")
	f.clickOn("place:machine:" + f.id("one"))
	f.shown("one", "/home/me")
	f.quiet()
	return f
}

func (f *fleet) clickOn(id string) {
	f.t.Helper()
	f.on(id)
	f.settle()
}

// shown checks what the tab in front shows, on a client that is connected.
func (f *fleet) shown(target, folder string) {
	f.t.Helper()
	a := f.model.files.front()
	if a == nil || !f.model.inFiles() {
		f.t.Fatalf("the window does not show\n%s", f.screen())
	}
	if got := folderOf(a.Area.(FolderShower).Folder()); a.files.home.id != f.id(target) || got != folder {
		f.t.Errorf("shows %s on %q, want %s on %q", got, a.files.home.id, folder, f.id(target))
	}
}

func (f *fleet) types(key ...string) {
	f.t.Helper()
	f.send(keys(key...)...)
	f.settle()
}

// tabFolders are what the tabs of the window show.
func (f *fleet) tabFolders() (out []string) {
	for _, a := range f.model.files.all() {
		out = append(out, folderOf(a.Area.(FolderShower).Folder()))
	}
	return out
}

func (f *fleet) goes(folder string) {
	f.t.Helper()
	f.send(does(func(m *Model) { m.showFilesFolder(api.FilesAt{Root: folder}) }))
	f.settle()
}

// inTab gives do the host of the tab in front of the window.
func (f *fleet) inTab(do func(h Host)) {
	f.t.Helper()
	f.send(does(func(m *Model) { do(filesHost{areaHost{m, m.files.front()}}) }))
	f.settle()
}

func TestEveryWayBackKeepsTheWindow(t *testing.T) {
	act := func(action string) func(*fleet) {
		return func(f *fleet) { f.send(does(func(m *Model) { m.do(action) })) }
	}
	on := func(id string) func(*fleet) { return func(f *fleet) { f.clickOn(id) } }
	for name, back := range map[string]func(*fleet){
		"files again": on("files"), "back": on("place:back"), "agents": on("place:agents"), "action": act(actAllFiles),
		"next space": act("next_workspace"), "next agent": act("next_agent"),
		"space":           func(f *fleet) { f.send(does(func(m *Model) { m.openSpace(machines.Own, spaceID) })) },
		"agent elsewhere": func(f *fleet) { f.send(does(func(m *Model) { m.openAgent(f.id("one"), secondPane) })) },
		"machine":         func(f *fleet) { f.send(does(func(m *Model) { m.showMachine(f.id("one"), destination{}) })) },
	} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				f := inWindow(t)
				f.agent("", api.AgentBlocked)
				f.goes("/srv/app")
				f.clickOn("filesnew")
				f.goes("/srv/web")
				before := f.tabFolders()
				back(f)
				f.settle()
				if f.model.inFiles() {
					t.Fatalf("the window still shows\n%s", f.screen())
				}
				if name != "next agent" && f.model.side.Agents != (name == "agents") {
					t.Error("the list of agents")
				}
				f.sees("Spaces", true)
				f.clickOn("files")
				f.shown("one", "/srv/web")
				if got := f.tabFolders(); !slices.Equal(got, before) || len(got) != 2 {
					t.Errorf("tabs %q, before %q", got, before)
				}
			})
		})
	}
}

func TestSidebarOfTheWindow(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inWindow(t, "two")
		f.agent("one", api.AgentBlocked)
		f.goes("/srv/app")
		f.goes("/etc")
		f.snapshot("files_window")
		f.sees("Spaces", false)

		f.clickOn("place:downloads")
		f.shown("one", "/home/me/Downloads")
		f.clickOn("place:disk")
		f.shown("one", "/")
		f.clickOn("place:home")
		f.shown("one", "/home/me")
		f.clickOn("place:recent:1")
		f.shown("one", "/srv/app")

		f.clickOn("place:machine:" + f.id("two"))
		f.shown("two", "/home/me")
		if f.surface("place:downloads") {
			t.Error("two has no Downloads")
		}
		if n := len(f.model.files.all()); n != 1 {
			t.Errorf("%d tabs", n)
		}
		f.clickOn("place:recent:0")
		f.shown("one", "/srv/app")

		f.clickOn("sidetoggle")
		f.snapshot("files_window_strip")
		f.clickOn("place:home")
		f.shown("one", "/home/me")
		if f.model.machine.now.ID != machines.Own {
			t.Error("another machine is chosen")
		}
	})
}

func TestRecentFolders(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inWindow(t)
		recent := func(want ...string) {
			t.Helper()
			var got []string
			for _, at := range f.model.side.Files.Recent {
				got = append(got, at.Root)
			}
			if !slices.Equal(got, want) {
				t.Errorf("recent %q, want %q", got, want)
			}
		}
		for _, folder := range []string{"/", "/home/me/Downloads", "/a", "/a/b", "/a/b/c", "/home/me"} {
			f.goes(folder)
		}
		recent("/a/b/c") // neither the places nor the way there
		f.goes("/a/b2")
		f.goes("/a/b/c")
		recent("/a/b/c", "/a/b2")
		for i := range recentMost {
			f.goes("/x" + strings.Repeat("x", i))
		}
		if n := len(f.model.side.Files.Recent); n != recentMost {
			t.Errorf("%d are kept", n)
		}
	})
}

func TestTheWindowOutlivesTheClient(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inWindow(t, "two")
		f.model.side.file = filepath.Join(t.TempDir(), "client.json")
		f.goes("/srv/app")
		f.clickOn("filesnew")
		f.clickOn("place:machine:" + f.id("two"))
		f.goes("/etc")
		f.clickOn("filestab:0")
		f.lose("two", errors.New("no way there"))

		again := func() {
			t.Helper()
			side, err := LoadSidebar(f.model.side.file)
			if err != nil {
				t.Fatal(err)
			}
			side.Alerts, side.Prompts = f.model.side.Alerts, f.model.side.Prompts
			next := NewMachines(f.all, PaneRoom(wide, 24, side), side, f.model.areas.make)
			next.after, next.copy = f.model.after, f.model.copy
			f.model.transfers.all.Close()
			f.model = next
			t.Cleanup(next.transfers.all.Close)
			f.readKeys(ownBindings)
			f.send(tea.WindowSizeMsg{Width: wide, Height: 24})
			f.settle()
		}
		again()
		f.shown("one", "/srv/app")
		if got := f.tabFolders(); !slices.Equal(got, []string{"/srv/app", "/etc"}) {
			t.Errorf("tabs %q", got)
		}
		if got := f.model.side.Files.Recent; len(got) != 2 || got[0].Root != "/srv/app" {
			t.Errorf("recent %+v", got)
		}
		f.clickOn("filestab:1")
		f.sees("No connection to two", true)
		delete(f.refuse, "two")
		f.clickOn("place:machine:" + f.id("two")) // which connects it
		f.pass(time.Minute)
		f.shown("two", "/etc")
		f.sees("No connection", false)
		if a := f.model.files.front(); a.Area.(*testKeeper).client != a.files.client || len(a.files.client.Spaces()) == 0 {
			t.Error("the tab has no connection")
		}

		f.clickOn("files")
		again()
		if f.model.inFiles() || len(f.model.files.all()) != 2 {
			t.Errorf("open %t, %d tabs", f.model.inFiles(), len(f.model.files.all()))
		}
	})
}

// A machine that is away shows how it stands, and the others go on.
func TestTheWindowWithoutAConnection(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inWindow(t)
		f.goes("/srv/app")
		area := f.model.files.front().Area.(*testKeeper)
		f.lose("one", errors.New("no way there"))
		f.sees("No connection to one", true)
		f.sees("offline", true)
		area.take()
		f.types("x")
		f.clickOn("place:home")
		if got := area.take(); len(got) != 0 {
			t.Errorf("the area got %q", got)
		}
		f.shown("one", "/srv/app")
		f.clickOn("place:machine:")
		f.shown("", "/home/me")
		f.types("x")

		f.clickOn("filesnew")
		f.model.files.front().Area.(*testKeeper).take()
		f.goTo("one")
	})
}

// Each request of a tab goes to its machine, although another one is chosen.
func TestHostOfAWindowTab(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inWindow(t, "two")
		one, disk := f.id("one"), f.disk("one")
		disk.Jobs = &clienttest.Jobs{}
		for _, d := range []*clienttest.Files{disk, f.disk("")} {
			d.Add("/srv/a.txt", "a")
			d.Add("/srv/sub", clienttest.Folder)
		}
		on := func(what string, want bool) {
			t.Helper()
			j := f.job()
			if j.Order.From.Machine != one || want && j.Order.To.Machine != one {
				t.Errorf("%s: from %q to %q", what, j.Order.From.Machine, j.Order.To.Machine)
			}
		}
		f.inTab(func(h Host) { h.PackFiles(paths("a.txt"), "x", api.ArchiveTarGz, nil) })
		on("pack", false)
		f.inTab(func(h Host) { h.UnpackFiles(paths("x.zip")[0]) })
		on("unpack", false)
		f.inTab(func(h Host) { h.CopyFiles(paths("a.txt")) })
		f.inTab(func(h Host) { h.PasteFiles(api.FilesAt{Root: "/srv/sub"}, "") })
		on("paste", true)
		f.inTab(func(h Host) { h.MoveFiles(paths("a.txt"), api.FilesAt{Root: "/srv/other"}, false) })
		on("move", true)
		f.has("", map[string]string{"/srv/a.txt": "a", "/srv/sub/a.txt": ""})

		f.inTab(func(h Host) {
			if h.Elsewhere() == "" || h.CanSend() {
				t.Errorf("elsewhere %q, sends %t", h.Elsewhere(), h.CanSend())
			}
		})
		area := f.model.files.front().Area.(*testKeeper)
		area.take()
		f.inTab(func(h Host) { h.Compare(paths("a", "b"), false) })
		if got := area.take(); !slices.Contains(got, "compare one:/srv/a with one:/srv/b") {
			t.Errorf("the area got %q", got)
		}
		f.goes("/srv")
		f.inTab(func(h Host) { h.CloneRepository() })
		if w, ok := f.model.pop.(*cloneForm); !ok || w.machine != one || w.dir.String() != "/srv" {
			t.Errorf("the window to clone is %+v", f.model.pop)
		}
		f.types("esc")
		f.goes("/home/me")
		f.quiet()
		f.clickOn("place:trash")
		f.sees("Trash on one", true)
		if got := f.got("one"); len(got) != 1 || !strings.HasPrefix(got[0], api.MethodTrashList) {
			t.Errorf("one got %q", got)
		}
		f.wants("")
		f.wants("two")
	})
}

// Files come from the machine of the user and go there, not to the one that is chosen.
func TestFilesOfTheUserInAWindowTab(t *testing.T) {
	home := homeWith(t, "a.txt")
	inBubble(t, func(t *testing.T) {
		f, desk := inWindow(t), &desk{t: t}
		f.model.side.Here = &Here{Dialog: desk.dialog}
		f.disk("one").Add("/srv/b.txt", "b")
		file := filepath.Join(home, "a.txt")
		f.inTab(func(h Host) { h.DropFiles(api.FilesAt{Root: "/srv/dropped"}, "", file) })
		f.says(`Copy "a.txt"?`, "Into /srv/dropped on one.")
		f.presses("Copy")
		desk.gives(file)
		f.inTab(func(h Host) { h.UploadFiles(api.FilesAt{Root: "/srv/up"}, "", false) })
		f.has("one", map[string]string{"/srv/dropped/a.txt": "from a.txt", "/srv/up/a.txt": "from a.txt"})
		desk.gives(home)
		f.inTab(func(h Host) { h.DownloadFiles(paths("b.txt"), nil) })
		holds(t, filepath.Join(home, "b.txt"), "b")
		f.apart()
	})
}

func TestSudoOfAWindowTab(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inWindow(t)
		sudoOn(f.servers["one"])
		sudoOn(f.servers[""])
		runs := 0
		wants := func() {
			f.inTab(func(h Host) {
				h.WithSudo(Unlock{About: "x", Verb: "Do", Run: func(bool) { runs++ }, Fail: func(string) {}})
			})
		}
		wants()
		if s := f.model.secret; s == nil || !slices.Contains(s.lines, "Machine: one") {
			t.Fatalf("no question\n%s", f.screen())
		}
		f.password(rightPassword)
		wants()
		if runs != 2 {
			t.Errorf("done %d times", runs)
		}
		f.wants("")

		f.clickOn("place:machine:") // where sudo is still closed
		wants()
		if s := f.model.secret; s == nil || !slices.Contains(s.lines, "Machine: this machine") || runs != 2 {
			t.Errorf("no question for this machine, done %d times\n%s", runs, f.screen())
		}
	})
}

// The machine that shows may be lost while a tab of another one asks for the password.
func TestSudoWithoutTheMachineThatShows(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inWindow(t, "two")
		sudoOn(f.servers["one"])
		f.clickOn("files")
		f.goTo("two")
		f.clickOn("files")
		runs := 0
		f.inTab(func(h Host) {
			h.WithSudo(Unlock{About: "x", Verb: "Do", Run: func(bool) { runs++ }, Fail: func(string) {}})
		})
		f.lose("two", errors.New("no way there"))
		f.shown("one", "/home/me")
		f.password(rightPassword)
		if runs != 1 {
			t.Errorf("done %d times\n%s", runs, f.screen())
		}
		f.send(does(func(m *Model) { m.do(trashAct) }))
		f.settle()
		f.sees("Trash on one", true)
	})
}

func TestPreviewFromTheWindowServesTheFolderAlone(t *testing.T) {
	f := startPreviews(t, wide, true)
	f.model.areas.make = func(c *client.Client, _ *state.Tab) Area { return &testKeeper{client: c} }
	f.on("files")
	f.settle()
	in := func(at api.FilesAt) {
		f.send(does(func(m *Model) { filesHost{areaHost{m, m.files.front()}}.Preview(at, false) }))
		f.settle()
	}
	in(api.FilesAt{Root: "/", Path: "page.html"})
	if len(f.opened) != 0 || !strings.Contains(f.screen(), "could read the whole disk") {
		t.Fatalf("opened %q\n%s", f.opened, f.screen())
	}
	f.press("esc")
	in(api.FilesAt{Root: "/work", Path: "demo/docs/orders.html"}) // in a repository
	if len(f.opened) != 1 {
		t.Fatalf("not opened\n%s", f.screen())
	}
	if !strings.Contains(visited(t, f.opened[0]), "orders") || strings.Contains(f.opened[0], "docs") {
		t.Errorf("%s shows %q", f.opened[0], visited(t, f.opened[0]))
	}
}

func TestTopOfDisk(t *testing.T) {
	for folder, want := range map[string]bool{"/": true, `C:\`: true, "D:": true, "/srv": false, `C:\Users`: false} {
		if topOfDisk(folder) != want {
			t.Errorf("%s: %t", folder, !want)
		}
	}
}

// What is about a space stays away while the window covers it.
func TestActionsInTheWindow(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inWindow(t)
		sp, _ := f.model.client.Tab()
		panes := len(f.panes())
		for _, action := range []string{"split_right", "close_pane", actNewTab, actNextTab, actPrevTab, "rename_tab", "toggle_second_sidebar", "cycle_area"} {
			f.send(does(func(m *Model) { m.do(action) }))
			f.settle()
		}
		if got, _ := f.model.client.Tab(); len(got.Tabs) != len(sp.Tabs) || len(f.panes()) != panes {
			t.Error("the space has changed")
		}
		for _, c := range f.model.commands(f.model.commandScope()) {
			if c.id == "do:split_right" {
				t.Error("the list offers a split")
			}
		}
		f.types("ctrl+space", "a", "l", "l", "space", "f", "i", "l", "e", "s", "enter")
		if f.model.inFiles() {
			t.Errorf("All files does not close it\n%s", f.screen())
		}
	})
}

func TestAHiddenSidebarComesBackFromTheWindow(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inWindow(t)
		set := config.DefaultSidebar()
		set.WhenHidden = config.SidebarGone
		f.model.side.Settings = func() config.SidebarSettings { return set }
		f.clickOn("sidetoggle")
		f.sees("Places", false)
		f.sees(showLabel, true)
		f.clickOn("sidetoggle")
		f.sees("Places", true)
	})
}
