package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func folders(path, parent string, names ...string) api.Dirs {
	out := api.Dirs{Path: path, Parent: parent}
	for _, n := range names {
		out.Dirs = append(out.Dirs, api.Dir{Name: n, Path: path + "/" + n, Repo: strings.HasPrefix(n, "r")})
	}
	return out
}

func listed(path string) string {
	if path == "" {
		return "dir.list {}"
	}
	return fmt.Sprintf(`dir.list {"path":%q}`, path)
}

func created(name, dir string) string {
	return fmt.Sprintf(`space.create {"name":%q,"auto_name":true,"focus":true,"dir":%q}`, name, dir)
}

func TestPickFolderByKeyboard(t *testing.T) {
	f := start(t, 100, 24, onePane)
	f.server.Describe(api.Pane{ID: f.client.Focused(), Status: api.StatusRunning, Dir: "/work"})
	f.server.SetDirs(folders("/work", "/", "alpha", "repo", "Rest", "\u202eodd\u009b", "漢字のフォルダ"))
	f.settle()
	f.send(keys("ctrl+b", "shift+n")...)
	f.want(listed("/work"))
	f.snapshot("picker")

	f.send(keys("r", "e")...)
	f.send(tea.PasteMsg{Content: "S\n"})
	f.snapshot("picker_filter")
	f.server.SetDirs(folders("/work/Rest", "/work"))
	f.send(keys("enter", "enter")...) // the second one comes too early to mean anything
	f.want(listed("/work/Rest"))
	f.send(keys("enter")...)
	f.want(created("Rest", "/work/Rest"))
	if f.model.picker != nil || f.model.space().Name != "Rest" {
		t.Error("the new space is not open")
	}

	// Up with the backspace key or the row, down again, and away.
	f.server.SetDirs(folders("/work", "/", "alpha", "repo"))
	f.send(keys("ctrl+b", "shift+n")...)
	f.settle()
	f.send(keys("backspace")...)
	f.want(listed(""), listed("/"))
	f.send(keys("down", "enter")...)
	f.want(listed("/"))
	f.send(keys("down", "down", "down", "down", "down", "up", "enter")...)
	f.want(listed("/work/alpha"))
	f.send(keys("x", "esc", "y")...)
	f.want(typed(f.client.Focused(), "y"))
}

func TestPickFolderByMouse(t *testing.T) {
	f := start(t, 100, 24, onePane)
	var many []string
	for i := range 40 {
		many = append(many, fmt.Sprintf("dir%02d", i))
	}
	list := folders("/work", "/", many...)
	list.Truncated = true
	f.server.SetDirs(list)
	f.on("newspace")
	f.want(listed(""))
	x, y := f.find("pick:4")
	for range 20 {
		f.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: x, Y: y})
	}
	f.snapshot("picker_many")
	f.mustHave(false, "pick:0", "edge", "newspace")
	f.requests()
	f.press("enter") // only brings the selected folder back
	f.want()
	f.mustHave(true, "pick:0")
	for range 20 {
		f.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: x, Y: y})
	}
	f.on("pick:41")
	f.want(listed("/work/dir39"))
	f.on("pick:1")
	f.want(listed("/"))
	f.on("pick:0")
	f.want(created("work", "/work"))

	for _, close := range []func(){
		func() { f.tap(1, 1) },
		func() { f.on("pickclose") },
	} {
		f.on("newspace")
		f.requests()
		f.on("picker") // the frame
		if f.model.picker == nil {
			t.Fatal("a click on the picker closes it")
		}
		close()
		if f.model.picker != nil {
			t.Error("the picker is still open")
		}
		f.want()
	}
}

func TestPickFolderProblems(t *testing.T) {
	f := start(t, 100, 24, onePane)
	f.server.Describe(api.Pane{ID: f.client.Focused(), Status: api.StatusRunning, Dir: "/gone"})
	f.settle()
	f.server.Refuse(api.MethodDirList, api.CodeNotFound)
	f.send(keys("ctrl+b", "shift+n")...)
	f.want(listed("/gone"), listed("")) // then home
	f.snapshot("picker_problem")
	f.send(keys("enter", "down", "backspace")...)
	f.want()
	f.send(keys("esc")...)

	// The drives of a Windows server are no folder.
	f = start(t, 100, 24, onePane)
	f.server.SetDirs(api.Dirs{Path: api.DirDrives, Dirs: []api.Dir{{Name: `C:\`, Path: `C:\`}}})
	f.on("newspace")
	f.settle()
	f.server.Requests()
	f.server.SetDirs(api.Dirs{Path: `C:\Users`, Parent: `C:\`})
	f.send(keys("enter")...)
	f.want(listed(`C:\`))
	f.send(keys("enter")...)
	f.want(created("Users", `C:\Users`))
}

func TestPickerInATinyTerminal(t *testing.T) {
	f := start(t, 30, 8, onePane)
	f.server.SetDirs(folders("/a/very/long/path/to/the/folder", "/a", "one", "two", "three"))
	f.send(keys("ctrl+b", "shift+n", "down", "down", "down")...)
	f.settle()
	f.send(keys("down", "down", "down")...)
	f.snapshot("picker_tiny")
	for w := 1; w < 12; w++ {
		for h := 1; h < 8; h++ {
			f.send(tea.WindowSizeMsg{Width: w, Height: h})
			f.model.View()
		}
	}
}
