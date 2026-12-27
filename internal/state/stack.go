package state

import (
	"fmt"
	"slices"
)

// Stack is an area of a space that shows one of its tabs. Both places are in
// the space. The row above Content has its tabs, see belowTabs. The column right
// of it is for the line to a stack beside it.
type Stack struct {
	ID      ID
	Rect    Rect
	Content Rect
}

func (sp *Space) full() Rect { return Rect{0, 0, sp.Cols, sp.Rows} }

// Alone reports that a client sees one stack of the space at a time, which then
// has the room of all.
func (sp *Space) Alone() bool { return sp.Zoomed || sp.OneTab }

// Stacks lists the stacks of the space in tree order, none if it comes from a
// server that does not know them. In a space that is Alone each fills it.
func (sp *Space) Stacks() []Stack {
	if sp.Root == nil {
		return nil
	}
	tiles := sp.Root.tiles(sp.full(), nil)
	out := make([]Stack, len(tiles))
	for i, t := range tiles {
		if sp.Alone() {
			t.Rect = sp.full()
		}
		out[i] = Stack{ID: t.Stack, Rect: t.Rect, Content: t.Rect.belowTabs()}
		if t.Rect.X+t.Rect.W < sp.Cols {
			out[i].Content.W = max(t.Rect.W-1, 1)
		}
	}
	return out
}

// belowTabs is the room of a stack at r for the contents of its tabs, at least
// one cell. At the top of the space the row of the tabs is outside of it. A stack
// of a single row has no other one for its tabs.
func (r Rect) belowTabs() Rect {
	if r.Y > 0 && r.H > 1 {
		r.Y, r.H = r.Y+1, r.H-1
	}
	r.W, r.H = max(r.W, 1), max(r.H, 1)
	return r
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

// Borders lists the borders between the stacks of the space, none while it is
// Alone.
func (sp *Space) Borders() []Border {
	if sp.Root == nil || sp.Alone() {
		return nil
	}
	return sp.Root.borders(sp.full(), nil)
}

// Neighbor returns the stack next to the given one in direction d, also while
// the space is Alone. ok is false at the edge.
func (sp *Space) Neighbor(stack ID, d Direction) (id ID, ok bool) {
	if !d.valid() || !sp.hasStack(stack) {
		return "", false
	}
	return neighbor(sp.Root.tiles(sp.full(), nil), stack, d)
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
// of its space, in the order of Stacks. If the space is Alone or the client shows
// one tab at a time, it is only that of the active stack.
func (s *Session) ShownTabs(id ClientID) ([]ID, error) {
	tabs, err := s.ActiveTabs(id)
	if len(tabs) == 0 {
		return nil, err
	}
	c := s.clients[id]
	if sp, err := s.FindSpace(c.space); err == nil && (c.oneTab || sp.Alone()) {
		return []ID{c.tab()}, nil
	}
	return tabs, nil
}

// ActiveTabs lists the active tab of every stack of the space a client looks at,
// in sight or not, in the order of Stacks.
func (s *Session) ActiveTabs(id ClientID) ([]ID, error) {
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

// SelectLastStack shows the stack a client used before its active one, in
// whatever space that is. Without one nothing happens.
func (s *Session) SelectLastStack(id ClientID) error {
	c, err := s.client(id)
	if err != nil {
		return err
	}
	for _, key := range c.recent {
		if _, t, err := s.FindKey(key); err == nil && t.Stack != c.stack[c.space] {
			return s.SelectStack(id, t.Stack)
		}
	}
	return nil
}

// SwapStacks exchanges the places of two stacks of one space.
func (s *Session) SwapStacks(a, b ID) error {
	sp, err := s.FindStack(a)
	if err != nil {
		return err
	}
	if !sp.hasStack(b) {
		return fmt.Errorf("%w: stack %q is not in the space of %q", ErrInvalid, b, a)
	}
	la, _ := findLeaf(sp.Root, nil, a)
	lb, _ := findLeaf(sp.Root, nil, b)
	la.Stack, lb.Stack = b, a
	s.stacksChanged(sp)
	return nil
}

// ZoomStacks lets every client see only its active stack of a space, or with on
// unset all of them again. Splitting ends it, and so does closing the last but
// one. With one stack nothing happens.
func (s *Session) ZoomStacks(space ID, on bool) error {
	sp, err := s.FindSpace(space)
	if err != nil || sp.Zoomed == on || on && sp.Root.leaf() {
		return err
	}
	sp.Zoomed = on
	s.stacksChanged(sp)
	s.settlePlaces()
	return nil
}

// SplitStack puts a new stack on side d of another one and returns its only tab,
// which has one new pane. ratio is its share of the old one and counts as a dragged
// border. With 0 the row is evened out, or if it is dragged, the stack halved. name
// and group are as in NewTab.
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
	sp.Zoomed = false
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
	if err := s.checkLeave(src, dst, t); err != nil {
		return err
	}
	s.moveTabTo(src, dst, t, stack, index)
	return nil
}

func (s *Session) moveTabTo(src, dst *Space, t *Tab, stack ID, index int) {
	mirror := dst.ShowingPane(t.Pane.ID) // goes with the move
	rest := slices.DeleteFunc(slices.Clone(dst.Tabs), func(o *Tab) bool { return o == t || o == mirror })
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
}

// MoveTabBeside is MoveTabTo for a new stack on side d of another one. ratio is
// as in SplitStack. The only tab of a stack cannot go beside that.
func (s *Session) MoveTabBeside(id, stack ID, d Direction, ratio float64) error {
	src, t, err := s.FindTab(id)
	if err != nil {
		return err
	}
	dst, err := s.checkSplit(stack, d)
	if err != nil {
		return err
	}
	if err := s.checkLeave(src, dst, t); err != nil {
		return err
	}
	if t.Stack == stack && len(src.StackTabs(stack)) == 1 {
		return fmt.Errorf("%w: the stack has no other tab", ErrInvalid)
	}
	s.moveTab(src, dst, t, s.putStack(dst, stack, d, ratio), len(dst.Tabs))
	s.stacksChanged(dst)
	return nil
}

// moveTab puts a tab into a stack of dst, at index in the tabs of that space without a
// mirror of it, which goes. If src has no other tab, it goes too.
func (s *Session) moveTab(src, dst *Space, t *Tab, stack ID, index int) {
	from := t.Stack
	if from == stack {
		src.Tabs = move(src.Tabs, slices.Index(src.Tabs, t), index)
	} else {
		mirror, follow := s.meetMirror(dst, t)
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
		if mirror != nil {
			s.dropEmpty(dst, mirror.Stack)
		}
	}
	if src != dst {
		t.Group = ""
	}
	s.emit(Event{Kind: EvTabMoved, Space: dst.ID, Tab: t.ID, Stack: stack})
	if len(src.Tabs) == 0 {
		s.dropSpace(src)
	} else {
		s.dropEmpty(src, from)
	}
	s.fit(dst, "")
	s.normalize()
}

// takeTab takes a tab out of its space. Clients that have it active in its stack
// go to the one it was opened from, see NewTabFrom, or else next to it there.
func (s *Session) takeTab(sp *Space, t *Tab) {
	tabs := sp.StackTabs(t.Stack)
	if i := slices.Index(tabs, t); len(tabs) > 1 {
		next := tabs[max(i-1, 0)+b2i(i == 0)]
		if back := sp.tab(t.Back); back != nil && back.Stack == t.Stack {
			next = back
		}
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
			for _, key := range slices.Backward(c.recent) {
				if in, t, err := s.FindKey(key); err == nil && in == sp {
					c.stack[sp.ID] = t.Stack
				}
			}
		}
	}
	sp.Root.dropLeaf(leaf, parent)
	sp.Zoomed = sp.Zoomed && !sp.Root.leaf()
	s.emit(Event{Kind: EvStackClosed, Space: sp.ID, Stack: stack})
	s.stacksChanged(sp)
}

// SetStackRatio sets the share of a stack in the split it belongs to, which then
// counts as dragged. A ratio outside of 0 to 1 is clamped to MinRatio..MaxRatio.
func (s *Session) SetStackRatio(stack ID, ratio float64) error {
	sp, split, err := s.stackSplit(stack, 0)
	if err != nil {
		return err
	}
	if !(ratio > 0 && ratio < 1) {
		ratio = clampRatio(ratio)
	}
	if split.First.Stack != stack {
		ratio = 1 - ratio
	}
	split.Ratio, split.Dragged = ratio, true
	sp.Root.settle()
	s.stacksChanged(sp)
	return nil
}

// SetStackBorder moves the border on side d of a stack to ratio of the room of the
// nearest split that has that border. Only the two areas of the row at the border
// change, and the row counts as dragged.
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

// EvenStacks gives all areas of a row the same size again, and the row no longer
// counts as dragged: the row of the border on side d of a stack, or with d 0 the row
// the stack is in.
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

// fit gives every tab of a space the room its stack has for it.
func (s *Session) fit(sp *Space, by ClientID) {
	for _, st := range sp.Stacks() {
		for _, t := range sp.StackTabs(st.ID) {
			if t.resize(st.Content, sp.cell) {
				s.emit(Event{Kind: EvTabResized, Space: sp.ID, Tab: t.ID, Stack: st.ID, Client: by})
			}
		}
	}
}

func (t *Tab) resize(r Rect, cell Cell) (changed bool) {
	changed = t.Cols != r.W || t.Rows != r.H || t.cell != cell
	t.Cols, t.Rows, t.cell = r.W, r.H, cell
	return changed
}

// AddStacks puts the tabs of a space that comes from a time before there were
// stacks into one of the size of the tab used last. It runs before Check, which
// refuses what is broken.
func (s *Session) AddStacks() {
	for _, sp := range s.Spaces {
		if sp == nil || sp.Root != nil || len(sp.Tabs) == 0 {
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
