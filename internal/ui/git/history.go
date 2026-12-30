package git

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The buttons of the history.
const (
	buttonAllFiles = "all-files"
	buttonCurrent  = "current"
)

// The things its menus do.
const (
	actionCommit   = "commit"
	actionCopyHash = "hash"
)

// historyMsg turns to the history of a branch, of a file or of both.
type historyMsg struct {
	place             *place
	from, label, path string
}

// history is the view of the commits: a list and, once one is opened, what it
// changes.
type history struct {
	a    *Area
	at   *place
	repo string

	base    *commits // of the checked out commit, all files
	log     *commits // the one on the screen
	commit  *commit  // nil while the list is shown
	reading bool     // a commit is asked for right now

	wide bool
	top  int // the first line of the view

	picking bool   // two commits are being chosen to compare
	first   string // the first of them, "" before it is chosen
}

func (a *Area) newHistory(p *place, repo string) view {
	h := &history{a: a, at: p, repo: repo, base: &commits{}}
	h.log = h.base
	return h
}

func (a *Area) showHistory(msg historyMsg) {
	if msg.place != a.at {
		return
	}
	for i, v := range a.at.views {
		if h, ok := v.(*history); ok {
			h.open(msg.from, msg.label, msg.path)
			a.turn(i)
		}
	}
}

// open shows the history from a branch and of a file, from the top.
func (h *history) open(from, label, path string) {
	h.commit, h.picking = nil, false
	h.log = h.base
	if from != "" || path != "" {
		h.log = &commits{from: from, label: label, path: path}
	}
}

func (h *history) name() string { return "History" }

func (h *history) gitAt() api.GitAt { return api.GitAt{Space: h.at.tab, Repo: h.repo} }

func (h *history) refresh() {
	if h.commit != nil {
		h.commit.refresh()
		return
	}
	h.check(h.log)
	h.pump()
}

func (h *history) take(msg tea.Msg) {
	m, ok := msg.(action)
	if !ok || m.view != h {
		return
	}
	switch m.do {
	case actionCopy, actionCopyHash:
		h.a.host.CopyPath(m.path)
	case actionBlame:
		h.a.blame(h.repo, m.path)
	case actionCommit:
		h.picking = false
		h.enter()
	case actionShow:
		if h.commit != nil {
			h.commit.openDiff()
		}
	default:
		h.press(m.do)
	}
}

// enter opens the selected commit.
func (h *history) enter() {
	if h.picking {
		h.pickCommit()
	} else if l := h.log; l.sel < len(l.all) && h.a.apart {
		h.a.hand(h.choice(), true)
	} else if l.sel < len(l.all) {
		h.commit = h.newCommit(l.all[l.sel])
		h.commit.refresh()
	}
}

// choice is the selected commit, for the tab for diffs.
func (h *history) choice() chosen {
	info := h.log.all[h.log.sel]
	return h.a.choice(h.repo, key{commit: info.ID}, info)
}

func (h *history) draw(g *page, focused bool) {
	h.wide, h.top = g.width >= wideFrom, len(g.lines)
	if h.commit != nil {
		h.commit.draw(g, focused)
		return
	}
	l := h.log
	if l.from != "" {
		g.text(h.a.styles, tui.StyleTitle, "Branch: "+l.label)
	}
	if l.path != "" {
		g.text(h.a.styles, tui.StyleTitle, "File: "+l.path)
	}
	if h.picking {
		g.text(h.a.styles, tui.StyleTitle, h.pickPrompt())
	}
	if l.err != "" {
		g.text(h.a.styles, tui.StyleWarn, "Could not read the history: "+l.err)
	}
	switch {
	case !l.loaded && l.err == "":
		g.text(h.a.styles, tui.StyleHint, "Loading…")
	case l.loaded && len(l.all) == 0:
		g.text(h.a.styles, tui.StyleHint, "No commits.")
	default:
		h.drawList(g, focused)
	}
}

func (h *history) drawList(g *page, focused bool) {
	l := h.log
	height := 1
	if !h.wide {
		height = 2
	}
	l.list.lay(g, len(l.all), height)
	g.entries(h.a.styles, &l.list, func() {
		for i := l.list.top; i < len(l.all) && g.room() > 0; i++ {
			h.drawCommit(g, l.all[i], i == l.sel, focused)
		}
		if l.more && g.room() > 0 {
			g.text(h.a.styles, tui.StyleHint, "  Loading more…")
		}
	}, h.pump)
}

func (h *history) drawCommit(g *page, c api.GitCommit, selected, focused bool) {
	st := look.Current().Commit(selected)
	line := h.a.headSpans(c, st)
	author := &line[len(line)-1]
	author.text = tui.Pad(h.a.styles.Truncate(author.text, 14), 14)
	if h.wide {
		line = append(line, span{" ", st.Text})
		h.a.spanRow(g, append(line, titleSpans(c, st)...), selected, focused)
		return
	}
	h.a.spanRow(g, line, selected, focused)
	if g.room() > 0 {
		title := titleSpans(c, look.Current().Commit(false))
		g.lines = append(g.lines, "    "+render(h.a.styles, title, max(g.width-4, 0)))
	}
}

// headSpans are the hash, the date and the author of c.
func (a *Area) headSpans(c api.GitCommit, st look.CommitStyles) []span {
	return []span{
		{tui.Escape(short(c.ID)), st.Hash}, {" ", st.Text}, {a.date(c.When), st.Date}, {" ", st.Text},
		{tui.Escape(c.Author), st.Author},
	}
}

// titleSpans are the branches and tags on c and its subject.
func titleSpans(c api.GitCommit, st look.CommitStyles) (all []span) {
	for _, ref := range refSpans(c, st) {
		all = append(all, ref, span{" ", st.Text})
	}
	return append(all, subjectSpans(tui.Escape(c.Subject), c.Merge, st)...)
}

func short(id string) string { return id[:min(len(id), 7)] }

func (h *history) key(msg tea.KeyPressMsg) (done bool) {
	s := msg.String()
	if h.commit != nil {
		return h.commit.key(s)
	}
	l := h.log
	by, moves := step(s, l.list.rows, len(l.all))
	if (moves || s == "enter" || s == "m") && l.list.bring(l.sel) {
		return false
	}
	if moves {
		h.move(by)
		return false
	}
	switch s {
	case "enter":
		h.enter()
	case "esc", "backspace":
		h.cancel()
	case "m":
		h.a.menu(h, 1, h.top+1)
	case "b":
		if l.from != "" {
			h.press(buttonCurrent)
		}
	}
	return false
}

func (h *history) move(by int) {
	l := h.log
	if len(l.all) == 0 {
		return
	}
	l.sel = max(min(l.sel+by, len(l.all)-1), 0)
	l.list.total = len(l.all)
	l.list.reveal(l.sel)
	if !h.picking {
		h.a.hand(h.choice(), false)
	}
	h.pump()
}

func (h *history) press(id string) {
	if h.commit != nil {
		h.commit.press(id)
		return
	}
	l := h.log
	switch id {
	case buttonCompare:
		h.picking, h.first = true, ""
	case actionWithNow, actionWithAnother:
		h.compareFrom(id)
	case buttonPickCancel:
		h.picking = false
	case buttonBack:
		h.a.turn(0)
	case buttonAllFiles:
		h.open(l.from, l.label, "")
		h.refresh()
	case buttonCurrent:
		h.open("", "", l.path)
		h.refresh()
	case buttonActions:
		if !l.list.bring(l.sel) {
			h.a.menu(h, 1, h.top+1)
		}
	}
}

func (h *history) longPressAt(x, y int) bool {
	if h.commit != nil {
		return h.commit.longPressAt(x, y)
	}
	_, ok := h.log.list.at(y)
	return ok
}

func (h *history) gesture(g ui.Gesture) {
	if h.commit != nil {
		h.commit.gesture(g)
		return
	}
	l := h.log
	switch i, on := l.list.at(g.LY); {
	case g.Kind == ui.WheelStep && !g.Sideways:
		l.list.wheel(g.Steps)
		h.pump()
	case g.Kind == ui.LongPress || g.Kind == ui.Click && g.Button == ui.Right:
		if on {
			l.sel = i
			h.a.menu(h, g.LX, g.LY)
		}
	case g.Button == ui.Left && (g.Kind == ui.Click || g.Kind == ui.DoubleClick):
		if on {
			l.sel = i
			h.enter()
		}
	}
}

// choices are what can be done with the selected commit, or in the open one.
func (h *history) choices() []ui.Choice {
	if h.commit != nil {
		return h.commit.choices()
	}
	l := h.log
	choice := func(label, do string) ui.Choice { return ui.Choice{Label: label, Msg: action{h, do, ""}} }
	var choices []ui.Choice
	if l.sel < len(l.all) {
		choices = append(choices, choice("Show commit", actionCommit))
		choices = append(choices, h.compareChoices(choice)...)
		choices = append(choices, ui.Choice{Label: "Copy hash", Msg: action{h, actionCopyHash, l.all[l.sel].ID}})
	}
	choices = append(choices, ui.Choice{})
	if l.path != "" {
		choices = append(choices, choice("All files", buttonAllFiles))
	}
	if l.from != "" {
		choices = append(choices, choice("Current branch", buttonCurrent))
	}
	return choices
}

// lines splits a message into lines of at most width cells, escaped.
func lines(message string, width int) (all []string) {
	for line := range strings.SplitSeq(message, "\n") {
		all = append(all, wrap(tui.Escape(strings.TrimRight(line, "\r")), width)...)
	}
	return all
}

func (h *history) typing() bool { return false }

func (h *history) more() []ui.Choice { return h.choices() }
