package diffview

import (
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/highlight/code"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

func long(n int) Diff {
	lines := make([]Line, n)
	for i := range lines {
		lines[i] = Line{Sign: " -+"[i%3], Text: "x := " + strconv.Itoa(i) + " // number"}
	}
	return Diff{Name: "a.go", Hunks: []Hunk{{OldStart: 1, NewStart: 1, Lines: lines}}}
}

func TestScrollingCostsOnlyTheLinesOnTheScreen(t *testing.T) {
	for _, width := range []int{80, 140} {
		v := New(look.Styles(), code.New())
		v.Set(long(20_000))
		v.Draw(width, 30)
		v.drawn, v.colored, v.compared = 0, 0, 0
		const steps = 50
		for range steps {
			v.Scroll(3)
			v.Draw(width, 30)
		}
		sides := 1
		if v.Split() {
			sides = 2
		}
		if v.drawn > steps*30*sides {
			t.Errorf("width %d: %d lines formatted in %d drawings", width, v.drawn, steps)
		}
		if v.compared > steps*30*sides {
			t.Errorf("width %d: %d pairs compared in %d drawings", width, v.compared, steps)
		}
		if v.colored > 2*colorLines {
			t.Errorf("width %d: %d lines colored", width, v.colored)
		}
		v.Last()
		v.drawn, v.colored = 0, 0
		v.Draw(width, 30)
		if v.drawn > 30*sides || v.colored > 2*colorLines {
			t.Errorf("width %d: the end formatted %d and colored %d lines", width, v.drawn, v.colored)
		}
	}
}

func TestSidewaysScrollbarAndAnchor(t *testing.T) {
	v := New(look.Styles(), code.New())
	v.Set(long(100))
	first := ansi.Strip(strings.Join(v.Draw(40, 10), "\n"))
	if !strings.Contains(first, "▐") || !strings.Contains(first, "x := 0 // number") {
		t.Fatalf("no scrollbar or first line\n%s", first)
	}
	v.Sideways(1)
	if got := ansi.Strip(v.Draw(40, 10)[1]); strings.Contains(got, "x :=") || !strings.Contains(got, "mber") {
		t.Errorf("not moved to the side: %q", got)
	}
	v.First()
	v.Drag(9)
	if last := ansi.Strip(v.Draw(40, 10)[9]); !strings.Contains(last, "x := 99") {
		t.Errorf("thumb at the end shows %q", last)
	}
	v.Scroll(-30)
	top := ansi.Strip(v.Draw(140, 10)[0])
	v.Toggle()
	v.Toggle()
	if got := ansi.Strip(v.Draw(140, 10)[0]); got != top {
		t.Errorf("toggling twice moved from %q to %q", top, got)
	}
}
