package vt

import (
	"errors"

	"go.mitchellh.com/libghostty"
)

// SelectionKind tells what a selection covers.
type SelectionKind int

// Selection kinds.
const (
	// SelectChars runs from one cell to another in reading order.
	SelectChars SelectionKind = iota + 1
	// SelectLines covers whole rows.
	SelectLines
)

// Selection is the selected range. Both ends are included.
type Selection struct {
	Kind       SelectionKind
	Start, End Pos
}

type selState struct {
	kind         SelectionKind
	anchor, head *libghostty.TrackedGridRef
	// copying means the head follows the copy cursor.
	copying bool
	// pending means only the anchor was set: nothing is shown as selected.
	pending bool
	// holder is who drags the selection, "" once it is finished.
	holder string
	// first and last are the ends of the word a drag by words began on.
	first, last *libghostty.TrackedGridRef
	// text is what the range held when it was last read.
	text string
}

// end is where a tracked end is now. While dragged, one on a dropped line is
// at the oldest line, so there is always a range left to copy.
func (s *selState) end(r *libghostty.TrackedGridRef) (Pos, bool) {
	p, ok := tracked(r)
	return p, ok || s.holder != ""
}

var errEmptyScreen = errors.New("vt: nothing to select")

// Select replaces the selection. It stays on its text while output arrives and
// the viewport scrolls. It ends on a resize, a screen switch, a reset and,
// unless it is being dragged, as soon as its range no longer holds that text,
// because the line was dropped or the program moved or overwrote it.
func (e *Emulator) Select(kind SelectionKind, anchor, head Pos) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.selectRange(kind, anchor, head)
}

func (e *Emulator) selectRange(kind SelectionKind, anchor, head Pos) error {
	e.dropSelection()
	if _, rows := e.gridSize(); rows == 0 {
		return errEmptyScreen
	}
	a, err := e.track(e.clamp(anchor))
	if err != nil {
		return err
	}
	h, err := e.track(e.clamp(head))
	if err != nil {
		a.Close()
		return err
	}
	e.marks.sel = &selState{kind: kind, anchor: a, head: h}
	e.record()
	return nil
}

// record remembers the text of a range that was just set.
func (e *Emulator) record() {
	s := e.marks.sel
	r, ok := e.selectionRange()
	if ok {
		s.text, ok = e.textOf(r)
	}
	if !ok {
		e.dropSelection()
	}
}

// moveHead moves the free end of an intact selection.
func (e *Emulator) moveHead(p Pos) bool {
	if _, ok := e.selection(); !ok {
		return false
	}
	if e.marks.sel.first != nil {
		p = e.wordDrag(p)
	}
	if e.marks.sel.head.Set(e.term, screenPoint(p)) != nil {
		return false
	}
	if h, ok := tracked(e.marks.sel.head); ok {
		a, _ := tracked(e.marks.sel.anchor)
		e.marks.sel.pending = e.marks.sel.pending && h == a
	}
	e.record()
	return e.marks.sel != nil
}

// ExtendSelection moves the free end of the selection. It reports false if
// there is no selection.
func (e *Emulator) ExtendSelection(head Pos) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.moveHead(e.clamp(head))
}

// ClearSelection removes the selection.
func (e *Emulator) ClearSelection() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.dropSelection()
}

func (e *Emulator) dropSelection() {
	if s := e.marks.sel; s != nil {
		s.anchor.Close()
		s.head.Close()
		s.first.Close()
		s.last.Close()
		e.marks.sel = nil
	}
}

// Selection returns the current selection.
func (e *Emulator) Selection() (Selection, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.shownSelection()
}

func (e *Emulator) shownSelection() (Selection, bool) {
	r, ok := e.selection()
	if !ok || e.marks.sel.pending {
		return Selection{}, false
	}
	return r, true
}

// selection drops a finished selection that lost its text, so it never covers
// other text. A dragged one takes what its range holds now.
func (e *Emulator) selection() (Selection, bool) {
	if e.marks.sel == nil {
		return Selection{}, false
	}
	r, ok := e.selectionRange()
	if ok && !e.marks.sel.pending {
		var text string
		text, ok = e.textOf(r)
		ok = ok && (e.marks.sel.holder != "" || text == e.marks.sel.text)
		if ok {
			e.marks.sel.text = text
		}
	}
	if !ok {
		e.dropSelection()
		return Selection{}, false
	}
	return r, true
}

func (e *Emulator) selectionRange() (Selection, bool) {
	s := e.marks.sel
	start, ok1 := s.end(s.anchor)
	end, ok2 := s.end(s.head)
	if !ok1 || !ok2 {
		return Selection{}, false
	}
	if end.before(start) {
		start, end = end, start
	}
	if s.kind == SelectLines {
		cols, _ := e.gridSize()
		start.Col, end.Col = 0, cols-1
	}
	// Wide characters are always taken as a whole.
	if e.wide(start) == libghostty.CellWideSpacerTail {
		start.Col--
	}
	if e.wide(end) == libghostty.CellWideWide {
		end.Col++
	}
	return Selection{Kind: s.kind, Start: start, End: end}, true
}

func (e *Emulator) wide(p Pos) libghostty.CellWide {
	ref, err := e.term.GridRef(screenPoint(p))
	if err != nil {
		return libghostty.CellWideNarrow
	}
	cell, err := ref.Cell()
	if err != nil {
		return libghostty.CellWideNarrow
	}
	w, _ := cell.Wide()
	return w
}

// SelectedText returns the selected text. Wrapped lines are joined and spaces
// at the end of lines are cut.
func (e *Emulator) SelectedText() (string, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, ok := e.shownSelection(); !ok {
		return "", false
	}
	return e.marks.sel.text, true
}

func (e *Emulator) textOf(s Selection) (string, bool) {
	start, err := e.term.GridRef(screenPoint(s.Start))
	if err != nil {
		return "", false
	}
	// A GridRef is only valid until the next call into the terminal.
	from := *start
	end, err := e.term.GridRef(screenPoint(s.End))
	if err != nil {
		return "", false
	}
	text, err := e.format(libghostty.WithFormatterUnwrap(true), libghostty.WithFormatterTrim(true),
		libghostty.WithFormatterSelection(&libghostty.Selection{Start: from, End: *end}))
	return text, err == nil
}

// format renders the active screen as plain text.
func (e *Emulator) format(opts ...libghostty.FormatterOption) (string, error) {
	f, err := libghostty.NewFormatter(e.term, opts...)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return f.FormatString()
}
