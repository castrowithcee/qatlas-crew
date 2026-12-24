package ui

import (
	"os"
	"runtime"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// hostCursor is what the model knows about the cursor of the user's terminal.
// The renderer of Bubble Tea has it for the fields of qcrew, the model places it
// for programs, also where a program hides it: input methods open their window
// there.
type hostCursor struct {
	goos string // of this client, "" until Run knows it
	wsl  bool
	out  *cursorOutput // nil without a terminal

	program *programCursor // of the frame being drawn
	now     *hostPlace     // as put last, nil if qcrew's own cursor has it
	last    *hostPlace     // where a visible one was last

	pane   state.ID // whose cursor settle watches
	settle cursorSettle
	due    bool // a wake for settle is on its way
}

// hostPlace is where the cursor of a program goes.
type hostPlace struct {
	x, y    int
	visible bool
	style   int // DECSCUSR, 0 for that of the terminal
}

// useHost has the model place the cursor through the output of the program,
// which it returns.
func (m *Model) useHost(f *os.File) *cursorOutput {
	m.host.goos = runtime.GOOS
	m.host.wsl = runtime.GOOS == "linux" && runsInWSL()
	m.ime.apply = switchASCIIInput
	m.host.out = newCursorOutput(f, f, runtime.GOOS != "windows")
	return m.host.out
}

// releaseHost gives the terminal back as the renderer knows it.
func (m *Model) releaseHost() {
	m.host.put(nil, false)
	m.host.out = nil // a frame drawn after this must not park again
	m.setASCIIInput(false)
}

func runsInWSL() bool {
	if _, err := os.Stat("/run/WSL"); err == nil {
		return true
	}
	return insideWSL(os.ReadFile, os.Getenv)
}

// drawsCursor reports whether qcrew draws the cursor itself.
func drawsCursor(setting, goos string, wsl bool) bool {
	switch setting {
	case config.CursorNative:
		return false
	case config.CursorDrawn:
		return true
	}
	return goos == "windows" || wsl
}

// settles reports whether positions settle: ConPTY parks the cursor at cells it
// repaints before it returns to where the program has it.
func (h *hostCursor) settles() bool { return h.goos == "windows" }

// put places the cursor, at once unless a frame follows. nil leaves it to the
// renderer.
func (h *hostCursor) put(at *hostPlace, frameFollows bool) {
	h.now = at
	if h.out != nil {
		h.out.park(at, frameFollows)
	}
}

func (m *Model) cursorSettings() config.CursorSettings {
	if m.side.Cursor == nil {
		return config.DefaultCursor()
	}
	return m.side.Cursor()
}

// placeCursor decides between the cursor of a field of qcrew, which it returns
// for the renderer, and that of the terminal at the program, which it returns as
// place. A drawn cursor goes onto c.
func (m *Model) placeCursor(c *canvas, cursor *tea.Cursor) (*tea.Cursor, *hostPlace) {
	p := m.host.program
	m.host.program = nil
	if cursor == nil {
		return nil, m.host.parked(c)
	}
	if p == nil || p.at != cursor {
		return cursor, nil
	}
	at := &hostPlace{x: cursor.X, y: cursor.Y, visible: p.shown.Visible, style: cursorStyle(p.shown)}
	if !at.visible {
		return nil, at
	}
	last := *at
	m.host.last = &last
	if drawsCursor(m.cursorSettings().Host, m.host.goos, m.host.wsl) {
		if cell := c.CellAt(at.x, at.y); cell != nil {
			cell.Style.Attrs ^= uv.AttrReverse
		}
		at.visible = false
	}
	return nil, at
}

// parked is the hidden cursor without a program that says where it is: where it
// last showed, at first the bottom right corner.
func (h *hostCursor) parked(c *canvas) *hostPlace {
	at := hostPlace{x: max(c.Width()-1, 0), y: max(c.Height()-1, 0)}
	if h.last != nil {
		at.x, at.y = min(h.last.x, at.x), min(h.last.y, at.y)
	}
	return &at
}

// settleDue draws again once the position of the cursor may have settled.
type settleDue struct{}

func (settleDue) fire(m *Model) { m.host.due, m.dirty = false, true }

// observeCursor tells settle what the focused program says about its cursor.
func (m *Model) observeCursor() {
	h := &m.host
	if !h.settles() || m.width == 0 {
		return
	}
	var t tile
	switch {
	case m.float != nil:
		t = m.floatTile()
	default:
		for _, pane := range m.tiles(m.layout().panes) {
			if pane.focused {
				t = pane
			}
		}
	}
	if t.screen == nil || t.id != h.pane {
		h.pane, h.settle = t.id, cursorSettle{}
	}
	if t.screen == nil {
		return
	}
	h.settle.observe(t.screen.Cursor, m.now())
	if wait, ok := h.settle.delay(); ok && !h.due {
		h.due = true
		m.later = append(m.later, m.after(wait, func(time.Time) tea.Msg { return settleDue{} }))
	}
}
