package ui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// kitBar is the item of the target of a scroll bar of the kit.
const kitBar = "\x00scroll"

// Bar is a scroll bar the program draws itself, at the cell X, Y of its top.
// Move shows the line Top first.
type Bar struct {
	X, Y int
	look.Scrollbar
	Move func(top int)
}

func barAt(bars []Bar, x, y int) int {
	for i, b := range bars {
		if b.Shown() && x == b.X && y >= b.Y && y < b.Y+b.Height {
			return i
		}
	}
	return -1
}

// OnKitBar reports that the cell x, y of targets holds a scroll bar of the kit.
func OnKitBar(targets []tui.Target, x, y int) bool {
	return tui.NewMouseMap(targets, true, nil).Hit(x, y).Item == kitBar
}

// BarGrip is what the left button holds of the scroll bars.
type BarGrip struct {
	own int         // the bar drawn here that is held, counted from 1
	kit *tui.Clicks // holds a bar of the kit
}

// Own takes a gesture that is about one of bars, whose cells count as x, y does,
// and reports that it did. A press beside the bar is not one.
func (b *BarGrip) Own(bars []Bar, g Gesture, x, y int) bool {
	move := func(i int) { bars[i].Move(bars[i].TopAt(y - bars[i].Y)) }
	switch g.Kind {
	case DragStart:
		b.own = 0
		i := barAt(bars, x-(g.X-g.StartX), y-(g.Y-g.StartY))
		if g.Button != Left || i < 0 {
			return false
		}
		b.own = i + 1
		move(i)
		return true
	case DragMove, DragEnd, DragCancel:
		held := b.own
		if held == 0 {
			return false
		}
		if g.Kind != DragCancel && held <= len(bars) {
			move(held - 1)
		}
		if g.Kind != DragMove {
			b.own = 0
		}
		return true
	case Click, DoubleClick, LongPress:
		i := barAt(bars, x, y)
		if i >= 0 && g.Button == Left && g.Kind != LongPress {
			move(i)
		}
		return i >= 0
	}
	return false
}

// Kit drags a scroll bar of the kit among targets and reports that the gesture
// was one of that. A click on such a bar is left to the part, whose MouseMap
// takes it, but a request for a menu on it is swallowed.
func (b *BarGrip) Kit(targets []tui.Target, g Gesture, x, y int) bool {
	at := func(x, y int) tea.Mouse { return tea.Mouse{Button: tea.MouseLeft, X: x, Y: y} }
	switch g.Kind {
	case DragStart:
		b.kit = nil
		clicks := &tui.Clicks{}
		start := at(x-(g.X-g.StartX), y-(g.Y-g.StartY))
		if g.Button != Left ||
			tui.NewMouseMap(targets, true, clicks).Handle(tea.MouseClickMsg(start)).Item != kitBar {
			return false
		}
		b.kit = clicks
		tui.NewMouseMap(targets, true, clicks).Handle(tea.MouseMotionMsg(at(x, y)))
		return true
	case DragMove, DragEnd, DragCancel:
		if b.kit == nil {
			return false
		}
		m := tui.NewMouseMap(targets, true, b.kit)
		m.Handle(tea.MouseMotionMsg(at(x, y)))
		if g.Kind != DragMove {
			m.Handle(tea.MouseReleaseMsg(at(x, y)))
			b.kit = nil
		}
		return true
	case LongPress:
		return OnKitBar(targets, x, y)
	case Click:
		return g.Button != Left && OnKitBar(targets, x, y)
	}
	return false
}
