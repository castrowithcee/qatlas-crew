package ui

import (
	"cmp"
	"errors"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// areaKinds are the tabs without a terminal that the user opens, in the order of the tab row.
var areaKinds = []struct {
	kind  state.Kind
	title string
}{{state.KindOverview, "Overview"}, {state.KindFiles, "Files"}, {state.KindGit, "Git"}}

// kindTitle is what a tab of the kind is called, also in the table of icons.
func kindTitle(kind state.Kind) string {
	for _, k := range areaKinds {
		if k.kind == kind {
			return k.title
		}
	}
	switch kind {
	case state.KindTerminal:
		return "Terminal"
	case state.KindFile:
		return "File"
	case state.KindMirror:
		return "Mirror"
	}
	return clean(string(kind), false)
}

// tabIcon is the icon of what a tab shows with a blank behind it, "" where there are none, and the sign of a file with
// unsaved changes.
func (m *Model) tabIcon(t *state.Tab) (out string) {
	name := look.ActionIcon(kindTitle(t.Kind))
	switch t.Kind {
	case state.KindFile:
		name = look.FileIcon(fileName(t))
	case state.KindMirror:
		name = look.ActionIcon(m.mirrorIcon(t))
	}
	if icon := m.iconStyles().Icon(name); icon != "" {
		out = icon + " "
	}
	if a := m.areaByID(t.ID); a != nil && t.Kind == state.KindFile && a.unsaved() != WorkNone {
		out += unsavedSign
	}
	return out
}

// offered are the kinds to open for the folder of the active tab.
func (m *Model) offered() (out []state.Kind) {
	if m.space() == nil || m.areas.make == nil {
		return nil
	}
	for _, k := range areaKinds {
		if m.showsKind(k.kind) {
			out = append(out, k.kind)
		}
	}
	return out
}

// openArea shows the tab of the kind for the folder of the active tab: that of its space or worktree group, or see
// otherTab. A new one goes into the active group.
func (m *Model) openArea(kind state.Kind) {
	if sp, tab := m.client.Tab(); sp != nil {
		m.openTab(m.areaFrom(api.TabOpen{Kind: kind}, sp, tab), nil)
	}
}

// openTab is openArea for what p names. then gets its area, nil for nothing.
func (m *Model) openTab(p api.TabOpen, then func(*areaTab)) {
	if m.away() {
		return
	}
	if !m.client.OpensTabs() {
		m.tellOutdated(m.machine.now.ID, "A "+kindTitle(p.Kind)+" tab")
		return
	}
	if sp := m.space(); sp != nil && sp.ID == p.Space && p.Stack == "" {
		p.Stack = m.client.Stack()
	}
	var tab state.ID
	on := m.client
	m.client.OpenTab(p, func(opened api.TabOpened, err error) {
		tab = opened.Tab
		switch {
		case err == nil || !on.still():
		case errors.Is(err, client.ErrNoMirrors):
			m.tellOutdated(m.machine.now.ID, "Showing a terminal in another space")
		default:
			m.refused(reasonOf(err))
		}
	})
	m.client.Ordered(func() {
		if then == nil {
			return
		}
		if sp, t := tabIn(m.client.Client, tab); t != nil {
			if a := m.areaOf(sp, t); a != nil {
				then(a)
				m.relayout()
			}
		}
	})
}

// cycleArea goes from a terminal to the first of what openArea opens, from that to the next, and from the last back to
// the terminal.
func (m *Model) cycleArea() {
	kinds := m.offered()
	_, tab := m.client.Tab()
	if i := slices.Index(kinds, tab.Kind) + 1; i < len(kinds) {
		m.openArea(kinds[i])
		return
	}
	m.toTerminal()
}

// leaveArea ends the area of a tab that has gone. One with unsaved work stays until that is safe, see settleLeft.
func (m *Model) leaveArea(a *areaTab) {
	m.hideArea(a)
	m.areas.tabs = slices.DeleteFunc(m.areas.tabs, func(b *areaTab) bool { return a == b })
	if a.unsaved() != WorkNone && !a.forgone {
		m.areas.left = append(m.areas.left, a)
		m.storeArea(a)
	}
}

// settleLeft ends the areas that are left once their work is kept, and says what became of it. Whatever closed the tab,
// also another client or a command, what cannot be kept is only lost if the user says so.
func (m *Model) settleLeft() {
	for _, a := range slices.Clone(m.areas.left) {
		switch work := a.unsaved(); {
		case work == WorkPending:
		case work == WorkAtRisk:
			if !a.asked && m.free() && m.leaving == nil && !m.away() {
				a.asked = true
				m.askLeft(a)
			}
		default:
			if work == WorkStored {
				m.hintSay("Unsaved changes in " + a.name() + " are kept as a draft")
			}
			m.dropLeft(a)
		}
	}
}

func (m *Model) dropLeft(a *areaTab) {
	m.areas.left = slices.DeleteFunc(m.areas.left, func(b *areaTab) bool { return a == b })
}

func (m *Model) askLeft(a *areaTab) {
	m.show(&dialog{
		title:   a.name() + " was closed",
		lines:   []string{"Its unsaved changes for " + clean(cmp.Or(a.File(), a.Dir), false) + " are kept nowhere else."},
		buttons: []string{"Open again", "Discard"},
		lost:    func(m *Model) bool { return !slices.Contains(m.areas.left, a) },
		picks:   []func(*Model){func(m *Model) { m.reopen(a) }, func(m *Model) { m.dropLeft(a) }},
	})
}

// reopen brings back the tab of an area that is left, in a new space for its folder if that has closed too.
func (m *Model) reopen(a *areaTab) {
	a.asked = false // in case it does not work
	again := func(space, group, of state.ID) {
		p := api.TabOpen{Kind: a.Kind, Space: space, Group: group, Of: of}
		if a.Kind == state.KindFile {
			p.Dir, p.Path = a.Dir, a.Path
		}
		m.openTab(p, func(now *areaTab) {
			if now == a || !slices.Contains(m.areas.left, a) || now.unsaved() != WorkNone {
				return
			}
			// The folder of the space may be another one now.
			if sp, t := tabIn(m.client.Client, now.tab); t != nil {
				m.hideArea(now)
				m.areas.tabs = slices.DeleteFunc(m.areas.tabs, func(b *areaTab) bool { return b == now })
				m.adopt(a, sp, t)
			}
		})
	}
	sp := m.spaceByID(a.space)
	_, g := m.groupByID(a.group)
	if sp != nil && a.Away {
		if o := m.tabForDir(sp, a.Dir); o != nil {
			again(a.space, "", o.ID)
			return
		}
	} else if sp != nil && (a.group == "" || g != nil) {
		again(a.space, a.group, "")
		return
	}
	m.client.Act(api.MethodSpaceCreate,
		api.SpaceCreate{Name: client.SpaceName(a.Dir), AutoName: true, Focus: true, Launch: api.Launch{Dir: a.Dir}})
	m.client.Ordered(func() {
		if now := m.space(); now != nil && now.ID != a.space {
			again(now.ID, "", "")
		}
	})
}

// adopt has an area that is left go on in the tab t.
func (m *Model) adopt(a *areaTab, sp *state.Space, t *state.Tab) *areaTab {
	m.dropLeft(a)
	a.follow(sp, t)
	a.told, a.asked, a.forgone = false, false, false
	m.areas.tabs = append(m.areas.tabs, a)
	return a
}
