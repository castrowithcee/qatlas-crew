package ui

import (
	"cmp"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

const (
	// promptCols is the least width of the window, which its upper line needs, and that of the terminal beside it.
	promptCols = 40
	// promptMostCols keeps the lines of the text below the terminal easy to read.
	promptMostCols = 92
	promptRows     = 9 // the least height of the window
	promptOutput   = 5 // rows that stay for the terminal above it
)

// promptPlace is where a window is: in the room of its terminal, of which it leaves a part or nothing, or in the second
// sidebar.
type promptPlace struct {
	w      *promptWindow
	box    Rect
	room   Rect     // of its terminal or view, which it never leaves
	as     string   // a value of prompt_layout, "" if the user cannot choose
	fits   []string // the layouts there is room for
	inset  int      // the columns it takes from the program
	rows   int      // the rows it takes from it, whatever its layout
	covers bool     // nothing of the terminal shows
}

// promptChoice is a layout that the settings file could not take. It counts while the file still says over.
type promptChoice struct{ over, as string }

func promptLayouts() []settingChoice {
	return []settingChoice{{"line", config.PromptLine}, {"below", config.PromptBelow}, {"beside", config.PromptBeside},
		{"sidebar", config.PromptSidebar}, {"free", config.PromptFree}, {"large", config.PromptLarge}}
}

func (m *Model) savedPromptLayout() string {
	if p := m.side.Prompts; p != nil && p.Layout != nil {
		return p.Layout()
	}
	return config.PromptLine
}

// promptLayout is the layout the user wants.
func (m *Model) promptLayout() string {
	saved := m.savedPromptLayout()
	if c := m.promptAs; c.as != "" && c.over == saved {
		return c.as
	}
	return saved
}

// choosePromptLayout moves a window and has the settings file remember it for the next ones.
func (m *Model) choosePromptLayout(w *promptWindow, as string) {
	if m.narrow() && m.promptLayout() == config.PromptSidebar { // which the narrow view only stands in for
		if w.as == config.PromptSidebar {
			w.whole = as == config.PromptLarge
		} else {
			w.as = as
		}
		m.relayout()
		return
	}
	if as != config.PromptSidebar {
		m.leaveSidebar(w)
	}
	w.as = as
	if as != config.PromptLine {
		m.standing.larger = as
	} else if w.stays { // it goes back there by itself, which is no choice for the next ones
		m.relayout()
		return
	}
	m.promptAs = promptChoice{m.savedPromptLayout(), as}
	if m.side.ConfigFile != "" {
		if err := config.ReadFile(m.side.ConfigFile).Set("prompt_layout", as); err != nil {
			m.hintRefused("The layout is not remembered: " + err.Error())
		} else if a := m.side.Alerts; a != nil && a.Reload != nil {
			a.Reload()
			m.restyle()
			m.promptAs = promptChoice{}
		}
	}
	if as == config.PromptSidebar {
		m.enterPrompt(w)
	}
	m.relayout()
}

// promptPlaces are the windows on the screen.
func (m *Model) promptPlaces() []promptPlace {
	if len(m.prompts) == 0 {
		return nil
	}
	_, places := m.fitPrompts(m.layout())
	return places
}

// placeOf is where a window is, false if it does not show.
func (m *Model) placeOf(w *promptWindow) (promptPlace, bool) {
	for _, p := range m.promptPlaces() {
		if p.w == w {
			return p, true
		}
	}
	return promptPlace{}, false
}

// fitPrompts makes room for the windows in the groups and returns the terminals that still show. The window with the
// focus has the room of all groups alone where its own terminal is too small.
func (m *Model) fitPrompts(l layout) (tiles []tile, places []promptPlace) {
	if l.covered {
		return nil, nil
	}
	view := m.promptRoom()
	for _, g := range l.groups {
		if g.tab == nil || g.tab.Terminal() == "" {
			continue
		}
		t := m.tileOf(g)
		w := m.promptIn(t, g.at)
		if w == nil {
			tiles = append(tiles, t)
			continue
		}
		if view && w.as == config.PromptSidebar {
			tiles, places = append(tiles, t), append(places, m.placeInView(w, l, g, t)...)
			continue
		}
		alone := t
		p := m.placePrompt(w, &t, g.at)
		p.rows = m.lastingRows(w, alone, g.at)
		if (p.covers || p.as == config.PromptFree) && t.focused && m.mode.kind == copyModeOn { // which has to be seen
			tiles = append(tiles, alone)
			continue
		}
		if p.as == "" && t.focused {
			p.box = l.panes
			return nil, []promptPlace{p}
		}
		if places = append(places, p); !p.covers {
			tiles = append(tiles, t)
		}
	}
	return tiles, places
}

// placePrompt makes room for a window in its terminal. Below, that only shows less of its screen: a new size would have
// the agent draw everything again. A tab with the size of another client may reach out of area, but no window does.
func (m *Model) placePrompt(w *promptWindow, t *tile, area Rect) promptPlace {
	r := roomIn(*t, area)
	if m.tooSmall(r) {
		return m.placeSmall(w, t, r)
	}
	p := promptPlace{w: w, room: r, as: m.standIn(w), fits: m.layoutsAt(r)}
	if !slices.Contains(p.fits, p.as) {
		p.as = config.PromptLarge
		if slices.Contains(p.fits, config.PromptBelow) {
			p.as = config.PromptBelow
		}
	}
	t.prompt = w
	switch p.as {
	case config.PromptLine:
		m.placeLine(&p, t)
	case config.PromptBelow:
		width := min(r.Width, promptMostCols)
		height := min(max(cmp.Or(w.size.below, r.Height/3), promptRows, m.promptNeeds(w, width)), r.Height-promptOutput)
		p.box = Rect{r.X + (r.Width-width)/2, r.Y + r.Height - height, width, height}
		cutBelow(t, p.box.Y)
	case config.PromptBeside:
		width := min(max(cmp.Or(w.size.beside, r.Width/2), promptCols), r.Width-promptCols)
		p.box = Rect{r.X + r.Width - width, r.Y, width, r.Height}
		p.inset = t.outer.X + t.outer.Width - p.box.X
		t.outer.Width, t.inner.Width = t.outer.Width-p.inset, max(t.inner.Width-p.inset, 0)
	case config.PromptFree:
		p.box = freeBox(r, w.size.free, m.promptNeeds(w, cmp.Or(w.size.free.Width, r.Width*62/100)))
	default:
		p.box, p.covers = r, true
	}
	return p
}

// roomIn is what of area belongs to a terminal.
func roomIn(t tile, area Rect) Rect {
	r := t.outer
	r.Width, r.Height = max(min(r.Width, area.X+area.Width-r.X), 0), max(min(r.Height, area.Y+area.Height-r.Y), 0)
	return r
}

// standsIn reports that a terminal has room for a line that stays, which leaves its program enough rows to work with.
func standsIn(t tile, area Rect) bool {
	r := roomIn(t, area)
	return r.Width >= promptLineCols && r.Height >= promptLineLeast+promptOutput
}

// promptIn is the window of a terminal, nil also for a line that stays where that has no room.
func (m *Model) promptIn(t tile, area Rect) *promptWindow {
	w := m.promptOf(t.id)
	if w != nil && w.lasting() && !standsIn(t, area) {
		return nil
	}
	return w
}

// lastingRows are those the program has less for the line that stays, whatever its layout is now.
func (m *Model) lastingRows(w *promptWindow, t tile, area Rect) int {
	if w.stays && standsIn(t, area) && m.client.Can(proto.CapPaneInsetRows) {
		return promptLineLeast
	}
	return 0
}

// placeSmall places a window where only the line, if that, has room beside the whole screen.
func (m *Model) placeSmall(w *promptWindow, t *tile, r Rect) promptPlace {
	p := promptPlace{w: w, box: r, room: r, covers: true, fits: m.layoutsAt(r)}
	if as := m.standIn(w); as == config.PromptLine && len(p.fits) > 0 {
		p.as, p.covers = as, false
		m.placeLine(&p, t)
	}
	return p
}

func fitsLine(r Rect) bool { return r.Width >= promptLineCols && r.Height >= promptLineRoom }

// tooSmall reports a terminal at r that has room for nothing but the line, if that.
func (m *Model) tooSmall(r Rect) bool {
	return m.narrow() || r.Width < promptCols || r.Height < promptRows
}

// layoutsAt are the layouts there is room for with the terminal at r, none if the window can only cover it.
func (m *Model) layoutsAt(r Rect) (fits []string) {
	if fitsLine(r) {
		fits = append(fits, config.PromptLine)
	}
	if m.promptRoom() && (len(fits) > 0 || !m.tooSmall(r)) {
		fits = append(fits, config.PromptSidebar)
	}
	if m.tooSmall(r) {
		if len(fits) > 0 {
			fits = append(fits, config.PromptLarge)
		}
		return fits
	}
	if r.Height >= promptRows+promptOutput {
		fits = append(fits, config.PromptBelow)
	}
	if r.Width >= 2*promptCols && m.client.Can(proto.CapPaneInset) {
		fits = append(fits, config.PromptBeside)
	}
	if r.Width > promptCols || r.Height > promptRows {
		fits = append(fits, config.PromptFree)
	}
	fits = append(fits, config.PromptLarge)
	return fits
}

// cutBelow takes the rows from y on from what shows of a pane. Its program keeps its size.
func cutBelow(t *tile, y int) {
	cut := t.outer.Y + t.outer.Height - y
	t.outer.Height, t.inner.Height = t.outer.Height-cut, max(t.inner.Height-cut, 0)
	lift(t)
}

// freeBox is a free window in r of at least rows rows: where the user put it, else in the middle, always all of it
// within r.
func freeBox(r, at Rect, rows int) Rect {
	width := min(max(cmp.Or(at.Width, r.Width*62/100), promptCols), r.Width)
	height := min(max(cmp.Or(at.Height, r.Height*62/100), promptRows, rows), r.Height)
	x, y := (r.Width-width)/2, (r.Height-height)/2
	if at.Width > 0 {
		x, y = min(at.X, r.Width-width), min(at.Y, r.Height-height)
	}
	return Rect{r.X + x, r.Y + y, width, height}
}

// paneView is what the window of a prompt keeps of the pane above it.
type paneView struct {
	most  int // the rows above the view while the last output shows
	back  int // how far the user went back into those
	known bool
}

// lift moves the picture of a pane up, so that its last rows show above the window of a prompt. With the scrollback in
// view the distance stays what it was, else a step back would not show.
func lift(t *tile) {
	s := t.screen
	if s == nil {
		return
	}
	over := int(s.Rows) - t.inner.Height
	if over <= 0 {
		return
	}
	v := &t.prompt.view
	if s.Scroll.Offset == 0 {
		v.most = lastRow(s) + 1 - t.inner.Height
	} else if !v.known {
		v.most = over
	}
	v.known = true
	t.most = min(max(v.most, 0), over)
	t.skip = max(t.most-v.back, 0)
}

// lastRow is the last row of a screen with text, -1 if there is none.
func lastRow(s *proto.Screen) int {
	for i := len(s.Cells) - 1; i >= 0; i-- {
		if text := s.Cells[i].Text; text != "" && text != " " {
			return i / int(s.Cols)
		}
	}
	return -1
}

// span is how many rows of the output of a pane do not show, and how many of them lie below the view. Those above the
// view of a pane the window of a prompt has shortened are among them.
func (t tile) span() (hidden, below int) {
	hidden = max(int(t.screen.Scroll.Total)-int(t.screen.Rows), 0)
	return hidden + t.most, min(int(t.screen.Scroll.Offset), hidden) + t.most - t.skip
}

// goBack takes the view of a pane to where below rows lie under it. What the scrollback has no rows for, it takes from
// those above the shortened view. It returns the pane as it shows then and the offset that is left for the server.
func (m *Model) goBack(t tile, below int) (tile, int) {
	if t.most == 0 {
		return t, below
	}
	hidden, _ := t.span()
	offset := min(below, hidden-t.most)
	v := &t.prompt.view
	v.back = below - offset
	t.skip = t.most - v.back
	m.relayout()
	return t, offset
}

// scrollBy moves the view of a pane by rows, downwards if by is positive.
func (m *Model) scrollBy(t tile, by int) tile {
	if t.most > 0 {
		hidden, below := t.span()
		before := below - (t.most - t.skip)
		var offset int
		t, offset = m.goBack(t, min(max(below-by, 0), hidden))
		if by = before - offset; by == 0 {
			return t
		}
	}
	m.client.Flush("select")
	m.client.Send(api.MethodPaneScroll, api.PaneScroll{Pane: t.id, Lines: -by})
	return t
}

// wheelOutput scrolls the output of a pane beside or above the window of a prompt. Unlike the wheel elsewhere it never
// becomes arrow keys of a full screen program, which would change its input field.
func (m *Model) wheelOutput(t tile, g Gesture) bool {
	if t.prompt == nil || g.Sideways || t.screen == nil || t.screen.Mouse != proto.MouseOff {
		return false
	}
	t = m.scrollBy(t, g.Steps*cmp.Or(m.mouseSettings().ScrollLines, 1))
	if m.mark.dragging && m.mark.pane == t.id {
		m.extendSelection(t)
	}
	return true
}

// placePrompts adds the surfaces of the windows, over what they take from the panes.
func (m *Model) placePrompts(add func(Surface, target)) {
	for _, p := range m.promptPlaces() {
		add(Surface{ID: "prompt:" + string(p.w.pane), Rect: p.box}, target{kind: onPrompt, prompt: p.w})
	}
}
