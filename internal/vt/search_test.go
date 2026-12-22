package vt

import (
	"reflect"
	"testing"
)

func wantMatches(t testing.TB, e *Emulator, needle string, want ...Match) {
	t.Helper()
	got := e.Search(needle)
	if len(got) != len(want) || len(got) > 0 && !reflect.DeepEqual(got, want) {
		t.Errorf("search %q: %v, want %v", needle, got, want)
	}
}

func matchOn(row, from, to int) Match { return Match{Pos{row, from}, Pos{row, to}} }

func TestSearchCaseMattersOnlyWithUpperCase(t *testing.T) {
	e := emulatorShowing(t, 20, 3, "Äpfel äpfel ÄPFEL")
	wantMatches(t, e, "äpfel", matchOn(0, 0, 4), matchOn(0, 6, 10), matchOn(0, 12, 16))
	wantMatches(t, e, "Äpfel", matchOn(0, 0, 4))
}

func TestSearchFindsCellsBehindWideCharacters(t *testing.T) {
	e := emulatorShowing(t, 20, 3, "界\U0001F600é x")
	wantMatches(t, e, "é x", matchOn(0, 4, 6))
}

func TestSearchCoversTheWholeScrollback(t *testing.T) {
	e := emulatorShowing(t, 10, 3, "needle\r\n"+numbered(0, 2000)+"a long needle")
	wantMatches(t, e, "needle", matchOn(0, 0, 5), Match{Pos{2001, 7}, Pos{2002, 2}})
	wantMatches(t, e, "")
	wantMatches(t, e, "absent")
	wantMatches(t, e, "needlea")
}

// Blank rows must not shift the rows the plain text is matched against.
func TestSearchAfterBlankRows(t *testing.T) {
	e := emulatorShowing(t, 10, 3, "\r\n\r\n\x1b[41m\x1b[K\x1b[0m\r\nx\r\n\r\n\r\n\r\ny")
	wantMatches(t, e, "x", matchOn(3, 0, 0))
	wantMatches(t, e, "y", matchOn(7, 0, 0))
}
