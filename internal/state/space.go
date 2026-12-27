package state

import (
	"fmt"
	"slices"
	"strings"
)

// move relocates the element at from to index to, both clamped to the list.
func move[T any](list []T, from, to int) []T {
	to = max(0, min(to, len(list)-1))
	v := list[from]
	list = slices.Delete(list, from, from+1)
	return slices.Insert(list, to, v)
}

// NewSpace adds a space with one tab and one pane. An empty name is an
// automatic one, the space number until FollowName says otherwise.
func (s *Session) NewSpace(name, host string) ID {
	return s.newSpace(name, name == "", host)
}

// NewAutoSpace is NewSpace with an automatic name that starts as name.
func (s *Session) NewAutoSpace(name, host string) ID {
	return s.newSpace(name, true, host)
}

func (s *Session) newSpace(name string, auto bool, host string) ID {
	sp := s.putSpace(name, auto, host)
	s.addTab(sp, sp.Root.Stack, "", "")
	s.normalize()
	return sp.ID
}

// putSpace adds a space with one stack whose first tab the caller adds.
func (s *Session) putSpace(name string, auto bool, host string) *Space {
	sp := &Space{ID: s.newID(prefixSpace), Name: defaultName(name, len(s.Spaces)+1), AutoName: auto, Host: host,
		Root: &Node{Stack: s.newID(prefixStack)}, Cols: DefaultCols, Rows: DefaultRows}
	s.Spaces = append(s.Spaces, sp)
	s.emit(Event{Kind: EvSpaceCreated, Space: sp.ID})
	return sp
}

// RenameSpace changes the name of a space. An empty name makes it automatic
// again, and it keeps the old one until FollowName.
func (s *Session) RenameSpace(id ID, name string) error {
	sp, err := s.FindSpace(id)
	if err != nil {
		return err
	}
	if sp.AutoName = strings.TrimSpace(name) == ""; !sp.AutoName {
		sp.Name = name
	}
	s.emit(Event{Kind: EvSpaceRenamed, Space: id})
	return nil
}

// MoveSpace puts a space at index in the space list. A pinned space stays
// among the pinned ones and any other below them.
func (s *Session) MoveSpace(id ID, index int) error {
	sp, err := s.FindSpace(id)
	if err != nil {
		return err
	}
	from := slices.Index(s.Spaces, sp)
	if sp.Pinned {
		index = min(index, s.pinned()-1)
	} else {
		index = max(index, s.pinned())
	}
	s.Spaces = move(s.Spaces, from, index)
	s.emit(Event{Kind: EvSpaceMoved, Space: id})
	return nil
}

// PinSpace pins a space or unpins it. It goes to the border between the two
// groups: a pinned one to the end of the pinned ones, an unpinned one to the
// start of the others.
func (s *Session) PinSpace(id ID, pinned bool) error {
	sp, err := s.FindSpace(id)
	if err != nil || sp.Pinned == pinned {
		return err
	}
	from := slices.Index(s.Spaces, sp)
	to := s.pinned()
	if !pinned {
		to--
	}
	sp.Pinned = pinned
	s.Spaces = move(s.Spaces, from, to)
	s.emit(Event{Kind: EvSpacePinned, Space: id})
	return nil
}

// pinned counts the pinned spaces.
func (s *Session) pinned() (n int) {
	for _, sp := range s.Spaces {
		n += b2i(sp.Pinned)
	}
	return n
}

// NoteSpace reports EvSpaceGit: the repository of a space, which the model
// does not hold, has changed.
func (s *Session) NoteSpace(id ID) error {
	if _, err := s.FindSpace(id); err != nil {
		return err
	}
	s.emit(Event{Kind: EvSpaceGit, Space: id})
	return nil
}

// NoteSpaceMetadata reports EvSpaceMetadata: what scripts say about a space,
// which the model does not hold, has changed.
func (s *Session) NoteSpaceMetadata(id ID) error {
	if _, err := s.FindSpace(id); err != nil {
		return err
	}
	s.emit(Event{Kind: EvSpaceMetadata, Space: id})
	return nil
}

// CloseSpace removes a space with all its tabs and panes. Clients that looked
// at it move to the neighbouring space, on the tab they used there last.
func (s *Session) CloseSpace(id ID) error {
	sp, err := s.FindSpace(id)
	if err != nil {
		return err
	}
	s.dropSpace(sp)
	s.normalize()
	return nil
}

// dropSpace is CloseSpace without normalize.
func (s *Session) dropSpace(sp *Space) {
	i := slices.Index(s.Spaces, sp)
	for _, c := range s.clients {
		if len(s.Spaces) > 1 && c.space == sp.ID {
			c.space = s.Spaces[max(i-1, 0)+b2i(i == 0)].ID
		}
	}
	s.Spaces = slices.Delete(s.Spaces, i, i+1)
	s.emit(Event{Kind: EvSpaceClosed, Space: sp.ID})
	for _, t := range sp.Tabs {
		s.endMirrors(t)
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (s *Session) addTab(sp *Space, stack ID, name string, group ID) *Tab {
	return s.addTabWith(sp, stack, name, group, "")
}

// addTabWith is addTab for a pane that has an ID already.
func (s *Session) addTabWith(sp *Space, stack ID, name string, group, pane ID) *Tab {
	t := s.putTab(sp, stack, name, group)
	if pane == "" {
		pane = s.newID(prefixPane)
	}
	t.Pane.ID = pane
	s.emit(Event{Kind: EvPaneCreated, Space: sp.ID, Tab: t.ID, Pane: pane})
	return t
}

// putTab adds a tab whose pane or kind the caller sets.
func (s *Session) putTab(sp *Space, stack ID, name string, group ID) *Tab {
	t := &Tab{ID: s.newID(prefixTab), Name: name, Group: group, Stack: stack}
	for _, st := range sp.Stacks() {
		if st.ID == stack {
			t.resize(st.Content, sp.cell)
		}
	}
	sp.Tabs = append(sp.Tabs, t)
	s.emit(Event{Kind: EvTabCreated, Space: sp.ID, Tab: t.ID, Group: group, Stack: stack})
	return t
}

// NewTab adds a tab with one pane at the end of a space, optionally in a
// worktree group of that space. It goes into the stack that is active for the
// client that acted last.
func (s *Session) NewTab(space ID, name string, group ID) (ID, error) {
	sp, err := s.FindSpace(space)
	if err != nil {
		return "", err
	}
	return s.NewTabIn(s.stackFor(sp), name, group)
}

// NewTabIn is NewTab for a given stack.
func (s *Session) NewTabIn(stack ID, name string, group ID) (ID, error) {
	sp, err := s.FindStack(stack)
	if err != nil {
		return "", err
	}
	if err := checkGroup(sp, group); err != nil {
		return "", err
	}
	t := s.addTab(sp, stack, name, group)
	s.normalize()
	return t.ID, nil
}

// NewTabFrom adds a tab with one pane to the stack and worktree group of another
// tab, which shows again when the new one closes.
func (s *Session) NewTabFrom(from ID) (ID, error) {
	sp, t, err := s.FindTab(from)
	if err != nil {
		return "", err
	}
	made := s.addTab(sp, t.Stack, "", t.Group)
	made.Back = from
	s.normalize()
	return made.ID, nil
}

func checkGroup(sp *Space, group ID) error {
	if group == "" || slices.ContainsFunc(sp.Groups, func(g *Group) bool { return g.ID == group }) {
		return nil
	}
	return fmt.Errorf("%w: group %q", ErrNotFound, group)
}

// RenameTab changes the name of a tab, an empty one takes it away.
func (s *Session) RenameTab(id ID, name string) error {
	sp, t, err := s.FindTab(id)
	if err != nil {
		return err
	}
	if strings.TrimSpace(name) == "" {
		name = ""
	}
	t.Name = name
	s.emit(Event{Kind: EvTabRenamed, Space: sp.ID, Tab: id})
	return nil
}

// CloseTab removes a tab. Closing the last tab of a stack removes the stack, and
// closing that of a space closes the space.
func (s *Session) CloseTab(id ID) error {
	sp, t, err := s.FindTab(id)
	if err != nil {
		return err
	}
	if len(sp.Tabs) == 1 {
		return s.CloseSpace(sp.ID)
	}
	s.dropTab(sp, t)
	s.normalize()
	return nil
}

// dropTab removes a tab that is not the only one of its space, without normalize.
func (s *Session) dropTab(sp *Space, t *Tab) {
	s.takeTab(sp, t)
	for _, o := range sp.Tabs {
		if o.Back == t.ID {
			o.Back = t.Back
		}
	}
	s.emit(Event{Kind: EvTabClosed, Space: sp.ID, Tab: t.ID, Stack: t.Stack})
	s.dropEmpty(sp, t.Stack)
	s.endMirrors(t)
}

// MoveTab puts a tab at index in a space, which may be another one, where it
// goes into the stack NewTab would take. The tab and its panes keep their IDs.
// The last tab of a space cannot leave it, nor one that shows a folder or file, and a
// tab leaving its space drops its worktree group. A mirror of it there goes.
func (s *Session) MoveTab(id, space ID, index int) error {
	src, t, err := s.FindTab(id)
	if err != nil {
		return err
	}
	dst, err := s.FindSpace(space)
	if err != nil {
		return err
	}
	if src == dst {
		s.moveTab(src, dst, t, t.Stack, index)
		return nil
	}
	if err := s.checkLeave(src, dst, t); err != nil {
		return err
	}
	s.moveTab(src, dst, t, s.stackFor(dst), index)
	return nil
}

func (s *Session) checkLeave(src, dst *Space, t *Tab) error {
	switch {
	case src == dst:
	case t.Kind != KindTerminal && t.Kind != KindMirror:
		return fmt.Errorf("%w: a tab that shows %s stays in the space with its folder", ErrInvalid, t.Kind)
	case len(src.Tabs) == 1:
		return fmt.Errorf("%w: last tab of a space cannot move", ErrInvalid)
	case t.Kind == KindMirror:
		return s.checkMirror(dst, t.Of)
	}
	return nil
}

// AddGroup adds a worktree group to a space.
func (s *Session) AddGroup(space ID, name, path, branch string) (ID, error) {
	sp, err := s.FindSpace(space)
	if err != nil {
		return "", err
	}
	if err := checkName(name); err != nil {
		return "", err
	}
	g := &Group{ID: s.newID(prefixGroup), Name: name, Path: path, Branch: branch}
	sp.Groups = append(sp.Groups, g)
	s.emit(Event{Kind: EvGroupCreated, Space: space, Group: g.ID})
	return g.ID, nil
}

// RenameGroup changes the name of a group.
func (s *Session) RenameGroup(id ID, name string) error {
	sp, g, err := s.FindPlace(id)
	if err != nil || g == nil {
		return fmt.Errorf("%w: group %q", ErrNotFound, id)
	}
	if err := checkName(name); err != nil {
		return err
	}
	g.Name = name
	s.emit(Event{Kind: EvGroupRenamed, Space: sp.ID, Group: id})
	return nil
}

// RemoveGroup removes a group and closes its tabs. Nothing outside the model
// is touched, so the worktree on disk stays.
func (s *Session) RemoveGroup(space, group ID) error {
	sp, err := s.FindSpace(space)
	if err != nil {
		return err
	}
	if err := checkGroup(sp, group); err != nil || group == "" {
		return fmt.Errorf("%w: group %q", ErrNotFound, group)
	}
	sp.Groups = slices.DeleteFunc(sp.Groups, func(g *Group) bool { return g.ID == group })
	var tabs []ID
	for _, t := range sp.Tabs {
		if t.Group == group {
			tabs = append(tabs, t.ID)
		}
	}
	for _, id := range tabs {
		if _, _, err := s.FindTab(id); err == nil {
			_ = s.CloseTab(id)
		}
	}
	s.emit(Event{Kind: EvGroupRemoved, Space: space, Group: group})
	return nil
}

// SetTabGroup assigns a tab to a group of its space, or "" for none.
func (s *Session) SetTabGroup(tab, group ID) error {
	sp, t, err := s.FindTab(tab)
	if err != nil {
		return err
	}
	if err := checkGroup(sp, group); err != nil {
		return err
	}
	switch {
	case t.Kind == KindMirror:
		return fmt.Errorf("%w: a mirror belongs to no worktree", ErrInvalid)
	case t.Kind != KindTerminal:
		return fmt.Errorf("%w: a tab that shows %s belongs to the folder it shows", ErrInvalid, t.Kind)
	}
	t.Group = group
	s.emit(Event{Kind: EvTabGrouped, Space: sp.ID, Tab: tab, Group: group})
	return nil
}
