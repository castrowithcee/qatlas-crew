package state

import "fmt"

// Kind says what a tab shows. All but a terminal are drawn by the clients
// themselves: such a tab has no pane but a folder, Tab.Dir, and belongs to the
// space or worktree group with that folder.
type Kind string

// The kinds of tabs.
const (
	KindTerminal Kind = ""
	KindOverview Kind = "overview"
	KindFiles    Kind = "files"
	KindGit      Kind = "git"
)

func (k Kind) known() bool {
	switch k {
	case KindTerminal, KindOverview, KindFiles, KindGit:
		return true
	}
	return false
}

// single reports that a space and each of its worktree groups has at most one
// tab of the kind.
func (k Kind) single() bool { return k != KindTerminal }

// Key names a tab where otherwise its pane is named: it is the ID of that, or of
// the tab itself if it has none.
func (t *Tab) Key() ID {
	if t.Kind == KindTerminal {
		return t.Pane.ID
	}
	return t.ID
}

func (t *Tab) noTerminal() error {
	return fmt.Errorf("%w: tab %q shows %s and has no terminal", ErrInvalid, t.ID, t.Kind)
}

// FindKey returns the tab with the given Key and its space.
func (s *Session) FindKey(key ID) (*Space, *Tab, error) {
	if key == "" {
		return nil, nil, fmt.Errorf("%w: no terminal is active", ErrNotFound)
	}
	for _, sp := range s.Spaces {
		for _, t := range sp.Tabs {
			if t.Key() == key {
				return sp, t, nil
			}
		}
	}
	return nil, nil, fmt.Errorf("%w: pane %q", ErrNotFound, key)
}

// Showing returns the tab of a space, or with group of that worktree group, that
// shows kind, nil if there is none.
func (sp *Space) Showing(kind Kind, group ID) *Tab {
	for _, t := range sp.Tabs {
		if t.Kind == kind && t.Group == group {
			return t
		}
	}
	return nil
}

// NewTabOf is NewTabIn for a tab without a terminal, which shows dir. Without a
// stack it goes where NewTab would put it. There must be none Showing the same.
func (s *Session) NewTabOf(kind Kind, dir string, space, stack ID, name string, group ID) (ID, error) {
	sp, err := s.FindSpace(space)
	if err != nil {
		return "", err
	}
	if stack == "" {
		stack = s.stackFor(sp)
	}
	switch err := checkGroup(sp, group); {
	case err != nil:
		return "", err
	case !sp.hasStack(stack):
		return "", fmt.Errorf("%w: stack %q in space %q", ErrNotFound, stack, space)
	case kind == KindTerminal || !kind.known() || dir == "":
		return "", fmt.Errorf("%w: a tab of kind %q for %q", ErrInvalid, kind, dir)
	case kind.single() && sp.Showing(kind, group) != nil:
		return "", fmt.Errorf("%w: tab %q shows %s already", ErrInvalid, sp.Showing(kind, group).ID, kind)
	}
	t := s.putTab(sp, stack, name, group)
	t.Kind, t.Dir = kind, dir
	s.normalize()
	return t.ID, nil
}

// NewSpaceOf is NewSpace with a tab without a terminal, see NewTabOf.
func (s *Session) NewSpaceOf(kind Kind, dir, name string) (space, tab ID, err error) {
	if kind == KindTerminal || !kind.known() || dir == "" {
		return "", "", fmt.Errorf("%w: a tab of kind %q for %q", ErrInvalid, kind, dir)
	}
	sp := s.putSpace(name, name == "", "")
	tab, err = s.NewTabOf(kind, dir, sp.ID, sp.Root.Stack, "", "")
	return sp.ID, tab, err
}

// validateKinds checks what the tabs of a space show.
func validateKinds(sp *Space) (errs []error) {
	type place struct {
		kind  Kind
		group ID
	}
	seen := map[place]bool{}
	for _, t := range sp.Tabs {
		at := place{t.Kind, t.Group}
		switch {
		case !t.Kind.known():
			errs = append(errs, fmt.Errorf("tab %s has unknown kind %q", t.ID, t.Kind))
		case (t.Kind == KindTerminal) != (t.Dir == ""):
			errs = append(errs, fmt.Errorf("tab %s of kind %q has folder %q", t.ID, t.Kind, t.Dir))
		case t.Kind != KindTerminal && t.Pane != (Pane{}):
			errs = append(errs, fmt.Errorf("tab %s of kind %q has a pane", t.ID, t.Kind))
		case t.Kind.single() && seen[at]:
			errs = append(errs, fmt.Errorf("space %s has more than one tab of kind %q in group %q", sp.ID, t.Kind, t.Group))
		}
		seen[at] = true
	}
	return errs
}
