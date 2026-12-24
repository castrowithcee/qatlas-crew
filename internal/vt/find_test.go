package vt

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// chunks makes searches go rows at a time.
func chunks(t *testing.T, rows int) {
	old := chunkRows
	chunkRows = rows
	t.Cleanup(func() { chunkRows = old })
}

func TestSearchInChunksFindsTheSame(t *testing.T) {
	e := emulatorShowing(t, 10, 3, "\r\n\r\nneedle\r\n\x1b[41m\x1b[K\x1b[0m\r\n"+
		"a long needle that wraps needle\r\n\r\n界界界界needle\r\n"+numbered(0, 40)+"needle")
	want := e.Search("needle")
	if len(want) != 5 {
		t.Fatalf("%d matches: %v", len(want), want)
	}
	for rows := 1; rows <= 5; rows++ {
		chunks(t, rows)
		if got := e.Search("needle"); !reflect.DeepEqual(got, want) {
			t.Errorf("chunks of %d: %v, want %v", rows, got, want)
		}
	}
}

func wantHit(t *testing.T, e *Emulator, needle string, backward bool, index, total int, at Pos) {
	t.Helper()
	hit, ok := e.CopySearch(needle, backward)
	if !ok || hit.Index != index || hit.Total != total || hit.Start != at {
		t.Errorf("backward %v: %+v (%v), want %d/%d at %v", backward, hit, ok, index, total, at)
	}
}

func TestCopySearchCountsAFullScrollback(t *testing.T) {
	chunks(t, 7)
	e := emulatorShowing(t, 20, 3, strings.Repeat("hit\r\nmiss\r\n", 100))
	copyAt(t, e, Pos{0, 0})
	wantHit(t, e, "hit", false, 2, 100, Pos{2, 0})
	wantHit(t, e, "hit", false, 3, 100, Pos{4, 0})
	wantHit(t, e, "hit", true, 2, 100, Pos{2, 0})
	wantHit(t, e, "hit", true, 1, 100, Pos{0, 0})
	wantHit(t, e, "hit", true, 100, 100, Pos{198, 0})
	wantHit(t, e, "hit", false, 1, 100, Pos{0, 0})
}

func TestCopySearchStopsCountingAtTheLimit(t *testing.T) {
	e := emulatorShowing(t, 101, 3, strings.Repeat(strings.Repeat("x", 100)+"\r\n", 110))
	copyAt(t, e, Pos{0, 0})
	hit, ok := e.CopySearch("x", false)
	if !ok || hit.Index != 2 || hit.Total != MaxCount || !hit.More || hit.Start != (Pos{0, 1}) {
		t.Errorf("%+v (%v)", hit, ok)
	}
}

func TestPreparedSearchIsDroppedOrLeavesTheCursor(t *testing.T) {
	e := emulatorShowing(t, 20, 3, "one two one")
	copyAt(t, e, Pos{0, 0})
	run := e.PrepareCopySearch("one", false)
	e.ClearCopySearch()
	if hit, ok := run(); ok {
		t.Errorf("cleared, yet %+v", hit)
	}
	run = e.PrepareCopySearch("one", false)
	e.CopyStop()
	if hit, ok := run(); ok {
		t.Errorf("left, yet %+v", hit)
	}
}

// found lists the marked cells of the screen: m a match, C the current one.
func found(t *testing.T, e *Emulator) []string {
	t.Helper()
	s, err := e.Screen()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, line := range s.Lines {
		var b strings.Builder
		for _, c := range line {
			switch {
			case c.Attr&AttrCurrent != 0:
				b.WriteByte('C')
			case c.Attr&AttrFound != 0:
				b.WriteByte('m')
			default:
				b.WriteByte('.')
			}
		}
		out = append(out, b.String())
	}
	return out
}

func wantFound(t *testing.T, e *Emulator, want ...string) {
	t.Helper()
	if got := found(t, e); !slices.Equal(got, want) {
		t.Errorf("marked %q, want %q", got, want)
	}
}

func TestScreenMarksMatches(t *testing.T) {
	// A match over a soft wrap, one with wide characters and one that starts
	// above the screen.
	e := emulatorShowing(t, 6, 3, "xxxxab\r\n界ab\r\nxxxxxab")
	copyAt(t, e, Pos{0, 0})
	if _, ok := e.CopySearch("ab", false); !ok {
		t.Fatal("not found")
	}
	wantFound(t, e, "....CC", "..mm..", ".....m")
	e.SetScrollOffset(0)
	wantFound(t, e, "..mm..", ".....m", "m.....")
	wantHit(t, e, "ab", false, 2, 3, Pos{1, 2})
	wantFound(t, e, "..CC..", ".....m", "m.....")
	wantHit(t, e, "界a", true, 1, 1, Pos{1, 0})
	wantFound(t, e, "CCC...", "......", "......")
	e.ClearCopySearch()
	wantFound(t, e, "......", "......", "......")
}

func TestScreenListsRowsWhoseMarksWent(t *testing.T) {
	e := emulatorShowing(t, 10, 3, "ab")
	e.CopyStart()
	e.CopySearch("ab", false)
	found(t, e)
	e.CopyStop()
	s, err := e.Screen()
	if err != nil || !slices.Contains(s.Dirty, 0) || s.Lines[0][0].Attr != 0 {
		t.Errorf("dirty %v, attr %v, %v", s.Dirty, s.Lines[0][0].Attr, err)
	}
}
