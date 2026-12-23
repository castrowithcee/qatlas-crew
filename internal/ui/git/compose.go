package git

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	buttonDo      = "do"
	buttonDropped = "drop"
	maxMessage    = 64 << 10
	// shownStaged is how many staged files the message is written beside.
	shownStaged = 5
)

// message is a commit message being written. It stays with the place until it is committed or dropped.
type message struct {
	editor *tui.Editor
	amend  bool
}

type draftKey struct {
	repo  string
	amend bool
}

// written reports that leaving would lose typed text.
func (m *message) written() bool { return m.editor.Modified() }

func newMessageEditor(text string) (*tui.Editor, error) {
	keys, ids := look.EditorKeys()
	translator, err := tui.NewTranslator(i18n.English, i18n.Catalogs[tui.TextID]{}, keys)
	if err != nil {
		return nil, err
	}
	e, err := tui.NewEditor(tui.EditorSpec{Keys: ids, MaxBytes: maxMessage, Wrap: true}, keys, translator)
	if err != nil {
		return nil, err
	}
	return e, e.Load(text)
}

// compose opens the editor of the message, with the text typed before.
func (c *changes) compose(amend bool) { c.openMessage(draftKey{c.repo, amend}, "") }

func (c *changes) openMessage(k draftKey, text string) {
	m := c.at.messages[k]
	if m == nil || k.amend && !m.written() {
		e, err := newMessageEditor(text)
		if err != nil {
			c.note = "Could not open the editor."
			return
		}
		m = &message{editor: e, amend: k.amend}
		if c.at.messages == nil {
			c.at.messages = map[draftKey]*message{}
		}
		c.at.messages[k] = m
	}
	c.writing, c.note = m, ""
}

// amend reads the last message to start from.
func (c *changes) amend() {
	if c.busy {
		return
	}
	c.busy, c.note = true, ""
	ask(c.a, api.MethodGitCommitLast, c.gitAt(), func(res api.GitLast, err error) {
		c.busy = false
		switch {
		case !c.a.live(c.at, c):
		case err != nil:
			c.note = reason(err)
		default:
			c.openMessage(draftKey{c.repo, true}, res.Message)
		}
	})
}

type rewriteMsg struct {
	view *changes
	m    *message
}

// submit commits what is staged with the message.
func (c *changes) submit(m *message, rewrite bool) {
	text, _ := m.editor.Snapshot()
	place := c.at
	switch {
	case place.job != nil && place.job.running:
		return
	case strings.TrimSpace(text) == "":
		c.note = "The message is empty."
		return
	case !m.amend && !c.hasStaged():
		c.note = "Nothing is staged."
		return
	}
	title := "Commit"
	if m.amend {
		title = "Amend"
	}
	run := &job{title: title, running: true}
	place.job, c.note = run, ""
	req := api.GitCommitCreate{GitAt: c.gitAt(), Message: text, Staged: c.status.Staged, Amend: m.amend, Rewrite: rewrite}
	// The answer counts also when the view is not shown, since the commit happened.
	ask(c.a, api.MethodGitCommitCreate, req, func(res api.GitCommitted, err error) { c.committed(m, run, res, err) })
}

func (c *changes) committed(m *message, run *job, res api.GitCommitted, err error) {
	place := c.at
	run.running = false
	switch {
	case err != nil:
		run.lines = []string{reason(err)}
	case res.Status == api.CommitFailed:
		run.lines, run.hint = res.Output, res.Hint
	case res.Status == api.CommitPublished:
		place.job = nil
		c.a.host.Ask(ui.Question{
			Title:   "Amend a pushed commit?",
			Lines:   []string{"A remote already has this commit. Pushing the new one would need a force push, which is not offered."},
			Choices: []ui.Choice{{Label: "Amend", Msg: rewriteMsg{c, m}}, {Label: "Cancel"}},
		})
	default:
		place.job = nil
		delete(place.messages, draftKey{c.repo, m.amend})
		c.writing = nil
		c.note = "Committed: " + res.Summary
	}
	if c.a.live(place, c) {
		c.reread()
	}
}

func (c *changes) hasStaged() bool {
	for _, e := range c.entries {
		if e.staged {
			return true
		}
	}
	return false
}

// drop gives up the message, asking first where text was typed.
func (c *changes) drop(m *message) {
	if !m.written() {
		c.dropped(m)
		return
	}
	c.a.host.Ask(ui.Question{
		Title: "Discard message?", Lines: []string{"What you have typed will be lost."},
		Choices: []ui.Choice{{Label: "Discard", Msg: dropMsg{c, m}}, {Label: "Cancel"}},
	})
}

type dropMsg struct {
	view *changes
	m    *message
}

func (c *changes) dropped(m *message) {
	delete(c.at.messages, draftKey{c.repo, m.amend})
	c.writing = nil
}

func (c *changes) drawMessage(g *page, m *message, focused bool) {
	styles := c.a.styles
	label, title := "Commit", "Commit message"
	if m.amend {
		label, title = "Amend", "Amend the last commit"
	}
	g.buttons(styles, look.Button{ID: buttonDo, Label: label}, look.Button{ID: buttonBack, Label: "Back"},
		look.Button{ID: buttonDropped, Label: "Discard message"})
	g.text(styles, tui.StyleTitle, title)
	if c.note != "" {
		g.text(styles, tui.StyleWarn, c.note)
	}
	var staged []string
	for _, e := range c.entries {
		if e.staged {
			staged = append(staged, e.change.Index+" "+e.path)
		}
	}
	g.text(styles, tui.StyleHint, "Staged files: "+strconv.Itoa(len(staged))+". Ctrl+s commits.")
	for i, s := range staged {
		if i == shownStaged {
			g.text(styles, tui.StyleHint, "and "+strconv.Itoa(len(staged)-i)+" more")
			break
		}
		g.text(styles, tui.StyleHint, s)
	}
	m.editor.SetFocused(focused)
	view, targets := m.editor.View(styles, g.width, g.room())
	g.targets = append(g.targets, tui.OffsetTargets(targets, 0, len(g.lines))...)
	g.lines = append(g.lines, strings.Split(look.Restyle(view, targets), "\n")...)
}

func (c *changes) messageKey(m *message, msg tea.KeyPressMsg) {
	s := msg.String()
	if s == "ctrl+s" || s == "ctrl+enter" {
		c.submit(m, false)
		return
	}
	res, handled := m.editor.Update(msg)
	switch {
	case handled:
		c.edited(res)
	case s == "esc":
		c.writing = nil
	}
}

func (c *changes) edited(r tui.EditorResult) {
	if r.Err != nil {
		c.note = "The message would become too long."
	}
	if r.Copy {
		c.a.host.Copy(r.Text)
	}
}

func (c *changes) paste(text string) {
	if m := c.writing; m != nil {
		res, _ := m.editor.Paste(text)
		c.edited(res)
	}
}

func mouseAt(g ui.Gesture, x, y int) tea.Mouse {
	out := tea.Mouse{Button: tea.MouseLeft, X: x, Y: y}
	if g.Mods&api.ModShift != 0 {
		out.Mod = tea.ModShift
	}
	return out
}

// messageGesture takes the mouse while the message is written.
func (c *changes) messageGesture(m *message, g ui.Gesture) {
	switch {
	case g.Kind == ui.WheelStep:
		m.editor.Wheel(g.Steps)
	case c.a.grip.Kit(c.a.targets, g, g.LX, g.LY):
	case g.Button != ui.Left:
	case g.Kind == ui.Click || g.Kind == ui.DoubleClick:
		c.messageClick(m, g)
	case g.Kind == ui.DragStart || g.Kind == ui.DragMove || g.Kind == ui.DragEnd || g.Kind == ui.DragCancel:
		c.messageDrag(m, g)
	}
}

func (c *changes) messageClick(m *message, g ui.Gesture) {
	mouse := tui.NewMouseMap(c.a.targets, true, nil)
	click := tea.MouseClickMsg(mouseAt(g, g.LX, g.LY))
	r := mouse.Handle(click)
	if id, ok := look.Clicked(r); ok {
		switch id {
		case buttonDo:
			c.submit(m, false)
		case buttonBack:
			c.writing = nil
		case buttonDropped:
			c.drop(m)
		default:
			c.a.press(id, g)
		}
		return
	}
	if m.editor.Mouse(mouse, click) {
		m.editor.Mouse(mouse, tea.MouseReleaseMsg(click))
		return
	}
	res, _ := m.editor.Click(r)
	c.edited(res)
}

func (c *changes) messageDrag(m *message, g ui.Gesture) {
	mouse := tui.NewMouseMap(c.a.targets, true, nil)
	move := tea.MouseMotionMsg(mouseAt(g, g.LX, g.LY))
	switch g.Kind {
	case ui.DragStart:
		start := mouseAt(g, g.StartX-(g.X-g.LX), g.StartY-(g.Y-g.LY))
		m.editor.Mouse(mouse, tea.MouseClickMsg(start))
		m.editor.Mouse(mouse, move)
	case ui.DragMove:
		m.editor.Mouse(mouse, move)
	default:
		m.editor.Mouse(mouse, move)
		m.editor.Mouse(mouse, tea.MouseReleaseMsg(move))
	}
}
