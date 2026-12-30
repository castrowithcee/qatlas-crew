package ui

import (
	"slices"

	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// In the layout "Sidebar" the window of a prompt is a view of the second sidebar. The view shows the window of the agent
// in the active tab, whose terminal keeps its room. Where the sidebar has none, a line in the terminal stands for it.

// kindPrompt is that view. It is no kind of a tab, and the server does not know it.
const kindPrompt state.Kind = "prompt"

// promptShare is what a new view gets of its column where the views above have 1.
const promptShare = 0.7

// promptViewText are the rows of text that a low view keeps before all else above them.
const promptViewText = 2

// herePrompt is the window of the active tab, which the view shows, nil for none.
func (m *Model) herePrompt() *promptWindow {
	if id := m.client.Focused(); id != "" {
		return m.promptOf(id)
	}
	return nil
}

// hidden reports that a window does not show, so that no question about it does either.
func (w *promptWindow) hidden(m *Model) bool {
	_, shown := m.placeOf(w)
	return !shown
}

// promptRoom reports that the second sidebar has room for the view, whether it is open, collapsed or not there yet.
func (m *Model) promptRoom() bool {
	if m.full || m.narrow() || m.areas.make == nil {
		return false
	}
	d := m.side.Dock
	if len(d.Columns) == 0 {
		d.Columns = [][]DockGroup{{{Views: []state.Kind{kindPrompt}}}}
	}
	return d.size(m.mainRoom()) > 0
}

// viewAt is where a view shows, empty if it does not.
func (l layout) viewAt(kind state.Kind) Rect {
	if i := slices.IndexFunc(l.dock, func(b dockBox) bool { return b.Front == kind }); i >= 0 {
		return l.dock[i].at
	}
	return Rect{}
}

// placeInView is where the view shows the window of the terminal t in g, none if it does not.
func (m *Model) placeInView(w *promptWindow, l layout, g group, t tile) []promptPlace {
	at := l.viewAt(kindPrompt)
	if !g.active || at.Height <= 0 {
		return nil
	}
	return []promptPlace{{w: w, box: at, room: at, as: w.as, fits: m.layoutsAt(roomIn(t, g.at)), rows: m.lastingRows(w, t, g.at)}}
}

// standIn is the layout of a window that shows in its terminal, also for want of room in the second sidebar.
func (m *Model) standIn(w *promptWindow) string {
	switch {
	case w.as != config.PromptSidebar:
		return w.as
	case w.whole && m.narrow():
		return config.PromptLarge
	}
	return config.PromptLine
}

// readsForView reports that a prompt is read that the view shows. Its pane keeps its size until then, as the text
// depends on where it wraps.
func (m *Model) readsForView() bool {
	return slices.ContainsFunc(m.prompts, func(w *promptWindow) bool {
		return w.as == config.PromptSidebar && w.editor == nil && w.asked != nil
	})
}

// enterPrompt gives the keyboard to a window. In the second sidebar it waits for the focus of the pane: the view is that
// of the active tab.
func (m *Model) enterPrompt(w *promptWindow) {
	m.takeKeys(w)
	if w.as == config.PromptSidebar {
		m.client.Ordered(func() {
			if slices.Contains(m.prompts, w) && m.herePrompt() == w {
				m.takeKeys(w)
				m.openArea(kindPrompt)
			}
		})
	}
	m.relayout()
}

// editHere opens the prompt of the agent in the active tab, for a click into the view that has no window yet.
func (m *Model) editHere() {
	if id := m.client.Focused(); id != "" && m.offersPrompt() {
		m.openPrompt(id, nil)
	}
}

// dockPrompt opens the view in front: a new one below the last views, or beside them where the sidebar is flat, as long
// as all have room then, else as a tab.
func (m *Model) dockPrompt() {
	d := &m.side.Dock
	var last state.Kind
	if n := len(d.Columns); n > 0 && !d.holds(kindPrompt) {
		column := d.Columns[n-1]
		last = column[len(column)-1].Front
	}
	d.open(kindPrompt, m.dock.keys)
	apart := func(d *Dock) bool {
		if d.flat() {
			return d.place(kindPrompt, last, dropRight)
		}
		done := d.place(kindPrompt, last, dropDown)
		d.group(kindPrompt).Share = promptShare
		return done
	}
	if last != "" && m.shows(apart) {
		own := d.clone()
		apart(&own)
		main := m.mainRoom()
		i, j := own.at(kindPrompt)
		if own.groupHeights(i, above(own.inside(main, own.size(main))).Height)[j] > promptRows {
			*d = own
		}
	}
	m.side.save()
}

// followPromptView has the view show the window of the active tab and take it over from its terminal. Going to another
// agent never takes the keyboard from its terminal, as with every view.
func (m *Model) followPromptView() {
	here := m.herePrompt()
	if !m.promptRoom() {
		m.standForView(here)
		return
	}
	if here != nil {
		m.bringPromptView(here)
	}
	m.standing.forView = nil
	shows, keys := m.viewShows(kindPrompt), m.viewWithKeys() == kindPrompt
	for _, w := range m.prompts {
		switch {
		case w == here && shows:
			w.as, w.whole, w.idle = config.PromptSidebar, false, !keys
		case w.as != config.PromptSidebar:
		case w.stays: // its line is back
			w.as = config.PromptLine
		default:
			w.idle = true
		}
	}
}

// bringPromptView opens the view for a window that belongs there, once there is room. It gets the keyboard if the line
// that stood for it has that, else a collapsed sidebar stays so.
func (m *Model) bringPromptView(here *promptWindow) {
	d, goesOn := &m.side.Dock, here == m.standing.forView && !here.idle && m.dock.keys == ""
	if !goesOn && (here.as != config.PromptSidebar || d.holds(kindPrompt)) {
		return
	}
	folded := d.Folded
	m.dockPrompt()
	if _, tab := m.client.Tab(); goesOn && tab != nil {
		m.dock = dockState{keys: kindPrompt, over: tab.ID}
	} else if folded {
		d.Folded = true
		m.side.save()
	}
}

// standForView notes the window that stands in its terminal while the second sidebar has no room. It goes back there with
// the keyboard, if it has that then.
func (m *Model) standForView(here *promptWindow) {
	lines := here != nil && here.stays && here.as == config.PromptLine && here == m.standing.forView
	if here != nil && here.as != config.PromptSidebar && !lines {
		here = nil
	}
	m.standing.forView = here
	for _, w := range m.prompts {
		if w.stays && w.as == config.PromptSidebar {
			w.as = config.PromptLine
		}
	}
}

// closePromptView closes the view and with it the window it shows, as "Cancel" does.
func (m *Model) closePromptView() {
	if w := m.herePrompt(); w != nil && w.as == config.PromptSidebar {
		m.cancelPrompt(w)
		return
	}
	m.undockPrompt(nil)
	m.relayout()
}

// dropPrompt closes a window for good, and the view if that shows it.
func (m *Model) dropPrompt(w *promptWindow) {
	if w == m.herePrompt() && m.promptRoom() {
		m.leaveSidebar(w)
	}
	m.closePrompt(w)
}

// leaveSidebar closes the view of a window that is to show elsewhere.
func (m *Model) leaveSidebar(w *promptWindow) {
	if w.as == config.PromptSidebar {
		m.undockPrompt(w)
	}
}

// undockPrompt takes the view out of the second sidebar. What was begun for other agents than that of w stays under their
// terminals, which keep the keyboard.
func (m *Model) undockPrompt(w *promptWindow) {
	for _, other := range m.prompts {
		if other.as == config.PromptSidebar {
			other.as, other.idle = config.PromptLine, other.idle || other != w
		}
	}
	if m.dock.keys == kindPrompt {
		m.dock = dockState{}
	}
	m.side.Dock.close(kindPrompt)
	m.side.save()
}

// promptViewEntries are those of the menu of the view: the other layouts there is room for.
func (m *Model) promptViewEntries() []entry {
	w := m.herePrompt()
	if w == nil {
		return nil
	}
	place, _ := m.placeOf(w)
	place.fits = slices.DeleteFunc(place.fits, func(as string) bool { return as == config.PromptSidebar })
	return append(m.layoutEntries(place), sep)
}

// viewHead puts the agent above the buttons and the notes of the view, all in at most most rows: in a low view the text
// goes before them. The menu of the view has the layouts too.
func (m *Model) viewHead(w *promptWindow, most int, bars []string, targets []tui.Target, notes []string) (above []string, at []tui.Target) {
	title := look.Styles().Render(tui.StyleTitle, clean(m.client.Pane(w.pane).Agent, false))
	switch {
	case 1+len(bars)+len(notes) <= most:
		return slices.Concat([]string{title}, bars, notes), tui.OffsetTargets(targets, 0, 1)
	case len(bars)+len(notes) <= most:
		return slices.Concat(bars, notes), targets
	}
	return notes[:min(len(notes), max(most, 0))], nil
}

// drawPromptHint says in the view what it is for while it shows no window.
func (m *Model) drawPromptHint(c *canvas, r Rect) {
	agent := clean(m.client.Pane(m.client.Focused()).Agent, false)
	if agent == "" {
		drawMessage(c, r, "No agent in this tab. Go to one to write its prompt here.")
		return
	}
	how := "Click here to edit its prompt."
	if key := m.promptKey(); key != "" {
		how = "Click here or press " + key + " to edit its prompt."
	}
	c.text(r.X, r.Y, r.Width, agent, uv.Style{Attrs: uv.AttrBold})
	drawMessage(c, Rect{r.X, r.Y + 1, r.Width, r.Height - 1}, how)
}
