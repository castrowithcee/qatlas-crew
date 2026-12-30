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
	case state.KindDiff:
		return "Diff"
	case state.KindMirror:
		return "Mirror"
	case kindPrompt:
		return "Prompt"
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
	case state.KindTerminal, state.KindMirror:
		name = look.ActionIcon(m.terminalIcon(t))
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
	if m.space() == nil || m.areas.make == nil || m.inFiles() {
		return nil
	}
	for _, k := range areaKinds {
		if m.showsKind(k.kind) {
			out = append(out, k.kind)
		}
	}
	return out
}

// openArea shows the view of the kind for the folder of the active tab in the second sidebar, with the keyboard.
func (m *Model) openArea(kind state.Kind) { m.openView(kind, nil) }

// openTab shows the tab for what p names, a new one in the active group. then gets its area, nil for nothing.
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
		if tab != "" {
			m.leaveView()
		}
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
	if i := slices.Index(kinds, cmp.Or(m.viewWithKeys(), tab.Kind)) + 1; i < len(kinds) {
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
		return
	}
	m.endArea(a)
}

// settleLeft ends the areas that are left once their work is kept, and says what became of it. Whatever closed the tab,
// also another client or a command, what cannot be kept is only lost if the user says so.
func (m *Model) settleLeft() {
	if m.files.ending != nil {
		m.settleFiles() // nothing comes back
	}
	for _, a := range slices.Concat(m.areas.left, m.files.left) {
		switch work := a.unsaved(); {
		case work == WorkPending:
		case work == WorkAtRisk:
			if m.free() && m.leaving == nil && m.asksLeft(a) {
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
	if m.files.ending != nil && len(m.files.left) == 0 {
		m.quit(m.files.ending)
	}
}

// asksLeft reports that the user is to be asked about an area that is left.
func (m *Model) asksLeft(a *areaTab) bool {
	if a.files != nil {
		return !a.asked || m.files.ending != nil
	}
	return !a.asked && !m.away()
}

func (m *Model) dropLeft(a *areaTab) {
	for _, left := range []*[]*areaTab{&m.areas.left, &m.files.left} {
		*left = slices.DeleteFunc(*left, func(b *areaTab) bool { return a == b })
	}
}

func (m *Model) askLeft(a *areaTab) {
	if a.files != nil {
		m.askLeftFile(a)
		return
	}
	m.show(&dialog{
		title:   a.name() + " was closed",
		lines:   []string{"Its unsaved changes for " + clean(cmp.Or(a.File(), a.where()), false) + " are kept nowhere else."},
		buttons: []string{"Open again", "Discard"},
		lost:    func(m *Model) bool { return !slices.Contains(m.areas.left, a) },
		picks:   []func(*Model){func(m *Model) { m.reopen(a) }, func(m *Model) { m.dropLeft(a) }},
	})
}

// reopen brings back an area that is left: a file in a tab, anything else in the second sidebar. If its space has closed
// too, it gets a new one for its folder.
func (m *Model) reopen(a *areaTab) {
	a.asked = false // in case it does not work
	sp := m.spaceByID(a.space)
	_, g := m.groupByID(a.group)
	again := func() { m.reopenView(a) }
	if a.Kind == state.KindFile {
		again = func() { m.reopenFile(a) }
	}
	if sp != nil && (a.group == "" || g != nil) && (!a.Away || m.tabForDir(sp, a.Dir) != nil) {
		m.showPlaceOf(sp, a)
		m.client.Ordered(again)
		return
	}
	m.client.Act(api.MethodSpaceCreate,
		api.SpaceCreate{Name: client.SpaceName(a.where()), AutoName: true, Focus: true, Launch: api.Launch{Dir: a.where()}})
	m.client.Ordered(func() {
		if now := m.space(); now != nil && now.ID != a.space {
			a.space, a.group = now.ID, ""
			again()
		}
	})
}

// showPlaceOf goes to a tab of sp about the folder of an area that is left, if the active one is not.
func (m *Model) showPlaceOf(sp *state.Space, a *areaTab) {
	at, _ := m.viewFolder()
	switch {
	case a.Kind == state.KindFile, at.dir != "" && at.dir == a.where():
	case a.Away:
		m.selectTab(m.tabForDir(sp, a.Dir).ID)
	case at.space != a.space || at.group != a.group || at.away:
		m.openEntry(cmp.Or(a.group, a.space))
	}
}

// reopenView has an area that is left go on in the second sidebar, also if the folder of the space is another one now.
func (m *Model) reopenView(a *areaTab) {
	at, ok := m.viewFolder()
	if !ok || m.away() || !slices.Contains(m.areas.left, a) {
		return
	}
	if now := m.areaView(a.Kind); now != nil && now != a {
		if now.unsaved() != WorkNone {
			return
		}
		m.hideArea(now)
		m.areas.tabs = slices.DeleteFunc(m.areas.tabs, func(b *areaTab) bool { return b == now })
		m.endArea(now)
		m.adoptView(a, at)
	}
	m.openArea(a.Kind)
}

func (m *Model) reopenFile(a *areaTab) {
	m.openTab(api.TabOpen{Kind: a.Kind, Space: a.space, Group: a.group, Dir: a.Dir, Path: a.Path}, nil)
}

// adopt has an area that is left go on in the tab t.
func (m *Model) adopt(a *areaTab, sp *state.Space, t *state.Tab) *areaTab {
	m.dropLeft(a)
	a.follow(sp, t)
	a.told, a.asked, a.forgone = false, false, false
	m.areas.tabs = append(m.areas.tabs, a)
	return a
}
