package state

import (
	"encoding/json"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxFolderName is the longest name of a folder a space takes over, in bytes.
const maxFolderName = 256

// FolderName is the last element of dir, a path of this or of a Windows
// machine. It is empty if that is no usable name.
func FolderName(dir string) string {
	name := dir[strings.LastIndexByte(dir, '/')+1:]
	if !strings.HasPrefix(dir, "/") { // Windows
		name = dir[strings.LastIndexAny(dir, `/\`)+1:]
	}
	if len(name) > maxFolderName || !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl) {
		return ""
	}
	return name
}

// TabName is the name of a tab of the space. Without one it is its position, or if
// it has no terminal its file or kind.
func (sp *Space) TabName(t *Tab) string {
	if t.Name != "" {
		return t.Name
	}
	if t.Kind == KindFile {
		return t.Path[strings.LastIndexByte(t.Path, '/')+1:]
	}
	if t.Kind != KindTerminal {
		return string(t.Kind)
	}
	for i, have := range sp.Tabs {
		if have.ID == t.ID {
			return strconv.Itoa(i + 1)
		}
	}
	return ""
}

// FollowName gives a space with an automatic name the one its folder has now.
// Nothing happens to a given name, or for an empty one.
func (s *Session) FollowName(id ID, name string) error {
	sp, err := s.FindSpace(id)
	if err != nil || !sp.AutoName || name == "" || name == sp.Name {
		return err
	}
	sp.Name = name
	s.emit(Event{Kind: EvSpaceRenamed, Space: id})
	return nil
}

// maxTabNumber bounds the names of saved tabs that count as numbers once made up.
const maxTabNumber = 999

// UnmarshalJSON brings a state of an earlier version up to date. It tells
// automatic names from given ones if that was not noted yet: a space named like
// its folder follows it, and a tab named by a number has no name. And it puts the
// tabs of a space without stacks into one, and every pane into a tab of its own.
func (v *Saved) UnmarshalJSON(b []byte) error {
	type plain Saved
	if err := json.Unmarshal(b, (*plain)(v)); err != nil || v.Session == nil {
		return err
	}
	for _, sp := range v.Session.Spaces {
		if sp != nil && !v.Names {
			v.markNames(sp)
		}
	}
	v.Names = true
	v.Session.AddStacks()
	return v.Session.adoptSplits(b)
}

// markNames runs before Check, so it takes nothing for granted.
func (v *Saved) markNames(sp *Space) {
	var home *Tab
	for _, t := range sp.Tabs {
		if n, err := strconv.Atoi(t.Name); err == nil && n > 0 && n <= maxTabNumber && strconv.Itoa(n) == t.Name {
			t.Name = ""
		}
		if home == nil || home.Group != "" && t.Group == "" {
			home = t
		}
	}
	if home == nil {
		return
	}
	name := FolderName(v.Panes[home.Pane.ID].Dir)
	sp.AutoName = name != "" && name == sp.Name
}
