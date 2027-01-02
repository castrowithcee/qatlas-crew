package files

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/treediff"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	treecompare "github.com/castrowithcee/qatlas-crew/internal/client/compare"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/diffview"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	doCompareWith = "compare"
	// The keys of the comparison beside those of a list.
	cmpRefresh = "r"
	cmpStop    = "x"
	// contentTime bounds reading the two files of a diff.
	contentTime = time.Minute
	// filterItem begins the target of a chip.
	filterItem = "filter:"
)

// cmpFilters are the chips, chosen with the number keys and by left and right.
var cmpFilters = []struct {
	name   string
	states []treediff.State
}{
	{"changes", []treediff.State{treediff.Maybe, treediff.Different, treediff.OnlyLeft, treediff.OnlyRight, treediff.Unread}},
	{"different", []treediff.State{treediff.Different}},
	{"only left", []treediff.State{treediff.OnlyLeft}},
	{"only right", []treediff.State{treediff.OnlyRight}},
	{"same", []treediff.State{treediff.Same}},
}

// comparing is a comparison of two folders or files that shows in place of the list.
type comparing struct {
	run         *treecompare.Comparison
	left, right transfer.Place
	ctx         context.Context // ends with the comparison, also for reading files
	cancel      context.CancelFunc
	filter      int
	at, top     int  // the marked entry and the first one that shows
	rows        int  // of the last drawing
	told        bool // that a server is too old
	note        string
	asked       int // counts the files read, so that a late answer is dropped
}

type compareMsg struct {
	at   []api.FilesAt
	file bool
}

type comparedMsg struct{ c *comparing }

type contentMsg struct {
	c     *comparing
	asked int
	diff  diffview.Compared
	note  string // why there is no diff
}

func startComparing(left, right transfer.Place) *comparing {
	ctx, cancel := context.WithCancel(context.Background())
	return &comparing{run: treecompare.Start(left, right), left: left, right: right, ctx: ctx, cancel: cancel}
}

// wait brings a message once the comparison stands differently, or nothing once it no longer shows.
func (c *comparing) wait() tea.Cmd {
	wake := c.run.Wake()
	return func() tea.Msg {
		select {
		case <-wake:
			return comparedMsg{c}
		case <-c.ctx.Done():
			return nil
		}
	}
}

// stopCmd ends the comparison, which waits a moment.
func (c *comparing) stopCmd() tea.Cmd {
	return func() tea.Msg {
		c.run.Stop()
		return nil
	}
}

func (c *comparing) total() (n int) {
	counts := c.run.Status().Counts
	for _, s := range cmpFilters[c.filter].states {
		n += counts[s]
	}
	return n
}

func (c *comparing) move(to int) {
	c.at, c.note = max(min(to, c.total()-1), 0), ""
	c.top = max(min(c.top, c.at), c.at-c.rows+1, 0)
}

// entry is the marked one.
func (c *comparing) entry() (treediff.Entry, bool) {
	some, _ := c.run.Entries(c.at+1, cmpFilters[c.filter].states...)
	if c.at >= len(some) {
		return treediff.Entry{}, false
	}
	return some[c.at], true
}

func (c *comparing) choose(filter int) {
	n := len(cmpFilters)
	c.filter, c.at, c.top, c.note = (filter+n)%n, 0, 0, ""
}

func (a *Area) startCompare(msg ui.CompareStarted) {
	p := a.at
	a.endCompare(p)
	a.closeFind(p)
	p.pick, p.grep = nil, nil
	p.unselect()
	p.cmp = startComparing(msg.Left, msg.Right)
	a.cmds = append(a.cmds, p.cmp.wait())
}

// endCompare goes back to the list and stops the comparison.
func (a *Area) endCompare(p *place) {
	if p.cmp == nil {
		return
	}
	p.cmp.cancel()
	a.cmds = append(a.cmds, p.cmp.stopCmd())
	p.cmp = nil
}

// Close implements ui.Closer.
func (a *Area) Close() tea.Cmd {
	a.endWork(a.at)
	c := a.at.cmp
	if c == nil {
		return nil
	}
	a.at.cmp = nil
	c.cancel()
	return c.stopCmd()
}

// compared takes a change of the comparison.
func (a *Area) compared(msg comparedMsg) {
	if msg.c != a.at.cmp {
		return
	}
	status := msg.c.run.Status()
	if !status.State.Over() {
		a.cmds = append(a.cmds, msg.c.wait())
		return
	}
	var side *treecompare.Error
	if !msg.c.told && errors.As(status.Err, &side) && errors.Is(status.Err, treecompare.ErrOutdated) {
		msg.c.told = true
		a.host.CompareOutdated(side.Machine)
	}
}

// compareProblem says why a side could not be compared or read. Parts of it are untrusted.
func compareProblem(err error) string {
	var side *treecompare.Error
	switch {
	case !errors.As(err, &side):
		return reason(err)
	case errors.Is(err, treecompare.ErrOutdated):
		return "the server of " + side.Name + " cannot compare files yet"
	case errors.Is(err, transfer.ErrLost):
		return "the connection to " + side.Name + " has ended"
	}
	return side.Name + ": " + reason(side.Err)
}

func (a *Area) cmpKey(p *place, msg tea.KeyPressMsg) {
	c := p.cmp
	switch key := msg.String(); {
	case a.keys.Is(msg, tui.ActionBack, tui.InputNavigation):
		a.endCompare(p)
	case key == cmpRefresh:
		filter := c.filter
		a.startCompare(ui.CompareStarted{Left: c.left, Right: c.right})
		p.cmp.filter = filter
	case key == cmpStop:
		a.cmds = append(a.cmds, c.stopCmd())
	case msg.Code == tea.KeyEnter:
		a.openDifference(c)
	case msg.Code == tea.KeyLeft:
		c.choose(c.filter - 1)
	case msg.Code == tea.KeyRight, msg.Code == tea.KeyTab:
		c.choose(c.filter + 1)
	default:
		if i, err := strconv.Atoi(key); err == nil && i >= 1 && i <= len(cmpFilters) {
			c.choose(i - 1)
		}
		c.moveKey(msg.Code)
	}
}

// moveKey takes the keys that move in the entries.
func (c *comparing) moveKey(code rune) {
	page := max(c.rows-1, 1)
	switch code {
	case tea.KeyUp:
		c.move(c.at - 1)
	case tea.KeyDown:
		c.move(c.at + 1)
	case tea.KeyPgUp:
		c.move(c.at - page)
	case tea.KeyPgDown:
		c.move(c.at + page)
	case tea.KeyHome:
		c.move(0)
	case tea.KeyEnd:
		c.move(c.total() - 1)
	}
}

// cmpClick marks the entry under the pointer and shows its diff.
func (a *Area) cmpClick(c *comparing, r tui.MouseResult) {
	if name, ok := strings.CutPrefix(r.Item, filterItem); ok {
		if i, err := strconv.Atoi(name); err == nil {
			c.choose(i)
		}
		return
	}
	if i, err := strconv.Atoi(r.Item); err == nil {
		c.move(i)
		a.openDifference(c)
	}
}

// headButtons are the actions above a comparison, beside the way back.
func (c *comparing) headButtons() []look.Action {
	if !c.run.Status().State.Over() {
		return []look.Action{{Key: cmpStop, Label: "Stop", Desc: "End the comparison"}}
	}
	return []look.Action{{Key: cmpRefresh, Label: "Refresh", Desc: "Compare again"}}
}

// openDifference reads both files of the marked entry and shows how they differ in the tab for diffs.
func (a *Area) openDifference(c *comparing) {
	e, ok := c.entry()
	if !ok || e.State != treediff.Different {
		return
	}
	if !e.Files() {
		c.note = "Only two files can be shown side by side."
		return
	}
	c.asked++
	c.note = "Reading " + e.Path + "…"
	asked, run, ctx := c.asked, c.run, c.ctx
	shown := diffview.Compared{Name: e.Path, Left: c.sideName(treediff.Left, e.Path), Right: c.sideName(treediff.Right, e.Path)}
	a.cmds = append(a.cmds, func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, contentTime)
		defer cancel()
		var data [2][]byte
		for side := range data {
			got, err := run.Content(ctx, side, e.Path)
			if err != nil {
				return contentMsg{c: c, asked: asked, note: "Not shown: " + compareProblem(err) + "."}
			}
			data[side] = got
		}
		var note string
		shown.Diff, note = diffOf(e.Path, data[0], data[1])
		return contentMsg{c: c, asked: asked, diff: shown, note: note}
	})
}

// sideName says which file of which machine a side of an entry is.
func (c *comparing) sideName(side int, name string) string {
	place := []transfer.Place{c.left, c.right}[side]
	at := place.At
	at.Path = c.run.PathOf(side, name)
	return place.Name + ":" + ui.FolderOf(at)
}

func (a *Area) contentRead(msg contentMsg) {
	c := a.at.cmp
	if c != msg.c || c.asked != msg.asked {
		return
	}
	c.note = msg.note
	if msg.note == "" {
		a.host.ShowDiff(msg.diff, true)
	}
}

// compareChoice compares the marked entry, or the shown folder without one.
func compareChoice(t target) ui.Choice {
	at, file := t.at(), t.name != "" && t.kind != api.FileKindDir
	if t.name == "" {
		at.Path = keyOf(t.dir)
	}
	return ui.Choice{Label: "Compare with...", Msg: compareMsg{[]api.FilesAt{at}, file}}
}

// compareSelected compares two selected entries with each other, or one with what is chosen next.
func (a *Area) compareSelected(p *place) {
	b := p.picked()
	if !a.refused(p, p.holdsArchived(b)) && a.usable(b) && len(b.entries) <= 2 {
		a.host.Compare(b.at(), len(b.entries) == 1 && b.entries[0].kind != api.FileKindDir)
	}
}
