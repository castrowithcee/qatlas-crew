package git

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// pull drags with the left button from x, y over the given cells and lets go at the last one.
func (f *fixture) pull(x, y int, to ...[2]int) {
	f.t.Helper()
	f.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y}) // its command waits for a long press
	for _, p := range to {
		f.send(tea.MouseMotionMsg{Button: tea.MouseLeft, X: p[0], Y: p[1]})
	}
	last := to[len(to)-1]
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: last[0], Y: last[1]})
}

// end is the cell of the last character of the first text that reads as label.
func (f *fixture) end(label string) (x, y int) {
	f.t.Helper()
	x, y = f.find(label)
	return x + utf8.RuneCountInString(label) - 1, y
}

func (f *fixture) copiedIs(want string) {
	f.t.Helper()
	if len(f.copies) == 0 || f.copies[len(f.copies)-1] != want {
		f.t.Fatalf("copied %q, want %q\n%s", f.copies, want, strings.Join(f.screen(), "\n"))
	}
	f.copies = nil
}

func (f *fixture) drag(from, to string) {
	f.t.Helper()
	x, y := f.find(from)
	tx, ty := f.end(to)
	f.pull(x, y, [2]int{tx, ty})
}

// marked reports that the cell of the screen has the look of selected text.
func (f *fixture) marked(x, y int) bool {
	lines := strings.Split(f.model.View().Content, "\n")
	cells := uv.NewScreenBuffer(f.area.drawn*2, 1)
	uv.NewStyledString(lines[y]).Draw(cells, cells.Bounds())
	want := look.Current().Selected
	if ground := look.Current().Ground; want.Bg == nil { // what the theme paints below it
		want.Fg, want.Bg = ground.Fg, ground.Bg
	}
	return cells.CellAt(x, 0).Style.String() == want.String()
}

// guide opens the diff of docs/guide.md, where lines can be picked.
func guide(t *testing.T, width int, lines ...string) *fixture {
	t.Helper()
	d := staged()
	d.byName[""].diffs["docs/guide.md"] = api.GitDiff{Hunks: []api.GitHunk{hunk(1, lines...)}}
	f := opened(t, width, 24, d)
	f.click("M docs/guide.md")
	return f
}

func TestDragOverDiffTextCopiesAndTheNumbersMark(t *testing.T) {
	f := guide(t, 120, "-alpha one", "+beta 界界", "+\tgamma \u202e")
	f.drag("alpha", `gamma \u202e`)
	f.copiedIs("alpha one\nbeta 界界\n    gamma \\u202e")
	if marks := f.changes().diff.Marks(); len(marks) != 0 {
		t.Fatalf("a drag over text marked %v", marks)
	}
	bx, by := f.find("界界")
	f.pull(bx+1, by, [2]int{bx + 2, by}) // the second half of a wide character counts as it
	f.copiedIs("界界")

	x, y := f.find("alpha")
	f.pull(x-4, y, [2]int{x + 2, y + 1}) // from the numbers
	if marks := f.changes().diff.Marks(); len(marks) != 2 || len(f.copies) != 0 {
		t.Fatalf("marks %v, copied %q", marks, f.copies)
	}
	f.click("beta") // a click without a drag still takes a line back
	if marks := f.changes().diff.Marks(); len(marks) != 1 {
		t.Errorf("after a click: %v", marks)
	}
	f.click("beta")
	if len(f.copies) != 0 {
		t.Errorf("a double click picks here and copies nothing: %q", f.copies)
	}
}

func TestSideBySideSelectionStaysInItsHalf(t *testing.T) {
	f := guide(t, 200, " same", "-old one", "-old two", "+new one", "+new two", "+new three")
	if !f.changes().diff.Split() {
		t.Fatal("not side by side")
	}
	x, y := f.find("old one")
	f.pull(x, y, [2]int{199, y + 2})
	f.copiedIs("old one\nold two")
	x, y = f.find("new one")
	f.pull(x, y, [2]int{x + 8, y + 2})
	f.copiedIs("new one\nnew two\nnew three")
}

func TestHeadsNotesAndSidewaysAreNotCopied(t *testing.T) {
	d := staged()
	long := "start " + strings.Repeat("x", 150)
	h := hunk(1, "+"+long, "+short")
	h.NoBreak = []int{1}
	d.byName[""].diffs["docs/guide.md"] = api.GitDiff{Hunks: []api.GitHunk{h, hunk(40, "+later")}}
	f := opened(t, 120, 24, d)
	f.click("M docs/guide.md")
	x, y := f.find("start")
	f.pull(x, y, [2]int{119, y + 3})
	f.copiedIs(long + "\nshort\nlater")
}

func TestDragBeyondTheDiffScrolls(t *testing.T) {
	var lines, want []string
	for i := range 60 {
		lines, want = append(lines, fmt.Sprintf("+row %02d", i)), append(want, fmt.Sprintf("row %02d", i))
	}
	f := guide(t, 120, lines...)
	x, y := f.find("row 00")
	f.pull(x, y, [2]int{x + 10, 23})
	f.copiedIs(strings.Join(want, "\n"))
}

func TestANewDiffDropsTheSelection(t *testing.T) {
	f := guide(t, 120, "+alpha")
	withoutCopyOnSelect(f)
	f.drag("alpha", "alpha")
	if f.area.SelectedText() != "alpha" {
		t.Fatalf("kept %q", f.area.SelectedText())
	}
	f.send(tea.MouseMotionMsg{}) // away from the line, which the pointer lights too
	x, y := f.find("alpha")
	if !f.marked(x, y) || !f.marked(x+4, y) || f.marked(x-1, y) || f.marked(x+5, y) {
		t.Error("the selected text and only it is marked")
	}
	f.disk.set(func() {
		r := f.disk.byName[""]
		r.diffs["docs/guide.md"] = api.GitDiff{Hunks: []api.GitHunk{hunk(1, "+other")}}
		r.stamp++
	})
	f.refresh()
	f.see("other")
	f.press(tea.Key{Code: 'c', Mod: tea.ModCtrl})
	if f.area.SelectedText() != "" || len(f.copies) != 0 {
		t.Errorf("copied %q, kept %q", f.copies, f.area.SelectedText())
	}
}

func withoutCopyOnSelect(f *fixture) {
	f.side.Mouse = func() config.Mouse {
		m := config.DefaultMouse()
		m.CopyOnSelect = false
		return m
	}
}

// commitView opens the newest commit of a history.
func commitView(t *testing.T, width int, body string) *fixture {
	t.Helper()
	d := demo()
	d.commits, d.body = 3, body
	f := opened(t, width, 24, d)
	f.press(letter('2'))
	f.press(enter)
	return f
}

func TestCommitDiffAndMessageAreSelected(t *testing.T) {
	f := commitView(t, 120, "")
	x, y := f.find("in main.go")
	f.pull(x-5, y, [2]int{x + 20, y + 1}) // nothing can be marked here, the numbers select too
	f.copiedIs("in main.go\nmore")
	f.drag("Why", `\u202e.`)
	f.copiedIs("Why it was done,\nin two lines \\u202e.")
	f.drag("0000003 2", "Ada Example")
	f.copiedIs("0000003 2026-01-04 Ada Example")
	f.drag("M main.go", "new.md")
	f.copiedIs("main.go\ndocs/old.md -> docs/new.md")

	x, y = f.find("done")
	f.tap(x+1, y)
	f.tap(x+1, y)
	f.copiedIs("done")
	x, y = f.find("more")
	f.tap(x+1, y)
	f.tap(x+1, y)
	f.copiedIs("more")
}

func (f *fixture) tap(x, y int) {
	f.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
}

func TestWrappedMessageCopiesAsOneLineAndKeeps(t *testing.T) {
	long := strings.Repeat("lorem ipsum ", 9) + "end"
	f := commitView(t, 120, long)
	withoutCopyOnSelect(f)
	f.drag("lorem", "end")
	if len(f.copies) != 0 {
		t.Fatalf("letting go copied %q", f.copies)
	}
	f.press(tea.Key{Code: 'c', Mod: tea.ModCtrl})
	f.copiedIs(long)
	f.click("lorem") // a click drops it
	if f.area.SelectedText() != "" {
		t.Errorf("kept %q", f.area.SelectedText())
	}
	f.drag("lorem", "end")
	f.press(esc) // back to the commits
	if f.area.SelectedText() != "" {
		t.Errorf("kept after leaving: %q", f.area.SelectedText())
	}
}

func TestOutputOfGitIsSelected(t *testing.T) {
	d := branched()
	d.job = api.GitJob{Lines: []string{"error: rejected", "hint: fetch first"}, Done: true, Failed: true}
	f := opened(t, 120, 24, d)
	f.press(letter('3'))
	f.press(letter('P'))
	f.see("Push: failed", "hint: fetch first")
	f.drag("rejected", "hint: fetch")
	f.copiedIs("rejected\nhint: fetch")
	f.see("Push: failed")
}
