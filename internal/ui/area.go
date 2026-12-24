package ui

import (
	"slices"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// Area is something the user can put in the place of the terminals or beside
// them, picked on the right of the tab row. The frame knows nothing about its
// content.
type Area interface {
	// Title is its label in the tab row.
	Title() string
	// Available reports whether it has something to show for a space. An area
	// without content does not appear.
	Available(space *state.Space) bool
	// Update takes what happens: AreaShown, a tea.KeyPressMsg or tea.PasteMsg
	// while the area has the keyboard, a Gesture with LX and LY relative to
	// the area, and every message the frame does not know, such as the results
	// of its own commands. done gives the keyboard back to the terminal.
	Update(msg tea.Msg) (cmd tea.Cmd, done bool)
	// View draws it in at most width by height cells, styles allowed, and says
	// where its cursor is, relative to the area, nil for none.
	View(width, height int, focused bool) (string, *tea.Cursor)
}

// AreaShown tells an area that it is on the screen, for a space. It comes
// again when the space changes.
type AreaShown struct{ Space state.ID }

// AreaHidden tells an area that it left the screen. AreaShown brings it back.
type AreaHidden struct{}

// AreaSynced tells the area on the screen that the client took in what the
// server sent, so answers of its requests may have arrived.
type AreaSynced struct{}

const (
	// minBeside is the least width of an area and of the panes next to it.
	minBeside   = 20
	dividerWide = 1
)

type areaState struct {
	list    []Area
	open    int // 1 based, 0 for none
	focused bool
	beside  bool
	width   int // the width the user dragged to, 0 for the default
	space   state.ID
	seen    int // the area that was last on the screen, 1 based

	set     int       // counts the lists, one for each machine that showed
	waiting []tea.Msg // came while the machine was away
}

// areaMsg is what a command of an area brought. It belongs to the areas that
// were there then, not to those of another machine.
type areaMsg struct {
	set int
	msg tea.Msg
}

func (a areaMsg) fire(m *Model) {
	switch {
	case a.set != m.areas.set:
	case m.away():
		m.areas.waiting = append(m.areas.waiting, a.msg)
	default:
		m.broadcast(a.msg)
	}
}

// ofSet has what cmd brings come back as areaMsg.
func ofSet(set int, cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	return func() tea.Msg {
		switch msg := cmd().(type) {
		case nil:
			return nil
		case tea.BatchMsg:
			out := make(tea.BatchMsg, len(msg))
			for i, one := range msg {
				out[i] = ofSet(set, one)
			}
			return out
		default:
			return areaMsg{set, msg}
		}
	}
}

func (m *Model) space() *state.Space {
	sp, _ := m.client.Tab()
	return sp
}

// areaSpace is what the areas show. In a worktree group the group stands for
// the space: it has its ID, and Groups holds that group alone.
func (m *Model) areaSpace() *state.Space {
	sp, tab := m.client.Tab()
	if sp == nil || tab.Group == "" {
		return sp
	}
	i := slices.IndexFunc(sp.Groups, func(g *state.Group) bool { return g.ID == tab.Group })
	if i < 0 {
		return sp
	}
	out := *sp
	out.ID, out.Groups = tab.Group, sp.Groups[i:i+1]
	return &out
}

// available lists the areas, 1 based, that the row offers now.
func (m *Model) available() []int {
	sp := m.areaSpace()
	var out []int
	for i, a := range m.areas.list {
		if sp != nil && a.Available(sp) {
			out = append(out, i+1)
		}
	}
	return out
}

// shownArea is the open area, nil if there is none on the screen.
func (m *Model) shownArea() Area {
	sp := m.areaSpace()
	if m.areas.open == 0 || m.full || sp == nil || !m.areas.list[m.areas.open-1].Available(sp) {
		return nil
	}
	return m.areas.list[m.areas.open-1]
}

// besideWidth is the width of the open area beside the panes, 0 if it covers
// them or the terminal is too narrow for both.
func (m *Model) besideWidth() int {
	room := m.width - m.sideWidth()
	most := room - minBeside - dividerWide
	if !m.areas.beside || m.narrow() || most < minBeside {
		return 0
	}
	want := m.areas.width
	if want == 0 {
		want = room * 2 / 5
	}
	return min(max(want, minBeside), most)
}

// covered reports that an open area hides the panes.
func (m *Model) covered() bool { return m.shownArea() != nil && m.besideWidth() == 0 }

// areaHasKeys reports that what is typed goes to the open area.
func (m *Model) areaHasKeys() bool {
	return m.shownArea() != nil && (m.areas.focused || m.covered())
}

// checkArea closes an area its space has no use for and tells the open one
// about a new space.
func (m *Model) checkArea() {
	sp := m.areaSpace()
	if m.areas.open == 0 || sp == nil || m.full {
		return
	}
	if m.shownArea() == nil {
		m.areas.open, m.areas.focused, m.areas.space = 0, false, ""
		return
	}
	if sp.ID != m.areas.space {
		m.areas.space = sp.ID
		m.toArea(AreaShown{sp.ID})
	}
}

func (m *Model) openArea(i int) {
	m.full, m.areas.open, m.areas.focused, m.areas.space = false, i, true, ""
	m.relayout()
}

func (m *Model) closeArea() {
	m.areas.open, m.areas.focused = 0, false
	m.relayout()
}

// toTerminal gives the keyboard back to the panes, closing an area that hides
// them.
func (m *Model) toTerminal() {
	if m.covered() {
		m.closeArea()
		return
	}
	m.areas.focused, m.dirty = false, true
}

// cycleArea focuses the open area, else opens the next one and after the last
// closes it.
func (m *Model) cycleArea() {
	if m.shownArea() != nil && !m.areaHasKeys() {
		m.areas.focused, m.dirty = true, true
		return
	}
	for _, i := range m.available() {
		if i > m.areas.open || m.shownArea() == nil {
			m.openArea(i)
			return
		}
	}
	m.closeArea()
}

func (m *Model) toggleBeside() {
	if m.shownArea() != nil {
		m.areas.beside = !m.areas.beside
		m.relayout()
	}
}

// noteHidden tells an area that left the screen.
func (m *Model) noteHidden() {
	now := 0
	if m.shownArea() != nil {
		now = m.areas.open
	}
	before := m.areas.seen
	m.areas.seen = now
	if before != 0 && before != now {
		if now == 0 {
			m.areas.space = "" // so that AreaShown comes again
		}
		m.deliver(before, AreaHidden{})
	}
}

// toArea hands a message to the open area.
func (m *Model) toArea(msg tea.Msg) {
	if m.shownArea() != nil {
		m.deliver(m.areas.open, msg)
	}
}

func (m *Model) deliver(i int, msg tea.Msg) {
	cmd, done := m.areas.list[i-1].Update(msg)
	if cmd != nil {
		m.later = append(m.later, ofSet(m.areas.set, cmd))
	}
	m.dirty = true
	if done && i == m.areas.open && m.areaHasKeys() {
		m.toTerminal()
	}
}

// broadcast gives every area a message the frame does not know.
func (m *Model) broadcast(msg tea.Msg) {
	for i := range m.areas.list {
		m.deliver(i+1, msg)
	}
	if len(m.areas.list) > 0 {
		m.relayout() // what an area has to show may have changed
	}
}

func (m *Model) dragDivider(g Gesture) {
	if g.Button != Left || (g.Kind != DragStart && g.Kind != DragMove && g.Kind != DragEnd) {
		return
	}
	m.areas.width = max(m.width-g.X-dividerWide, minBeside)
	m.relayout()
}

// drawArea draws the open area and returns its cursor.
func (m *Model) drawArea(c *canvas, l layout) *tea.Cursor {
	a := m.shownArea()
	if a == nil || l.area.Width <= 0 || l.area.Height <= 0 {
		return nil
	}
	for y := range l.divider.Height {
		c.SetCell(l.divider.X, l.divider.Y+y, &uv.Cell{Content: "│", Width: 1, Style: look.Current().Frame})
	}
	text, cursor := a.View(l.area.Width, l.area.Height, m.areaHasKeys())
	drawStyled(c, l.area, text)
	if cursor == nil || !m.areaHasKeys() || cursor.X < 0 || cursor.Y < 0 ||
		cursor.X >= l.area.Width || cursor.Y >= l.area.Height {
		return nil
	}
	at := *cursor
	at.X, at.Y = at.X+l.area.X, at.Y+l.area.Y
	return &at
}

// drawStyled draws text with styles into r.
func drawStyled(c *canvas, r Rect, text string) {
	screen := uv.NewScreenBuffer(r.Width, r.Height)
	screen.Method = c.width
	uv.NewStyledString(text).Draw(screen, screen.Bounds())
	for y, line := range screen.Lines {
		for x := range line {
			cell := line[x]
			if !utf8.ValidString(cell.Content) || strings.ContainsFunc(cell.Content, harmful) {
				cell.Content = " "
			}
			if cell.Width > 0 {
				c.SetCell(r.X+x, r.Y+y, &cell)
			}
		}
	}
}
