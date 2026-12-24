package ui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	searchWidth  = 96
	searchHeight = 32
)

// listRow is a line of a searchList. One with an id can be chosen.
type listRow struct {
	id    string
	head  bool // a heading, chosen only if the user asks for it
	tail  bool // a further line of the row above, with its id
	spans []span
}

// listButton is a button of a searchList. Its key presses it too.
type listButton struct {
	key, label string
	main       bool // the one a click on a row presses
	run        func(m *Model, s *searchList, id string)
}

// lead is what stands before the label.
func (b listButton) lead() string {
	if b.key == "" {
		return ""
	}
	return " " + b.key
}

// searchList is a window with a search line above a list. It keeps its size
// while the search changes.
type searchList struct {
	title, hint string
	note        string // beside the title
	pickOnly    bool   // a click chooses a row and presses nothing, the pointer chooses none
	// rows are the lines for the words of the search, which are in lower case,
	// and the number of the filter.
	rows    func(m *Model, words []string, only, width int) []listRow
	filters []string     // the first one shows everything
	buttons []listButton // before the one that closes
	input   renaming
	first   int // the first line that shows
	only    int // the filter in effect
	// chosen is the id of the chosen row. It stays if the row goes, so that
	// enter never does something with a row that took its place.
	chosen string
	shown  listPlace // where the chosen row was last brought into view
}

type listPlace struct{ row, height int }

type searchListLayout struct {
	box, close, input, body Rect
	chips, buttons          []Rect // the last button closes
	rows                    []listRow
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

// flow sets things of these widths one after the other in rows of width w, and
// returns how many rows they take.
func flow(widths []int, x, y, w, gap int) (out []Rect, rows int) {
	used := 0
	for _, width := range widths {
		width = min(width, max(w, 0))
		if rows == 0 || used+width > w {
			used, rows = 0, rows+1
		}
		out = append(out, Rect{x + used, y + rows - 1, width, 1})
		used += width + gap
	}
	return out, rows
}

func (s *searchList) chip(i int) string {
	if i == s.only {
		return "● " + s.filters[i]
	}
	return "○ " + s.filters[i]
}

// allButtons are those of the list and the one that closes.
func (s *searchList) allButtons() []listButton {
	close := listButton{key: "esc", label: "Close", run: func(m *Model, _ *searchList, _ string) { m.closePopup() }}
	return append(slices.Clone(s.buttons), close)
}

func (s *searchList) widths(m *Model) (chips, buttons []int) {
	for i := range s.filters {
		chips = append(chips, m.method.StringWidth(s.chip(i)))
	}
	for _, b := range s.allButtons() {
		buttons = append(buttons, m.method.StringWidth(b.lead()+" "+b.label+" "))
	}
	return chips, buttons
}

// frame is where the parts of the window are.
func (s *searchList) frame(m *Model) searchListLayout {
	var l searchListLayout
	chips, buttons := s.widths(m)
	if m.narrow() {
		l.box = Rect{0, 0, m.width, m.height}
		w := min(m.method.StringWidth(closeSwitch), m.width)
		l.close = Rect{m.width - w, 0, w, min(1, m.height)}
		l.input = Rect{0, 1, m.width, 1}
		var n, k int
		l.chips, n = flow(chips, 1, 2, m.width-2, 2)
		// The button that closes is at the top here.
		buttons = buttons[:len(buttons)-1]
		_, k = flow(buttons, 0, 0, m.width-2, 1)
		l.buttons, _ = flow(buttons, 1, m.height-k, m.width-2, 1)
		rule := len(look.Divider(m.width))
		l.body = Rect{0, 2 + n + rule, m.width, max(m.height-2-n-rule-k, 0)}
		return l
	}
	w, h := min(searchWidth, m.width), min(searchHeight, m.height)
	l.box = Rect{(m.width - w) / 2, (m.height - h) / 2, w, h}
	l.close = Rect{l.box.X + max(w-4, 0), l.box.Y, min(3, w), min(1, h)}
	l.input = Rect{l.box.X + 1, l.box.Y + 1, max(w-2, 0), 1}
	var n int
	l.chips, n = flow(chips, l.box.X+2, l.box.Y+2, w-4, 2)
	_, k := flow(buttons, 0, 0, w-4, 1)
	l.buttons, _ = flow(buttons, l.box.X+2, l.box.Y+max(h-1-k, 0), w-4, 1)
	l.body = Rect{l.box.X + 1, l.box.Y + 3 + n, max(w-2, 0), max(h-5-n-k, 0)}
	return l
}

func (s *searchList) layout(m *Model) searchListLayout {
	l := s.frame(m)
	// The column of the bar stays free, so that the text never moves.
	words := strings.Fields(strings.ToLower(string(s.input.text)))
	l.rows = s.rows(m, words, s.only, max(l.body.Width-1, 1))
	s.follow(l.rows, l.body.Height)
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

func pickable(rows []listRow) (out []int) {
	for i, r := range rows {
		if r.id != "" && !r.tail {
			out = append(out, i)
		}
	}
	return out
}

func (s *searchList) gone(*Model) bool { return false }

func (s *searchList) scroll(m *Model, by int) {
	s.first = max(s.first+by, 0) // layout holds it back at the end
	m.relayout()
}

// move chooses another row, or scrolls a list that has none to choose.
func (s *searchList) move(m *Model, by int) {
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

// filter shows what filter i lets through.
func (s *searchList) filter(m *Model, i int) {
	if n := len(s.filters); n > 0 {
		s.only = (i + n) % n
		s.restart()
		m.relayout()
	}
}

// restart goes to the first match after a change of what is shown.
func (s *searchList) restart() {
	s.first, s.chosen, s.shown = 0, "", listPlace{}
}

func (s *searchList) press(m *Model, b listButton) { b.run(m, s, s.chosen) }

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

func (s *searchList) key(m *Model, k tea.Key) {
	if s.pressKey(m, k) {
		return
	}
	page := max(s.layout(m).body.Height-1, 1)
	switch {
	case k.Code == tea.KeyEscape, k.Code == tea.KeyEnter, k.Code == tea.KeyKpEnter:
		m.closePopup()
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
	case k.Code == tea.KeyBackspace && len(s.input.text) == 0 && s.only != 0:
		s.filter(m, 0)
	default:
		s.search(m, func() { s.input.edit(k) })
	}
}

func (s *searchList) paste(m *Model, text string) {
	s.search(m, func() { s.input.insert(text) })
}

// search shows the first match after a change of the text.
func (s *searchList) search(m *Model, change func()) {
	before := string(s.input.text)
	if change(); string(s.input.text) != before {
		s.restart()
	}
	m.relayout()
}

func (s *searchList) place(m *Model, add func(Surface, target)) {
	l := s.layout(m)
	add(Surface{ID: "outside", Rect: Rect{0, 0, m.width, m.height}}, target{kind: onOutside})
	add(Surface{ID: "popup", Rect: l.box}, target{kind: onPopup})
	for i := s.first; i < min(len(l.rows), s.first+l.body.Height); i++ {
		if id := l.rows[i].id; id != "" {
			at := Rect{l.body.X, l.body.Y + i - s.first, max(l.body.Width-1, 0), 1}
			if l.rows[i].tail {
				id += ":more"
			}
			add(Surface{ID: "row:" + id, Rect: at}, target{kind: onItem, action: "row", id: state.ID(l.rows[i].id)})
		}
	}
	for i, r := range l.chips {
		add(Surface{ID: "chip:" + strconv.Itoa(i), Rect: r}, target{kind: onItem, action: "filter", row: i})
	}
	for i, r := range l.buttons {
		add(Surface{ID: "choice:" + strconv.Itoa(i), Rect: r}, target{kind: onItem, action: "button", row: i})
	}
	add(Surface{ID: "popupclose", Rect: l.close}, target{kind: onOutside})
}

func (s *searchList) gesture(m *Model, t target, g Gesture) {
	switch {
	case g.Kind == WheelStep && !g.Sideways:
		if len(pickable(s.layout(m).rows)) > 0 {
			s.move(m, g.Steps)
		} else {
			s.scroll(m, g.Steps)
		}
	case g.Kind == Hover && t.action == "row" && !s.pickOnly:
		s.chosen, m.dirty = string(t.id), true
	case g.Kind == Click && t.kind == onOutside:
		m.closePopup()
	case clicked(g) && t.kind == onItem:
		s.click(m, t)
	}
}

func (s *searchList) click(m *Model, t target) {
	switch t.action {
	case "row":
		s.chosen = string(t.id)
		if i := slices.IndexFunc(s.buttons, func(b listButton) bool { return b.main }); i >= 0 && !s.pickOnly {
			s.press(m, s.buttons[i])
		}
	case "filter":
		s.filter(m, t.row)
	case "button":
		s.press(m, s.allButtons()[t.row])
	}
}

func (s *searchList) bars(m *Model) []Bar {
	l := s.layout(m)
	return rowBar(l.body, len(l.rows), s.first, func(top int) { s.scrollTo(m, top) })
}

func (s *searchList) draw(m *Model, c *canvas) *tea.Cursor {
	l := s.layout(m)
	c.ClearArea(uv.Rect(l.box.X, l.box.Y, l.box.Width, l.box.Height))
	bold, quiet := uv.Style{Attrs: uv.AttrBold}, look.Current().Quiet
	if m.narrow() {
		c.line(0, 0, max(l.box.Width-m.method.StringWidth(closeSwitch), 0), span{" " + s.title, bold}, span{"  " + s.note, quiet})
		c.line(l.close.X, l.close.Y, l.close.Width, span{closeSwitch, look.Current().Button})
		c.rule(Rect{0, l.body.Y - len(look.Divider(m.width)), l.box.Width, 1}, quiet)
	} else {
		if l.box.Width < 3 || l.box.Height < 3 {
			return nil
		}
		drawBox(c, l.box, look.Current().Focus)
		title := []span{{" " + s.title + " ", bold}}
		if s.note != "" {
			title = append(title, span{s.note + " ", quiet})
		}
		c.line(l.box.X+2, l.box.Y, l.box.Width-7, title...)
		c.line(l.close.X, l.close.Y, l.close.Width, span{" × ", look.Current().Button})
	}
	s.drawRows(m, c, l)
	s.drawControls(c, l)
	return s.drawInput(m, c, l.input)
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
	if len(l.rows) == 0 && l.body.Height > 0 {
		c.line(l.body.X, l.body.Y, l.body.Width, span{" Nothing matches.", look.Current().Quiet})
	}
}

// drawControls draws the filters and the buttons.
func (s *searchList) drawControls(c *canvas, l searchListLayout) {
	t := look.Current()
	for i, r := range l.chips {
		style := t.Quiet
		if i == s.only {
			style = t.Accent
		}
		c.line(r.X, r.Y, r.Width, span{s.chip(i), style})
	}
	buttons := s.allButtons()
	for i, r := range l.buttons {
		b := buttons[i]
		key, label := t.ButtonKey, t.Button
		if b.main {
			key, label = t.ButtonAccent, t.ButtonAccent
		}
		c.line(r.X, r.Y, r.Width, span{b.lead(), key}, span{" " + b.label + " ", label})
	}
}

func (s *searchList) drawInput(m *Model, c *canvas, r Rect) *tea.Cursor {
	text, column := s.input.shown(m, max(r.Width-4, 1))
	c.line(r.X, r.Y, r.Width, span{" > ", look.Current().Quiet}, span{text: text})
	if text == "" {
		c.line(r.X+4, r.Y, r.Width-4, span{s.hint, look.Current().Quiet})
	}
	if x := r.X + 3 + column; x < m.width && r.Y < m.height {
		return tea.NewCursor(x, r.Y)
	}
	return nil
}
