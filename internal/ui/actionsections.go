package ui

import (
	"cmp"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	hereGroup   = "Here"
	alwaysGroup = "Always"
)

// sectionEntry puts a command into a section of the list, shown while nothing is typed. All others only the search
// finds.
type sectionEntry struct {
	id    string
	label string // instead of the name of the command
	can   func(*Model, commandScope) bool
}

// hereActions are those on the active pane or tab, each only where it can be done. The actions of an area and of the
// prompt come before them.
var hereActions = []sectionEntry{
	{id: "do:" + actSplitRight},
	{id: "do:" + actSplitDown},
	{id: "do:" + actZoom, can: severalGroups},
	{id: "do:resize_mode", can: severalGroups},
	{id: "do:even_panes", can: severalGroups},
	{id: "do:copy_mode", can: onPane},
	{id: "do:edit_scrollback", can: onPane},
	{id: "do:clear_pane", can: onPane},
	{id: "do:" + actPutTerminal, can: putsText},
	{id: "do:" + actSaveSnippet, can: savesSnippet},
	{id: "do:" + actNewTab},
	{id: "do:" + actNewAgent},
	{id: "do:rename_pane", can: onPane},
	{id: "do:rename_tab", can: namesTab},
	{id: "do:" + actClosePane, can: onPane},
	{id: "do:close_tab", can: inTabArea}, // on a pane it would do what "Close the pane" does
	{id: "do:" + actFullWidth, can: growsView},
	{id: "do:" + actFullWidth, label: withTerminal, can: shrinksView},
	{id: "view:close"},
}

var alwaysActions = []sectionEntry{
	{id: "do:goto", label: "Go to"},
	{id: "do:snippets", label: "Snippets"},
	{id: "do:" + actAllFiles, label: allFilesTitle},
	{id: "do:settings", label: "Settings"},
	{id: "do:help", label: "Keys"},
	{id: "do:" + actDetach, label: "Detach"},
}

func onPane(_ *Model, s commandScope) bool       { return s.area == nil && s.pane != "" }
func putsText(m *Model, s commandScope) bool     { return onPane(m, s) && m.canPut(s.pane) }
func inTabArea(_ *Model, s commandScope) bool    { return s.area != nil && s.view == "" }
func namesTab(_ *Model, s commandScope) bool     { return s.mirror == "" && s.view == "" }
func savesSnippet(m *Model, s commandScope) bool { return onPane(m, s) && s.book.writable() }

// The narrow view shows one group alone.
func severalGroups(m *Model, _ commandScope) bool {
	sp := m.space()
	return sp != nil && len(sp.Stacks()) > 1 && !m.narrow()
}

// sectioned are the two sections of the list, taken from all commands.
func (m *Model) sectioned(s commandScope, all []command) []command {
	var out []command
	add := func(group string, c command) {
		c.group = group
		out = append(out, c)
	}
	take := func(group string, entries []sectionEntry) {
		for _, e := range entries {
			i := slices.IndexFunc(all, func(c command) bool { return c.id == e.id })
			if i < 0 || e.can != nil && !e.can(m, s) {
				continue
			}
			c := all[i]
			if e.label != "" {
				c.name = e.label
				c.icon = cmp.Or(look.ActionIcon(e.label), c.icon)
			}
			add(group, c)
		}
	}
	// On a machine that is away nothing can be done with what shows.
	if _, tab := m.client.Tab(); (tab != nil || m.inFiles()) && !m.cutOff() {
		for _, c := range all {
			if c.here {
				add(hereGroup, c)
			}
		}
		take(hereGroup, hereActions)
	}
	take(alwaysGroup, alwaysActions)
	return out
}
