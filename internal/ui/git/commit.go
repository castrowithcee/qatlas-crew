package git

import (
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// commit is an opened commit: its message and files, and the diff of the
// selected one.
type commit struct {
	h    *history
	info api.GitCommit

	files  []api.GitChange
	total  int
	loaded bool
	asking bool
	err    string
	sel    int // index in files
	list   scroll
	rows   []commitRow // of the last drawing, the message and the files

	pane

	opened bool // where only one of both fits, the diff is on the screen
	width  int  // of the list, 0 while it is not there
}

// commitRow is a line of the message if file is -1, else name is what it shows of the file.
type commitRow struct {
	text string
	file int
	name string
	sep  string // what stands before it in the copied text
}

func (h *history) newCommit(info api.GitCommit) *commit {
	c := &commit{h: h, info: info}
	c.pane = h.a.newPane(func() bool { return h.a.live(h.at, h) && h.commit == c },
		func() (key, bool) {
			if c.sel >= len(c.files) {
				return key{}, false
			}
			return key{path: c.files[c.sel].Path, commit: info.ID}, true
		},
		func(k key, offset int) (string, any) {
			return api.MethodGitCommitDiff, api.GitCommitDiffRead{GitAt: h.gitAt(), Commit: k.commit, Path: k.path, Offset: offset}
		})
	return c
}

// refresh reads the commit, which never changes, until it is there.
func (c *commit) refresh() {
	if c.loaded {
		c.catchUp()
		return
	}
	if c.asking || c.h.reading {
		return
	}
	c.asking, c.h.reading = true, true
	req := api.GitCommitRead{GitAt: c.h.gitAt(), Commit: c.info.ID}
	ask(c.h.a, api.MethodGitCommit, req, func(res api.GitCommitFiles, err error) {
		c.asking, c.h.reading = false, false
		switch {
		case !c.live():
			if now := c.h.commit; now != nil && c.h.a.live(c.h.at, c.h) {
				now.refresh() // another one was opened meanwhile
			}
		case err != nil:
			c.err = reason(err)
		default:
			c.info, c.files, c.total = res.Commit, res.Files, res.Total
			c.loaded, c.err = true, ""
			c.loadDiff()
		}
	})
}

func (c *commit) draw(g *page, focused bool) {
	wide := g.width >= wideFrom
	c.width, c.diffW = 0, 0
	switch {
	case !wide && c.h.a.alone && len(c.files) > 0:
		c.drawAbove(g, focused)
	case !wide && c.opened:
		c.drawFile(g, 0, g.width)
	case wide && len(c.files) > 0:
		c.h.a.beside(g, func(left *page) { c.drawList(left, focused && !c.inDiff) },
			func(right *page, x int) { c.drawFile(right, x, right.width) })
	default:
		c.drawList(g, focused)
	}
}

// drawAbove draws the list, in at most half of the lines, and its diff below it.
func (c *commit) drawAbove(g *page, focused bool) {
	c.layRows(g.width)
	height := g.height
	g.height = len(g.lines) + min(len(c.rows), g.room()/2)
	c.drawList(g, focused && !c.inDiff)
	for g.room() > 0 {
		g.lines = append(g.lines, "")
	}
	if g.height = height; g.room() > 0 {
		g.lines = append(g.lines, c.h.a.styles.Render(tui.StyleHint, strings.Repeat("─", g.width)))
	}
	c.drawFile(g, 0, g.width)
}

func (c *commit) drawFile(g *page, x, width int) {
	if c.sel < len(c.files) {
		c.drawDiff(g, x, width, c.files[c.sel].Path)
	}
}

// layRows makes the lines of the list: what the commit says and its files.
func (c *commit) layRows(width int) {
	c.rows = c.rows[:0]
	say := func(text string) {
		for line := range strings.SplitSeq(text, "\n") {
			c.sayWrapped(line, width, func(l string) string { return l })
		}
	}
	c.layHead(width)
	if c.info.Merge {
		say("Merge, compared with its first parent.")
	}
	st := look.Current().Commit(false)
	c.sayWrapped(c.info.Subject, width, func(l string) string {
		return render(c.h.a.styles, subjectSpans(l, c.info.Merge, st), width)
	})
	if body := strings.TrimRight(c.info.Body, "\n"); body != "" {
		say("\n" + body)
	}
	say("")
	switch {
	case c.err != "":
		say("Could not read the commit: " + c.err)
	case !c.loaded:
		say("Loading…")
	case len(c.files) < c.total:
		say("Only " + strconv.Itoa(len(c.files)) + " of " + strconv.Itoa(c.total) + " files.")
	default:
		say("Files: " + strconv.Itoa(c.total))
	}
	for i, f := range c.files {
		name := f.Path
		if f.From != "" {
			name = f.From + " -> " + name
		}
		name = c.h.a.styles.TruncateLeft(tui.Escape(name), max(width-4, 0))
		c.rows = append(c.rows, commitRow{tui.Escape(f.Index) + " " + name, i, name, "\n"})
	}
}

// sayWrapped adds one line of the message, drawn by draw, wrapped to width cells.
func (c *commit) sayWrapped(line string, width int, draw func(string) string) {
	pieces := lines(line, width)
	seps := ui.WrapSeps(tui.Escape(strings.TrimRight(line, "\r")), pieces)
	for i, l := range pieces {
		c.rows = append(c.rows, commitRow{text: draw(l), file: -1, sep: seps[i]})
	}
}

// layHead makes the lines with hash, date and author and with the branches and
// tags. What does not fit beside each other goes on below.
func (c *commit) layHead(width int) {
	st := look.Current().Commit(false)
	var line []span
	sep := "\n"
	flush := func() {
		if len(line) > 0 {
			c.rows = append(c.rows, commitRow{text: render(c.h.a.styles, line, width), file: -1, sep: sep})
			line, sep = nil, " "
		}
	}
	add := func(spans []span) {
		sep = "\n"
		for _, s := range spans {
			if len(line) > 0 && spansWidth(line)+1+spansWidth([]span{s}) > width {
				flush()
			}
			if len(line) > 0 {
				line = append(line, span{" ", st.Text})
			}
			line = append(line, s)
		}
		flush()
	}
	head := c.h.a.headSpans(c.info, st)
	parts := []span{head[0], head[2]}
	for _, l := range wrap(head[4].text, width) {
		parts = append(parts, span{l, st.Author})
	}
	add(parts)
	add(refSpans(c.info, st))
}

func (c *commit) drawList(g *page, focused bool) {
	c.width = g.width
	c.layRows(g.width)
	c.list.lay(g, len(c.rows), 1)
	if c.list.bar().Shown() {
		c.layRows(g.width - 1) // the message wraps beside the bar
		c.list.lay(g, len(c.rows), 1)
	}
	g.entries(c.h.a.styles, &c.list, func() {
		for i := c.list.top; i < len(c.rows) && g.room() > 0; i++ {
			if r := c.rows[i]; r.file >= 0 {
				c.h.a.row(g, r.text, r.file == c.sel, focused)
			} else {
				g.lines = append(g.lines, c.h.a.styles.Truncate(r.text, g.width))
			}
		}
	}, func() {})
}

func (c *commit) choose(file int) {
	if file != c.sel {
		c.sel = file
		c.clearDiff()
		c.loadDiff()
	}
}

// move selects a file by steps away and keeps it on the screen. At the first
// one it goes on to the message.
func (c *commit) move(by int) {
	if len(c.files) == 0 || by < 0 && c.sel == 0 {
		c.list.by(by)
		return
	}
	c.choose(max(min(c.sel+by, len(c.files)-1), 0))
	if i := slices.IndexFunc(c.rows, func(r commitRow) bool { return r.file == c.sel }); i >= 0 {
		c.list.reveal(i)
	}
}

// bring reveals the selected file where the list shows and the wheel had taken the file out of it.
func (c *commit) bring() bool {
	return c.width > 0 && !c.inDiff && c.list.bring(slices.IndexFunc(c.rows, func(r commitRow) bool { return r.file == c.sel }))
}

// brought reports that key s acts on the selected file and only brought it back into view.
func (c *commit) brought(s string, moves bool) bool {
	return (moves && s != "pgup" && s != "pgdown" || s == "enter" || s == "m") && c.bring()
}

// openDiff turns to the diff of the selected file.
func (c *commit) openDiff() {
	if c.sel < len(c.files) {
		c.inDiff, c.opened = true, true
	}
}

// back goes from the diff to the files, and from them to the commits.
func (c *commit) back() {
	if c.inDiff || c.opened {
		c.inDiff, c.opened = false, false
		return
	}
	if !c.h.a.alone {
		c.h.commit = nil
		c.h.refresh()
	}
}

func (c *commit) key(s string) (done bool) {
	by, moves := step(s, c.list.rows, len(c.rows))
	if c.brought(s, moves) {
		return false
	}
	switch {
	case s == "esc" && c.h.a.alone && !c.inDiff:
		return true
	case c.hunkKey(s):
	case s == "m":
		c.h.a.menu(c.h, 1, c.h.top+1)
	case s == "esc" || s == "backspace":
		c.back()
	case c.inDiff:
		c.diffKey(s)
	case s == "enter":
		c.openDiff()
	case s == "pgup" || s == "pgdown":
		c.list.by(by)
	case moves:
		c.move(by)
	}
	return false
}

// fileAt is the file at x, y of the area.
func (c *commit) fileAt(x, y int) (int, bool) {
	i, ok := c.list.at(y)
	if !ok || x >= c.width || c.rows[i].file < 0 {
		return 0, false
	}
	return c.rows[i].file, true
}

func (c *commit) longPressAt(x, y int) bool {
	_, ok := c.fileAt(x, y)
	return ok || c.onDiff(x, y)
}

func (c *commit) gesture(g ui.Gesture) {
	left := g.Button == ui.Left
	switch {
	case g.Kind == ui.WheelStep:
		c.wheel(g)
	case g.Kind == ui.LongPress || g.Kind == ui.Click && g.Button == ui.Right:
		c.contextMenu(g.LX, g.LY)
	case left && c.selectsText(g):
	case left && drags(g):
		c.drag(g)
	case left && (g.Kind == ui.Click || g.Kind == ui.DoubleClick):
		c.click(g.LX, g.LY)
	}
}

func (c *commit) wheel(g ui.Gesture) {
	overList := g.LX < c.width && !c.onDiff(g.LX, g.LY)
	switch {
	case g.Sideways && !overList:
		c.diff.Sideways(g.Steps)
	case g.Sideways:
	case overList:
		c.list.by(g.Steps * tui.WheelTextLines)
	default:
		c.diff.Scroll(g.Steps * tui.WheelTextLines)
	}
}

func (c *commit) click(x, y int) {
	if i, ok := c.fileAt(x, y); ok {
		c.choose(i)
		c.inDiff = false
		// Where the diff is not beside the list, it takes its place.
		if !c.h.wide && !c.h.a.alone {
			c.openDiff()
		}
		return
	}
	c.clickDiff(x, y)
}

func (c *commit) press(id string) {
	switch id {
	case buttonBack:
		if c.h.wide {
			c.inDiff, c.opened = false, false // beside the files there is one way only
		}
		c.back()
	case actionCopyHash:
		c.h.a.host.CopyPath(c.info.ID)
	case buttonNext, buttonSplit:
		c.pressDiff(id)
	case buttonActions:
		if !c.bring() {
			c.h.a.menu(c.h, 1, c.h.top+1)
		}
	}
}

func (c *commit) contextMenu(x, y int) {
	if i, ok := c.fileAt(x, y); ok {
		c.choose(i)
		c.inDiff = false
	} else if c.onDiff(x, y) {
		c.inDiff = true
	}
	c.h.a.menu(c.h, x, y)
}

// choices are what can be done with the selected file and the commit.
func (c *commit) choices() []ui.Choice {
	choice := func(label, do string) ui.Choice { return ui.Choice{Label: label, Msg: action{c.h, do, ""}} }
	var choices []ui.Choice
	if c.sel < len(c.files) {
		path := c.files[c.sel].Path
		if !c.inDiff {
			choices = append(choices, choice("Show diff", actionShow))
		}
		choices = append(choices, c.diffChoices(choice)...)
		choices = append(choices, ui.Choice{})
		if from := c.h.log; !c.h.a.alone {
			choices = append(choices, ui.Choice{Label: "History of this file", Msg: historyMsg{c.h.at, from.from, from.label, path}})
		}
		choices = append(choices, c.h.a.blameChoices(c.h, c.files[c.sel])...)
		choices = append(choices, ui.Choice{Label: "Copy path", Msg: action{c.h, actionCopy, path}})
	}
	choices = append(choices, ui.Choice{Label: "Copy hash", Msg: action{c.h, actionCopyHash, c.info.ID}})
	if c.h.a.alone {
		return choices
	}
	return append(choices, ui.Choice{}, ui.Choice{Label: "Back", Msg: action{c.h, buttonBack, ""}, As: "Back to the list"})
}

// wrap breaks an escaped line.
func wrap(line string, width int) []string {
	return strings.Split(ansi.Wrap(line, max(width, 1), ""), "\n")
}
