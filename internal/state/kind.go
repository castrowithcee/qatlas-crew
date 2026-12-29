package state

import (
	"cmp"
	"fmt"
	"strings"
)

// Kind says what a tab shows. All but a terminal and a mirror are drawn by the clients
// themselves: such a tab has no pane but a folder, Tab.Dir, and belongs to the
// space or worktree group with that folder. That of a file may be another one, its
// file is Tab.Path below it. With Tab.Away it is another one for the other kinds too.
type Kind string

// The kinds of tabs.
const (
	KindTerminal Kind = ""
	KindOverview Kind = "overview"
	KindFiles    Kind = "files"
	KindGit      Kind = "git"
	KindFile     Kind = "file"
	KindDiff     Kind = "diff"   // what the client has chosen in its git, which only that knows
	KindMirror   Kind = "mirror" // see mirror.go
)

func (k Kind) known() bool {
	switch k {
	case KindTerminal, KindOverview, KindFiles, KindGit, KindFile, KindDiff, KindMirror:
		return true
	}
	return false
}

// single reports that a space and each of its worktree groups has at most one
// tab of the kind, apart from those that are Away.
func (k Kind) single() bool { return k != KindTerminal && k != KindFile && k != KindMirror }

// Content is what a tab without a terminal shows: Dir, or for KindFile the file Path
// below it, with slashes. For KindMirror it is only the pane Of. Away says that the
// space has another folder than Dir.
type Content struct {
	Kind      Kind
	Dir, Path string
	Of        ID
	Away      bool
}

// Content is what the tab shows.
func (t *Tab) Content() Content { return Content{t.Kind, t.Dir, t.Path, t.Of, t.Away} }

// Same is equal for contents of which a space, or a worktree group of it, has only one tab.
func (c Content) Same() Content {
	switch {
	case c.Kind.single() && c.Away:
		return Content{Kind: c.Kind, Dir: c.Dir, Away: true}
	case c.Kind.single():
		return Content{Kind: c.Kind}
	}
	return Content{Kind: c.Kind, Path: c.File(), Of: c.Of}
}

// File is the whole path of the file, "" for another kind. The machine may be one with Windows.
func (c Content) File() string {
	if c.Kind != KindFile {
		return ""
	}
	if strings.HasPrefix(c.Dir, "/") {
		return strings.TrimRight(c.Dir, "/") + "/" + c.Path
	}
	return strings.ReplaceAll(strings.TrimRight(c.Dir, `/\`)+"/"+c.Path, "/", `\`)
}

func (c Content) check() error {
	if c.Kind == KindTerminal || !c.fits() {
		return fmt.Errorf("%w: a tab of kind %q for %q in %q", ErrInvalid, c.Kind, c.Path, c.Dir)
	}
	return nil
}

// fits reports that c has what its kind needs and nothing else.
func (c Content) fits() bool {
	return c.Kind.known() && (c.Dir == "") == (c.Kind == KindTerminal || c.Kind == KindMirror) &&
		(c.Path != "") == (c.Kind == KindFile) && (c.Of != "") == (c.Kind == KindMirror) && (!c.Away || c.Kind.single())
}

// Key names a tab where otherwise its pane is named: it is the ID of that, or of
// the tab itself if it has none.
func (t *Tab) Key() ID {
	if t.Kind == KindTerminal {
		return t.Pane.ID
	}
	return t.ID
}

func (t *Tab) noTerminal() error {
	if t.Kind == KindMirror {
		return fmt.Errorf("%w: tab %q mirrors pane %q of another space and has no terminal of its own", ErrInvalid, t.ID, t.Of)
	}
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
	return sp.ShowingSame(Content{Kind: kind}, group)
}

// ShowingSame is Showing for a content with its Dir and Path, which a file needs.
func (sp *Space) ShowingSame(c Content, group ID) *Tab {
	for _, t := range sp.Tabs {
		if t.Group == group && t.Kind == c.Kind && t.Content().Same() == c.Same() {
			return t
		}
	}
	return nil
}

// NewTabOf is NewTabIn for a tab without a terminal. Without a stack it goes where
// NewTab would put it. There must be none ShowingSame. A mirror and what is Away have no
// worktree group.
func (s *Session) NewTabOf(c Content, space, stack ID, name string, group ID) (ID, error) {
	sp, err := s.FindSpace(space)
	if err != nil {
		return "", err
	}
	if stack == "" {
		stack = s.stackFor(sp)
	}
	switch err := cmp.Or(checkGroup(sp, group), c.check()); {
	case err != nil:
		return "", err
	case !sp.hasStack(stack):
		return "", fmt.Errorf("%w: stack %q in space %q", ErrNotFound, stack, space)
	case group != "" && (c.Away || c.Kind == KindMirror):
		return "", fmt.Errorf("%w: only what shows the folder of a worktree belongs to it", ErrInvalid)
	case sp.ShowingSame(c, group) != nil:
		return "", fmt.Errorf("%w: tab %q shows this %s already", ErrInvalid, sp.ShowingSame(c, group).ID, c.Kind)
	}
	if c.Kind == KindMirror {
		if err := s.checkMirror(sp, c.Of); err != nil {
			return "", err
		}
	}
	t := s.putTab(sp, stack, name, group)
	t.Kind, t.Dir, t.Path, t.Of, t.Away = c.Kind, c.Dir, c.Path, c.Of, c.Away
	s.normalize()
	return t.ID, nil
}

// NewSpaceOf is NewSpace with a tab that shows a folder or file, see NewTabOf.
func (s *Session) NewSpaceOf(c Content, name string) (space, tab ID, err error) {
	if err := c.check(); err != nil {
		return "", "", err
	}
	if c.Kind == KindMirror {
		return "", "", fmt.Errorf("%w: a space does not start with a mirror", ErrInvalid)
	}
	sp := s.putSpace(name, name == "", "")
	tab, err = s.NewTabOf(c, sp.ID, sp.Root.Stack, "", "")
	return sp.ID, tab, err
}

// validateKinds checks what the tabs of a space show.
func validateKinds(sp *Space) (errs []error) {
	type place struct {
		shows Content
		group ID
	}
	seen := map[place]bool{}
	for _, t := range sp.Tabs {
		at := place{t.Content().Same(), t.Group}
		switch {
		case !t.Kind.known():
			errs = append(errs, fmt.Errorf("tab %s has unknown kind %q", t.ID, t.Kind))
		case !t.Content().fits() || t.Away && t.Group != "":
			errs = append(errs, fmt.Errorf("tab %s of kind %q shows %+v", t.ID, t.Kind, t.Content()))
		case t.Kind != KindTerminal && t.Pane != (Pane{}):
			errs = append(errs, fmt.Errorf("tab %s of kind %q has a pane", t.ID, t.Kind))
		case t.Kind != KindTerminal && seen[at]:
			errs = append(errs, fmt.Errorf("space %s has more than one tab of kind %q for the same in group %q", sp.ID, t.Kind, t.Group))
		}
		seen[at] = true
	}
	return errs
}
