package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

type loadedMsg struct{ text string }

// testArea shows what it was told. Escape gives the keyboard back.
type testArea struct {
	title string // of the kind of its tab
	got   []string
	text  string
}

func (a *testArea) kind() state.Kind { return state.Kind(strings.ToLower(a.title)) }

type kindArea interface {
	Area
	kind() state.Kind
}

// offer has the tabs of each kind show one of the areas, and a repository in the folder of every space if one of them is
// about those.
func (f *fixture) offer(areas ...kindArea) {
	byKind := map[state.Kind]Area{}
	for _, a := range areas {
		byKind[a.kind()] = a
		if a.kind() == state.KindFiles {
			continue
		}
		for _, sp := range f.client.Spaces() {
			f.server.SetFolder(sp.ID, api.GitFolder{Repos: 1})
		}
	}
	f.model.areas.make = func(_ *client.Client, t *state.Tab) Area { return byKind[t.Kind] }
	f.settle()
}

// shownKind is what the view with the keyboard shows, else the active tab.
func (f *fixture) shownKind() state.Kind {
	if k := f.model.viewWithKeys(); k != "" {
		return k
	}
	_, tab := f.client.Tab()
	return tab.Kind
}

// anArea is the way to the frame of an area that no tab shows, until the next change of the layout.
func anArea(m *Model) areaHost {
	a := &areaTab{Area: &testArea{}}
	m.areas.tabs = append(m.areas.tabs, a)
	return areaHost{m, a}
}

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
	case CompareStarted:
		a.got = append(a.got, "compare "+msg.Left.Name+":"+folderOf(msg.Left.At)+" with "+msg.Right.Name+":"+folderOf(msg.Right.At))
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

// withAreas starts a user interface with files and git to open.
func withAreas(t *testing.T, width, height int) (*fixture, *testArea, *testArea) {
	t.Helper()
	files, git := &testArea{title: "Files"}, &testArea{title: "Git"}
	f := start(t, width, height, onePane)
	f.offer(files, git)
	f.server.Requests()
	return f, files, git
}

// tap clicks at a place of the screen.
func (f *fixture) tap(x, y int) {
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y}, tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
}

// ownSurface is the ID of a button that each group has in its row, or of its area, of the active one unless id names it.
func (f *fixture) ownSurface(id string) string {
	if k := f.model.viewWithKeys(); id == "areabody" && k != "" {
		return id + ":" + string(k)
	}
	if _, tab := f.model.client.Tab(); id == "areabody" && tab != nil {
		return id + ":" + string(tab.ID)
	}
	if slices.Contains([]string{"viewsize", "viewoptions"}, id) {
		if k := f.model.viewWithKeys(); k != "" {
			return id + ":" + string(k)
		}
		return id + ":" + string(f.model.side.Dock.lead())
	}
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

func TestAreaKeysAndFocus(t *testing.T) {
	f, files, git := withAreas(t, wide, 12)
	pane := f.client.Focused()
	key := fmt.Sprintf(`pane.key {"pane":%q,"key":{"rune":120,"text":"x","from_bytes":true}}`, pane)

	f.press("ctrl+b", "a") // the overview, which this test has nothing for
	f.press("ctrl+b", "a", "x")
	f.send(tea.PasteMsg{Content: "text"})
	f.settle()
	f.took(files, "shown", "key x", "paste text")
	f.press("ctrl+b", "ctrl+b")
	f.took(files, "key ctrl+b")
	f.requests()
	f.press("esc", "x")
	f.took(files, "key esc")
	f.want(key)

	x, y := f.find("areabody:files") // which stays open
	f.tap(x+3, y+2)
	f.took(files, "click 3,2")
	f.press("ctrl+b", "a")
	f.took(git, "shown")
	f.press("ctrl+b", "a") // after the last one the terminal
	if f.shownKind() != state.KindTerminal {
		t.Errorf("%q shows", f.shownKind())
	}
}
