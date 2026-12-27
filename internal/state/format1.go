package state

import "slices"

// Cover is what a pane of format 1 lies over.
type Cover struct {
	Focus  ID `json:"focus,omitempty"`
	Zoomed ID `json:"zoomed,omitempty"`
}

// intact reports whether the trees of all tabs can be walked.
func (s *Session) intact() bool {
	return !slices.ContainsFunc(s.Spaces, func(sp *Space) bool {
		return sp == nil || len(sp.Tabs) == 0 || slices.ContainsFunc(sp.Tabs, func(t *Tab) bool {
			return t == nil || checkNode(t.Root, false) != nil
		})
	})
}

// separatePanes brings the tabs of format 1, which could be split, up to date:
// each pane gets a tab of its own in the same stack, right behind the one before.
// The first keeps the tab. It runs before Check, which refuses what is broken.
func (s *Session) separatePanes() {
	if !s.intact() {
		return
	}
	for _, sp := range s.Spaces {
		var tabs []*Tab
		for _, t := range sp.Tabs {
			s.noteZoomed(sp, t)
			tabs = append(tabs, s.separate(t)...)
		}
		sp.Tabs = tabs
	}
}

func (s *Session) separate(t *Tab) []*Tab {
	panes := t.Root.leaves()
	tabs, tabOf := []*Tab{t}, map[ID]ID{panes[0].ID: t.ID}
	for _, p := range panes[1:] {
		n := &Tab{ID: s.newID(prefixTab), Name: p.Name, Group: t.Group, Stack: t.Stack, Root: &Node{Pane: p},
			Cols: t.Cols, Rows: t.Rows}
		tabs, tabOf[p.ID] = append(tabs, n), n.ID
	}
	t.Root, t.Zoomed = &Node{Pane: panes[0]}, ""
	for i, p := range panes {
		if p.Over != nil {
			tabs[i].Back, p.Over = tabOf[p.Over.Focus], nil
		}
	}
	return tabs
}

// noteZoomed makes the zoomed pane of a tab, the only one in sight, the one of the
// tab that was used last. What was used last says where a client starts.
func (s *Session) noteZoomed(sp *Space, t *Tab) {
	if !t.hasPane(t.Zoomed) {
		return
	}
	at := slices.IndexFunc(s.Recent, t.hasPane)
	if at < 0 {
		tabs := sp.StackTabs(t.Stack)
		if tabs[0] != t || slices.ContainsFunc(s.Recent, func(p ID) bool {
			return slices.ContainsFunc(tabs, func(o *Tab) bool { return o.hasPane(p) })
		}) {
			return // another tab was in sight
		}
		at = len(s.Recent)
	}
	rest := slices.DeleteFunc(slices.Clone(s.Recent), func(p ID) bool { return p == t.Zoomed })
	s.Recent = slices.Insert(rest, at, t.Zoomed)
}
