package state

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// In format 1 a tab was divided into panes. Such tabs come from saved sessions and
// from servers of that time, and each of their panes gets a tab of its own while
// they are read.

// splitTab is a tab of format 1. Its Root has a pane alone in every later one.
type splitTab struct {
	tabFields
	Root   *splitNode `json:"root"`
	Zoomed ID         `json:"zoomed"` // the pane that fills the tab
}

type splitNode struct {
	Pane *struct {
		Pane
		Over *struct { // what the pane lies over
			Focus ID `json:"focus"`
		} `json:"over"`
	} `json:"pane"`
	First  *splitNode `json:"first"`
	Second *splitNode `json:"second"`
}

// madeSign stands between the tab and the pane in the ID of a tab made for a pane.
const madeSign = "."

// SplitFrom returns the tab that was divided for the ID of a tab made for one of
// its panes. The server the tab comes from does not know that ID.
func SplitFrom(id ID) (tab ID, ok bool) {
	was, _, ok := strings.Cut(string(id), madeSign)
	return ID(was), ok
}

func (n *splitNode) leaves(out []*splitNode) ([]*splitNode, error) {
	switch {
	case n == nil || n.Pane != nil && (n.First != nil || n.Second != nil):
		return nil, fmt.Errorf("%w: broken panes in a tab", ErrInvalid)
	case n.Pane != nil:
		return append(out, n), nil
	}
	out, err := n.First.leaves(out)
	if err != nil {
		return nil, err
	}
	return n.Second.leaves(out)
}

// separate returns a tab for each pane, in the same stack and in their order. The
// first keeps what the tab was.
func (t *splitTab) separate() ([]*Tab, error) {
	if t == nil {
		return nil, fmt.Errorf("%w: missing tab", ErrInvalid)
	}
	if t.Kind != KindTerminal { // its pane is only for older clients
		made := Tab(t.tabFields)
		return []*Tab{&made}, nil
	}
	leaves, err := t.Root.leaves(nil)
	if err != nil {
		return nil, err
	}
	tabs, tabOf := make([]*Tab, len(leaves)), map[ID]ID{}
	for i, l := range leaves {
		made := Tab(t.tabFields)
		made.Pane = l.Pane.Pane
		if i > 0 {
			made.ID, made.Name, made.Back = t.ID+madeSign+made.Pane.ID, made.Pane.Name, ""
		}
		tabs[i], tabOf[made.Pane.ID] = &made, made.ID
	}
	for i, l := range leaves {
		if l.Pane.Over != nil {
			tabs[i].Back = tabOf[l.Pane.Over.Focus]
		}
	}
	return tabs, nil
}

// UnmarshalJSON also reads a space whose tabs are divided into panes.
func (sp *Space) UnmarshalJSON(b []byte) error {
	type plain Space
	in := struct {
		*plain
		Tabs []*splitTab `json:"tabs"`
	}{plain: (*plain)(sp)}
	if err := json.Unmarshal(b, &in); err != nil {
		return err
	}
	sp.Tabs = nil
	for _, t := range in.Tabs {
		tabs, err := t.separate()
		if err != nil {
			return err
		}
		sp.Tabs = append(sp.Tabs, tabs...)
	}
	return nil
}

// adoptSplits makes the tabs that separate has made in the saved session b tabs like
// all others, with IDs of the session.
func (s *Session) adoptSplits(b []byte) error {
	var saved struct {
		Session struct {
			Spaces []struct{ Tabs []splitTab }
		}
	}
	if err := json.Unmarshal(b, &saved); err != nil {
		return err
	}
	for i, sp := range s.Spaces {
		if sp == nil {
			continue
		}
		for _, t := range saved.Session.Spaces[i].Tabs {
			s.noteZoomed(sp, t.ID, t.Zoomed)
		}
		ids := map[ID]ID{}
		for _, t := range sp.Tabs {
			if _, made := SplitFrom(t.ID); made {
				old := t.ID
				t.ID = s.newID(prefixTab)
				ids[old] = t.ID
			}
		}
		for _, t := range sp.Tabs {
			if id := ids[t.Back]; id != "" {
				t.Back = id
			}
		}
	}
	return nil
}

// noteZoomed makes the zoomed pane of a tab, the only one that was in sight, the one
// of the tab that was used last. What was used last says where a client starts.
func (s *Session) noteZoomed(sp *Space, tab, zoomed ID) {
	parts := map[ID]bool{} // the panes of the tab
	for _, t := range sp.Tabs {
		if was, _ := SplitFrom(t.ID); was == tab {
			parts[t.Key()] = true
		}
	}
	first := sp.tab(tab)
	if first == nil || !parts[zoomed] {
		return
	}
	at := slices.IndexFunc(s.Recent, func(p ID) bool { return parts[p] })
	if at < 0 {
		tabs := sp.StackTabs(first.Stack)
		if tabs[0] != first || slices.ContainsFunc(tabs, func(t *Tab) bool { return slices.Contains(s.Recent, t.Pane.ID) }) {
			return // another tab was in sight
		}
		at = len(s.Recent)
	}
	rest := slices.DeleteFunc(slices.Clone(s.Recent), func(p ID) bool { return p == zoomed })
	s.Recent = slices.Insert(rest, at, zoomed)
}
