package git

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// barRows finds the column that holds a scroll bar and its rows.
func (f *fixture) barRows() (x, top, bottom int) {
	f.t.Helper()
	top = -1
	lines := f.screen()
	for y, line := range lines {
		r := []rune(line)
		for i := 20; i < len(r); i++ {
			if r[i] == '▐' || r[i] == '▕' && i == x && top >= 0 {
				if top < 0 {
					x, top = i, y
				}
				bottom = y
				break
			}
		}
	}
	if top < 0 {
		f.t.Fatalf("no scroll bar\n%s", strings.Join(lines, "\n"))
	}
	return x, top, bottom
}

func (f *fixture) dragBar(x, from, to int) {
	f.t.Helper()
	f.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: from})
	f.send(tea.MouseMotionMsg{Button: tea.MouseLeft, X: x, Y: from + 1})
	f.send(tea.MouseMotionMsg{Button: tea.MouseLeft, X: x, Y: to})
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: to})
	f.settle()
}

func (f *fixture) tapAt(x, y int) {
	f.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.settle()
}

// scrolls drags the bar to both ends, clicks beside the thumb and turns the
// wheel.
func (f *fixture) scrolls(first, last string) {
	f.t.Helper()
	x, top, bottom := f.barRows()
	f.dragBar(x, top, bottom+5)
	f.see(last)
	f.gone(first)
	f.dragBar(x, bottom, 0)
	f.see(first)
	f.tapAt(x, bottom)
	f.see(last)
	f.tapAt(x, top)
	f.see(first)
	for range 4 {
		f.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: x - 2, Y: top + 1})
	}
	f.settle()
	f.gone(first)
}

func longRepo() *disk {
	d := newDisk()
	for i := range 40 {
		name := "file" + strconv.Itoa(100+i)
		d.byName[""].changes = append(d.byName[""].changes, api.GitChange{Path: name, Tree: "M"})
		d.byName[""].diffs[name] = api.GitDiff{}
		d.branches = append(d.branches, api.GitBranch{Name: "topic" + strconv.Itoa(100+i)})
		d.stashes = append(d.stashes, api.GitStash{Ref: fmt.Sprint(i), Message: "stash" + strconv.Itoa(100+i)})
	}
	d.commits = 40
	return d
}

func TestScrollBarsOfTheLists(t *testing.T) {
	f := opened(t, 110, 20, longRepo())
	f.scrolls("M file100", "M file139")
	f.press(letter('2'))
	f.scrolls("Commit number 40", "Commit number 1 ")
	f.press(letter('3'))
	f.scrolls("topic100", "topic139")
	f.press(letter('4'))
	f.scrolls("stash100", "stash139")
}

func TestScrollBarsOfACommitAndOfOutput(t *testing.T) {
	d := longRepo()
	f := opened(t, 110, 9, d)
	f.press(letter('2'))
	f.press(enter)
	x, top, bottom := f.barRows()
	list := &f.area.current().(*history).commit.list
	f.dragBar(x, top, bottom+5)
	if list.top != list.total-list.rows || list.top == 0 {
		t.Fatalf("top %d of %d, %d rows", list.top, list.total, list.rows)
	}
	f.dragBar(x, bottom, 0)
	if list.top != 0 {
		t.Fatalf("top %d", list.top)
	}

	j := &job{title: "Fetch"}
	for i := range 60 {
		j.add([]string{"out" + strconv.Itoa(100+i)})
	}
	f.area.at.job = j
	f.send(tea.WindowSizeMsg{Width: 110, Height: 20})
	f.scrolls("out100", "out159")
}
