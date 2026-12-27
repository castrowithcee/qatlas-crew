package state

import (
	"fmt"
	"slices"
)

// Stack is an area of a space that shows one of its tabs.
type Stack struct {
	ID   ID
	Rect Rect // in the space
}

func (sp *Space) full() Rect { return Rect{0, 0, sp.Cols, sp.Rows} }

// Stacks lists the stacks of the space in tree order, none if it comes from a
// server that does not know them.
func (sp *Space) Stacks() []Stack {
	if sp.Root == nil {
		return nil
	}
	tiles := sp.Root.tiles(sp.full(), nil)
	out := make([]Stack, len(tiles))
	for i, t := range tiles {
		out[i] = Stack{ID: t.Pane, Rect: t.Rect}
	}
	return out
}

func (sp *Space) stackIDs() (ids []ID) {
	for _, st := range sp.Stacks() {
		ids = append(ids, st.ID)
	}
	return ids
}

// StackTabs lists the tabs of a stack in their order.
func (sp *Space) StackTabs(stack ID) []*Tab {
	var out []*Tab
	for _, t := range sp.Tabs {
		if t.Stack == stack {
			out = append(out, t)
		}
	}
	return out
}

// Borders lists the borders between the stacks of the space.
func (sp *Space) Borders() []Border {
	if sp.Root == nil {
		return nil
	}
	return sp.Root.borders(sp.full(), nil)
}

func (sp *Space) hasStack(id ID) bool {
	if sp.Root == nil {
		return false
	}
	leaf, _ := findLeaf(sp.Root, nil, id)
	return leaf != nil
}

func (sp *Space) tab(id ID) *Tab {
	if i := slices.IndexFunc(sp.Tabs, func(t *Tab) bool { return t.ID == id }); i >= 0 {
		return sp.Tabs[i]
	}
	return nil
}

// FindStack returns the space holding the stack.
func (s *Session) FindStack(id ID) (*Space, error) {
	for _, sp := range s.Spaces {
		if sp.hasStack(id) {
			return sp, nil
		}
	}
	return nil, fmt.Errorf("%w: stack %q", ErrNotFound, id)
}

// ShownTabs lists the tabs a client has in sight: the active one of every stack
// of its space, in the order of Stacks.
func (s *Session) ShownTabs(id ClientID) ([]ID, error) {
	c, err := s.client(id)
	if err != nil {
		return nil, err
	}
	sp, err := s.FindSpace(c.space)
	if err != nil {
		return nil, nil // there is no space at all
	}
	var out []ID
	for _, id := range sp.stackIDs() {
		out = append(out, c.active[id])
	}
	return out, nil
}

// stackFor returns the stack of sp that is active for the client that acted
// last, else the first one.
func (s *Session) stackFor(sp *Space) ID {
	if c := s.clients[s.lastActive]; c != nil && sp.hasStack(c.stack[sp.ID]) {
		return c.stack[sp.ID]
	}
	return sp.Root.firstLeaf()
}

// SelectStack makes a stack the active one of a client, on the tab it has there.
func (s *Session) SelectStack(id ClientID, stack ID) error {
	c, err := s.client(id)
	if err != nil {
		return err
	}
	if _, err := s.FindStack(stack); err != nil {
		return err
	}
	return s.SelectTab(id, c.active[stack])
}

// SplitStack puts a new stack on side d of another one and returns its only tab,
// which has one new pane. ratio is as in SplitPane, name and group as in NewTab.
func (s *Session) SplitStack(stack ID, d Direction, ratio float64, name string, group ID) (ID, error) {
	sp, err := s.checkSplit(stack, d)
	if err != nil {
		return "", err
	}
	if err := checkGroup(sp, group); err != nil {
		return "", err
	}
	t := s.addTab(sp, s.putStack(sp, stack, d, ratio), name, group)
	s.stacksChanged(sp)
	s.normalize()
	return t.ID, nil
}

func (s *Session) checkSplit(stack ID, d Direction) (*Space, error) {
	if !d.valid() {
		return nil, invalidDirection(d)
	}
	return s.FindStack(stack)
}

// putStack adds a stack whose first tab the caller adds.
func (s *Session) putStack(sp *Space, beside ID, d Direction, ratio float64) ID {
	leaf, _ := findLeaf(sp.Root, nil, beside)
	id := s.newID(prefixStack)
	sp.Root.splitLeaf(leaf, &Node{Stack: id}, d, ratio)
	s.emit(Event{Kind: EvStackCreated, Space: sp.ID, Stack: id})
	return id
}

// MoveTabTo puts a tab at index among those of a stack. The rules of MoveTab for
// another space hold. A stack left empty goes. Clients that look at the tab
// follow it.
func (s *Session) MoveTabTo(id, stack ID, index int) error {
	src, t, err := s.FindTab(id)
	if err != nil {
		return err
	}
	dst, err := s.FindStack(stack)
	if err != nil {
		return err
	}
	if err := checkLeave(src, dst); err != nil {
		return err
	}
	rest := slices.DeleteFunc(slices.Clone(dst.Tabs), func(o *Tab) bool { return o == t })
	at, seen := len(rest), 0
	for i, o := range rest {
		if o.Stack != stack {
			continue
		}
		if seen >= index {
			at = i
			break
		}
		at, seen = i+1, seen+1
	}
	s.moveTab(src, dst, t, stack, at)
	return nil
}

// MoveTabBeside is MoveTabTo for a new stack on side d of another one. ratio is
// as in SplitPane. The only tab of a stack cannot go beside that.
func (s *Session) MoveTabBeside(id, stack ID, d Direction, ratio float64) error {
	src, t, err := s.FindTab(id)
	if err != nil {
		return err
	}
	dst, err := s.checkSplit(stack, d)
	if err != nil {
		return err
	}
	if err := checkLeave(src, dst); err != nil {
		return err
	}
	if t.Stack == stack && len(src.StackTabs(stack)) == 1 {
		return fmt.Errorf("%w: the stack has no other tab", ErrInvalid)
	}
	s.moveTab(src, dst, t, s.putStack(dst, stack, d, ratio), len(dst.Tabs))
	s.stacksChanged(dst)
	return nil
}

// moveTab puts a tab into a stack of dst, at index in the tabs of that space.
func (s *Session) moveTab(src, dst *Space, t *Tab, stack ID, index int) {
	from := t.Stack
	if from == stack {
		src.Tabs = move(src.Tabs, slices.Index(src.Tabs, t), index)
	} else {
		var follow []*client
		for _, c := range s.clients {
			if c.tab() == t.ID {
				follow = append(follow, c)
			}
		}
		s.takeTab(src, t)
		dst.Tabs = slices.Insert(dst.Tabs, max(0, min(index, len(dst.Tabs))), t)
		t.Stack = stack
		for _, c := range follow {
			c.show(dst, t)
		}
	}
	if src != dst {
		t.Group = ""
	}
	s.emit(Event{Kind: EvTabMoved, Space: dst.ID, Tab: t.ID, Stack: stack})
	s.dropEmpty(src, from)
	s.fit(dst, "")
	s.normalize()
}

// takeTab takes a tab out of its space. Clients that have it active in its stack
// go to the one next to it there.
func (s *Session) takeTab(sp *Space, t *Tab) {
	tabs := sp.StackTabs(t.Stack)
	if i := slices.Index(tabs, t); len(tabs) > 1 {
		next := tabs[max(i-1, 0)+b2i(i == 0)]
		for _, c := range s.clients {
			if c.active[t.Stack] == t.ID {
				c.active[t.Stack] = next.ID
			}
		}
	}
	sp.Tabs = slices.DeleteFunc(sp.Tabs, func(o *Tab) bool { return o == t })
}

// dropEmpty removes a stack without tabs, unless it is the only one of its
// space. Clients that have it active go back to the stack they used before it,
// else to one that takes its room.
func (s *Session) dropEmpty(sp *Space, stack ID) {
	leaf, parent := findLeaf(sp.Root, nil, stack)
	if parent == nil || len(sp.StackTabs(stack)) > 0 {
		return
	}
	next := parent.other(leaf).firstLeaf()
	for _, c := range s.clients {
		if c.stack[sp.ID] == stack {
			c.stack[sp.ID] = next
			for _, pane := range slices.Backward(c.recent) {
				if in, t, err := s.FindPane(pane); err == nil && in == sp {
					c.stack[sp.ID] = t.Stack
				}
			}
		}
	}
	sp.Root.dropLeaf(leaf, parent)
	s.emit(Event{Kind: EvStackClosed, Space: sp.ID, Stack: stack})
	s.stacksChanged(sp)
}

// SetStackBorder is SetBorder for the border on side d of a stack.
func (s *Session) SetStackBorder(stack ID, d Direction, ratio float64) error {
	if !d.valid() {
		return invalidDirection(d)
	}
	sp, split, err := s.stackSplit(stack, d)
	if err != nil {
		return err
	}
	sp.Root.move(sp.full(), split, ratio)
	s.stacksChanged(sp)
	return nil
}

// EvenStacks is EvenRow for the border on side d of a stack, or with d 0 for the
// row the stack is in.
func (s *Session) EvenStacks(stack ID, d Direction) error {
	if d != 0 && !d.valid() {
		return invalidDirection(d)
	}
	sp, split, err := s.stackSplit(stack, d)
	if err != nil {
		return err
	}
	sp.Root.evenOut(split)
	s.stacksChanged(sp)
	return nil
}

func (s *Session) stackSplit(stack ID, d Direction) (*Space, *Node, error) {
	sp, err := s.FindStack(stack)
	if err != nil {
		return nil, nil, err
	}
	split := sp.Root.splitOf(stack, d)
	if split == nil {
		return nil, nil, noBorder(stack)
	}
	return sp, split, nil
}

func (s *Session) stacksChanged(sp *Space) {
	s.emit(Event{Kind: EvStacksChanged, Space: sp.ID})
	s.fit(sp, "")
}

// fit gives every tab of a space the size of its stack.
func (s *Session) fit(sp *Space, by ClientID) {
	for _, st := range sp.Stacks() {
		for _, t := range sp.StackTabs(st.ID) {
			if t.resize(st.Rect, sp.cell) {
				s.emit(Event{Kind: EvTabResized, Space: sp.ID, Tab: t.ID, Stack: st.ID, Client: by})
			}
		}
	}
}

// resize gives a tab the size of its stack, which may be too small for a cell.
func (t *Tab) resize(r Rect, cell Cell) (changed bool) {
	cols, rows := max(r.W, 1), max(r.H, 1)
	changed = t.Cols != cols || t.Rows != rows || t.cell != cell
	t.Cols, t.Rows, t.cell = cols, rows, cell
	return changed
}

// addStacks puts the tabs of a space that was saved before there were stacks
// into one of the size of the tab used last. It runs before Check, which refuses
// what is broken.
func (s *Session) addStacks() {
	for _, sp := range s.Spaces {
		if sp == nil || len(sp.Tabs) == 0 || slices.ContainsFunc(sp.Tabs, func(t *Tab) bool {
			return t == nil || checkNode(t.Root, false) != nil
		}) {
			return
		}
	}
	for _, sp := range s.Spaces {
		if sp.Root != nil {
			continue
		}
		sp.Root = &Node{Stack: s.newID(prefixStack)}
		for _, t := range sp.Tabs {
			t.Stack = sp.Root.Stack
		}
		if _, t, err := s.FindPane(s.LastPane("", sp.ID)); err == nil {
			sp.Cols, sp.Rows = t.Cols, t.Rows
		}
		s.fit(sp, "")
	}
}
