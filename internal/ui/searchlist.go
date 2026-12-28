package ui

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	searchWidth  = 96
	searchHeight = 32
	rowSign      = 3 // the width of the sign of a row that can be marked, with its blanks
)

// listRow is a line of a searchList. One with an id can be chosen.
type listRow struct {
	id    string
	head  bool // a heading, chosen only if the user asks for it
	tail  bool // a further line of the row above, with its id
	more  bool // goes on the text of the row above, which was wrapped
	split int  // where the second of two columns starts, 0 for one column
	spans []span
	links []rowLink
}

// rowLink is a part of a row that does something else than the row.
type rowLink struct {
	x, width int
	name     string
	offer    bool // of a row that cannot be chosen, for searchList.offer
	tip      string
}

// listButton is an action of a searchList. Its key does it too.
type listButton struct {
	key    string
	label  string // "" for one that only its key does
	tip    string // "" for the usual one of the label
	main   bool   // the one a click on a row does
	manage bool   // it changes the list, so it stands in the head
	free   bool   // it does nothing with the chosen row
	// with says whether it is there for the chosen row, nil for always.
	with func(id string) bool
	run  func(m *Model, s *searchList, id string)
}

// searchList is a window with a search line above a list. It keeps its size
// while the search changes.
type searchList struct {
	title, hint string
	note        string // beside the title
	pickOnly    bool   // a click chooses a row and presses nothing, the pointer chooses none
	width       int    // 0 for searchWidth
	height      int    // 0 for searchHeight
	tabs        *windowTabs
	below       []string // quiet lines below the list
	warnings    []string // messages below those
	under       overlay  // what comes back when it closes, nil for the screen
	// rows are the lines for the words of the search, which are in lower case,
	// and the number of the filter.
	rows    func(m *Model, words []string, only, width int) []listRow
	filters []string // the first one shows everything
	caption string   // what the filters choose, before them
	// filtered hears of the filter that the user chose.
	filtered func(m *Model, only int)
	// more are chips after the filters.
	more func() []listChip
	// link does what a link of a row stands for.
	link    func(m *Model, name string)
	offer   func(m *Model, name string)
	buttons []listButton
	// complete takes tab, where the input can be completed.
	complete func(m *Model)
	// opens says that a click may bring another list, which the second click of a double one must not hit.
	opens bool
	// mark marks a row where several can be chosen, with a click on the sign at its start or with a space, typed. It
	// reports whether it did.
	mark  func(m *Model, id string, typed bool) bool
	input renaming
	first int // the first line that shows
	only  int // the filter in effect
	// chosen is the id of the chosen row. It stays if the row goes, so that
	// enter never does something with a row that took its place.
	chosen string
	shown  listPlace // where the chosen row was last brought into view
	used   bool      // a key was pressed in it

	scope *commandScope // of the list of actions, nil for any other

	Selection
	onBelow bool // the selection is in the lines below the list
	onRight bool // it is in the second of two columns
}

type listPlace struct{ row, height int }

type searchListLayout struct {
	windowLayout
	input, body Rect
	chips       []listChip
	chipsAt     []Rect
	caption     string
	captionAt   Rect
	tabs        []Rect
	below       []string
	belowSeps   []string
	warnings    []messageRow
	belowAt     int // the row of the first line of below
	rows        []listRow
}

// holdsAll reports that text holds all words, which are in lower case.
func holdsAll(text string, words []string) bool {
	text = strings.ToLower(text)
	for _, w := range words {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

func (s *searchList) window() popupWindow {
	w := popupWindow{title: s.title, aside: s.note, width: cmp.Or(s.width, searchWidth),
		height: cmp.Or(s.height, searchHeight), fills: true}
	for i, b := range s.buttons {
		wb := windowButton{label: b.label, surface: "choice:" + strconv.Itoa(i),
			target: target{kind: onItem, action: "button", row: i, tip: b.tip}, main: b.main}
		switch {
		case b.label == "" || b.with != nil && !b.with(s.chosen):
		case b.manage:
			w.manage = append(w.manage, wb)
		default:
			w.buttons = append(w.buttons, wb)
		}
	}
	return w
}

// frame is where the parts of the window are.
func (s *searchList) frame(m *Model) searchListLayout {
	l := searchListLayout{windowLayout: s.window().layout(m)}
	in := l.content
	if s.tabs != nil {
		l.tabs, in = s.tabs.layout(m, in)
	}
	for _, line := range s.below {
		pieces := wrapped(m, line, l.room(m))
		l.below = append(l.below, pieces...)
		l.belowSeps = append(l.belowSeps, WrapSeps(line, pieces)...)
	}
	l.warnings = m.messageRows(look.LevelWarning, l.room(m), s.warnings...)
	if n := len(l.below) + len(l.warnings); n > 0 {
		in.Height = max(in.Height-n-1, 0)
		l.belowAt = in.Y + in.Height + 1
	}
	l.input = Rect{in.X, in.Y, in.Width, min(fieldRows, in.Height)}
	used := min(l.input.Height+s.placeChips(m, &l), in.Height)
	// The scrollbar is beside the content.
	l.body = Rect{in.X, in.Y + used, in.Width + 1, in.Height - used}
	return l
}

// words are those of the search, in lower case.
func (s *searchList) words() []string { return strings.Fields(strings.ToLower(s.input.String())) }

func (s *searchList) layout(m *Model) searchListLayout {
	l := s.frame(m)
	// The column of the bar stays free, so that the text never moves.
	l.rows = s.rows(m, s.words(), s.only, max(l.body.Width-1, 1))
	before := s.chosen
	s.follow(l.rows, l.body.Height)
	if s.chosen != before { // it may have other buttons, all in the head
		rows := l.rows
		l = s.frame(m)
		l.rows = rows
	}
	s.first = max(min(s.first, len(l.rows)-l.body.Height), 0)
	return l
}

// follow chooses a row if none was, and scrolls to the chosen one when it or
// the room for it has changed.
func (s *searchList) follow(rows []listRow, height int) {
	if s.chosen == "" {
		if i := slices.IndexFunc(rows, func(r listRow) bool { return r.id != "" && !r.head }); i >= 0 {
			s.chosen = rows[i].id
		} else if i := slices.IndexFunc(rows, func(r listRow) bool { return r.id != "" }); i >= 0 {
			s.chosen = rows[i].id
		}
	}
	now := listPlace{s.chosenRow(rows), height}
	if now.row >= 0 && now != s.shown {
		// A line above it stays in sight, mostly its heading.
		end := now.row
		if end+1 < len(rows) && rows[end+1].tail {
			end++
		}
		if !slices.ContainsFunc(rows[end+1:], func(r listRow) bool { return r.id != "" }) {
			end = max(end, min(len(rows)-1, now.row+height-2)) // no key goes on to the lines below the last one
		}
		s.first = max(min(s.first, now.row-1), end-height+1, 0)
	}
	s.shown = now
}

func (s *searchList) chosenRow(rows []listRow) int {
	if s.chosen == "" {
		return -1
	}
	return slices.IndexFunc(rows, func(r listRow) bool { return r.id == s.chosen })
}

// reveal brings the chosen row back into view and reports whether the wheel or the bar had taken it out.
func (s *searchList) reveal(m *Model) bool {
	l := s.layout(m)
	at := s.chosenRow(l.rows)
	if at < 0 || l.body.Height <= 0 || !outOfView(at, s.first, l.body.Height) {
		return false
	}
	s.shown = listPlace{}
	m.relayout()
	return true
}

func pickable(rows []listRow) (out []int) {
	for i, r := range rows {
		if r.id != "" && !r.tail {
			out = append(out, i)
		}
	}
	return out
}

func (s *searchList) gone(*Model) bool { return false }

func (s *searchList) close(m *Model) {
	m.pop = s.under
	m.relayout()
}

func (s *searchList) scroll(m *Model, by int) {
	s.first = max(s.first+by, 0) // layout holds it back at the end
	m.relayout()
}

// move chooses another row, or scrolls a list that has none to choose.
func (s *searchList) move(m *Model, by int) {
	if s.reveal(m) {
		return
	}
	l := s.layout(m)
	picks := pickable(l.rows)
	if len(picks) == 0 {
		s.scroll(m, by)
		return
	}
	at := slices.Index(picks, s.chosenRow(l.rows))
	if at < 0 { // the chosen row is gone: start with what is in sight
		at = max(slices.IndexFunc(picks, func(i int) bool { return i >= s.first }), 0)
		by = 0
	}
	s.chosen = l.rows[picks[max(min(at+by, len(picks)-1), 0)]].id
	m.relayout()
}

// scrollTo is for the scrollbar: the chosen row stays in sight.
func (s *searchList) scrollTo(m *Model, top int) {
	l := s.layout(m)
	s.first = top
	if at := s.chosenRow(l.rows); at >= 0 {
		seen := slices.DeleteFunc(pickable(l.rows), func(i int) bool { return i < top || i >= top+l.body.Height })
		if len(seen) > 0 && !slices.Contains(seen, at) {
			at = seen[0]
			if s.shown.row > seen[len(seen)-1] {
				at = seen[len(seen)-1]
			}
			s.chosen = l.rows[at].id
		}
		s.shown.row = at
	}
	m.relayout()
}

// restart goes to the first match after a change of what is shown.
func (s *searchList) restart() {
	s.first, s.chosen, s.shown = 0, "", listPlace{}
}

func (s *searchList) press(m *Model, b listButton) {
	if b.free || !s.reveal(m) {
		b.run(m, s, s.chosen)
	}
}

// pressKey presses the button of a key and reports whether there is one.
func (s *searchList) pressKey(m *Model, k tea.Key) bool {
	if k.Code == tea.KeyKpEnter {
		k.Code = tea.KeyEnter
	}
	s.layout(m) // chooses what has come since the last look
	for _, b := range s.buttons {
		if b.key != "" && b.key == k.String() {
			s.press(m, b)
			return true
		}
	}
	// The key of a button that is switched off must not close the window.
	return s.pickOnly && k.Code == tea.KeyEnter && k.Mod != 0
}

// switchTab takes the keys that go to the other tab, in a window that has tabs,
// or tab where the input can be completed.
func (s *searchList) switchTab(m *Model, k tea.Key) bool {
	if s.complete != nil && k.Code == tea.KeyTab {
		s.complete(m)
		return true
	}
	if s.tabs == nil || k.Code != tea.KeyTab && !s.tabs.key(k) {
		return false
	}
	s.tabs.pick(m, 1-s.tabs.on)
	return true
}

func (s *searchList) marks(m *Model, k tea.Key) bool {
	return s.mark != nil && k.Code == tea.KeySpace && k.Mod == 0 && (s.reveal(m) || s.mark(m, s.chosen, true))
}

func (s *searchList) key(m *Model, k tea.Key) {
	s.used = true
	if s.pressKey(m, k) || s.switchTab(m, k) || s.marks(m, k) {
		return
	}
	page := max(s.layout(m).body.Height-1, 1)
	switch {
	case k.Code == tea.KeyEscape, k.Code == tea.KeyEnter, k.Code == tea.KeyKpEnter:
		s.close(m)
	case k.Code == tea.KeyUp, k.Code == tea.KeyKpUp, s.buttons != nil && k.String() == "ctrl+p":
		s.move(m, -1)
	case k.Code == tea.KeyDown, k.Code == tea.KeyKpDown, s.buttons != nil && k.String() == "ctrl+n":
		s.move(m, 1)
	case k.Code == tea.KeyPgUp, k.Code == tea.KeyKpPgUp:
		s.move(m, -page)
	case k.Code == tea.KeyPgDown, k.Code == tea.KeyKpPgDown:
		s.move(m, page)
	case k.String() == "shift+tab":
		s.filter(m, s.only-1)
	case k.Code == tea.KeyBackspace && s.input.String() == "" && s.clearChip(m):
	default:
		s.search(m, func() { s.input.edit(m, k) })
	}
}

func (s *searchList) paste(m *Model, text string) {
	s.search(m, func() { s.input.Insert(text) })
}

// search shows the first match after a change of the text.
func (s *searchList) search(m *Model, change func()) {
	before := s.input.String()
	if change(); s.input.String() != before {
		s.restart()
	}
	m.relayout()
}

func (s *searchList) place(m *Model, add func(Surface, target)) {
	l := s.layout(m)
	l.place(m, add)
	placeField(add, l.input)
	for i := s.first; i < min(len(l.rows), s.first+l.body.Height); i++ {
		if id := l.rows[i].id; id != "" {
			at := Rect{l.body.X, l.body.Y + i - s.first, max(l.body.Width-1, 0), 1}
			if l.rows[i].tail {
				id += ":more"
			}
			add(Surface{ID: "row:" + id, Rect: at}, target{kind: onItem, action: "row", id: state.ID(l.rows[i].id)})
			for _, link := range l.rows[i].links {
				add(Surface{ID: "link:" + id + ":" + link.name, Rect: Rect{at.X + link.x, at.Y, link.width, 1}},
					target{kind: onItem, action: "link", id: state.ID(link.name),
						tip: "Show only what has the tag " + clean(link.name, false)})
			}
		}
		for _, link := range l.rows[i].links {
			if link.offer {
				add(Surface{ID: "offer:" + link.name, Rect: Rect{l.body.X + link.x, l.body.Y + i - s.first, link.width, 1}},
					target{kind: onItem, action: "offer", id: state.ID(link.name), tip: link.tip})
			}
		}
	}
	if s.tabs != nil {
		s.tabs.place(l.tabs, add)
	}
	for i, r := range l.chipsAt {
		add(Surface{ID: "chip:" + strconv.Itoa(i), Rect: r}, target{kind: onItem, action: "filter", row: i, tip: l.chips[i].tip})
	}
}

func (s *searchList) gesture(m *Model, t target, g Gesture) {
	switch {
	case g.Kind == WheelStep && !g.Sideways:
		s.scroll(m, g.Steps*wheelRows)
	case t.action == actField && m.fieldGesture(&s.input, g):
		m.relayout()
	case s.selects(m, g):
		m.dirty = true
	case g.Kind == Hover && t.action == "row" && !s.pickOnly:
		s.chosen, m.dirty = string(t.id), true
	case g.Kind == Click && t.kind == onOutside:
		s.close(m)
	case clicked(g) && t.kind == onItem:
		s.click(m, t, g)
	}
}

func (s *searchList) clickRow(m *Model, id string, g Gesture) {
	if s.opens && g.Kind == DoubleClick || s.mark != nil && g.LX < rowSign && s.mark(m, id, false) {
		return
	}
	s.chosen = id
	if s.pickOnly {
		m.relayout() // the row may have other buttons
	}
	if i := slices.IndexFunc(s.buttons, func(b listButton) bool { return b.main }); i >= 0 && !s.pickOnly {
		s.press(m, s.buttons[i])
	}
}

func (s *searchList) click(m *Model, t target, g Gesture) {
	switch t.action {
	case "row":
		s.clickRow(m, string(t.id), g)
	case "tab":
		s.tabs.pick(m, t.row)
	case "filter":
		if chips := s.chips(); t.row < len(chips) {
			chips[t.row].press(m)
		}
	case "link":
		s.link(m, string(t.id))
	case "offer":
		s.offer(m, string(t.id))
	case "button":
		s.press(m, s.buttons[t.row])
	}
}

func (s *searchList) bars(m *Model) []Bar {
	l := s.layout(m)
	return rowBar(l.body, len(l.rows), s.first, func(top int) { s.scrollTo(m, top) })
}

func (s *searchList) draw(m *Model, c *canvas) *tea.Cursor {
	l := s.layout(m)
	l.draw(m, c)
	s.drawRows(m, c, l)
	if s.tabs != nil {
		s.tabs.draw(c, l.tabs)
	}
	for i, line := range l.below {
		if y := l.belowAt + i; y < l.content.Y+l.content.Height {
			c.line(l.content.X, y, l.content.Width, span{line, look.Current().Quiet})
		}
	}
	for i, row := range l.warnings {
		if y := l.belowAt + len(l.below) + i; y < l.content.Y+l.content.Height {
			m.drawMessageRow(c, l.content.X, y, l.content.Width, row)
		}
	}
	l.drawChips(c)
	markText(c, s.Marked())
	return m.drawField(c, l.input, &s.input, s.hint, true)
}

func (s *searchList) drawRows(m *Model, c *canvas, l searchListLayout) {
	width := max(l.body.Width-1, 0)
	for y := range min(l.body.Height, len(l.rows)-s.first) {
		row := l.rows[s.first+y]
		spans := row.spans
		if row.id != "" && row.id == s.chosen {
			spans = m.selected(c, Rect{l.body.X, l.body.Y + y, width, 1}, spans)
		}
		c.line(l.body.X, l.body.Y+y, width, spans...)
	}
	m.markIcons(c, Rect{l.body.X, l.body.Y, width, l.body.Height}, listIcons...)
	if len(l.rows) == 0 && l.body.Height > 0 {
		c.line(l.body.X, l.body.Y, l.body.Width, span{" Nothing matches.", look.Current().Quiet})
	}
}
