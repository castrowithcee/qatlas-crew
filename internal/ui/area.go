package ui

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// Area is what a tab without a terminal or a view of the second sidebar shows. Each has one of its own. The frame knows
// nothing about its content.
type Area interface {
	// Update takes what happens: AreaShown, a tea.KeyPressMsg or tea.PasteMsg
	// while it has the keyboard, a Gesture with LX and LY relative to
	// the area, and every message the frame does not know, such as the results
	// of its own commands. done gives the keyboard back, see leaveTab.
	Update(msg tea.Msg) (cmd tea.Cmd, done bool)
	// View draws it in at most width by height cells, styles allowed, and says
	// where its cursor is, relative to the area, nil for none.
	View(width, height int, focused bool) (string, *tea.Cursor)
}

// AreaMaker makes what a tab of a machine shows, nil for a kind it does not know. A view of the second sidebar has a tab
// with nothing but its kind, and its folder if that is not the one of the space or worktree.
type AreaMaker func(c *client.Client, t *state.Tab) Area

// AreaShown tells an area that it is on the screen. It comes again when it has been hidden, after a new
// connection, and when the area goes on in another tab.
type AreaShown struct {
	Place state.ID // the space or worktree group it is about
	Tab   state.ID // names the folder it shows in requests, for a view that may be Place
}

// AreaHidden tells an area that it left the screen. AreaShown brings it back.
type AreaHidden struct{}

// AreaSynced tells each area on the screen that the client took in what the
// server sent, so answers of its requests may have arrived.
type AreaSynced struct{}

// areaTab is the area of a tab, or without one a view of the second sidebar.
type areaTab struct {
	Area
	state.Content
	tab, space, group state.ID
	asks              state.ID  // names the folder of a view
	dir               string    // where the folder of a view was last
	from              state.ID  // for a file the tab with the folder it was opened for, if that is an otherTab
	told              bool      // that it is on the screen
	forgone           bool      // the user agreed to lose its work
	asked             bool      // about its work after its tab was gone
	apart             bool      // what was said last with DiffsApart
	diff              any       // what a view gave to Host.ShowDiff last
	files             *filesTab // of a tab of the Files window, nil for all others
}

func (a *areaTab) place() state.ID {
	if a.group != "" {
		return a.group
	}
	return a.space
}

// areaState holds the areas of the machine that shows.
type areaState struct {
	make    AreaMaker
	tabs    []*areaTab
	left    []*areaTab // their tabs have closed, but there is unsaved work
	waiting []areaMsg  // came while the machine was away
	parked  map[home]parkedViews
}

// areaMsg is what a command of an area brought. It belongs to that one alone.
type areaMsg struct {
	of  *areaTab
	msg tea.Msg
}

func (a areaMsg) fire(m *Model) {
	switch {
	case a.of.files != nil:
		m.filesMsg(a)
	case !m.areas.has(a.of):
	case m.away():
		m.areas.waiting = append(m.areas.waiting, a)
	default:
		m.deliver(a.of, a.msg)
		m.relayout() // what it has to show may have changed
	}
}

func (s *areaState) has(a *areaTab) bool {
	return slices.Contains(s.tabs, a) || slices.Contains(s.left, a)
}

// brings has what cmd brings come back as areaMsg.
func (a *areaTab) brings(cmd tea.Cmd) tea.Cmd {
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
				out[i] = a.brings(one)
			}
			return out
		default:
			return areaMsg{a, msg}
		}
	}
}

func (m *Model) space() *state.Space {
	sp, _ := m.client.Tab()
	return sp
}

// areaSpace is the space of the active tab. In a worktree group the group stands for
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

// areaHasKeys reports that what is typed goes to an area, which is so in a tab without a terminal and in a view of the
// second sidebar. The editor of a prompt there is none: it belongs to the terminal, as in its other layouts.
func (m *Model) areaHasKeys() bool {
	if m.inFiles() {
		return true
	}
	if k := m.viewWithKeys(); k != "" {
		return k != kindPrompt
	}
	_, tab := m.client.Tab()
	return tab != nil && tab.Terminal() == ""
}

// keyPane is the pane that has the keyboard as far as the tabs and views go, "" if an area has it.
func (m *Model) keyPane() state.ID {
	if m.areaHasKeys() {
		return ""
	}
	return m.client.Focused()
}

// activeArea is the area that has the keyboard, nil for a terminal.
func (m *Model) activeArea() *areaTab {
	if m.inFiles() {
		return m.files.front()
	}
	if k := m.viewWithKeys(); k != "" {
		return m.areaView(k)
	}
	sp, tab := m.client.Tab()
	if tab == nil {
		return nil
	}
	return m.areaOf(sp, tab)
}

// areaOf is the area of a tab, which it makes for a new one. It is nil for a terminal and for what this version does
// not know.
func (m *Model) areaOf(sp *state.Space, t *state.Tab) *areaTab {
	if t.Terminal() != "" || m.areas.make == nil {
		return nil
	}
	if a := m.areaByID(t.ID); a != nil && a.shows(t) {
		return a
	}
	// Work that is left goes on in a tab for the same.
	if i := slices.IndexFunc(m.areas.left, func(a *areaTab) bool { return a.shows(t) }); i >= 0 {
		return m.adopt(m.areas.left[i], sp, t)
	}
	made := m.areas.make(m.client.Client, t)
	if made == nil {
		return nil
	}
	a := &areaTab{Area: made}
	a.follow(sp, t)
	m.addArea(a)
	m.fillDiff(a)
	return a
}

func (m *Model) addArea(a *areaTab) {
	if h, ok := a.Area.(Hosted); ok {
		h.Attach(areaHost{m, a})
	}
	m.areas.tabs = append(m.areas.tabs, a)
}

func (a *areaTab) shows(t *state.Tab) bool { return a.Content == t.Content() }

func (a *areaTab) follow(sp *state.Space, t *state.Tab) {
	a.Content, a.tab, a.space, a.group = t.Content(), t.ID, sp.ID, t.Group
}

func (m *Model) areaByID(tab state.ID) *areaTab {
	for _, a := range m.areas.tabs {
		if a.tab == tab && !a.docked() {
			return a
		}
	}
	return nil
}

// followTabs ends the areas whose tabs have gone. A session that came anew is empty at first, which says nothing about
// its tabs.
func (m *Model) followTabs() {
	if len(m.client.Spaces()) == 0 {
		return
	}
	m.followViews()
	for _, a := range slices.Clone(m.areas.tabs) {
		if a.docked() {
			continue
		}
		if sp, t := tabIn(m.client.Client, a.tab); t == nil || !a.shows(t) {
			m.leaveArea(a)
		} else if a.space != sp.ID || a.group != t.Group {
			a.follow(sp, t)
			a.told = false // so that AreaShown comes again
		}
	}
}

// followAreas tells the areas whether they are on the screen, after what l shows.
func (m *Model) followAreas(l layout) {
	m.followTabs()
	m.followFiles()
	on := m.areasOn(l)
	for _, a := range slices.Clone(m.areas.tabs) {
		switch shown := slices.Contains(on, a); {
		case shown && !a.told:
			m.tellApart(a)
			a.told = true
			m.deliver(a, AreaShown{a.place(), cmp.Or(a.tab, a.asks)})
		case shown:
			m.tellApart(a)
		case a.told:
			m.hideArea(a)
		}
	}
}

// areasOn are the areas that l shows.
func (m *Model) areasOn(l layout) (on []*areaTab) {
	sp := m.space()
	for _, g := range l.groups {
		if g.tab == nil || g.at.Width <= 0 || g.at.Height <= 0 {
			continue
		}
		if a := m.areaOf(sp, g.tab); a != nil {
			on = append(on, a)
		}
	}
	for _, b := range l.dock {
		if a := m.areaView(b.Front); a != nil && b.at.Width > 0 && b.at.Height > 0 {
			on = append(on, a)
		}
	}
	return on
}

func (m *Model) hideArea(a *areaTab) {
	if a.told {
		a.told = false
		m.deliver(a, AreaHidden{})
	}
}

// tabIn returns a tab and its space, nil if there is none.
func tabIn(c *client.Client, id state.ID) (*state.Space, *state.Tab) {
	for _, sp := range c.Spaces() {
		for _, t := range sp.Tabs {
			if t.ID == id {
				return sp, t
			}
		}
	}
	return nil, nil
}

// toTerminal gives the keyboard to the terminal that goes with the active tab.
func (m *Model) toTerminal() {
	m.leaveView()
	if id := m.terminal(); id != "" && !m.away() {
		m.focusPane(id)
	}
}

// toArea hands a message to the area that has the keyboard.
func (m *Model) toArea(msg tea.Msg) {
	if a := m.activeArea(); a != nil {
		a.forgone = false // it did not close, and there may be more to lose now
		if !a.told {
			m.relayout() // which tells it
		}
		m.deliver(a, msg)
	}
}

func (m *Model) deliver(a *areaTab, msg tea.Msg) {
	before := a.unsaved()
	cmd, done := a.Update(msg)
	if cmd != nil {
		m.later = append(m.later, a.brings(cmd))
	}
	if a.Kind == state.KindFile && (before == WorkNone) != (a.unsaved() == WorkNone) {
		defer m.relayout() // the sign of it takes room in the tab row
	}
	m.dirty = true
	if done && a == m.activeArea() {
		m.leaveTab()
	}
}

// syncedAreas tells the areas on the screen that the clients took in what the servers sent.
func (m *Model) syncedAreas() {
	for _, a := range slices.Concat(m.areas.tabs, m.files.all()) {
		if a.told {
			m.deliver(a, AreaSynced{})
		}
	}
}

// broadcast gives every area a message the frame does not know.
func (m *Model) broadcast(msg tea.Msg) {
	for _, a := range slices.Clone(m.areas.tabs) {
		m.deliver(a, msg)
	}
	if len(m.areas.tabs) > 0 {
		m.relayout() // what an area has to show may have changed
	}
}

// placeAreas makes the areas on the screen react to the mouse.
func (m *Model) placeAreas(l layout, add func(Surface, target)) {
	for _, g := range l.groups {
		if g.tab != nil && g.tab.Terminal() == "" {
			add(Surface{ID: "areabody:" + string(g.tab.ID), Rect: g.at}, target{kind: onAreaBody, id: g.tab.ID})
		}
	}
	m.placeDockSurfaces(l, add)
}

func (m *Model) areaGesture(t target, g Gesture) {
	if t.action == string(kindPrompt) {
		if clicked(g) {
			m.editHere()
		}
		return
	}
	if a := m.areaAt(t); a != nil {
		if t.area != nil && (g.Kind == Click || g.Kind == LongPress) { // also of the right button
			m.focusFilesPane(t.pane)
		}
		m.deliver(a, g)
		m.copyOnRelease(a.Area, g)
	} else if clicked(g) {
		m.tellOutdated(m.machine.now.ID, "This tab")
	}
}

// drawAreas draws the areas on the screen and returns the cursor of the one with
// the keyboard.
func (m *Model) drawAreas(c *canvas, l layout) (at *tea.Cursor) {
	for _, g := range l.groups {
		if g.tab == nil || g.tab.Terminal() != "" || g.at.Width <= 0 || g.at.Height <= 0 {
			continue
		}
		if cursor := m.drawArea(c, m.areaByID(g.tab.ID), g.tab.Kind, g.at, g.keys); cursor != nil {
			at = cursor
		}
	}
	if cursor := m.drawDock(c, l); cursor != nil {
		at = cursor
	}
	if cursor := m.drawFiles(c, l); cursor != nil {
		at = cursor
	}
	return at
}

// drawArea draws an area into r and returns its cursor if it has the keyboard. The one of a kind this version does not
// know is nil.
func (m *Model) drawArea(c *canvas, a *areaTab, kind state.Kind, r Rect, keys bool) *tea.Cursor {
	if a == nil {
		drawMessage(c, r, m.warnSign()+"This tab shows "+clean(string(kind), false)+
			", which needs a newer version of qcrew here.\n\n[ How to update ]")
		m.markIcons(c, r, icons.Warning)
		return nil
	}
	text, cursor := a.View(r.Width, r.Height, keys)
	drawStyled(c, r, text)
	if icons, ok := a.Area.(IconArea); ok {
		m.styleIcons(c, r, icons.Icons())
	}
	if cursor == nil || !keys || cursor.X < 0 || cursor.Y < 0 || cursor.X >= r.Width || cursor.Y >= r.Height {
		return nil
	}
	moved := *cursor
	moved.X, moved.Y = moved.X+r.X, moved.Y+r.Y
	return &moved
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
