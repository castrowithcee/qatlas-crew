package vt

// Scroll describes the viewport within the scrollback, in rows.
type Scroll struct {
	OffsetFromBottom, MaxOffset, Rows int
}

// ScrollInfo returns the viewport position.
func (e *Emulator) ScrollInfo() Scroll {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.scroll()
}

func (e *Emulator) scroll() Scroll {
	sb, err := e.term.Scrollbar()
	if err != nil || sb.Total < sb.Len {
		return Scroll{}
	}
	return Scroll{
		OffsetFromBottom: int(sb.Total - min(sb.Total, sb.Offset+sb.Len)),
		MaxOffset:        int(sb.Total - sb.Len),
		Rows:             int(sb.Len),
	}
}

// ScrollBy moves the viewport by delta rows, negative towards older output.
func (e *Emulator) ScrollBy(delta int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	_ = e.term.ScrollViewportDelta(delta)
}

// SetScrollOffset places the viewport the given number of rows above the end
// of the output, clamped to the scrollback. Zero follows new output.
func (e *Emulator) SetScrollOffset(fromBottom int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.setOffset(fromBottom)
}

func (e *Emulator) setOffset(fromBottom int) {
	s := e.scroll()
	fromBottom = min(max(fromBottom, 0), s.MaxOffset)
	if fromBottom == 0 {
		_ = e.term.ScrollViewportBottom()
		return
	}
	_ = e.term.ScrollViewportRow(uint(s.MaxOffset - fromBottom))
}
