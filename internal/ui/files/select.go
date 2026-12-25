package files

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/line"
)

// picked is the text selected with the mouse in the text view or the matches, both of which the kit selects in.
type picked struct {
	sel      tui.TextSelection
	at       tui.Rect // of the text that shows
	fromX    int      // where the drag began
	fromY    int
	x, y     int // the pointer, which may be outside
	scrolled int // rows since the drag began
	dragging bool
	stuck    bool // nothing more to scroll to
	text     string
	down     bool // the direction text was taken in
}

// inText lets the left button select in the text to search for or in what shows below, and reports whether it did.
func (a *Area) inText(p *place, g ui.Gesture) bool { return a.inSearch(p, g) || a.selects(p, g) }

// selects takes the gestures that select text, and reports whether it did.
func (a *Area) selects(p *place, g ui.Gesture) bool {
	if !hasText(p) {
		return false
	}
	switch {
	case g.Kind == ui.DoubleClick && g.Button == ui.Left:
		return p.file != nil && a.selectWord(g.LX, g.LY) // in the matches a double click opens
	case g.Kind == ui.DragStart && g.Button == ui.Left:
		x, y := g.Origin()
		if !a.press(x, y) {
			return false
		}
		a.pick.dragging = true
		a.dragTo(g.LX, g.LY)
	case (g.Kind == ui.DragMove || g.Kind == ui.DragEnd) && a.pick.dragging:
		a.dragTo(g.LX, g.LY)
		a.pick.dragging = g.Kind == ui.DragMove
	case g.Kind == ui.DragCancel && a.pick.dragging:
		a.ClearSelection()
	default:
		return false
	}
	return true
}

// hasText reports that the text view or the matches show.
func hasText(p *place) bool {
	switch {
	case p.edit != nil:
		return false
	case p.file != nil:
		return p.file.view != nil
	}
	return p.grep != nil && p.grep.query != ""
}

// press starts a selection at x, y, if there is text there that can be selected.
func (a *Area) press(x, y int) bool {
	a.ClearSelection()
	a.pick.sel.Mouse(a.mouseMap(), tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	if !a.pick.sel.Holds() {
		return false
	}
	a.pick.fromX, a.pick.fromY = x, y
	for _, t := range a.targets { // the last one without an action is the text itself
		if r := t.Rect; t.Action == "" && t.Item == "" && x >= r.X && x < r.X+r.Width && y >= r.Y && y < r.Y+r.Height {
			a.pick.at = r
		}
	}
	return true
}

func (a *Area) mouseMap() *tui.MouseMap { return tui.NewMouseMap(a.targets, true, nil) }

// dragTo takes the selection to the pointer. Beyond an edge it scrolls there first, faster the further out.
func (a *Area) dragTo(x, y int) {
	a.pick.x, a.pick.y, a.pick.stuck = x, y, false
	r := a.pick.at
	switch {
	case y < r.Y:
		a.scrollPicked(-min(max(3*(r.Y-y), 3), 15))
	case y >= r.Y+r.Height:
		a.scrollPicked(min(max(3*(y-r.Y-r.Height+1), 3), 15))
	default:
		a.extend()
	}
}

// extend moves the end of the selection to the pointer and takes the text.
func (a *Area) extend() {
	k := &a.pick
	at := tea.Mouse{Button: tea.MouseLeft, X: k.x, Y: k.y}
	k.sel.Mouse(a.mouseMap(), tea.MouseMotionMsg(at))
	took := k.sel // the release of a copy tells the text and leaves the drag going
	text, ok := took.Mouse(a.mouseMap(), tea.MouseReleaseMsg(at))
	if !ok {
		return
	}
	down := k.y+k.scrolled > k.fromY || k.y+k.scrolled == k.fromY && k.x >= k.fromX
	if a.at.grep != nil && down == k.down {
		text = keepRows(k.text, text, down)
	}
	k.text, k.down = text, down
}

// keepRows fills the rows of now that scrolled out of sight, which the list no longer tells, from before. Rows are
// counted from the end where the drag began.
func keepRows(before, now string, down bool) string {
	old, rows := strings.Split(before, "\n"), strings.Split(now, "\n")
	if !down {
		slices.Reverse(old)
		slices.Reverse(rows)
	}
	for i := range rows {
		if rows[i] == "" && i < len(old) {
			rows[i] = old[i]
		}
	}
	if !down {
		slices.Reverse(rows)
	}
	return strings.Join(rows, "\n")
}

// scrollPicked scrolls by rows, downwards if by is positive, and takes the selection to what is then under the
// pointer. It reports whether anything moved. It goes row by row, since the list only tells the rows that show.
func (a *Area) scrollPicked(by int) (moved bool) {
	a.extend()
	for range max(by, -by) {
		before, _ := a.View(a.width, a.height, true)
		a.scrollRow(by)
		after, _ := a.View(a.width, a.height, true) // the kit selects in what it drew last
		if before == after {
			break
		}
		moved = true
		a.pick.scrolled += max(min(by, 1), -1)
		a.extend()
	}
	return moved
}

func (a *Area) scrollRow(by int) {
	step := max(min(by, 1), -1)
	if a.at.file == nil {
		a.at.grep.list.Wheel(step)
		return
	}
	key := keyDown
	if step < 0 {
		key = keyUp
	}
	a.at.file.view.Act(key)
}

// selectWord selects the word at x, y of the text view, and reports whether there is one.
func (a *Area) selectWord(x, y int) bool {
	view, _ := a.View(a.width, a.height, true)
	rows := strings.Split(view, "\n")
	if y < 0 || y >= len(rows) {
		return false
	}
	from, to, ok := line.Word(ansi.Strip(rows[y]), x, ansi.StringWidth)
	if !ok || !a.press(from, y) {
		return false
	}
	// The end is moved past the word and back, so that a word of one character counts as selected.
	a.pick.x, a.pick.y = to, y
	a.pick.sel.Mouse(a.mouseMap(), tea.MouseMotionMsg{Button: tea.MouseLeft, X: to, Y: y})
	a.pick.x = to - 1
	a.extend()
	return a.pick.text != ""
}

// SelectedText implements ui.TextSelecter.
func (a *Area) SelectedText() string {
	if a.pick.dragging {
		return ""
	}
	return a.pick.text
}

// ClearSelection implements ui.TextSelecter.
func (a *Area) ClearSelection() {
	a.pick.sel.Clear()
	a.pick = picked{}
}

// EdgeHeld implements ui.TextSelecter.
func (a *Area) EdgeHeld() bool {
	k := &a.pick
	return k.dragging && !k.stuck && (k.y <= k.at.Y || k.y >= k.at.Y+k.at.Height-1)
}

// Autoscroll implements ui.TextSelecter.
func (a *Area) Autoscroll() {
	if !a.EdgeHeld() {
		return
	}
	by := 1
	if a.pick.y <= a.pick.at.Y {
		by = -1
	}
	a.pick.stuck = !a.scrollPicked(by)
}
