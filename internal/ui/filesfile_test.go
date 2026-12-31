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
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/diffview"
)

// testFile is the area of a file or diff. Its draft goes to its machine, as that of a real one.
type testFile struct {
	testKeeper
	spots   []FileSpot
	editing bool
	diff    any
}

func (a *testFile) ShowFile(s FileSpot)  { a.spots = append(a.spots, s) }
func (a *testFile) Editing() bool        { return a.editing }
func (a *testFile) UnsavedText() string  { return "the text" }
func (a *testFile) ShowDiff(what any)    { a.diff = what }
func (a *testFile) change(f *fleet)      { a.editing, a.work = true, WorkPending; f.settle() }
func (a *testFile) Title() (name string) { return a.shows() }

func (a *testFile) shows() string {
	c, _ := a.diff.(diffview.Compared)
	return c.Name
}

func (a *testFile) Store() tea.Cmd {
	if a.work == WorkNone || a.work == WorkStored {
		return nil
	}
	a.work = WorkPending
	a.client.Call(api.MethodDraftWrite, nil, func(_ json.RawMessage, err error) {
		if a.work = WorkStored; err != nil {
			a.work = WorkAtRisk
		}
	})
	return nil
}

// withRealFiles is inWindow with an area for each tab.
func withRealFiles(t *testing.T, targets ...string) *fleet {
	t.Helper()
	f := inWindow(t, targets...)
	f.model.areas.make = func(c *client.Client, tab *state.Tab) Area {
		if tab.Kind == state.KindFiles {
			return &testKeeper{testArea: testArea{title: "Files"}, client: c}
		}
		return &testFile{testKeeper: testKeeper{testArea: testArea{title: kindTitle(tab.Kind)}, client: c}}
	}
	f.goes("/srv")
	return f
}

func (f *fleet) opens(path string) *testFile {
	f.t.Helper()
	folder := slices.IndexFunc(f.model.files.all(), func(a *areaTab) bool { return a.Kind == state.KindFiles })
	f.send(does(func(m *Model) {
		m.selectFilesTab(folder)
		filesHost{areaHost{m, m.files.front()}}.OpenFile(api.FilesAt{Root: "/srv", Path: path}, FileSpot{})
	}))
	f.settle()
	a := f.model.files.front()
	if a.Kind != state.KindFile || a.File() != "/srv/"+path {
		f.t.Fatalf("shows %+v", a.Content)
	}
	return a.Area.(*testFile)
}

func (f *fleet) kinds() (out []string) {
	for _, a := range f.model.files.all() {
		_, name := f.model.filesWhere(a)
		out = append(out, name)
	}
	return out
}

func (f *fleet) wantKinds(want ...string) {
	f.t.Helper()
	if got := f.kinds(); !slices.Equal(got, want) {
		f.t.Errorf("tabs %q, want %q", got, want)
	}
}

func TestTabsWithFilesOfTheWindow(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := withRealFiles(t)
		first := f.opens("a/main.go")
		f.sees("one  /srv/a/main.go", true)
		f.types("esc")
		f.shown("one", "/srv")
		if f.opens("a/main.go") != first || len(first.spots) != 2 {
			t.Error("the open file got another tab")
		}
		f.opens("b/main.go")
		f.wantKinds("srv", "main.go · b", "main.go · a")

		f.clickOn("filesnew") // the folder of the file
		f.shown("one", "/srv/b")
		f.clickOn("filestab:1")
		f.types("esc") // to the folder it came from, not the nearest one
		f.shown("one", "/srv")
		f.clickOn("filesclose:0")
		f.wantKinds("main.go · b", "b", "main.go · a")
		f.clickOn("filestab:0")
		f.types("esc")
		f.shown("one", "/srv/b")

		// A file is no folder: another machine leaves it alone.
		f.clickOn("filestab:0")
		f.clickOn("place:machine:")
		f.shown("", "/home/me")
		if n := len(f.model.files.all()); n != 4 {
			t.Errorf("%d tabs", n)
		}
	})
}

func TestADiffOfTheWindow(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := withRealFiles(t)
		sp, _ := f.model.client.Tab()
		tabs := len(sp.Tabs)
		f.inTab(func(h Host) { h.ShowDiff(diffview.Compared{Name: "x.txt"}, true) })
		f.wantKinds("srv", "x.txt")
		f.sees("▱ one: srv", true)
		f.types("esc")
		f.shown("one", "/srv")
		f.inTab(func(h Host) { h.ShowDiff(diffview.Compared{Name: "y.txt"}, true) })
		f.wantKinds("srv", "y.txt")
		if places, at := f.model.files.pane().places(); len(places) != 1 || at != 0 {
			t.Errorf("remembers %+v at %d", places, at)
		}
		if sp, _ = f.model.client.Tab(); len(sp.Tabs) != tabs {
			t.Error("the space has another tab")
		}
	})
}

func TestTheFilesOfTheWindowOutliveTheClient(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := withRealFiles(t)
		f.model.side.file = filepath.Join(t.TempDir(), "client.json")
		f.opens("a/main.go")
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
		f.send(tea.WindowSizeMsg{Width: wide, Height: 24})
		f.settle()
		f.wantKinds("srv", "main.go")
		f.sees("one  /srv/a/main.go", true)
		if a := next.files.front(); a.files.home.id != f.id("one") || len(a.Area.(*testFile).got) == 0 {
			t.Error("the file is not on its machine or does not show")
		}
		f.types("esc")
		f.shown("one", "/srv")
	})
}

func refusesDrafts(s *clienttest.Server) {
	s.Answer(api.MethodDraftWrite, func(json.RawMessage) (any, string) { return nil, api.CodeInvalid })
}

// Each way to end a tab with unsaved text keeps the text on its machine, or asks.
func TestNoEndLosesTheTextOfTheWindow(t *testing.T) {
	for name, tt := range map[string]struct {
		end  func(*fleet)
		quit bool // else only the tab ends
	}{
		"close sign":   {func(f *fleet) { f.clickOn("filesclose:1"); f.presses("Close") }, false},
		"close action": {func(f *fleet) { f.send(does(func(m *Model) { m.do(actCloseTab) })); f.presses("Close") }, false},
		"removed": {func(f *fleet) {
			if _, err := remote.Remove(f.layout, f.id("one")); err != nil {
				f.t.Fatal(err)
			}
			f.pass(5 * time.Second)
		}, false},
		"detach":     {func(f *fleet) { f.send(does((*Model).detach)); f.settle() }, true},
		"last space": {(*fleet).lastSpace, true},
		"stopped session": {func(f *fleet) {
			f.send(does(func(m *Model) { m.leaveStopped(func(m *Model) { m.quit(nil) }) }))
			f.settle()
		}, true},
	} {
		for _, refused := range []bool{false, true} {
			t.Run(name+map[bool]string{true: " without a draft"}[refused], func(t *testing.T) {
				inBubble(t, func(t *testing.T) {
					f := withRealFiles(t)
					if refused {
						refusesDrafts(f.servers["one"])
					}
					file := f.opens("a.txt")
					file.change(f)
					if name == "removed" {
						file.Store() // as after the pause in the typing
						f.settle()
					}
					tt.end(f)
					if !refused {
						if f.settle(); file.work != WorkStored || f.model.done != tt.quit || !tt.quit && len(f.kinds()) > 1 {
							t.Fatalf("state %d, done %t, tabs %q\n%s", file.work, f.model.done, f.kinds(), f.screen())
						}
						return
					}
					f.wantsAnAnswer(file)
					if f.model.done {
						t.Fatal("the text is lost without a word")
					}
				})
			})
		}
	}
}

// lastSpace has another client close the last space of this machine.
func (f *fleet) lastSpace() {
	f.servers[""].Change(func(s *state.Session) { _ = s.CloseSpace(spaceID) })
	f.settle()
}

// wantsAnAnswer checks that a question shows about text that no draft holds.
func (f *fleet) wantsAnAnswer(file *testFile) {
	f.t.Helper()
	if d := f.dialog(); file.work != WorkAtRisk || !strings.Contains(strings.Join(d.lines, " "), "Unsaved changes cannot be kept") &&
		!strings.Contains(strings.Join(d.lines, " "), "are kept nowhere else") {
		f.t.Fatalf("state %d, %q %q", file.work, d.title, d.lines)
	}
}

// The client goes on until the user has dropped the text that its session leaves behind.
func TestTextOutlivesTheSession(t *testing.T) {
	for name, tt := range map[string]struct {
		end func(*fleet)
		err error
	}{
		"last space": {(*fleet).lastSpace, ErrNoSpace},
		"server": {func(f *fleet) {
			f.all.Close()
			f.servers[""].Close()
			f.settle()
		}, client.ErrClosed},
	} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				f := newFleet(t)
				f.withHomes()
				refusesDrafts(f.servers[""])
				f.model.areas.make = func(c *client.Client, tab *state.Tab) Area {
					return &testFile{testKeeper: testKeeper{testArea: testArea{title: kindTitle(tab.Kind)}, client: c}}
				}
				f.clickOn("files")
				file := f.opens("a.txt")
				file.change(f)
				var copied []string
				f.model.copy = func(text string) { copied = append(copied, text) }
				if name == "server" {
					f.model.machine.all = nil // the client of --remote has one server alone
				}
				tt.end(f)
				f.send(wakeMsg{})
				f.wantsAnAnswer(file)
				f.types("esc")
				f.wantsAnAnswer(file)
				f.presses("Copy text")
				if f.model.clip == "" && !slices.Equal(copied, []string{"the text"}) {
					t.Errorf("copied %q", copied)
				}
				f.wantsAnAnswer(file)
				if f.model.done {
					t.Fatal("it ended")
				}
				f.presses("Discard")
				if !f.model.done || !errors.Is(f.model.err, tt.err) {
					t.Errorf("done %t with %v", f.model.done, f.model.err)
				}
			})
		})
	}
}

// What a machine that is away could not take goes there once it is back, also for a tab that has closed meanwhile.
func TestTextWaitsForItsMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := withRealFiles(t)
		stays, closed := f.opens("a.txt"), f.opens("b.txt")
		stays.change(f)
		f.servers["one"].Answer(api.MethodDraftWrite, func(json.RawMessage) (any, string) { return clienttest.Silent, "" })
		closed.change(f)
		f.send(does(func(m *Model) { m.storeFilesOf(f.id("one")) }))
		f.clickOn("filesclose:1")
		f.presses("Close")
		f.wantKinds("srv", "a.txt")
		f.lose("one", errors.New("no way there"))
		if stays.work != WorkPending || closed.work != WorkPending || f.model.pop != nil {
			t.Fatalf("states %d and %d, a question %t", stays.work, closed.work, f.model.pop != nil)
		}
		delete(f.refuse, "one")
		f.pass(time.Minute)
		if stays.work != WorkStored || closed.work != WorkStored || len(f.model.files.left) != 0 {
			t.Errorf("states %d and %d, %d left", stays.work, closed.work, len(f.model.files.left))
		}
		if !strings.Contains(strings.Join(f.got("one"), "\n"), api.MethodDraftWrite) {
			t.Error("the new connection got no draft")
		}

		// Whoever leaves meanwhile is asked.
		stays.change(f)
		f.lose("one", errors.New("no way there"))
		f.send(does((*Model).detach))
		f.settle()
		f.wantsAnAnswer(stays)
		f.presses("Cancel")
		f.clickOn("filestab:1")
		f.clickOn("filesclose:1")
		f.says("Unsaved changes will be lost.")
	})
}

func TestAFileOpensWithTheTextThatIsLeft(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := withRealFiles(t)
		f.servers["one"].Answer(api.MethodDraftWrite, func(json.RawMessage) (any, string) { return clienttest.Silent, "" })
		file := f.opens("a.txt")
		file.change(f)
		f.clickOn("filesclose:1")
		f.presses("Close")
		if f.wantKinds("srv"); len(f.model.files.left) != 1 {
			t.Fatalf("%d are left", len(f.model.files.left))
		}
		if f.opens("a.txt") != file || len(f.model.files.left) != 0 {
			t.Error("it starts anew beside the text that is left")
		}
	})
}

// Another machine to look at ends nothing, and the settings say what a machine takes with it.
func TestTextOfTheWindowBesideOtherMachines(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := withRealFiles(t, "two")
		refusesDrafts(f.servers["one"])
		file := f.opens("a.txt")
		file.change(f)
		file.Store()
		f.settle()
		f.goTo("two")
		f.goTo("one")
		f.clickOn("files")
		if f.model.files.front().Area != Area(file) || file.work != WorkAtRisk || f.model.pop != nil {
			t.Errorf("state %d\n%s", file.work, f.screen())
		}
		if got := f.model.lostWith(f.id("one")); !slices.ContainsFunc(got, func(l string) bool { return strings.Contains(l, "can then only be copied") }) {
			t.Errorf("says %q", got)
		}
		if got := f.model.lostWith(f.id("two")); len(got) != 0 {
			t.Errorf("says %q", got)
		}
	})
}

func TestNeverAskingStillAsksForTextAtRisk(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := withRealFiles(t)
		tabs := config.DefaultTabs()
		tabs.ConfirmClose = config.ConfirmNever
		f.model.side.Tabs = func() config.Tabs { return tabs }
		file := f.opens("a.txt")
		file.change(f)
		f.clickOn("filesclose:1")
		if f.model.pop != nil || file.work != WorkStored || len(f.kinds()) != 1 {
			t.Errorf("asks %t, state %d, tabs %q", f.model.pop != nil, file.work, f.kinds())
		}
		file = f.opens("b.txt")
		file.editing, file.work = true, WorkAtRisk
		f.clickOn("filesclose:1")
		f.says("Close tab?", "Unsaved changes will be lost.")
	})
}

// A file of the same machine is edited once, in the window or in a space. That of another machine is another file.
func TestWhereAFileIsEdited(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := withRealFiles(t)
		f.goTo("one")
		f.servers["one"].Change(func(s *state.Session) {
			_, _ = s.NewTabOf(state.Content{Kind: state.KindFile, Dir: "/srv", Path: "a.txt"}, spaceID, "", "", "")
		})
		f.settle()
		sp, _ := f.model.client.Tab()
		f.send(does(func(m *Model) { m.selectTab(sp.Tabs[len(sp.Tabs)-1].ID) }))
		f.settle()
		space := f.model.activeArea()
		f.clickOn("files")
		window := f.opens("a.txt")
		elsewhere := func(a *areaTab) (is bool) {
			f.send(does(func(m *Model) { is = areaHost{m, a}.EditedElsewhere() }))
			f.settle()
			return is
		}
		if elsewhere(f.model.files.front()) || elsewhere(space) {
			t.Fatal("nobody edits it")
		}
		window.editing = true
		f.clickOn("files")
		if !elsewhere(space) || !f.model.inFiles() || !strings.Contains(f.model.hint.text, "being edited in this tab") {
			t.Errorf("in the window %t, %q", f.model.inFiles(), f.model.hint.text)
		}
		window.editing = false
		space.Area.(*testFile).editing = true
		if !elsewhere(f.model.files.front()) || f.model.inFiles() || f.model.activeArea() != space {
			t.Error("the tab of the space does not show")
		}
		f.clickOn("files")
		here := f.model.files.front()
		here.files.home = home{id: "elsewhere"}
		if elsewhere(here) {
			t.Error("a file of another machine is taken for this one")
		}
	})
}
