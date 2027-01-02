package files

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/line"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// field is the text field with the keyboard, nil if none has it.
func (f *finder) field() *line.Line {
	switch f.focus {
	case onQuery:
		return &f.query
	case onStart:
		return &f.start
	}
	return nil
}

// focusOn gives the keyboard to a part. A start folder that was typed counts once its field is left.
func (a *Area) focusOn(p *place, to findFocus) {
	f := p.finder
	left := f.focus == onStart && to != onStart
	f.focus = to
	if left && f.start.String() != f.applied {
		a.refind(p)
	}
}

// findStep goes to the next part by tab, or the one before.
func (a *Area) findStep(p *place, by int) {
	f := p.finder
	to := f.focus
	for {
		to = (to + findFocus(by) + onHits + 1) % (onHits + 1)
		if to != onStart || !f.machine {
			break
		}
	}
	a.focusOn(p, to)
}

// turn switches the scope, the kind or the regular expression and searches anew.
func (a *Area) turn(p *place, machine, content, regexp bool) {
	f := p.finder
	if f.machine == machine && f.content == content && f.regexp == regexp {
		return
	}
	f.machine, f.content, f.regexp, f.sent = machine, content, regexp, ""
	if machine && f.focus == onStart {
		f.focus = onQuery
	}
	a.refind(p)
}

func (a *Area) finderKey(p *place, msg tea.KeyPressMsg) {
	f := p.finder
	switch {
	case a.keys.Is(msg, tui.ActionBack, tui.InputNavigation):
		a.closeFind(p)
	case msg.Keystroke() == barFindName:
		a.focusOn(p, onQuery)
	case msg.Code == tea.KeyTab:
		by := 1
		if msg.Mod&tea.ModShift != 0 {
			by = -1
		}
		a.findStep(p, by)
	case f.focus == onHits:
		a.hitsKey(p, msg)
	case f.field() != nil:
		a.fieldKey(p, msg)
	default:
		a.switchKey(p, msg)
	}
}

func (a *Area) fieldKey(p *place, msg tea.KeyPressMsg) {
	f := p.finder
	switch {
	case msg.Code == tea.KeyEnter && f.focus == onStart:
		a.refind(p)
	case msg.Code == tea.KeyEnter && f.waits():
		a.startWaiting(p)
	case msg.Code == tea.KeyEnter || msg.Code == tea.KeyDown:
		a.focusOn(p, onHits)
	case msg.Code == tea.KeyUp && f.focus == onStart:
		a.focusOn(p, onQuery)
	default:
		l := f.field()
		was := l.String()
		l.Key(tea.Key(msg), a.host)
		if l.String() != was {
			a.edited(p)
		}
	}
}

// startWaiting starts the search that waits for Enter.
func (a *Area) startWaiting(p *place) {
	p.finder.sent = p.finder.query.String()
	a.refind(p)
}

// edited takes that a field changed: the search for what it said ends at once.
func (a *Area) edited(p *place) {
	f := p.finder
	if f.focus == onStart {
		a.endRun(f.run)
		f.sel.ClearSelection()
		f.run, f.bad, f.cursor, f.top = nil, "", "", ""
		return
	}
	a.refind(p)
}

func (a *Area) switchKey(p *place, msg tea.KeyPressMsg) {
	f := p.finder
	switch msg.String() {
	case "enter", "space", "left", "right":
		switch f.focus {
		case onScope:
			a.turn(p, !f.machine, f.content, f.regexp)
		case onKind:
			a.turn(p, f.machine, !f.content, f.regexp)
		case onRegexp:
			a.turn(p, f.machine, f.content, !f.regexp)
		}
	case "down":
		a.findStep(p, 1)
	case "up":
		a.findStep(p, -1)
	}
}

func (a *Area) hitsKey(p *place, msg tea.KeyPressMsg) {
	f := p.finder
	at := f.markedRow()
	switch msg.String() {
	case "enter":
		if f.waits() {
			a.startWaiting(p)
			return
		}
		a.openHit(p, at)
	case "up":
		if at == 0 {
			a.focusOn(p, onQuery)
			return
		}
		f.markRow(at - 1)
	case "down":
		f.markRow(at + 1)
	case "pgup":
		f.markRow(at - max(f.height, 1))
	case "pgdown":
		f.markRow(at + max(f.height, 1))
	case "home":
		f.markRow(0)
	case "end":
		f.markRow(len(f.rows()) - 1)
	}
}

// findPaste puts pasted text into the field with the keyboard.
func (a *Area) findPaste(p *place, text string) {
	if l := p.finder.field(); l != nil {
		l.Insert(text)
		a.edited(p)
	}
}

// findGesture takes a drag over the hits or in the field of the search, and reports whether it did. A double click
// opens a hit, so it selects no word there.
func (a *Area) findGesture(p *place, g ui.Gesture) bool {
	f := p.finder
	if f == nil {
		return false
	}
	if g.Kind != ui.DoubleClick && f.sel.Gesture(a.hitsText(f), g, g.LX, g.LY) {
		return true
	}
	_, y := g.Origin()
	r := a.searchBox
	if y < r.Y || y >= r.Y+r.Height {
		return false
	}
	x, _, _ := look.SearchText(a.iconStyles(), r.Width, r.Height)
	if !ui.LineGesture(&f.query, g, x, look.FieldWidth) {
		return false
	}
	a.focusOn(p, onQuery)
	return true
}

// findClick does what a click on a switch, a field or a hit asks for.
func (a *Area) findClick(p *place, item string, double bool) {
	f := p.finder
	switch item {
	case findQuery:
		a.focusOn(p, onQuery)
	case findStart:
		a.focusOn(p, onStart)
	// A click on a switch leaves the keyboard in the text, to type on.
	case findHere, findMachine:
		a.focusOn(p, onQuery)
		a.turn(p, item == findMachine, f.content, f.regexp)
	case findNames, findText:
		a.focusOn(p, onQuery)
		a.turn(p, f.machine, item == findText, f.regexp)
	case findRegexp:
		a.focusOn(p, onQuery)
		a.turn(p, f.machine, f.content, !f.regexp)
	default:
		row, ok := strings.CutPrefix(item, findRowItem)
		i, err := strconv.Atoi(row)
		if !ok || err != nil {
			return
		}
		a.focusOn(p, onHits)
		f.markRow(i)
		if double {
			a.openHit(p, i)
		}
	}
}

// findMenu marks the hit under the pointer and offers what can be done with it.
func (a *Area) findMenu(p *place, x, y int) {
	f := p.finder
	hit := a.mouseMap().Hit(x, y)
	row, ok := strings.CutPrefix(hit.Item, findRowItem)
	i, err := strconv.Atoi(row)
	if !ok || err != nil || i >= len(f.rows()) {
		return
	}
	a.focusOn(p, onHits)
	f.markRow(i)
	id := f.rows()[i].id()
	choice := func(label, what, as string) ui.Choice {
		return ui.Choice{Label: label, Msg: findMsg{f, what, id}, As: as}
	}
	a.openMenu(x, y, []ui.Choice{choice("Open", findOpen, "Open entry"), choice("Show in its folder", findShow, ""),
		choice("Copy", findCopy, ""), choice("Copy path", findCopyPath, "")})
}

// wheel scrolls the hits, the mark stays.
func (f *finder) wheel(steps int) { f.scrollTo(f.first() + steps*tui.WheelTextLines) }
