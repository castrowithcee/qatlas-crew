package overview

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func TestRepositoryMenuCopiesAndInsertsThePath(t *testing.T) {
	f := start(t, 140, 40, demo())
	f.open()
	f.wait("the worktrees", func() bool { return f.shows("worktree far") })
	var asked []api.PathAt
	f.server.Answer(api.MethodPathOf, func(raw json.RawMessage) (any, string) {
		var at api.PathAt
		_ = json.Unmarshal(raw, &at)
		asked = append(asked, at)
		return api.FullPath{Path: "/work/demo/code"}, ""
	})
	menu := func(label string, button tea.MouseButton) {
		t.Helper()
		for y, line := range f.screen() {
			if at := strings.Index(line, label); at >= 0 {
				x := len([]rune(line[:at]))
				_, cmd := f.model.Update(tea.MouseClickMsg{Button: button, X: x, Y: y})
				if button == tea.MouseLeft {
					f.run(cmd) // the wait for a long press
				}
				f.send(tea.MouseReleaseMsg{Button: button, X: x, Y: y})
				return
			}
		}
		t.Fatalf("no %q\n%s", label, strings.Join(f.screen(), "\n"))
	}
	menu("code", tea.MouseRight)
	f.click("Copy path")
	f.sync()
	menu("worktree far", tea.MouseRight)
	f.click("Insert path into shell")
	f.sync()
	f.open()                    // inserting went back to the terminal
	menu("code", tea.MouseLeft) // held: a long press
	f.click("Copy path")
	f.sync()
	if len(asked) != 3 || asked[0].Path != "code" || asked[1].Root != "/elsewhere/far" || asked[2].Path != "code" {
		t.Errorf("asked %+v", asked)
	}
}

// run does what a command asks for and passes on what comes of it.
func (f *fixture) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch m := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range m {
			f.run(c)
		}
	case nil:
	default:
		f.send(m)
	}
}

func TestPageMenuCopiesAndInsertsThePath(t *testing.T) {
	f := start(t, 100, 40, single())
	f.openPage()
	var asked []api.PathAt
	f.server.Answer(api.MethodPathOf, func(raw json.RawMessage) (any, string) {
		var at api.PathAt
		_ = json.Unmarshal(raw, &at)
		asked = append(asked, at)
		return api.FullPath{Path: "/work/demo"}, ""
	})
	side := 100 - f.area.width
	open := func(line string) {
		t.Helper()
		y := slices.IndexFunc(f.screen(), func(l string) bool { return strings.Contains(l, line) })
		f.send(tea.MouseClickMsg{Button: tea.MouseRight, X: side + 4, Y: y}, tea.MouseReleaseMsg{Button: tea.MouseRight, X: side + 4, Y: y})
	}
	open("Branch")
	if !f.shows("Open as space") {
		t.Fatalf("no menu of the page\n%s", strings.Join(f.screen(), "\n"))
	}
	f.click("Insert path into shell")
	f.sync()
	f.sent(api.MethodPanePaste)
	f.open()
	open("far")
	f.click("Insert path into shell")
	f.sync()
	if len(asked) != 2 || asked[0].Path != "" || asked[0].Root != "" || asked[1].Root != "/elsewhere/far" {
		t.Errorf("asked %+v", asked)
	}
}
