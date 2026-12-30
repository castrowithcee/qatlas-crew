package files

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
)

var above = tea.Key{Code: 'u', Text: "u"}

// window opens or closes the Files window.
func (f *fixture) window() {
	f.t.Helper()
	row := []rune(f.screen()[0])
	at := strings.Index(string(row), "▱")
	if at < 0 {
		f.t.Fatalf("no button for the window\n%s", string(row))
	}
	f.tap(len([]rune(string(row)[:at])), 0)
	f.settle()
}

// roaming is the Files window alone, on the only machine there is.
func roaming(t *testing.T, os string, d *disk, home api.Dirs) *fixture {
	t.Helper()
	f := startOn(t, os, 100, 24, d)
	f.server.SetDirs(home)
	f.window()
	return f
}

// windowed has the Files window show the home of the machine one, while the machine two is chosen.
type windowed struct {
	*abroad
	disk    *disk                         // of one
	servers map[string]*clienttest.Server // those for all but copying
	two     *Area                         // of the space there
}

func windowAbroad(t *testing.T) *windowed {
	t.Helper()
	f := &windowed{abroad: amongMachines(t, "one", "two"), disk: demo(), servers: map[string]*clienttest.Server{}}
	for target, s := range f.abroad.servers {
		f.servers[target] = s
	}
	one := f.servers["one"]
	one.SetDirs(api.Dirs{Path: f.disk.root})
	f.disk.serve(one)
	journalOn(one, f.disk)
	f.server = one
	permitted(f.fixture)
	f.goTo("one")
	f.window()
	area, c := f.area, f.client
	f.see("one: demo", "main.go")
	f.window()
	f.goTo("two")
	f.gone("one: demo")
	f.two = f.area
	f.area, f.client = area, c
	f.window()
	f.see("one: demo", "main.go", "one ", "/work/demo")
	for _, s := range f.servers {
		s.Requests()
	}
	return f
}

// asked are the requests about files that a machine got since the last call.
func (f *windowed) asked(target string) (out []string) {
	f.t.Helper()
	for _, m := range clienttest.Methods(f.servers[target].Requests()) {
		for _, about := range []string{"files.", "trash.", "transfer.", "sudo.", "path.", "dir.", "draft."} {
			if strings.HasPrefix(m, about) {
				out = append(out, m)
			}
		}
	}
	return out
}

// onlyOne checks that the machine one got the requests, and that no other one got any.
func (f *windowed) onlyOne(want ...string) {
	f.t.Helper()
	var got []string
	f.until(strings.Join(want, " and ")+" on one", func() bool {
		got = append(got, f.asked("one")...)
		return !slices.ContainsFunc(want, func(m string) bool { return !slices.Contains(got, m) })
	})
	for _, other := range []string{"", "two"} {
		if got := f.asked(other); len(got) != 0 {
			f.t.Errorf("%q got %q", other, got)
		}
	}
}

func TestEachActionReachesTheMachineOfItsTab(t *testing.T) {
	f := windowAbroad(t)
	f.newFileCalled("new.txt")
	f.onlyOne(api.MethodFilesCreate)
	f.see("new.txt")

	f.click("notes.txt")
	f.press(tea.Key{Code: tea.KeyF2})
	for range len("notes.txt") {
		f.press(tea.Key{Code: tea.KeyBackspace})
	}
	f.type_("named.txt")
	f.press(enter)
	f.onlyOne(api.MethodFilesRename)
	f.see("named.txt")

	f.click("main.go")
	f.press(tea.Key{Code: tea.KeyDelete}, enter)
	f.onlyOne(api.MethodFilesTrash)
	f.gone("▯ main.go")
	f.press(ctrl('z'))
	f.onlyOne(api.MethodFilesUndo)
	f.see("main.go")

	f.ctrlClick("main.go")
	f.press(ctrl('x'))
	f.open("docs/")
	f.press(tea.Key{Code: 'h', Text: "h"})
	f.onlyOne(api.MethodFilesMove)
	f.gone("▯ main.go")

	f.rightClick("logo.png")
	f.click("Copy path")
	f.onlyOne(api.MethodPathOf)
	if f.clip != "/work/demo/logo.png" {
		t.Errorf("the clipboard has %q", f.clip)
	}
	f.rightClick("logo.png")
	f.click("Permissions")
	f.onlyOne(api.MethodFilesPermissionsRead, api.MethodFilesPermissionsAccounts)
	f.press(esc)

	f.press(ctrl('f'))
	f.type_("guide")
	f.press(enter)
	f.onlyOne(api.MethodFilesFind)
	f.press(esc, esc)
}

// Both questions of sudo are about the machine of the tab, and so is what follows.
func TestSudoInAWindowTab(t *testing.T) {
	f := windowAbroad(t)
	one, sudo, confirmed := f.servers["one"], &fakeSudo{d: f.disk}, false
	one.Answer(api.MethodSudoStart, sudo.start)
	one.Answer(api.MethodSudoAnswer, sudo.answer)
	one.Answer(api.MethodSudoConfirm, func(json.RawMessage) (any, string) { confirmed = true; return nil, "" })
	one.Around(api.MethodFilesTrash, func(was clienttest.Answer) clienttest.Answer {
		return func(raw json.RawMessage) (any, string) {
			if code := sudo.refuse(decode[struct{ Sudo bool }](raw).Sudo); code != "" {
				return nil, code
			}
			if !confirmed {
				return api.SudoShared{Question: "q", Total: 1, Folders: []api.SharedFolder{{Path: "/work", Reason: api.SharedEveryone}}},
					api.CodeSudoShared
			}
			return was(raw)
		}
	})
	f.click("main.go")
	f.press(tea.Key{Code: tea.KeyDelete}, enter)
	f.see("Password for sudo", "Machine: one", "/work/demo/main.go")
	f.type_(typed)
	f.press(enter)
	f.see("Use sudo in a shared folder?", "Machine: one", "everyone may write there")
	f.click("Go on")
	f.gone("▯ main.go", "shared folder")
	f.onlyOne(api.MethodSudoStart, api.MethodSudoAnswer, api.MethodSudoConfirm, api.MethodFilesTrash)
}

func TestFilesAreCopiedToAndFromTheMachineOfTheTab(t *testing.T) {
	f := windowAbroad(t)
	f.disks["one"].Add("/work/demo", clienttest.Folder)
	f.disks["one"].Add("/work/demo/logo.png", "logo")
	f.click("logo.png")
	f.press(ctrl('c'))
	area, c := f.area, f.client
	f.window()
	f.goTo("two")
	f.press(ctrl('v'))
	f.arrives("two", "/srv/logo.png", "logo")

	f.area, f.client = f.two, f.two.client
	f.until("the list to show it", func() bool { return f.shows("▯ logo.png") })
	f.disks["two"].Add("/srv/b.txt", "b")
	f.refresh()
	f.click("b.txt")
	f.press(ctrl('c'))
	f.area, f.client = area, c
	f.window()
	f.click("logo.png")
	f.press(ctrl('v'))
	f.arrives("one", "/work/demo/b.txt", "b")
	if f.disks[""].Has("/work/demo/b.txt")+f.disks["two"].Has("/work/demo/b.txt") != "" {
		t.Error("something landed elsewhere")
	}
}

func TestAnAnswerAfterTheChoiceOfAnotherMachine(t *testing.T) {
	f := windowAbroad(t)
	begun, answer := make(chan struct{}), make(chan struct{})
	f.servers["one"].Around(api.MethodFilesTrash, func(was clienttest.Answer) clienttest.Answer {
		return func(raw json.RawMessage) (any, string) {
			close(begun)
			<-answer
			return was(raw)
		}
	})
	f.click("main.go")
	f.send(tea.KeyPressMsg{Code: tea.KeyDelete})
	f.send(tea.KeyPressMsg{Code: tea.KeyEnter})
	<-begun
	f.tapText("Back to")
	f.tapText("demo two")
	f.until("the other machine", func() bool { return f.all.Selected().Target == "two" && !f.shows("one: demo") })
	close(answer)
	f.settle()
	if got := f.asked("two"); slices.Contains(got, api.MethodFilesTrash) {
		t.Errorf("two got %q", got)
	}
	f.window()
	f.two.client.Sync()
	f.asked("two") // what its list still asked for
	f.gone("▯ main.go")
	f.press(ctrl('z'))
	f.see("▯ main.go")
	f.onlyOne(api.MethodFilesTrash, api.MethodFilesUndo)
}

// tapHeld is a second click on label, whose hint stays for the test to see: no timer runs.
func (f *fixture) tapHeld(label string) {
	f.t.Helper()
	f.second = true
	x, y := f.find(label)
	f.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.model.Update(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.second = false
}

// tapText is click without waiting for anything.
func (f *fixture) tapText(label string) {
	f.t.Helper()
	f.tap(f.find(label))
}

// find is where label first stands on the screen.
func (f *fixture) find(label string) (x, y int) {
	f.t.Helper()
	for y, line := range f.screen() {
		if at := strings.Index(line, label); at >= 0 {
			return len([]rune(line[:at])), y
		}
	}
	f.t.Fatalf("no %q", label)
	return 0, 0
}

func TestTheWindowLeavesOutWhatNeedsASpace(t *testing.T) {
	f := roaming(t, "", demo(), api.Dirs{Path: "/work/demo"})
	f.snapshot("window")
	f.click("main.go")
	labels := map[string]bool{}
	for _, c := range f.area.choices(f.area.at.about()) {
		labels[c.Label] = true
	}
	for _, no := range []string{"Edit", "Open", "Insert path", "Paste path into terminal", "Blame"} {
		if labels[no] {
			t.Errorf("the menu has %q", no)
		}
	}
	for _, yes := range []string{"Copy", "Move", "Copy path", "Rename", "Delete", "Permissions", "Clone repository"} {
		if !labels[yes] {
			t.Errorf("no %q in the menu: %v", yes, labels)
		}
	}
	sp, _ := f.client.Tab()
	tabs := len(sp.Tabs)
	f.click("main.go")
	f.tapHeld("main.go")
	f.see("So far a file opens only in the view Files of a space")
	f.press(enter, tea.Key{Code: 'e', Text: "e"})
	if sp, _ = f.client.Tab(); len(sp.Tabs) != tabs || len(f.opened) != 0 {
		t.Errorf("the space has %d tabs, %d files are open", len(sp.Tabs), len(f.opened))
	}
}

func TestThroughTheFoldersOfTheWindow(t *testing.T) {
	f := roaming(t, "", demo(), api.Dirs{Path: "/work/demo"})
	f.click("▸ ▱ docs") // the arrow opens it in the tree
	f.see("guide.md", "main.go", "▾ ▱ docs/")
	f.click("▾ ▱ docs")
	f.open("docs/")
	f.see("guide.md", "/work/demo/docs")
	f.gone("▯ main.go")
	f.press(above)
	f.see("main.go")
	f.press(above)
	f.see("outside.txt", "demo/")
	f.gone("Outside the space", "Back to space")
	f.press(esc, esc)
	f.see("outside.txt")
	if got := f.area.Folder(); got != (api.FilesAt{Root: "/work"}) {
		t.Errorf("shows %+v", got)
	}

	f.window()
	f.gone("outside.txt")
	f.window()
	f.see("outside.txt") // the folder is still the same
	f.area.ShowFolder(api.FilesAt{Root: "/work", Path: "demo/docs"})
	f.settle()
	f.see("guide.md", "/work/demo/docs")
}

func TestDrivesOfAWindowsMachine(t *testing.T) {
	d := demo()
	d.root = `C:\Users`
	d.folders[key(d.root, "")] = []api.FileEntry{dir("me"), file("a.txt")}
	d.folders[key(`C:\`, "")] = []api.FileEntry{dir("Users"), file("boot.ini")}
	d.folders[key(`D:\`, "")] = []api.FileEntry{file("data.csv")}
	f := roaming(t, "windows", d, api.Dirs{Path: d.root})
	f.see("a.txt", `C:\Users`)
	f.press(above)
	f.see("boot.ini")
	f.server.SetDirs(api.Dirs{Path: api.DirDrives, Dirs: []api.Dir{{Name: `C:\`, Path: `C:\`}, {Name: `D:\`, Path: `D:\`}}})
	f.press(above)
	f.see("Drives", `D:\`)
	f.gone("boot.ini")
	f.snapshot("window_drives")
	f.open(`D:\`)
	f.see("data.csv")
	f.press(above)
	f.press(tea.Key{Code: tea.KeyDown}, enter)
	f.see("data.csv")
}

func TestTheHomeFolderCannotBeRead(t *testing.T) {
	f := startOn(t, "", 100, 24, demo())
	f.server.Answer(api.MethodDirList, func(json.RawMessage) (any, string) { return nil, api.CodeNotFound })
	f.window()
	f.see("Could not")
	f.server.Answer(api.MethodDirList, func(json.RawMessage) (any, string) { return api.Dirs{Path: "/work/demo"}, "" })
	f.refresh()
	f.see("main.go")
}

func TestTheWindowGoesOnAfterALostConnection(t *testing.T) {
	f := windowAbroad(t)
	f.open("docs/")
	f.see("/work/demo/docs", "guide.md")
	was := f.servers["one"]
	was.Close()
	f.until("the notice", func() bool { return f.shows("one is") || f.shows("one:") && f.abroad.servers["one"] != was })
	f.until("the new connection", func() bool { return f.area.client != f.client })
	f.client = f.area.client
	f.settle()
	next := f.abroad.servers["one"]
	f.disk.serve(next)
	f.disk.set(func() {
		docs := key(f.disk.root, "docs")
		f.disk.folders[docs] = append(f.disk.folders[docs], file("later.md"))
	})
	f.refresh()
	f.see("/work/demo/docs", "guide.md", "later.md")
	if !slices.Contains(clienttest.Methods(next.Requests()), api.MethodFilesList) {
		t.Error("the new connection was not asked")
	}
}

// The window of the last time waits for the machines of its tabs.
func TestTheWindowIsBackBeforeItsMachine(t *testing.T) {
	f := amongLater(t, func(f *abroad) {
		saved := `{"files":{"open":true,"at":1,"tabs":[{"root":"/srv"},{"machine":"` + f.ids["one"] + `","root":"/srv","path":"docs"}]}}`
		if err := json.Unmarshal([]byte(saved), f.side); err != nil {
			t.Fatal(err)
		}
	}, "one")
	f.until("the folder", func() bool { return f.shows("old.txt") })
	f.see("one  /srv/docs")
	f.press(above)
	f.until("the folder above", func() bool { return f.shows("docs/") })
	f.see("one  /srv")
	f.tapText("▱ srv")
	f.until("the other tab", func() bool { return f.shows("this machine  /srv") && f.shows("docs/") })
}

func TestUnsavedTextStaysBehindTheWindow(t *testing.T) {
	f := editing(t, 100, 24, demo(), "main.go")
	f.server.SetDirs(api.Dirs{Path: "/work/demo"})
	f.press(tea.Key{Code: 'X', Text: "X"})
	f.pause()
	text := f.text()
	f.window()
	f.type_("n") // goes to the window
	f.press(esc)
	f.see("docs/")
	f.window()
	if got := f.text(); got != text {
		t.Errorf("the editor holds %q, want %q", got, text)
	}
	f.press(tea.Key{Code: 'Y', Text: "Y"})
	if got := f.text(); got == text {
		t.Error("the editor has no keyboard")
	}
}
