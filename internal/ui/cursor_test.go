package ui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// The host_cursor_policy cases follow herdr (src/client/tests/mod.rs, Apache-2.0).
func TestHostCursorPolicy(t *testing.T) {
	for _, c := range []struct {
		setting, goos string
		wsl, drawn    bool
	}{
		{config.CursorAuto, "linux", false, false}, {config.CursorAuto, "darwin", false, false},
		{config.CursorAuto, "windows", false, true}, {config.CursorAuto, "linux", true, true},
		{config.CursorNative, "windows", true, false}, {config.CursorDrawn, "linux", false, true},
	} {
		if got := drawsCursor(c.setting, c.goos, c.wsl); got != c.drawn {
			t.Errorf("%+v: %t", c, got)
		}
	}
}

func cursorFixture(t *testing.T, settings config.CursorSettings, at proto.Cursor) *fixture {
	side := &Sidebar{Narrow: func() int { return 0 }, Cursor: func() config.CursorSettings { return settings }}
	f := startSide(t, 30, 7, side, onePane)
	f.show(f.client.Focused(), func(s *proto.Screen) { s.Cursor = at }, "abc", "def")
	f.model.View()
	return f
}

// reversed tells whether the cell of the frame is in reverse video.
func (f *fixture) reversed(x, y int) bool {
	v := f.model.View()
	screen := uv.NewScreenBuffer(f.model.width, f.model.height)
	uv.NewStyledString(v.Content).Draw(screen, screen.Bounds())
	return screen.CellAt(x, y).Style.Attrs&uv.AttrReverse != 0
}

func (f *fixture) wantPlace(want hostPlace) {
	f.t.Helper()
	if v := f.model.View(); v.Cursor != nil {
		f.t.Errorf("the renderer has the cursor: %+v", v.Cursor)
	}
	if got := f.model.host.now; got == nil || *got != want {
		f.t.Errorf("placed %+v, want %+v", got, want)
	}
}

// The drawn_cursor cases follow herdr (src/protocol/render_ansi.rs, Apache-2.0).
func TestDrawnCursorReversesTheVisibleCursorCell(t *testing.T) {
	f := cursorFixture(t, config.CursorSettings{Host: config.CursorDrawn},
		proto.Cursor{X: 1, Y: 1, Visible: true, Shape: proto.CursorBar})
	x, y := f.model.host.now.x, f.model.host.now.y
	if !f.reversed(x, y) {
		t.Error("the cell is not reversed")
	}
	f.wantPlace(hostPlace{x: x, y: y, style: 6})
}

func TestDrawnCursorIgnoresAHiddenCursor(t *testing.T) {
	f := cursorFixture(t, config.CursorSettings{Host: config.CursorDrawn},
		proto.Cursor{X: 1, Y: 1, Shape: proto.CursorDefault})
	if f.reversed(f.model.host.now.x, f.model.host.now.y) {
		t.Error("the cell of a hidden cursor is reversed")
	}
}

func TestHiddenCursorStaysWhereTheProgramHasIt(t *testing.T) {
	f := cursorFixture(t, config.DefaultCursor(), proto.Cursor{X: 2, Y: 1, Shape: proto.CursorDefault})
	tile := f.model.tiles(f.model.layout().panes)[0]
	f.wantPlace(hostPlace{x: tile.inner.X + 2, y: tile.inner.Y + 1})
}

func TestRevealHiddenCursor(t *testing.T) {
	f := cursorFixture(t, config.CursorSettings{Host: config.CursorNative, RevealHidden: true},
		proto.Cursor{X: 2, Y: 1, Shape: proto.CursorDefault})
	tile := f.model.tiles(f.model.layout().panes)[0]
	f.wantPlace(hostPlace{x: tile.inner.X + 2, y: tile.inner.Y + 1, visible: true, style: 2})
}

// Without a program's cursor it is parked where one showed last, else at the
// bottom right.
func TestCursorParksWithoutAProgramCursor(t *testing.T) {
	h := &hostCursor{}
	c := newCanvas(30, 7, 0)
	if got := *h.parked(c); got != (hostPlace{x: 29, y: 6}) {
		t.Errorf("without history: %+v", got)
	}
	h.last = &hostPlace{x: 4, y: 2, visible: true}
	if got := *h.parked(c); got != (hostPlace{x: 4, y: 2}) {
		t.Errorf("with history: %+v", got)
	}
}

func TestCursorSettlesOnWindows(t *testing.T) {
	f := cursorFixture(t, config.CursorSettings{Host: config.CursorNative}, cur(1, 0))
	f.model.host.goos = "windows"
	var wakes []tea.Msg
	f.model.after = func(d time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
		wakes = append(wakes, fn(time.Time{}))
		return nil
	}
	f.send(settleDue{})
	f.model.View()
	start := *f.model.host.now
	f.show(f.client.Focused(), func(s *proto.Screen) { s.Cursor = cur(20, 3) }, "abc", "def")
	f.model.View()
	if *f.model.host.now != start {
		t.Errorf("moved at once: %+v", f.model.host.now)
	}
	if len(wakes) == 0 {
		t.Fatal("no wake asked for")
	}
	f.clock.t = f.clock.t.Add(cursorSettleMax)
	f.send(wakes[len(wakes)-1])
	f.model.View()
	if f.model.host.now.x != start.x+19 || f.model.host.now.y != start.y+3 {
		t.Errorf("after the wait: %+v from %+v", f.model.host.now, start)
	}
}

func TestInputSourceSwitchesForCommands(t *testing.T) {
	f := cursorFixture(t, config.CursorSettings{Host: config.CursorAuto, ASCIIInPrefix: true}, cur(0, 0))
	var calls []string
	f.model.ime.apply = func() func() {
		calls = append(calls, "ascii")
		return func() { calls = append(calls, "back") }
	}
	f.send(tea.KeyPressMsg{Code: 'b', Mod: tea.ModCtrl})
	f.send(tea.KeyPressMsg{Code: tea.KeyEscape})
	if got := strings.Join(calls, " "); got != "ascii back" {
		t.Errorf("calls %q", got)
	}
}
