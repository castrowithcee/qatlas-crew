package vt

import "testing"

// A program that has set no cursor shape leaves that of the user's terminal.
func TestCursorShapeOfTheTerminal(t *testing.T) {
	e, err := New(20, 5)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	want := func(e *Emulator, step string, shape CursorShape) {
		t.Helper()
		s, err := e.Screen()
		if err != nil {
			t.Fatal(err)
		}
		if s.Cursor.Shape != shape {
			t.Errorf("%s: shape %d, want %d", step, s.Cursor.Shape, shape)
		}
	}
	restore := func() *Emulator {
		t.Helper()
		saved, err := e.Save()
		if err != nil {
			t.Fatal(err)
		}
		state, err := saved.Encode(1 << 20)
		if err != nil {
			t.Fatal(err)
		}
		r, _, err := Restore(state)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(r.Close)
		return r
	}
	want(e, "new", CursorDefault)
	restored := restore()
	want(restored, "restored", CursorDefault)
	restored.Write([]byte("\x1b[5 q\x1b[0 q"))
	want(restored, "restored, reset", CursorDefault)

	e.Write([]byte("\x1b[5 q"))
	want(e, "bar", CursorBar)
	restored = restore()
	want(restored, "restored bar", CursorBar)
	restored.Write([]byte("\x1b[0 q"))
	want(restored, "restored bar, reset", CursorDefault)
	e.Write([]byte("\x1b[0 q"))
	want(e, "DECSCUSR 0", CursorDefault)
	e.Write([]byte("\x1b[2 q"))
	want(e, "block", CursorBlock)
	e.Write([]byte("\x1bc"))
	want(e, "RIS", CursorDefault)
}
