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

// AreaSynced tells each area on the screen that the client took in what the
// server sent, so answers of its requests may have arrived.
type AreaSynced struct{}

const (
	// minBeside is the least width of an area and of the panes next to it.
	minBeside   = 20
	dividerWide = 1
)

type areaState struct {
	list    []Area
	open    int // the area picked, 1 based, 0 for none
	second  int // the other one of two stacked, 1 based, 0 for none
	key     int // the one of both that had the keyboard last
	focused bool
	beside  bool
	width   int              // the width the user dragged to, 0 for the default
	split   int              // the rows of the upper area the user dragged to, 0 for the default
	told    map[int]state.ID // the space each area on the screen was told about
	placed  []int            // those on the screen at the last relayout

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

// areaHasKeys reports that what is typed goes to an area.
func (m *Model) areaHasKeys() bool {
	return m.shownArea() != nil && (m.areas.focused || m.covered())
}

// checkArea closes an area its space has no use for and tells those on the
// screen about a new space.
func (m *Model) checkArea() {
	sp := m.areaSpace()
	if m.areas.open == 0 || sp == nil || m.full {
		return
	}
	if m.areas.second != 0 && !m.usable(m.areas.second) {
		m.areas.second = 0
	}
	if !m.usable(m.areas.open) {
		m.areas.open, m.areas.second = m.areas.second, 0
		if m.areas.open == 0 {
			m.areas.focused = false
			return
		}
	}
	// Twice, as what one area shows in a new space may make room for the other.
	for range 2 {
		for _, i := range m.visibleAreas() {
			if m.areas.told[i] == sp.ID {
				continue
			}
			if m.areas.told == nil {
				m.areas.told = map[int]state.ID{}
			}
			m.areas.told[i] = sp.ID
			m.deliver(i, AreaShown{sp.ID})
		}
	}
	m.areas.key = m.keyed()
}

// openArea shows area i and gives it the keyboard. Of two stacked areas it takes
// the place of the one picked before, unless i is one of them.
func (m *Model) openArea(i int) {
	m.full = false
	if i == m.areas.second {
		m.areas.second = m.areas.open
	}
	m.areas.open, m.areas.key, m.areas.focused = i, i, true
	delete(m.areas.told, i) // so that AreaShown comes again
	// The other one would keep the whole column, so what was asked for could not show.
	if m.areas.second != 0 && m.needsColumn(m.areas.second) && !m.needsColumn(i) {
		m.areas.second = 0
	}
	m.relayout()
}

func (m *Model) closeArea() {
	m.areas.open, m.areas.second, m.areas.focused = 0, 0, false
	m.relayout()
}

// toTerminal gives the keyboard back to the panes, closing areas that hide
// them.
func (m *Model) toTerminal() {
	if m.covered() {
		m.closeArea()
		return
	}
	m.areas.focused, m.dirty = false, true
}

// cycleArea focuses the area on the screen, then the one below it, else opens
// the next one and after the last closes them.
func (m *Model) cycleArea() {
	if m.shownArea() != nil && !m.areaHasKeys() {
		m.areas.focused, m.dirty = true, true
		return
	}
	if on := m.visibleAreas(); len(on) == 2 && m.keyed() == on[0] {
		m.areas.key, m.dirty = on[1], true
		return
	}
	after := m.areas.open
	if m.paired() {
		after = max(after, m.areas.second)
	}
	for _, i := range m.available() {
		if m.shownArea() == nil || i > after {
			m.openArea(i)
			return
		}
	}
	m.closeArea()
}

func (m *Model) toggleBeside() {
	if m.shownArea() != nil {
		m.oneArea()
		m.areas.beside = !m.areas.beside
		m.relayout()
	}
}

// noteHidden tells the areas that left the screen.
func (m *Model) noteHidden() {
	on := m.visibleAreas()
	for i := range m.areas.list {
		if _, told := m.areas.told[i+1]; told && !slices.Contains(on, i+1) {
			delete(m.areas.told, i+1) // so that AreaShown comes again
			m.deliver(i+1, AreaHidden{})
		}
	}
}

// toArea hands a message to the area that has the keyboard.
func (m *Model) toArea(msg tea.Msg) {
	if i := m.keyed(); i != 0 {
		m.deliver(i, msg)
	}
}

func (m *Model) deliver(i int, msg tea.Msg) {
	cmd, done := m.areas.list[i-1].Update(msg)
	if cmd != nil {
		m.later = append(m.later, ofSet(m.areas.set, cmd))
	}
	m.dirty = true
	if done && m.areaHasKeys() && i == m.keyed() {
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

// drawArea draws the areas on the screen and returns the cursor of the one with
// the keyboard.
func (m *Model) drawArea(c *canvas, l layout) (at *tea.Cursor) {
	if len(l.parts) == 0 {
		return nil
	}
	for y := range l.divider.Height {
		c.SetCell(l.divider.X, l.divider.Y+y, &uv.Cell{Content: "│", Width: 1, Style: look.Current().Frame})
	}
	for x := range l.split.Width {
		c.SetCell(l.split.X+x, l.split.Y, &uv.Cell{Content: "─", Width: 1, Style: look.Current().Frame})
	}
	keyed := m.keyed()
	for _, p := range l.parts {
		if p.at.Width <= 0 || p.at.Height <= 0 {
			continue
		}
		focused := m.areaHasKeys() && p.area == keyed
		text, cursor := m.areas.list[p.area-1].View(p.at.Width, p.at.Height, focused)
		drawStyled(c, p.at, text)
		if icons, ok := m.areas.list[p.area-1].(IconArea); ok {
			m.styleIcons(c, p.at, icons.Icons())
		}
		if cursor == nil || !focused || cursor.X < 0 || cursor.Y < 0 || cursor.X >= p.at.Width || cursor.Y >= p.at.Height {
			continue
		}
		moved := *cursor
		moved.X, moved.Y = moved.X+p.at.X, moved.Y+p.at.Y
		at = &moved
	}
	return at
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
