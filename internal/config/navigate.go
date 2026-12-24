// The keys of the space list follow herdr (src/config/keybinds.rs), Copyright
// herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package config

import (
	"slices"
	"strconv"
	"strings"
)

// navigateReserved are the keys with a fixed meaning in the mode of
// workspace_picker.
var navigateReserved = []string{"esc", "enter", "tab", "shift+tab", "left", "right",
	"1", "2", "3", "4", "5", "6", "7", "8", "9"}

// resolveNavigate reads one binding of an action of that mode: a plain key,
// without the prefix.
func resolveNavigate(a Action, s string) ([]Bound, string) {
	s = strings.TrimSpace(s)
	if len(s) > len(prefixMark) && strings.EqualFold(s[:len(prefixMark)], prefixMark) {
		return nil, "must not have the prefix"
	}
	c, ok := parseChord(s)
	switch {
	case !ok || c.key == rangeMark:
		return nil, "is no key"
	case c.symbolWithShift():
		return nil, "never arrives: write the character it types, without shift"
	case slices.Contains(navigateReserved, c.name()):
		return nil, "has a fixed meaning there"
	}
	return []Bound{{Target: Target{Action: a.Name}, Key: c.name(), navigate: true}}, ""
}

// navigateLine names the line of a key of the mode, which shares no table with
// the other keys.
func navigateLine(key string) string { return "navigate:" + strconv.Quote(key) }

func (b *keymapBuilder) clashNavigate(k Bound) string {
	if other, ok := b.out.navigate[k.Key]; ok {
		return b.used(other.Action, b.lines[navigateLine(k.Key)])
	}
	return ""
}

func (b *keymapBuilder) addNavigate(k Bound, line int) {
	b.out.navigate[k.Key], b.lines[navigateLine(k.Key)] = k.Target, line
	b.out.Navigate = append(b.out.Navigate, k)
}
