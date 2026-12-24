package state

import "testing"

func TestBackgroundDecidesNoSize(t *testing.T) {
	s, _, a, b, _, other := place(t)
	_, tab, err := s.FindPane(a)
	mustOK(t, err)
	size := func(what string, cols, rows int) {
		t.Helper()
		mustOK(t, s.Validate())
		if tab.Cols != cols || tab.Rows != rows {
			t.Errorf("%s: %dx%d, want %dx%d", what, tab.Cols, tab.Rows, cols, rows)
		}
	}
	mustOK(t, s.Join("early", 200, 60))
	size("a client that starts in the background", DefaultCols, DefaultRows)
	mustOK(t, s.Attach("x", 100, 30))
	mustOK(t, s.FocusPane("x", b))
	mustOK(t, s.SetCell("x", Cell{Width: 9, Height: 18}))
	mustOK(t, s.Behind("x"))
	mustOK(t, s.SetSize("x", 50, 10))
	mustOK(t, s.SetCell("x", Cell{Width: 5, Height: 5}))
	size("nobody in the foreground", 100, 30)
	if tab.Cell() != (Cell{Width: 9, Height: 18}) {
		t.Errorf("cell %+v", tab.Cell())
	}
	mustOK(t, s.Attach("y", 90, 20))
	size("another client", 90, 20)
	mustOK(t, s.Detach("y"))
	size("the last one in the foreground left", 90, 20)

	// Back where it was, with the size it has now. The other one has never been
	// anywhere, so it goes where the last one is.
	mustOK(t, s.Attach("z", 90, 20))
	mustOK(t, s.FocusPane("z", other))
	mustOK(t, s.Front("x"))
	mustOK(t, s.Touch("x"))
	focused(t, s, "x", b)
	size("back", 50, 10)
	mustOK(t, s.Touch("z"))
	mustOK(t, s.Front("early"))
	focused(t, s, "early", other)
}

func TestPlaceInTheBackgroundOutlivesItsPane(t *testing.T) {
	s, _, a, b, _, _ := place(t)
	mustOK(t, s.Attach("x", 80, 24))
	mustOK(t, s.FocusPane("x", a))
	mustOK(t, s.FocusPane("x", b))
	mustOK(t, s.Behind("x"))
	mustOK(t, s.ClosePane(b))
	mustOK(t, s.Front("x"))
	focused(t, s, "x", a)
}
