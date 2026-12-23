// Dragging by words follows herdr (src/client/shell/word_selection.rs),
// Copyright herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package vt

// DragAt starts a selection that holder drags until it is cleared, replaced or
// ended by EndDrag. It stays while its text changes. By words it covers the
// word at p and grows by whole words; without a word there it starts as one of
// characters.
func (e *Emulator) DragAt(p ViewPos, kind SelectionKind, words bool, holder string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	at := e.viewPos(p)
	from, to, found := at, at, false
	if words {
		if lo, hi, ok := e.wordBounds(at); ok {
			from, to, found = lo, hi, true
		}
	}
	if err := e.selectRange(kind, from, to); err != nil || e.marks.sel == nil {
		return err
	}
	s := e.marks.sel
	s.holder, s.pending = holder, kind == SelectChars && !found
	if !found {
		return nil
	}
	var err error
	if s.first, err = e.track(from); err == nil {
		s.last, err = e.track(to)
	}
	if err != nil {
		e.dropSelection()
	}
	return err
}

// EndDrag drops the selection holder is still dragging, for one that is gone.
func (e *Emulator) EndDrag(holder string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if s := e.marks.sel; s != nil && s.holder == holder {
		e.dropSelection()
	}
}

// wordDrag anchors a selection by words at the far end of its first word and
// returns where its free end goes for the pointer at p.
func (e *Emulator) wordDrag(p Pos) Pos {
	s := e.marks.sel
	first, _ := s.end(s.first)
	last, _ := s.end(s.last)
	lo, hi, ok := e.wordBounds(p)
	if !ok {
		lo, hi = p, p
	}
	anchor, head := first, hi
	if p.before(first) {
		anchor, head = last, lo
	} else if hi.before(last) {
		head = last
	}
	if s.anchor.Set(e.term, screenPoint(anchor)) != nil {
		return p
	}
	return head
}
