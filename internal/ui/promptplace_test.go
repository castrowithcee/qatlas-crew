package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// writing is an agent whose output fills its pane, with above rows in the scrollback. The last row is "end".
func writing(t *testing.T, width, height, above int, setup func(*state.Session)) (*fixture, state.ID) {
	t.Helper()
	f := start(t, width, height, setup)
	id := f.paneIDs()[0]
	f.describe(id)
	f.writeRows(id, above)
	f.server.Requests()
	return f, id
}

func (f *fixture) describe(id state.ID) {
	f.server.Describe(api.Pane{ID: id, Status: api.StatusRunning, Agent: promptAgent})
	f.server.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) {
		return api.PromptOpened{Text: "one\ntwo", State: "s"}, ""
	})
}

// writeRows shows numbered rows in a pane, whose size must be that of its program.
func (f *fixture) writeRows(id state.ID, above int) {
	var tall int
	for _, t := range f.model.tiles(f.model.layout().panes) {
		if t.id == id {
			tall = t.inner.Height
		}
	}
	var lines []string
	for i := range tall - 1 {
		lines = append(lines, fmt.Sprintf("row %d", i))
	}
	f.show(id, func(s *proto.Screen) { s.Scroll.Total += uint32(above) }, append(lines, "end")...)
}

func (f *fixture) moveWindow(as string) {
	f.t.Helper()
	f.model.promptClick(promptTarget(f, promptMove+as))
	f.settle()
}

func (f *fixture) tile(id state.ID) tile {
	f.t.Helper()
	for _, t := range f.model.tiles(f.model.layout().panes) {
		if t.id == id {
			return t
		}
	}
	f.t.Fatalf("pane %s does not show", id)
	return tile{}
}

func TestPromptLayoutScreens(t *testing.T) {
	for name, c := range map[string]struct {
		width, height int
		setup         func(*state.Session)
	}{"big": {150, 40, onePane}, "small": {wide, 20, onePane}, "split": {150, 40, panes}} {
		t.Run(name, func(t *testing.T) {
			f, id := writing(t, c.width, c.height, 0, c.setup)
			for _, other := range f.paneIDs()[1:] {
				f.writeRows(other, 0)
			}
			f.press("ctrl+e")
			f.snapshot("prompt_below_" + name)
			f.moveWindow(config.PromptLarge)
			f.snapshot("prompt_large_" + name)
			f.moveWindow(config.PromptBeside)
			f.writeRows(id, 0)
			f.snapshot("prompt_beside_" + name)
		})
	}
}

func TestPromptBelowKeepsTheSizeOfThePane(t *testing.T) {
	f, id := writing(t, wide, 24, 0, onePane)
	f.press("ctrl+e")
	f.want(opened(id))
	if at := f.tile(id); at.skip != 9 || at.inner.Height != 13 {
		t.Errorf("%d rows above %d", at.skip, at.inner.Height)
	}
	f.moveWindow(config.PromptBeside)
	f.want(resize(40, 22))
	f.moveWindow(config.PromptBelow)
	f.want(resize(80, 22))
	f.moveWindow(config.PromptLarge)
	f.press("esc")
	f.want()
}

// Reading a prompt depends on where it wraps, so its pane becomes narrower only then.
func TestPromptBesideIsReadAtTheOldSize(t *testing.T) {
	f, id := writing(t, wide, 24, 0, onePane)
	f.model.promptAs = promptChoice{config.PromptBelow, config.PromptBeside}
	f.press("ctrl+e")
	f.want(opened(id), resize(40, 22))
	f.press("esc")
	f.want(resize(80, 22))
}

func TestPromptOpensAtTheEndOfItsText(t *testing.T) {
	f, _ := writing(t, wide, 24, 0, onePane)
	long := strings.Repeat("line\n", 50) + "last"
	f.server.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) { return api.PromptOpened{Text: long}, "" })
	f.press("ctrl+e")
	if line, column := f.model.prompt.editor.Position(); line != 51 || column != 5 {
		t.Errorf("the cursor is at %d,%d", line, column)
	}
	if !strings.Contains(f.screen(), "last") || f.model.prompt.modified() {
		t.Errorf("screen\n%s", f.screen())
	}
}

func TestMovingThePromptWindowKeepsTextAndCursor(t *testing.T) {
	f, _ := writing(t, wide, 24, 0, onePane)
	f.press("ctrl+e")
	f.typeText("!")
	f.press("left")
	f.press("left")
	keeps := func(what string) {
		t.Helper()
		if line, column := f.model.prompt.editor.Position(); line != 2 || column != 3 || f.promptText() != "one\ntwo!" {
			t.Errorf("%s: %q, cursor at %d,%d", what, f.promptText(), line, column)
		}
		if !strings.Contains(f.screen(), "two!") {
			t.Errorf("%s\n%s", what, f.screen())
		}
	}
	for _, as := range []string{config.PromptBeside, config.PromptLarge, config.PromptBelow} {
		f.moveWindow(as)
		keeps(as)
	}
	for _, size := range [][2]int{{200, 50}, {wide, 15}, {wide, 11}, {59, 40}, {wide, 24}} {
		f.send(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		keeps(fmt.Sprint(size))
	}
	for width := range 70 {
		for height := range 20 {
			f.send(tea.WindowSizeMsg{Width: width, Height: height})
			f.model.View()
		}
	}
	f.moveWindow(config.PromptLarge) // the last size has room for it
	keeps("at the end")
}

// Output that does not fill the screen stays where it is.
func TestPromptBelowShortOutput(t *testing.T) {
	f, id := writing(t, wide, 24, 0, onePane)
	f.press("ctrl+e")
	for rows, skip := range map[int]int{0: 0, 5: 0, 13: 0, 16: 3, 22: 9} {
		s := *f.model.client.Screen(id)
		s.Cells = make([]proto.Cell, len(s.Cells))
		for y := range rows {
			s.Cells[y*int(s.Cols)].Text = "x"
		}
		f.server.Show(id, s)
		f.settle()
		if got := f.tile(id).skip; got != skip {
			t.Errorf("%d rows: %d of them above the view, want %d", rows, got, skip)
		}
	}
}

func TestPromptLayoutIsRemembered(t *testing.T) {
	f, path := startSettings(t, wide, 24, "format: 1\n")
	f.describe(f.paneIDs()[0])
	f.settle()
	layout := func(want string) {
		t.Helper()
		f.press("ctrl+e")
		if got := f.model.layout().prompt.as; got != want {
			t.Errorf("it opens %q, want %q", got, want)
		}
	}
	layout(config.PromptBelow)
	f.moveWindow(config.PromptBeside)
	f.press("esc")
	f.wantFile(path, "format: 1\nprompt_layout: beside\n")
	layout(config.PromptBeside)

	// A file that cannot be written: this client still goes on with the choice.
	if err := os.WriteFile(path, []byte("format: 99\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.moveWindow(config.PromptLarge)
	if !strings.Contains(f.screen(), "not remembered") {
		t.Errorf("screen\n%s", f.screen())
	}
	f.press("esc")
	layout(config.PromptLarge)
	f.wantFile(path, "format: 99\n")
}

func TestPromptApplyKeys(t *testing.T) {
	for _, key := range []tea.KeyPressMsg{
		{Code: 's', Mod: tea.ModCtrl}, {Code: tea.KeyEnter, Mod: tea.ModCtrl}, {Code: 'e', Mod: tea.ModCtrl},
	} {
		f, _ := writing(t, wide, 24, 0, onePane)
		f.press("ctrl+e")
		f.server.Requests()
		f.send(key)
		if got := f.requests(); len(got) != 1 || !strings.HasPrefix(got[0], "prompt.write ") {
			t.Errorf("%s: requests %q", key, got)
		}
	}
}

func TestSelectingAboveThePromptWindow(t *testing.T) {
	f, id := writing(t, wide, 24, 0, panes)
	f.press("ctrl+e")
	f.server.Requests()
	at := f.tile(id)
	if at.skip == 0 {
		t.Fatal("nothing is above the view")
	}
	x, y := at.inner.X, at.inner.Y
	f.drag(x, y, [2]int{x + 3, y + 1})
	f.want(begin(id, 0, at.skip), extend(id, 3, at.skip+1), extend(id, 3, at.skip+1), target2(api.MethodPaneSelection, id),
		target2(api.MethodPaneSelectClear, id))

	other := f.tile(f.paneIDs()[1]).inner
	f.tap(other.X+1, other.Y+1) // the keyboard stays with the window
	f.send(tea.MouseClickMsg{Button: tea.MouseRight, X: x, Y: y}, tea.MouseReleaseMsg{Button: tea.MouseRight, X: x, Y: y})
	f.typeText("x")
	f.want()
	if f.model.pop != nil || f.promptText() != "one\ntwox" {
		t.Errorf("text %q, menu %v", f.promptText(), f.model.pop)
	}

	f.server.Link(linkA)
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x + 2, Y: y + 2, Mod: tea.ModCtrl})
	f.want(fmt.Sprintf(`pane.link_at {"pane":%q,"col":2,"row":%d}`, id, at.skip+2))
}

func TestKeptSelectionIsCopiedBesideThePromptWindow(t *testing.T) {
	f, id := writing(t, wide, 24, 0, onePane)
	f.model.side.Mouse = func() config.Mouse { return config.Mouse{Capture: true, ScrollLines: 3} }
	f.press("ctrl+e")
	at := f.tile(id).inner
	f.server.Selected("row 9")
	f.drag(at.X, at.Y, [2]int{at.X + 4, at.Y})
	f.settle()
	f.wantCopies()
	f.press("ctrl+c")
	f.wantCopies("row 9")
}

func TestProgramsGetTheMouseAboveThePromptWindow(t *testing.T) {
	f, id := writing(t, wide, 24, 0, onePane)
	f.press("ctrl+e")
	s := *f.model.client.Screen(id)
	s.Mouse = proto.MouseButtons
	f.server.Show(id, s)
	f.requests()
	at := f.tile(id)
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: at.inner.X + 4, Y: at.inner.Y + 2})
	got := f.requests()
	if want := fmt.Sprintf(`"col":4,"row":%d`, at.skip+2); len(got) != 1 || !strings.Contains(got[0], want) {
		t.Errorf("requests %q, want %s", got, want)
	}
}

func TestWheelAboveThePromptWindow(t *testing.T) {
	f, id := writing(t, wide, 24, 4, onePane)
	f.press("ctrl+e")
	f.server.Requests()
	at := f.tile(id)
	roll := func(b tea.MouseButton) { f.send(tea.MouseWheelMsg{Button: b, X: at.inner.X + 1, Y: at.inner.Y + 1}) }
	offset := func(n uint32) {
		s := *f.model.client.Screen(id)
		s.Scroll.Offset = n
		f.server.Show(id, s)
		f.settle()
	}
	shows := func(skip int) {
		t.Helper()
		if got := f.tile(id).skip; got != skip {
			t.Errorf("%d rows above the view, want %d", got, skip)
		}
	}
	shows(9)
	roll(tea.MouseWheelUp)
	f.want(scrolled(id, 3))
	offset(3)
	shows(9)
	roll(tea.MouseWheelUp) // one row is left of the scrollback, the others are those above the view
	f.want(scrolled(id, 1))
	offset(4)
	shows(7)
	for range 5 {
		roll(tea.MouseWheelUp)
	}
	f.want()
	shows(0)
	for range 4 {
		roll(tea.MouseWheelDown)
	}
	f.want(scrolled(id, -3))
	shows(9)
	if f.promptText() != "one\ntwo" {
		t.Error("the text changed")
	}

	f.drag(at.bar.X, at.bar.Y+at.bar.Height-1, [2]int{at.bar.X, at.bar.Y})
	top := fmt.Sprintf(`pane.scroll_to {"pane":%q,"offset":4}`, id)
	f.want(top, top)
	shows(0)
}

func TestImagesAboveThePromptWindow(t *testing.T) {
	f := startImages(t, tea.ImageProtocolKitty, onePane)
	id := f.client.Focused()
	f.describe(id)
	f.writeRows(id, 0)
	f.place(id, placed(1, 0, 10), placed(2, 10, 8), placed(3, 20, 20))
	f.press("ctrl+e")
	at := f.tile(id)
	where := map[int][2]int{}
	for _, im := range f.images() {
		where[im.X-at.inner.X] = [2]int{im.Clip.Min.Y - at.inner.Y, im.Clip.Max.Y - at.inner.Y}
	}
	if want := (map[int][2]int{0: {1, 3}, 10: {0, 1}, 20: {11, 13}}); fmt.Sprint(where) != fmt.Sprint(want) {
		t.Errorf("images at %v, want %v", where, want)
	}
	f.clear("the window", f.model.layout().prompt.box)
}

// An area over the panes would hide what the user wants to read.
func TestPromptShowsThePanes(t *testing.T) {
	f, _, _ := withAreas(t, wide, 24)
	id := f.paneIDs()[0]
	f.describe(id)
	f.on("area:1")
	f.model.openPrompt(id, nil)
	f.settle()
	if f.model.covered() || f.model.prompt == nil {
		t.Errorf("screen\n%s", f.screen())
	}
}
