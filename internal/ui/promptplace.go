package ui

import (
	"cmp"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	// Below these the window takes the whole screen.
	leastPromptScreen = 60
	leastPromptHeight = 12

	// promptCols is the least width of the window beside the panes or below them, which its upper line needs, and that
	// of the panes beside it.
	promptCols = 40
	// promptMostCols keeps the lines of the text below the panes easy to read.
	promptMostCols = 92
	promptRows     = 9 // the least height below the panes
	promptOutput   = 5 // rows that stay for the panes above it
)

// promptPlace is where the window of a prompt is, in a layout. The zero value is that without a window.
type promptPlace struct {
	box  Rect
	as   string   // a value of prompt_layout, "" for the whole screen
	fits []string // the layouts there is room for, none for the whole screen
}

// promptChoice is a layout that the settings file could not take. It counts while the file still says over.
type promptChoice struct{ over, as string }

func promptLayouts() []settingChoice {
	return []settingChoice{{"below", config.PromptBelow}, {"beside", config.PromptBeside}, {"large", config.PromptLarge}}
}

func (m *Model) savedPromptLayout() string {
	if p := m.side.Prompts; p != nil && p.Layout != nil {
		return p.Layout()
	}
	return config.PromptBelow
}

// promptLayout is the layout the user wants.
func (m *Model) promptLayout() string {
	saved := m.savedPromptLayout()
	if c := m.promptAs; c.as != "" && c.over == saved {
		return c.as
	}
	return saved
}

// choosePromptLayout moves the window and has the settings file remember it.
func (m *Model) choosePromptLayout(as string) {
	m.promptAs = promptChoice{m.savedPromptLayout(), as}
	if m.side.ConfigFile != "" {
		if err := config.ReadFile(m.side.ConfigFile).Set("prompt_layout", as); err != nil {
			m.hintRefused("The layout is not remembered: " + err.Error())
		} else if a := m.side.Alerts; a != nil && a.Reload != nil {
			a.Reload()
			m.restyle()
			m.promptAs = promptChoice{}
		}
	}
	m.relayout()
}

// placePrompt makes room for the window in a layout. Below, the panes only show less of their screens: a new size would
// have the agent draw everything again.
func (m *Model) placePrompt(l *layout) {
	l.room = l.panes
	if m.prompt == nil {
		return
	}
	p, all := &l.prompt, l.panes
	if m.narrow() || m.width < leastPromptScreen || m.height < leastPromptHeight {
		p.box = Rect{0, 0, m.width, m.height}
		return
	}
	if all.Width >= promptCols && all.Height >= promptRows+promptOutput {
		p.fits = append(p.fits, config.PromptBelow)
	}
	if all.Width >= 2*promptCols {
		p.fits = append(p.fits, config.PromptBeside)
	}
	p.fits = append(p.fits, config.PromptLarge)
	p.as = m.promptLayout()
	if !slices.Contains(p.fits, p.as) {
		p.as = config.PromptLarge
		if p.fits[0] == config.PromptBelow {
			p.as = config.PromptBelow
		}
	}
	switch p.as {
	case config.PromptBelow:
		w, h := min(all.Width, promptMostCols), max(all.Height/3, promptRows)
		p.box = Rect{all.X + (all.Width-w)/2, all.Y + all.Height - h, w, h}
		l.panes.Height -= h
	case config.PromptBeside:
		w := all.Width / 2
		p.box = Rect{all.X + all.Width - w, all.Y, w, all.Height}
		if m.prompt.editor != nil { // while the prompt is read, its wrapping must stay
			l.panes.Width -= w
			l.room = l.panes
		}
	default:
		p.box = Rect{2, 1, m.width - 4, m.height - 2}
	}
}

// shown is the tab as the panes show it: above the window of a prompt it has fewer rows than its programs know.
func (l layout) shown(tab *state.Tab) *state.Tab {
	if tab == nil || l.panes.Height == l.room.Height {
		return tab
	}
	out := *tab
	out.Rows = min(out.Rows, l.panes.Height)
	return &out
}

// paneView is what the window of a prompt keeps of a pane above it.
type paneView struct {
	most int // the rows above the view while the last output shows
	back int // how far the user went back into those
}

// lift moves the picture of a pane up, so that its last rows show above the window of a prompt. With the scrollback in
// view the distance stays what it was, else a step back would not show.
func (m *Model) lift(t *tile) {
	s := t.screen
	over := int(s.Rows) - t.inner.Height
	if over <= 0 {
		return
	}
	v, known := m.prompt.views[t.id]
	if s.Scroll.Offset == 0 {
		v.most = lastRow(s) + 1 - t.inner.Height
	} else if !known {
		v.most = over
	}
	m.prompt.views[t.id] = v
	t.most = min(max(v.most, 0), over)
	t.skip = max(t.most-v.back, 0)
}

// lastRow is the last row of a screen with text, -1 if there is none.
func lastRow(s *proto.Screen) int {
	for i := len(s.Cells) - 1; i >= 0; i-- {
		if text := s.Cells[i].Text; text != "" && text != " " {
			return i / int(s.Cols)
		}
	}
	return -1
}

// span is how many rows of the output of a pane do not show, and how many of them lie below the view. Those above the
// view of a pane the window of a prompt has shortened are among them.
func (t tile) span() (hidden, below int) {
	hidden = max(int(t.screen.Scroll.Total)-int(t.screen.Rows), 0)
	return hidden + t.most, min(int(t.screen.Scroll.Offset), hidden) + t.most - t.skip
}

// goBack takes the view of a pane to where below rows lie under it. What the scrollback has no rows for, it takes from
// those above the shortened view. It returns the pane as it shows then and the offset that is left for the server.
func (m *Model) goBack(t tile, below int) (tile, int) {
	if t.most == 0 {
		return t, below
	}
	hidden, _ := t.span()
	offset := min(below, hidden-t.most)
	v := m.prompt.views[t.id]
	v.back = below - offset
	m.prompt.views[t.id] = v
	t.skip = t.most - v.back
	m.relayout()
	return t, offset
}

// scrollBy moves the view of a pane by rows, downwards if by is positive.
func (m *Model) scrollBy(t tile, by int) tile {
	if t.most > 0 {
		hidden, below := t.span()
		before := below - (t.most - t.skip)
		var offset int
		t, offset = m.goBack(t, min(max(below-by, 0), hidden))
		if by = before - offset; by == 0 {
			return t
		}
	}
	m.client.Flush("select")
	m.client.Send(api.MethodPaneScroll, api.PaneScroll{Pane: t.id, Lines: -by})
	return t
}

// wheelOutput scrolls the output of a pane beside or above the window of a prompt. Unlike the wheel elsewhere it never
// becomes arrow keys of a full screen program, which would change its input field.
func (m *Model) wheelOutput(t tile, g Gesture) bool {
	if m.prompt == nil || g.Sideways || t.screen == nil || t.screen.Mouse != proto.MouseOff {
		return false
	}
	t = m.scrollBy(t, g.Steps*cmp.Or(m.mouseSettings().ScrollLines, 1))
	if m.mark.dragging && m.mark.pane == t.id {
		m.extendSelection(t)
	}
	return true
}

// placePromptWindow adds the surfaces of the window and of the output beside it. All else waits until it is closed.
func (m *Model) placePromptWindow(l layout, add func(Surface, target)) {
	if l.prompt.as != "" && l.prompt.as != config.PromptLarge && !m.covered() && !m.away() {
		m.placePanes(l.panes, func(s Surface, t target) {
			if t.kind == onScreen || t.kind == onBar {
				add(s, t)
			}
		})
	}
	add(Surface{ID: "prompt", Rect: l.prompt.box}, target{kind: onPrompt})
}
