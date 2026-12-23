package proto

import (
	"encoding/binary"
	"slices"
)

// reader takes bytes from a payload. After the first shortfall it keeps
// returning zeros and bad is set.
type reader struct {
	b   []byte
	bad bool
	// links is the table of the frame, used counts the entries cells named.
	links []string
	used  int
}

func (r *reader) take(n int) []byte {
	if r.bad || n > len(r.b) {
		r.bad = true
		return nil
	}
	out := r.b[:n]
	r.b = r.b[n:]
	return out
}

func (r *reader) u8() uint8 {
	if b := r.take(1); len(b) == 1 {
		return b[0]
	}
	return 0
}

func (r *reader) u16() uint16 {
	if b := r.take(2); len(b) == 2 {
		return binary.BigEndian.Uint16(b)
	}
	return 0
}

func (r *reader) u32() uint32 {
	if b := r.take(4); len(b) == 4 {
		return binary.BigEndian.Uint32(b)
	}
	return 0
}

func (r *reader) u64() uint64 {
	if b := r.take(8); len(b) == 8 {
		return binary.BigEndian.Uint64(b)
	}
	return 0
}

func (r *reader) color() Color {
	b := r.take(4)
	if len(b) != 4 {
		return Color{}
	}
	return Color{ColorKind(b[0]), b[1], b[2], b[3]}
}

func (r *reader) cell() Cell {
	c := Cell{Attrs: r.u16(), Fg: r.color(), Bg: r.color()}
	if c.Attrs&AttrUnderline != 0 {
		c.Underline, c.UnderlineColor = UnderlineStyle(r.u8()), r.color()
	}
	c.Text = string(r.take(int(r.u8())))
	if c.Attrs&attrLink != 0 {
		c.Attrs &^= attrLink
		c.Link = r.link()
	}
	return c
}

// cells reads n cells. The bytes left must hold n cells before any is made,
// so the announced size cannot make us reserve more than the frame carries.
func (r *reader) cells(n int) ([]Cell, error) {
	if r.bad || n*minCellLen > len(r.b) {
		return nil, badScreen("truncated cells")
	}
	cells := make([]Cell, n)
	for i := range cells {
		cells[i] = r.cell()
		if r.bad {
			return nil, badScreen("truncated cell")
		}
		if err := cells[i].validate(); err != nil {
			return nil, err
		}
	}
	return cells, nil
}

// DecodeScreen parses and validates a screen payload from the peer.
func DecodeScreen(b []byte) (*Screen, error) {
	r := &reader{b: b}
	kind := r.u8()
	linked := kind&kindLinks != 0
	kind &^= kindLinks
	s := &Screen{Delta: kind == 2}
	if kind != 1 && kind != 2 {
		return nil, badScreen("kind %d", kind)
	}
	s.Pane = string(r.take(int(r.u8())))
	s.Revision, s.Base = r.u64(), r.u64()
	s.Cols, s.Rows = r.u16(), r.u16()
	if err := r.status(&s.Status); err != nil {
		return nil, err
	}
	if err := s.validateHeader(); err != nil {
		return nil, err
	}
	if err := r.body(s, linked); err != nil {
		return nil, err
	}
	if r.used != len(r.links) {
		return nil, badScreen("unused links")
	}
	if r.bad {
		return nil, badScreen("truncated")
	}
	if len(r.b) != 0 {
		return nil, badScreen("%d trailing bytes", len(r.b))
	}
	return s, nil
}

// body reads what follows the status.
func (r *reader) body(s *Screen, linked bool) (err error) {
	if linked {
		if err := r.linkTable(); err != nil {
			return err
		}
	}
	if s.Delta {
		return r.lines(s)
	}
	s.Cells, err = r.cells(int(s.Cols) * int(s.Rows))
	return err
}

func (r *reader) status(s *Status) error {
	s.Cursor = Cursor{X: r.u16(), Y: r.u16()}
	flags := r.u8()
	s.Cursor.Visible = flags&cursorVisible != 0
	s.Cursor.Blinking = flags&cursorBlinking != 0
	s.Cursor.Shape = CursorShape(flags >> cursorShapeBit) // too large a value fails validation
	mouse := r.u8()
	s.Mouse, s.MousePixels = MouseMode(mouse&^(mousePixelsBit|allKeysBit)), mouse&mousePixelsBit != 0
	s.AllKeys = mouse&allKeysBit != 0
	s.Scroll = Scroll{Offset: r.u32(), Total: r.u32()}
	switch r.u8() {
	case 0:
	case 1:
		s.Selection = Selection{Active: true, StartX: r.u16(), StartY: r.u16(), EndX: r.u16(), EndY: r.u16()}
	default:
		return badScreen("selection flag")
	}
	if r.bad {
		return badScreen("truncated header")
	}
	return nil
}

func (r *reader) lines(s *Screen) error {
	n := int(r.u16())
	if n > int(s.Rows) {
		return badScreen("%d lines on %d rows", n, s.Rows)
	}
	for i := 0; i < n; i++ {
		y := r.u16()
		if y >= s.Rows || (i > 0 && y <= s.Lines[i-1].Y) {
			return badScreen("line order")
		}
		cells, err := r.cells(int(s.Cols))
		if err != nil {
			return err
		}
		s.Lines = append(s.Lines, Line{y, cells})
	}
	return nil
}

// View is the screen as a client knows it.
type View struct{ cur *Screen }

// Screen returns the current full screen, nil before the first frame.
func (v *View) Screen() *Screen { return v.cur }

// Apply merges a frame into the view. A delta that does not continue the view
// returns ErrGap and leaves the view as it was.
func (v *View) Apply(f *Screen) error {
	if !f.Delta {
		v.cur = f
		return nil
	}
	c := v.cur
	if c == nil || c.Revision != f.Base || c.Pane != f.Pane || c.Cols != f.Cols || c.Rows != f.Rows {
		return ErrGap
	}
	for _, l := range f.Lines {
		copy(c.Cells[int(l.Y)*int(c.Cols):], l.Cells)
	}
	c.Revision, c.Status = f.Revision, f.Status
	return nil
}

// Diff returns the smallest frame that takes a view at base to next: a delta
// of the changed rows, or next itself when base is missing, of another pane or
// size, or not older. Both must be full screens.
func Diff(base, next *Screen) *Screen {
	if base == nil || base.Pane != next.Pane || base.Cols != next.Cols || base.Rows != next.Rows ||
		base.Revision >= next.Revision {
		return next
	}
	d := &Screen{Pane: next.Pane, Revision: next.Revision, Base: base.Revision, Delta: true,
		Cols: next.Cols, Rows: next.Rows, Status: next.Status}
	w := int(next.Cols)
	for y := 0; y < int(next.Rows); y++ {
		old, now := base.Cells[y*w:(y+1)*w], next.Cells[y*w:(y+1)*w]
		if !slices.Equal(old, now) {
			d.Lines = append(d.Lines, Line{uint16(y), now})
		}
	}
	return d
}
