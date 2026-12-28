package git

import (
	"strconv"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

const (
	actionStash    = "stash"
	actionStashNew = "stash-new"
	actionApply    = "apply"
	actionPop      = "pop"
	actionDrop     = "drop-stash"
)

// stashMsg is the message typed for a new entry, and dropStashMsg the answer before dropping one.
type (
	stashMsg struct {
		view      *stashes
		message   string
		untracked bool
	}
	dropStashMsg struct {
		view   *stashes
		params api.GitStashUse
	}
)

// stashes is the view of the stash.
type stashes struct {
	a    *Area
	at   *place
	repo string

	all    api.GitStashes
	loaded bool
	asking bool
	err    string
	sel    int
	list   scroll
	top    int // the first line of the view
}

func (a *Area) newStashes(p *place, repo string) view { return &stashes{a: a, at: p, repo: repo} }

func (s *stashes) name() string { return "Stashes" }

func (s *stashes) typing() bool { return false }

func (s *stashes) gitAt() api.GitAt { return api.GitAt{Space: s.at.tab, Repo: s.repo} }

func (s *stashes) refresh() {
	if s.asking {
		return
	}
	s.asking = true
	req := api.GitStashRead{GitAt: s.gitAt(), Revision: s.all.Revision}
	ask(s.a, api.MethodGitStashList, req, func(res api.GitStashes, err error) {
		s.asking = false
		switch {
		case !s.a.live(s.at, s):
		case err != nil:
			s.err, s.all, s.loaded = reason(err), api.GitStashes{}, false
		case !res.Unchanged:
			s.all, s.loaded, s.err = res, true, ""
			s.sel = max(min(s.sel, len(res.Stashes)-1), 0)
			s.list.total = len(res.Stashes)
			s.list.clamp()
		}
	})
}

func (s *stashes) draw(g *page, focused bool) {
	s.top = len(g.lines)
	styles := s.a.styles
	switch {
	case s.err != "":
		g.text(styles, tui.StyleHint, "Could not read the stash.")
		g.text(styles, tui.StyleHint, s.err)
		return
	case !s.loaded:
		g.text(styles, tui.StyleHint, "Loading…")
		return
	}
	if len(s.all.Stashes) == 0 {
		g.text(styles, tui.StyleHint, "Nothing is stashed.")
		return
	}
	if s.all.Truncated {
		g.text(styles, tui.StyleWarn, "Only "+strconv.Itoa(len(s.all.Stashes))+" of "+strconv.Itoa(s.all.Total)+" entries.")
	}
	s.list.lay(g, len(s.all.Stashes), 1)
	g.entries(styles, &s.list, func() {
		for i := s.list.top; i < len(s.all.Stashes) && g.room() > 0; i++ {
			e := s.all.Stashes[i]
			s.a.row(g, tui.Pad(s.a.age(e.When), 4)+" "+tui.Escape(e.Message), i == s.sel, focused)
		}
	}, func() {})
}

// keys of the view and what they do.
var stashKeys = map[string]string{
	"a": actionApply, "enter": actionApply, "p": actionPop, "d": actionDrop, "delete": actionDrop, "z": actionStash, "Z": actionStashNew,
}

func (s *stashes) key(msg tea.KeyPressMsg) (done bool) {
	k := msg.String()
	by, moves := step(k, s.list.rows, len(s.all.Stashes))
	if (moves || k == "m") && s.list.bring(s.sel) {
		return false
	}
	if moves {
		s.sel = max(min(s.sel+by, len(s.all.Stashes)-1), 0)
		s.list.reveal(s.sel)
		return false
	}
	switch {
	case k == "esc":
		s.a.turn(0)
	case k == "m":
		s.a.menu(s, 1, s.top+1)
	default:
		s.do(stashKeys[k])
	}
	return false
}

func (s *stashes) do(id string) {
	switch id {
	case actionApply, actionPop, actionDrop, buttonActions: // they are about the selected stash
		if s.list.bring(s.sel) {
			return
		}
	}
	switch id {
	case actionStash, actionStashNew:
		s.askName(id == actionStashNew)
	case actionApply, actionPop, actionDrop:
		s.use(id)
	case buttonActions:
		s.a.menu(s, 1, s.top+1)
	}
}

func (s *stashes) press(id string) {
	if id == buttonBack {
		s.a.turn(0)
		return
	}
	s.do(id)
}

func (s *stashes) more() []ui.Choice {
	if s.err != "" || !s.loaded {
		return nil
	}
	return s.choices()
}

func (s *stashes) askName(untracked bool) {
	title, note := "Stash changes", "Message, may stay empty. New files stay."
	if untracked {
		title, note = "Stash changes and new files", "Message, may stay empty."
	}
	s.a.host.Ask(ui.Question{
		Title: title, Lines: []string{note},
		Choices: []ui.Choice{{Label: "Stash"}, {Label: "Cancel"}},
		Named:   func(message string) tea.Msg { return stashMsg{s, message, untracked} },
	})
}

// use applies, pops or drops the selected entry. Dropping asks first.
func (s *stashes) use(id string) {
	if s.sel >= len(s.all.Stashes) {
		return
	}
	e := s.all.Stashes[s.sel]
	params := api.GitStashUse{GitAt: s.gitAt(), Ref: e.Ref, Revision: s.all.Revision}
	switch id {
	case actionApply:
		s.a.act(s.at, "Apply stash", api.MethodGitStashApply, params)
	case actionPop:
		s.a.act(s.at, "Pop stash", api.MethodGitStashPop, params)
	default:
		params.Confirm = true
		s.a.host.Ask(ui.Question{
			Title: "Drop stash?", Lines: []string{e.Message, "The entry is lost."},
			Choices: []ui.Choice{{Label: "Drop", Msg: dropStashMsg{s, params}}, {Label: "Cancel"}},
		})
	}
}

func (s *stashes) take(msg tea.Msg) {
	switch m := msg.(type) {
	case stashMsg:
		if m.view == s {
			s.a.act(s.at, "Stash", api.MethodGitStashPush,
				api.GitStashPush{GitAt: s.gitAt(), Message: m.message, Untracked: m.untracked})
		}
	case dropStashMsg:
		if m.view == s {
			s.a.act(s.at, "Drop stash", api.MethodGitStashDrop, m.params)
		}
	case action:
		if m.view == s {
			s.do(m.do)
		}
	}
}

// choices are what can be done with the selected stash and the changes.
func (s *stashes) choices() (choices []ui.Choice) {
	add := func(label, do string) { choices = append(choices, ui.Choice{Label: label, Msg: action{s, do, ""}}) }
	if s.sel < len(s.all.Stashes) {
		add("Apply and keep", actionApply)
		add("Pop", actionPop)
	}
	choices = append(choices, ui.Choice{})
	add("Stash changes...", actionStash)
	add("Stash changes and new files...", actionStashNew)
	if s.sel < len(s.all.Stashes) {
		choices = append(choices, ui.Choice{})
		add("Drop...", actionDrop)
	}
	return choices
}

func (s *stashes) longPressAt(_, y int) bool {
	_, ok := s.list.at(y)
	return ok
}

func (s *stashes) gesture(g ui.Gesture) {
	i, on := s.list.at(g.LY)
	switch {
	case g.Kind == ui.WheelStep && !g.Sideways:
		s.list.wheel(g.Steps)
	case g.Kind == ui.LongPress || g.Kind == ui.Click && g.Button == ui.Right:
		if on {
			s.sel = i
			s.a.menu(s, g.LX, g.LY)
		}
	case g.Button == ui.Left && (g.Kind == ui.Click || g.Kind == ui.DoubleClick):
		if on {
			s.sel = i
		}
	}
}
