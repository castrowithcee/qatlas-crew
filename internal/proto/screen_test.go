package proto

import (
	"bytes"
	"errors"
	"reflect"
	"testing"
)

func blank() Cell { return Cell{} }

func exampleFull() *Screen {
	red := Color{Kind: ColorRGB, A: 255}
	return &Screen{
		Pane: "p-1", Revision: 5, Cols: 4, Rows: 2, Status: Status{
			Cursor: Cursor{X: 2, Y: 1, Visible: true, Blinking: true, Shape: CursorBar},
			Mouse:  MouseButtons, Scroll: Scroll{Offset: 3, Total: 9},
			Selection: Selection{Active: true, StartX: 1, EndX: 2, EndY: 1},
		},
		Cells: []Cell{
			{Text: "h", Fg: Color{Kind: ColorIndexed, A: 2}, Attrs: AttrBold}, {Text: "i"}, blank(), blank(),
			{Text: "世", Bg: red, Attrs: AttrWide | AttrUnderline,
				Underline: UnderlineCurly, UnderlineColor: red}, blank(), {Text: "é", Attrs: AttrItalic}, blank(),
		},
	}
}

func exampleDelta() *Screen {
	return &Screen{
		Pane: "p-1", Revision: 6, Base: 5, Delta: true, Cols: 4, Rows: 2, Status: Status{Cursor: Cursor{X: 3, Y: 1}},
		Lines: []Line{{Y: 1, Cells: []Cell{{Text: "x"}, blank(), blank(), {Text: "!", Attrs: AttrInverse}}}},
	}
}

func TestScreenExamples(t *testing.T) {
	for name, s := range map[string]*Screen{"screen_full.hex": exampleFull(), "screen_delta.hex": exampleDelta()} {
		payload, err := EncodeScreen(s)
		if err != nil {
			t.Fatal(name, err)
		}
		file := example(t, name, hexDump(frameBytes(t, FrameScreen, payload)))
		// The file is the reference: it must decode to the example.
		ft, p, err := ReadFrame(bytes.NewReader(unhex(t, file)))
		if err != nil || ft != FrameScreen {
			t.Fatal(name, ft, err)
		}
		got, err := DecodeScreen(p)
		if err != nil || !reflect.DeepEqual(got, s) {
			t.Errorf("%s: decoded %+v, err %v", name, got, err)
		}
	}
}

func TestViewAppliesDelta(t *testing.T) {
	var v View
	if err := v.Apply(exampleDelta()); !errors.Is(err, ErrGap) {
		t.Fatalf("delta on an empty view: %v", err)
	}
	if err := v.Apply(exampleFull()); err != nil {
		t.Fatal(err)
	}
	if err := v.Apply(exampleDelta()); err != nil {
		t.Fatal(err)
	}
	s := v.Screen()
	if s.Revision != 6 || s.Cells[4].Text != "x" || s.Cells[7].Text != "!" || s.Cells[0].Text != "h" || s.Cursor.X != 3 {
		t.Errorf("wrong result: %+v", s)
	}
	// The same delta again has a stale base: a gap, and the view is untouched.
	if err := v.Apply(exampleDelta()); !errors.Is(err, ErrGap) || v.Screen().Revision != 6 {
		t.Errorf("stale delta: %v", err)
	}
	resized := exampleFull()
	resized.Revision, resized.Cols, resized.Rows, resized.Cells = 7, 2, 2, make([]Cell, 4)
	_ = v.Apply(resized)
	d := exampleDelta()
	d.Base, d.Revision = 7, 8
	if err := v.Apply(d); !errors.Is(err, ErrGap) {
		t.Errorf("delta of another size: %v", err)
	}
}

func TestDiff(t *testing.T) {
	a := exampleFull()
	b := exampleFull()
	b.Revision = 6
	b.Cells[5] = Cell{Text: "z"}
	d := Diff(a, b)
	if !d.Delta || d.Base != 5 || len(d.Lines) != 1 || d.Lines[0].Y != 1 {
		t.Fatalf("diff: %+v", d)
	}
	var v View
	_ = v.Apply(a)
	if err := v.Apply(d); err != nil || !reflect.DeepEqual(v.Screen().Cells, b.Cells) {
		t.Fatalf("apply: %v", err)
	}
	if Diff(nil, b) != b || Diff(b, b) != b {
		t.Error("expected a full screen without a usable base")
	}
}

func TestEncodeScreenRefuses(t *testing.T) {
	mut := map[string]func(*Screen){
		"no pane":       func(s *Screen) { s.Pane = "" },
		"revision 0":    func(s *Screen) { s.Revision = 0 },
		"too wide":      func(s *Screen) { s.Cols = MaxDim + 1 },
		"cursor out":    func(s *Screen) { s.Cursor.X = 4 },
		"cell count":    func(s *Screen) { s.Cells = s.Cells[1:] },
		"long text":     func(s *Screen) { s.Cells[0].Text = repeat("a", MaxCellText+1) },
		"bad utf8":      func(s *Screen) { s.Cells[0].Text = "\xff" },
		"unknown attr":  func(s *Screen) { s.Cells[0].Attrs = 1 << 12 },
		"color kind":    func(s *Screen) { s.Cells[0].Fg.Kind = 9 },
		"base on full":  func(s *Screen) { s.Base = 1 },
		"huge screen":   func(s *Screen) { s.Cols, s.Rows, s.Cells = 1000, 1000, make([]Cell, 1_000_000) },
		"cursor shape":  func(s *Screen) { s.Cursor.Shape = CursorDefault + 1 },
		"mouse mode":    func(s *Screen) { s.Mouse = MouseMotion + 1 },
		"scroll offset": func(s *Screen) { s.Scroll.Offset = 10 },
		"selection out": func(s *Screen) { s.Selection.EndY = 2 },
		"reversed":      func(s *Screen) { s.Selection = Selection{Active: true, StartX: 1} },
		"stray range":   func(s *Screen) { s.Selection.Active = false },
		"underline":     func(s *Screen) { s.Cells[0].Attrs |= AttrUnderline },
		"stray style":   func(s *Screen) { s.Cells[0].Underline = UnderlineSingle },
		"delta no base": func(s *Screen) { s.Delta, s.Base, s.Cells = true, 5, nil },
	}
	for name, f := range mut {
		s := exampleFull()
		f(s)
		if _, err := EncodeScreen(s); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestDecodeScreenRefuses(t *testing.T) {
	good, _ := EncodeScreen(exampleFull())
	for name, in := range map[string][]byte{
		"empty":     nil,
		"kind 0":    append([]byte{0}, good[1:]...),
		"kind 3":    append([]byte{3}, good[1:]...),
		"truncated": good[:len(good)-1],
		"trailing":  append(append([]byte{}, good...), 0),
		"header":    good[:10],
	} {
		if _, err := DecodeScreen(in); !errors.Is(err, ErrBadScreen) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A header that announces 4096x4096 cells with no data must fail before allocating them.
	huge := append([]byte{}, good[:1+1+3+8+8]...)
	huge = append(huge, 0x10, 0, 0x10, 0, 0, 0, 0, 0) // size and cursor position
	huge = append(huge, make([]byte, 1+1+4+4+1)...)   // the rest of the header
	if _, err := DecodeScreen(huge); !errors.Is(err, ErrBadScreen) {
		t.Errorf("announced size: %v", err)
	}
}
