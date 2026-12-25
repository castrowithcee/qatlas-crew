package files

import (
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// pull drags from one cell to another and lets go.
func (f *fixture) pull(x, y, toX, toY int) {
	f.t.Helper()
	f.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.send(tea.MouseMotionMsg{Button: tea.MouseLeft, X: toX, Y: toY})
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: toX, Y: toY})
}

func (f *fixture) copied_(want string) {
	f.t.Helper()
	if len(f.clips) == 0 || f.clips[len(f.clips)-1] != want {
		f.t.Fatalf("copied %q, want %q\n%s", f.clips, want, strings.Join(f.screen(), "\n"))
	}
	f.clips = nil
}

// viewing opens a file with these lines.
func viewing(t *testing.T, body string) *fixture {
	t.Helper()
	d := demo()
	d.files[key(d.root, "main.go")] = text(body)
	f := opened(t, 90, 20, d)
	f.open("main.go")
	return f
}

func TestDragInTheFileCopiesTheTextOnly(t *testing.T) {
	f := viewing(t, "alpha beta\n界界 wide\ngamma delta\n")
	x, y := f.at("alpha")
	gx, gy := f.at("gamma")
	f.pull(x+6, y, gx+4, gy)
	f.copied_("beta\n界界 wide\ngamma")
	f.pull(x+1, y+1, x+3, y+1) // the second half of a wide character counts as it
	f.copied_("界界")

	f.pull(x, y, x, y) // no motion, no selection
	if len(f.clips) != 0 {
		t.Errorf("a click copied %q", f.clips)
	}
}

func TestAWrappedLineCopiesAsOne(t *testing.T) {
	long := strings.Repeat("word ", 30) + "end"
	f := viewing(t, long+"\n")
	f.press(tea.Key{Code: 'w', Text: "w"})
	f.see("end")
	x, y := f.at("word")
	ex, ey := f.at("end")
	if ey == y {
		t.Fatalf("the line does not wrap\n%s", strings.Join(f.screen(), "\n"))
	}
	f.pull(x, y, ex+2, ey)
	f.copied_(long)
}

func TestDragBeyondTheFileScrolls(t *testing.T) {
	var body strings.Builder
	for i := range 60 {
		body.WriteString("line" + strconv.Itoa(100+i) + "\n")
	}
	f := viewing(t, body.String())
	x, y := f.at("line100")
	f.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.send(tea.MouseMotionMsg{Button: tea.MouseLeft, X: x + 1, Y: y})
	f.send(tea.MouseMotionMsg{Button: tea.MouseLeft, X: x + 6, Y: 25})
	f.gone("line100")
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x + 6, Y: 25})
	if len(f.clips) != 1 {
		t.Fatalf("copied %q", f.clips)
	}
	got := strings.Split(f.clips[0], "\n")
	if len(got) < 20 || got[0] != "line100" || got[len(got)-1] != "line"+strconv.Itoa(99+len(got)) {
		t.Errorf("copied %q", f.clips[0])
	}
}

func TestDoubleClickCopiesAWord(t *testing.T) {
	f := viewing(t, "alpha beta x\n")
	f.open("beta")
	f.copied_("beta")
	f.open("x")
	f.copied_("x")
}

func TestWithoutCopyOnSelectCtrlCCopiesTheFile(t *testing.T) {
	f := viewing(t, "alpha beta\n")
	f.side.Mouse = func() config.Mouse {
		m := config.DefaultMouse()
		m.CopyOnSelect = false
		return m
	}
	copy := tea.Key{Code: 'c', Mod: tea.ModCtrl}
	f.press(copy) // nothing selected, nothing happens
	x, y := f.at("alpha")
	f.pull(x, y, x+4, y)
	if len(f.clips) != 0 {
		t.Fatalf("letting go copied %q", f.clips)
	}
	f.press(copy)
	f.copied_("alpha")
	f.press(copy) // it stays
	f.copied_("alpha")
	if f.quit {
		t.Error("ctrl+c ended the program")
	}
}

func TestDragOverTheMatchesSelectsAndOpensNothing(t *testing.T) {
	d := demo()
	d.matches = api.FileMatches{Matches: []api.FileMatch{
		{Path: "main.go", Kind: api.FileKindFile, Line: 1, Text: "first needle"},
		{Path: "main.go", Kind: api.FileKindFile, Line: 2, Text: "second needle"},
	}}
	f := opened(t, 90, 20, d)
	f.press(tea.Key(look.Press(barFindText)))
	f.type_("needle")
	f.click("Search")
	x, y := f.at("main.go:1")
	ex, ey := f.at("second needle")
	f.requests()
	f.pull(x, y, ex+5, ey)
	f.copied_("main.go:1\tfirst needle\nmain.go:2\tsecond")
	f.see("main.go:2") // still the matches
}

func TestDragBeyondTheMatchesScrolls(t *testing.T) {
	d := demo()
	var want []string
	for i := range 40 {
		n := strconv.Itoa(100 + i)
		d.matches.Matches = append(d.matches.Matches,
			api.FileMatch{Path: "main.go", Kind: api.FileKindFile, Line: 100 + i, Text: "needle " + n})
		want = append(want, "main.go:"+n+"\tneedle "+n)
	}
	f := opened(t, 90, 20, d)
	f.press(tea.Key(look.Press(barFindText)))
	f.type_("needle")
	f.click("Search")
	x, y := f.at("main.go:100")
	f.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.send(tea.MouseMotionMsg{Button: tea.MouseLeft, X: x + 1, Y: y})
	for range 4 {
		f.model.Update(tea.MouseMotionMsg{Button: tea.MouseLeft, X: 89, Y: 25})
	}
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: 89, Y: 25})
	f.gone("main.go:100")
	got := strings.Split(f.clips[len(f.clips)-1], "\n")
	if len(got) < 25 || strings.Join(got, "\n") != strings.Join(want[:len(got)], "\n") {
		t.Errorf("copied %q", got)
	}

	// And back up, from the end of the last match shown.
	last := "needle " + strconv.Itoa(99+len(got))
	x, y = f.at(last)
	f.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x + len(last), Y: y})
	f.send(tea.MouseMotionMsg{Button: tea.MouseLeft, X: x, Y: y})
	for range 4 {
		f.model.Update(tea.MouseMotionMsg{Button: tea.MouseLeft, X: 26, Y: 0})
	}
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: 26, Y: 0})
	up := strings.Split(f.clips[len(f.clips)-1], "\n")
	if from := len(got) - len(up); len(up) < 20 || from < 0 || up[len(up)/2] != want[from+len(up)/2] ||
		up[1] != want[from+1] {
		t.Errorf("copied %q", up)
	}
}
