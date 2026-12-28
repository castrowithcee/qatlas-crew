package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func (f *fixture) roll(x, y, steps int) {
	f.t.Helper()
	b := tea.MouseWheelDown
	if steps < 0 {
		b, steps = tea.MouseWheelUp, -steps
	}
	for range steps {
		f.send(tea.MouseWheelMsg{Button: b, X: x, Y: y})
	}
	f.settle()
}

func TestWheelLeavesTheSelectedWorktree(t *testing.T) {
	f := start(t, 60, 14, onePane)
	trees := make([]api.GitWorktree, 40)
	for i := range trees {
		trees[i] = api.GitWorktree{Path: fmt.Sprintf("/work/tree%02d", i), Branch: "b"}
	}
	list := &treeList{at: api.GitAt{Space: f.client.Spaces()[0].ID}, trees: trees}
	f.model.show(list)
	f.roll(10, 6, 1)
	if list.pick != 0 || list.first != wheelRows || f.has("tree:0") {
		t.Fatalf("pick %d, first %d\n%s", list.pick, list.first, f.screen())
	}
	f.requests()
	f.press("enter") // only brings the selection back
	if len(f.sent(api.MethodGitWorktreeOpen)) != 0 || !f.has("tree:0") {
		t.Fatalf("enter acted on a row out of view\n%s", f.screen())
	}
	f.press("enter")
	if len(f.sent(api.MethodGitWorktreeOpen)) != 1 {
		t.Fatal("enter does not open what shows")
	}
}

func TestWheelLeavesTheChoiceOfAMenu(t *testing.T) {
	f := start(t, 60, 8, onePane)
	var ran []int
	var entries []entry
	for i := range 20 {
		entries = append(entries, entry{label: fmt.Sprintf("entry %02d", i), run: func(*Model) { ran = append(ran, i) }})
	}
	f.model.openMenu(0, 0, nil, entries)
	f.settle()
	menu := f.model.pop.(*contextMenu)
	x, y := f.find("item:1")
	f.roll(x, y, 2)
	if menu.menu.At != 0 || menu.menu.First() != 2*wheelRows || f.has("item:0") {
		t.Fatalf("at %d, first %d\n%s", menu.menu.At, menu.menu.First(), f.screen())
	}
	f.press("enter")
	if len(ran) != 0 || !f.has("item:0") {
		t.Fatalf("enter ran %v\n%s", ran, f.screen())
	}
	f.press("down", "enter")
	if len(ran) != 1 || ran[0] != 1 {
		t.Fatalf("ran %v", ran)
	}
}

func TestAStillPointerDoesNotDragTheSelection(t *testing.T) {
	f, ids := going(t, wide, 14)
	list := f.goList()
	x, y := f.find("row:" + rowsOf(ids, 1)[0])
	f.send(tea.MouseMotionMsg{X: x, Y: y})
	f.roll(x, y, 1)
	chosen := list.chosen
	f.send(tea.MouseMotionMsg{X: x, Y: y}) // some terminals report motion within the cell after the wheel
	f.settle()
	if list.chosen != chosen {
		t.Fatalf("chosen %q became %q", chosen, list.chosen)
	}
}

func TestEnterBringsBackTheChoiceOfASearchList(t *testing.T) {
	f, ids := going(t, wide, 10)
	list := f.goList()
	f.roll(wide/2, 6, 1)
	if list.first == 0 || list.chosen != rowsOf(ids, 0)[0] || f.has("row:"+list.chosen) {
		t.Fatalf("first %d, chosen %q\n%s", list.first, list.chosen, f.screen())
	}
	f.requests()
	f.press("enter")
	if f.model.pop == nil || !f.has("row:"+list.chosen) {
		t.Fatalf("enter acted on a row out of view\n%s", f.screen())
	}
	f.press("enter")
	if f.model.pop != nil {
		t.Fatal("enter does not go to what shows")
	}
}

func TestWheelGoesOnFromTheTextToTheForm(t *testing.T) {
	f, _ := newSnippet(t, wide, 16)
	f.formTo(partText)
	for range 12 {
		f.put("line")
		f.press("enter")
	}
	f.send(tea.KeyPressMsg{Code: tea.KeyHome, Mod: tea.ModCtrl})
	f.settle()
	form := f.form()
	f.model.View()
	x, y := f.find("form:" + partText)
	before := form.top
	f.roll(x, y, 1)
	if form.top != before {
		t.Fatalf("the form scrolls before the text, from %d to %d", before, form.top)
	}
	f.roll(x, y, 8)
	if form.top == before {
		t.Fatalf("the form does not go on at the end of the text\n%s", f.screen())
	}
}

func TestEnterBringsBackTheControlOfTheSettings(t *testing.T) {
	f, path := startSettings(t, wide, 8, settingsFile)
	f.press("ctrl+b", "s", "tab", "tab", "tab", "tab", "tab", "tab", "tab", "tab", "tab", "tab") // Notifications
	page := f.page()
	x, y := f.find("scroll:0")
	f.roll(x, y, 5)
	if page.controlRect(page.layout(f.model), page.at).Width != 0 {
		t.Skip("the control still shows")
	}
	before := page.file.Value("notify_delay_ms")
	f.press("enter")
	if page.controlRect(page.layout(f.model), page.at).Width == 0 || page.editing != "" || page.list != "" {
		t.Fatalf("enter acted on a control out of view\n%s", f.screen())
	}
	f.wantFile(path, settingsFile)
	if page.file.Value("notify_delay_ms") != before || strings.Contains(f.screen(), "Not possible") {
		t.Fatal("something changed")
	}
}
