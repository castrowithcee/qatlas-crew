package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

type loadedMsg struct{ text string }

// testArea shows what it was told. Escape gives the keyboard back.
type testArea struct {
	title     string
	available bool
	got       []string
	text      string
}

func (a *testArea) Title() string                  { return a.title }
func (a *testArea) Available(sp *state.Space) bool { return a.available && sp != nil }

func (a *testArea) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case AreaShown:
		a.got = append(a.got, "shown")
		return func() tea.Msg { return loadedMsg{a.title + " loaded"} }, false
	case loadedMsg:
		if strings.HasPrefix(msg.text, a.title) {
			a.text = msg.text
		}
	case tea.KeyPressMsg:
		a.got = append(a.got, "key "+msg.String())
		return nil, msg.Code == tea.KeyEscape
	case tea.PasteMsg:
		a.got = append(a.got, "paste "+msg.Content)
	case FilesArrived:
		a.got = append(a.got, "files arrived")
	case Gesture:
		if msg.Kind == Click {
			a.got = append(a.got, fmt.Sprintf("click %d,%d", msg.LX, msg.LY))
		}
	}
	return nil, false
}

func (a *testArea) View(width, height int, focused bool) (string, *tea.Cursor) {
	lines := []string{a.text, fmt.Sprintf("%dx%d focused %t", width, height, focused), "\x1b[1mbold\x1b[0m \u202eevil"}
	return strings.Join(lines[:min(height, len(lines))], "\n"), tea.NewCursor(1, 1)
}

func (a *testArea) take() []string {
	got := a.got
	a.got = nil
	return got
}

func (f *fixture) took(a *testArea, want ...string) {
	f.t.Helper()
	if got := a.take(); !slices.Equal(got, want) {
		f.t.Errorf("area got %q, want %q", got, want)
	}
}

// withAreas starts a user interface with two areas and one without content.
func withAreas(t *testing.T, width, height int) (*fixture, *testArea, *testArea) {
	t.Helper()
	files, git := &testArea{title: "Files", available: true}, &testArea{title: "Git", available: true}
	f := start(t, width, height, onePane)
	f.model.areas.list = []Area{files, git, &testArea{title: "Empty"}}
	f.send(wakeMsg{})
	return f, files, git
}

// tap clicks at a place of the screen.
func (f *fixture) tap(x, y int) {
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y}, tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
}

// ownSurface is the ID of a button that each group has in its row, of the active one unless id names it.
func (f *fixture) ownSurface(id string) string {
	if slices.Contains([]string{"prev", "next", "new", "splitpane"}, id) {
		return id + ":" + string(f.client.Stack())
	}
	return id
}

// find returns a column of a surface of the screen.
func (f *fixture) find(id string) (x, y int) {
	f.t.Helper()
	id = f.ownSurface(id)
	for _, s := range f.model.router.surfaces {
		if s.ID == id {
			return s.Rect.X, s.Rect.Y
		}
	}
	f.t.Fatalf("no surface %s", id)
	return 0, 0
}

func (f *fixture) on(id string) { f.tap(f.find(id)) }

func resize(cols, rows int) string {
	return fmt.Sprintf(`client.resize {"cols":%d,"rows":%d}`, cols, rows)
}

func TestAreaCoversOrStandsBeside(t *testing.T) {
	f, files, git := withAreas(t, 60, 8)
	f.snapshot("row_areas")

	f.on("area:1")
	f.want() // the panes keep their size while covered
	f.took(files, "shown")
	f.send(loadedMsg{"Files loaded"})
	f.snapshot("area_covers")

	f.send(keys("ctrl+b", "d")...)
	f.want(resize(35, 6))
	f.snapshot("area_beside")

	f.on("beside")
	f.want(resize(60, 6))
	f.on("beside")
	f.want(resize(35, 6))

	x, y := f.find("divider")
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y + 2},
		tea.MouseMotionMsg{Button: tea.MouseLeft, X: x - 10, Y: y + 2},
		tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x - 10, Y: y + 2})
	f.want(resize(25, 6))
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: 25, Y: 3},
		tea.MouseMotionMsg{Button: tea.MouseLeft, X: 59, Y: 3},
		tea.MouseReleaseMsg{Button: tea.MouseLeft, X: 59, Y: 3})
	f.want(resize(39, 6)) // no narrower than the least

	f.on("area:2")
	f.took(git, "shown")
	f.on("area:2")
	f.want(resize(60, 6))
	if f.model.areas.open != 0 {
		t.Error("the area is still open")
	}

	f.send(tea.WindowSizeMsg{Width: 40, Height: 8})
	f.on("area:1")
	f.send(keys("ctrl+b", "d")...)
	f.want(resize(40, 6)) // too narrow for both
}

func TestAreaKeysAndFocus(t *testing.T) {
	f, files, git := withAreas(t, wide, 12)
	pane := f.client.Focused()
	key := fmt.Sprintf(`pane.key {"pane":%q,"key":{"rune":120,"text":"x","from_bytes":true}}`, pane)

	f.send(keys("ctrl+b", "a")...)
	f.took(files, "shown")
	f.send(keys("x")...)
	f.send(tea.PasteMsg{Content: "text"})
	f.took(files, "key x", "paste text")
	f.send(keys("ctrl+b", "ctrl+b")...)
	f.took(files, "key ctrl+b")
	f.want()
	f.send(keys("esc")...) // covering, so it closes
	f.took(files, "key esc")
	f.send(keys("x")...)
	f.want(key)

	f.send(keys("ctrl+b", "a", "ctrl+b", "d")...)
	f.settle()
	files.take()
	f.send(keys("esc", "x")...)
	f.want(resize(47, 10), key)
	f.took(files, "key esc")
	f.send(keys("ctrl+b", "a")...) // back to it
	f.send(keys("x")...)
	f.took(files, "key x")
	f.tap(left+2, 3) // into the pane
	f.send(keys("x")...)
	f.took(files)
	f.want(key)

	x, y := f.find("areabody")
	f.tap(x+3, y+2)
	f.took(files, "click 3,2")
	f.send(keys("x")...)
	f.took(files, "key x")

	f.send(keys("ctrl+b", "a")...)
	f.took(git, "shown")
	f.send(keys("ctrl+b", "a")...)
	if f.model.areas.open != 0 {
		t.Error("the area is still open")
	}
}

// A click on a tab brings the terminal back from a covering area.
func TestAreaGivesWayToTheTerminal(t *testing.T) {
	f, files, _ := withAreas(t, 60, 8)
	f.on("area:1")
	files.take()
	f.on("tab:" + string(f.model.space().Tabs[0].ID))
	if f.model.areas.open != 0 {
		t.Error("the area is still open")
	}
	f.on("area:1")
	files.available = false
	f.send(wakeMsg{})
	if f.model.areas.open != 0 {
		t.Error("an area without content is still open")
	}
}
