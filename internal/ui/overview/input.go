package overview

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/line"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

func (a *Area) key(msg tea.KeyPressMsg) (done bool) {
	p, key := a.at, msg.String()
	if p != nil && a.onSelection(key) && a.revealSelected() {
		return false
	}
	switch {
	case p == nil:
		return key == "esc"
	case p.typing && !a.paged:
		a.typed(msg)
	case a.move(key):
	case a.large:
		a.largeKey(key)
	case a.paged:
		return a.pageKey(key)
	default:
		return a.listKey(key)
	}
	return false
}

func (a *Area) pageKey(key string) (done bool) {
	switch {
	case key == "esc" && !a.backed:
		return true
	case a.backed && (key == "esc" || key == "backspace"):
		a.press(spotBack)
	}
	for _, b := range actions {
		if b.key == key {
			a.press(b.id)
		}
	}
	return false
}

func (a *Area) listKey(key string) (done bool) {
	switch p := a.at; key {
	case "esc":
		return true
	case "left":
		a.choose(p.sel-1, -1)
	case "right":
		a.choose(p.sel+1, 1)
	case "/", "ctrl+f":
		a.press(spotFilter)
	case "r":
		a.press(spotRefresh)
	case "v":
		a.press(spotView)
	case "s":
		a.press(spotSort)
	case "c":
		a.press(spotOnly + strconv.Itoa((p.only+1)%len(quickNames)))
	case "x":
		a.press(spotClear)
	case "m":
		a.menuOfSelected()
	}
	return false
}

// onSelection reports that key moves the selection or acts on it.
func (a *Area) onSelection(key string) bool {
	switch key {
	case "up", "down":
		return true
	case "k", "j", "home", "end", "enter":
		return a.paged || !a.at.typing
	case "left", "right", "m":
		return !a.paged && !a.at.typing
	}
	return false
}

// revealSelected scrolls back to the selected item and reports whether the wheel had taken it out of view.
func (a *Area) revealSelected() bool {
	sel := *a.sel()
	if sel < 0 || sel >= len(a.items) || len(a.hits) == 0 {
		return false
	}
	for _, line := range a.hits {
		for _, h := range line {
			if h.item == sel {
				return false
			}
		}
	}
	a.at.reveal = true
	return true
}

// move takes the keys that move the selection and open it.
func (a *Area) move(key string) bool {
	sel := *a.sel()
	switch key {
	case "up", "k":
		a.choose(sel-1, -1)
	case "down", "j":
		a.choose(sel+1, 1)
	case "home":
		a.choose(0, -1<<30)
	case "end":
		a.choose(len(a.items), 1<<30)
	case "pgup":
		*a.top() -= 10
	case "pgdown":
		*a.top() += 10
	case "enter":
		a.open(sel)
	default:
		return false
	}
	return true
}

// typed takes a key while the filter has the keyboard, where no key of the list is one.
func (a *Area) typed(msg tea.KeyPressMsg) {
	p := a.at
	switch key := msg.String(); key {
	case "esc", "enter":
		p.typing = false
	case "up", "down", "pgup", "pgdown":
		a.move(key)
	default:
		before := p.query.String()
		p.query.Key(tea.Key(msg), a.host)
		a.refiltered(before)
	}
}

func printable(text string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, text)
}

// filter shows what matches query, from its start.
func (a *Area) filter(query string) {
	a.at.query, a.at.sel, a.at.top = line.New(query), 0, 0
}

// refiltered shows the matches from their start if the filter is another one.
func (a *Area) refiltered(before string) {
	if a.at.query.String() != before {
		a.at.sel, a.at.top = 0, 0
	}
}

// top is the scroll position of what is drawn.
func (a *Area) top() *int {
	if a.large {
		return &a.at.large.top
	}
	if a.paged {
		return &a.rowOf(a.at, a.drawn).top
	}
	return &a.at.top
}

// sel is the selected item of what is drawn.
func (a *Area) sel() *int {
	if a.large {
		return &a.at.large.cur
	}
	if a.paged {
		return &a.rowOf(a.at, a.drawn).sel
	}
	return &a.at.sel
}

// choose selects item i. Where the selection cannot move, the view scrolls by scroll lines instead.
func (a *Area) choose(i, scroll int) {
	i = max(min(i, len(a.items)-1), 0)
	if i == *a.sel() || len(a.items) == 0 {
		*a.top() += scroll
		return
	}
	*a.sel(), a.at.reveal = i, true
	if a.large {
		a.at.large.curID = "" // the row counts now, not the entry
	}
}

func (a *Area) gesture(g ui.Gesture) {
	switch {
	case g.Kind == ui.WheelStep:
		*a.top() += g.Steps * tui.WheelTextLines
	case a.inFilter(g):
		a.press(spotFilter)
	case g.Kind == ui.DragStart:
		a.dragging = a.onBar(g.LX-(g.X-g.StartX), g.LY-(g.Y-g.StartY))
		a.drag(g.LY)
	case g.Kind == ui.DragMove || g.Kind == ui.DragEnd:
		a.drag(g.LY)
		a.dragging = a.dragging && g.Kind == ui.DragMove
	case g.Kind == ui.DragCancel:
		a.dragging = false
	case g.Kind == ui.LongPress || g.Kind == ui.Click && g.Button == ui.Right:
		a.context(g.LX, g.LY)
	case g.Kind == ui.Click && g.Button == ui.Left: // a double click has come as a click before
		a.click(g.LX, g.LY)
	}
}

// inFilter lets the left button put the cursor into the filter and select there, and reports whether it did.
func (a *Area) inFilter(g ui.Gesture) bool {
	x, y := g.Origin()
	i := slices.IndexFunc(a.spots, func(s spot) bool { return s.id == spotFilter })
	if i < 0 || !a.spots[i].holds(x, y) {
		return false
	}
	r := a.spots[i].rect
	at, _, _ := look.SearchText(a.iconStyles(), r.Width, r.Height)
	return ui.LineGesture(&a.at.query, g, at, look.FieldWidth)
}

func (a *Area) onBar(x, y int) bool {
	return a.bar.Shown() && x == a.width-1 && y >= a.bodyY && y < a.bodyY+a.bar.Height
}

func (a *Area) drag(y int) {
	if a.dragging {
		*a.top() = a.bar.TopAt(y - a.bodyY)
	}
}

// itemAt is the item at x, y of the area, -1 for none.
func (a *Area) itemAt(x, y int) int {
	if y -= a.bodyY; y < 0 || y >= len(a.hits) {
		return -1
	}
	i := slices.IndexFunc(a.hits[y], func(h hit) bool { return x >= h.from && x < h.to })
	if i < 0 {
		return -1
	}
	return a.hits[y][i].item
}

func (a *Area) click(x, y int) {
	if id, ok := look.ActionClicked(tui.NewMouseMap(a.keys, true, nil).Hit(x, y)); ok {
		a.at.typing = false
		a.press(id)
		return
	}
	for _, s := range a.spots {
		if s.holds(x, y) {
			a.press(s.id)
			return
		}
	}
	a.at.typing = false
	if a.onBar(x, y) {
		*a.top() = a.bar.TopAt(y - a.bodyY)
		return
	}
	if i := a.itemAt(x, y); i >= 0 {
		*a.sel() = i
		if a.large {
			a.clickRow(x, i)
			return
		}
		a.open(i)
	}
}

// open shows what item i names: the pane of an agent, the page of a repository of the list, or from such a page a
// working tree in the area of repositories.
func (a *Area) open(i int) {
	switch {
	case i < 0 || i >= len(a.items):
	case a.large:
		a.openLarge(i)
	case a.items[i].pane != "":
		a.host.FocusPane(a.items[i].pane)
	case a.items[i].large:
		a.ShowLarge(a.items[i].repo)
	case a.paged:
		a.host.OpenRepo(a.items[i].repo)
	default:
		a.details(a.at, a.items[i].repo)
	}
}

// clickRow checks the row of large files at its box and opens it elsewhere.
func (a *Area) clickRow(x, i int) {
	v := a.at.large
	v.curID = ""
	if x < largeMark {
		v.toggle(i)
		return
	}
	a.openLarge(i)
}

// details opens the page of a repository of the list.
func (a *Area) details(p *place, repo string) {
	p.detail, p.opened, p.typing = true, repo, false
}

// context opens the menu of what is at x, y.
func (a *Area) context(x, y int) {
	i := a.itemAt(x, y)
	switch {
	case a.large && i >= 0:
		a.at.large.cur, a.at.large.curID = i, ""
		a.host.OpenMenu(x, y, a.largeChoices(i))
	case a.large:
	case a.paged && i >= 0 && a.items[i].tree != "":
		a.host.OpenMenu(x, y, a.pathChoices(a.items[i]))
	case a.paged:
		a.menu(x, y)
	case i >= 0 && a.items[i].pane == "":
		a.at.sel = i
		a.repoMenu(x, y, a.items[i])
	}
}

// LongPressAt implements ui.LongPresser.
func (a *Area) LongPressAt(x, y int) bool {
	if a.onBar(x, y) {
		return false
	}
	if a.paged {
		return y >= a.bodyY && y < a.bodyY+a.bar.Height
	}
	i := a.itemAt(x, y)
	return i >= 0 && a.items[i].pane == ""
}

// menuOfSelected opens the menu of the selected repository of the list at its line.
func (a *Area) menuOfSelected() {
	sel := a.at.sel
	if sel < 0 || sel >= len(a.items) || a.items[sel].pane != "" {
		return
	}
	for y, line := range a.hits {
		for _, h := range line {
			if h.item == sel {
				a.repoMenu(h.from+2, a.bodyY+y, a.items[sel])
				return
			}
		}
	}
}
