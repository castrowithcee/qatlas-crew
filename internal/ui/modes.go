package ui

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/line"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

type modeKind int

const (
	noMode modeKind = iota
	copyModeOn
	resizeModeOn
	navigateOn
)

// closeCells are those of the × at the end of a badge, and actSpaceList what a
// click before them does in navigate mode.
const (
	closeCells   = 3
	actSpaceList = "space_list"
)

// keyMode is a mode in which the keys do not reach the program.
type keyMode struct {
	kind      modeKind
	pane      state.ID
	selecting bool
	search    *line.Line // what is typed after / or ?, nil if nothing is
	query     string     // of the last search
	backward  bool
	missed    bool // the last search found nothing
	// count is what the last search counted, asked and answered number the
	// searches sent and returned, yanking waits for them to copy.
	count           api.CopyResult
	asked, answered int
	yanking         bool
	preview         state.ID // the space navigate mode is on
}

func (m *Model) startResize() {
	m.leaveMode()
	m.mode = keyMode{kind: resizeModeOn, pane: m.client.Focused()}
	m.relayout()
}

func (m *Model) modeKey(k tea.Key, name string) {
	switch m.mode.kind {
	case copyModeOn:
		m.copyKey(k, name)
	case resizeModeOn:
		m.resizeKey(name)
	case navigateOn:
		m.navigateKey(k, name)
	}
}

func (m *Model) modePaste(text string) {
	if m.mode.search != nil {
		m.mode.search.Insert(text)
		m.relayout()
	}
}

// leaveMode ends copy or resize mode, if one is on.
func (m *Model) leaveMode() {
	if m.mode.kind == noMode {
		return
	}
	if m.mode.kind == copyModeOn {
		m.copyStep(m.mode.pane, api.CopyStop)
	}
	m.mode, m.dirty = keyMode{}, true
	m.placeSurfaces()
}

// checkMode leaves a mode whose pane is no longer the focused one, and copy
// mode of a pane that was cleared. Navigate mode goes on, for its keys move the
// focus.
func (m *Model) checkMode() {
	if ids := m.client.Cleared(); m.mode.kind == copyModeOn && slices.Contains(ids, m.mode.pane) {
		m.mode, m.dirty = keyMode{}, true // the server has ended it already
		m.placeSurfaces()
	}
	switch {
	case m.mode.kind == navigateOn:
		m.mode.pane = m.client.Focused()
	case m.mode.kind != noMode && m.client.Focused() != m.mode.pane:
		m.leaveMode()
	}
}

func (m *Model) copyStep(pane state.ID, do string) {
	m.client.Send(api.MethodPaneCopyMode, api.PaneCopy{Pane: pane, Do: do})
}

// modeLabel says which mode is on and how to leave it.
func (m *Model) modeLabel() string {
	switch {
	case m.mode.kind == resizeModeOn:
		return " RESIZE  hjkl, esc leaves × "
	case m.mode.kind == navigateOn:
		folds := ""
		if m.grouped() {
			folds = "space folds, "
		}
		return " NAVIGATE  " + m.previewName() + " ▾  ↑↓ enter, " + folds + "tab group, esc × "
	case m.mode.kind != copyModeOn:
		return ""
	case m.mode.search != nil:
		return " " + m.mode.sign() + m.mode.search.String() + "  × " // with a cell for the cursor
	case m.mode.missed:
		return " COPY  not found 0/0 × "
	}
	return " COPY  " + m.mode.counter() + "y copies, q leaves × "
}

// counter is "3/12 " after a search that found something, else empty.
func (k keyMode) counter() string {
	if k.count.Total == 0 {
		return ""
	}
	more := ""
	if k.count.More {
		more = "+"
	}
	return strconv.Itoa(k.count.Index) + "/" + strconv.Itoa(k.count.Total) + more + "  "
}

// modeBox returns where the badge of the mode shows, at the lower left of the
// active group, and its text.
func (m *Model) modeBox(area Rect) (Rect, string) {
	text := m.modeLabel()
	if text == "" || m.narrow() || area.Width < 1 || area.Height < 1 {
		return Rect{}, ""
	}
	if m.mode.search != nil && area.Height >= look.SearchRoom && area.Width >= searchBadge {
		width := min(area.Width, searchBadge)
		return Rect{area.X, area.Y + area.Height - look.SearchHeight, width, look.SearchHeight}, " × "
	}
	switch over := m.method.StringWidth(text) - area.Width; {
	case over <= 0:
	case m.mode.search != nil: // the field gets shorter
		text = " " + m.mode.sign() + strings.Repeat(" ", max(area.Width-searchFrame, 0)) + " × "
		text = m.method.Truncate(text, area.Width, "")
	default:
		text = m.method.Truncate(strings.TrimSpace(text), area.Width-2, "…") + " ×"
	}
	return Rect{area.X, area.Y + area.Height - 1, m.method.StringWidth(text), 1}, text
}

func (m *Model) drawMode(c *canvas, area Rect) Rect {
	r, text := m.modeBox(area)
	if r.Height > 1 { // the search box is drawSearch's
		c.text(r.X+r.Width-closeCells, r.Y+1, closeCells, text, look.Current().Mode)
	} else if r.Height > 0 {
		c.text(r.X, r.Y, r.Width, clean(text, false), look.Current().Mode)
	}
	return r
}

// placeMode makes the badge of the mode and what is in it react to the mouse.
func (m *Model) placeMode(l layout, add func(Surface, target)) {
	if r, _ := m.modeBox(l.here()); r.Height > 0 {
		add(Surface{ID: "mode", Rect: r}, target{kind: onMode})
		if m.mode.kind == navigateOn && r.Width > closeCells { // before its ×, the list to click
			list := Rect{r.X, r.Y, r.Width - closeCells, 1}
			add(Surface{ID: "modelist", Rect: list}, target{kind: onMode, action: actSpaceList})
		}
	}
	if r := m.searchField(l); r.Width > 0 {
		add(Surface{ID: "modesearch", Rect: r}, target{kind: onModeKey, action: actField})
	}
}

// editScrollback has the server open the output of the focused pane in the
// editor.
func (m *Model) editScrollback() {
	req := api.PaneScrollback{Pane: m.client.Focused(), Focus: true}
	m.client.Call(api.MethodPaneEditScrollback, req, func(res json.RawMessage, err error) {
		var out api.ScrollbackEditing
		if err == nil {
			err = json.Unmarshal(res, &out)
		}
		why := out.Reason
		if err != nil {
			why = reason(err)
		}
		if why != "" && m.pop == nil && m.picker == nil {
			m.show(&dialog{title: "Open output", lines: []string{"Not possible: " + clean(why, false)}})
		}
	})
}
