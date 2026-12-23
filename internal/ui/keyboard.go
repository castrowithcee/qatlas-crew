// Asking the outer terminal for every key as a sequence while the focused
// program wants that, and releasing held keys, follow herdr
// (src/client/shell_runtime.rs, src/client/shell/input.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package ui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// keyboard is what the outer terminal is asked for and what programs hold.
type keyboard struct {
	allKeys  bool    // every key is to arrive as a sequence
	releases bool    // the terminal has reported a key being let go
	held     []lease // in the order of the presses
}

// lease is a key whose press a program got.
type lease struct {
	pane state.ID
	key  tea.Key
	// final means that no release can be expected, so none is made up.
	final bool
}

// plainKey drops what only some keyboard protocols report: the lock states,
// and code 0 for composed text.
func plainKey(k tea.Key) tea.Key {
	k.Mod &^= tea.ModCapsLock | tea.ModNumLock | tea.ModScrollLock
	if k.Code == 0 && k.Text != "" {
		k.Code = tea.KeyExtended
	}
	return k
}

// loneModifier reports a key that only changes what other keys mean.
func loneModifier(code rune) bool {
	return code >= tea.KeyLeftShift && code <= tea.KeyIsoLevel5Shift ||
		code == tea.KeyCapsLock || code == tea.KeyScrollLock || code == tea.KeyNumLock
}

// keyTarget is the pane whose program gets the keys, empty while something of
// the client has the keyboard.
func (m *Model) keyTarget() state.ID {
	switch {
	case m.pop != nil:
		return ""
	case m.float != nil:
		return m.float.pane
	case m.prompt != nil, m.picker != nil, m.rename != nil, m.mode.kind != noMode, m.areaHasKeys():
		return ""
	}
	return m.client.Focused()
}

// modifierPress passes a modifier on to a program. For the client it means
// nothing: it ends no prefix, selection or anything else.
func (m *Model) modifierPress(k tea.Key) {
	switch {
	case m.prefix || m.keyTarget() == "":
		m.swallowed[k.Code] = true
	case k.IsRepeat && m.swallowed[k.Code]:
	default:
		delete(m.swallowed, k.Code)
		if !m.floatKey(k) {
			m.sendKey(k, false)
		}
	}
}

// giveKey sends a key to a pane. What follows a press belongs to the pane
// that got it.
func (m *Model) giveKey(id state.ID, k tea.Key, release bool) {
	i := m.leaseOf(k.Code)
	if i >= 0 {
		if release || k.IsRepeat {
			id = m.kbd.held[i].pane
		}
		m.kbd.held = slices.Delete(m.kbd.held, i, i+1)
	}
	key, ok := wireKey(k, release)
	if !ok {
		return
	}
	if !release {
		// Composed text has no release, and a terminal that never reported one
		// may not report any.
		final := k.Code == tea.KeyExtended || !m.kbd.releases && !loneModifier(k.Code)
		m.kbd.held = append(m.kbd.held, lease{id, k, final})
	}
	m.client.Send(api.MethodPaneKey, api.PaneKey{Pane: id, Key: key})
}

func (m *Model) leaseOf(code rune) int {
	return slices.IndexFunc(m.kbd.held, func(l lease) bool { return l.key.Code == code })
}

// letGo releases what is held in every pane but keep.
func (m *Model) letGo(keep state.ID) {
	var gone []lease
	m.kbd.held = slices.DeleteFunc(m.kbd.held, func(l lease) bool {
		out := l.pane != keep && !l.final
		if out {
			gone = append(gone, l)
		}
		return out
	})
	for _, l := range slices.Backward(gone) {
		m.swallowed[l.key.Code] = true // the real release, should it come
		if key, ok := wireKey(l.key, true); ok {
			key.Text = ""
			m.client.Send(api.MethodPaneKey, api.PaneKey{Pane: l.pane, Key: key})
		}
	}
}

// followKeyboard releases the keys of a pane that lost the keyboard and asks
// the terminal for what the program that has it wants.
func (m *Model) followKeyboard() {
	target := m.keyTarget()
	m.letGo(target)
	s := m.client.Screen(target)
	if all := s != nil && s.AllKeys; all != m.kbd.allKeys {
		m.kbd.allKeys, m.dirty = all, true
	}
}

// leaveTerminal lets go of keys and mouse buttons: the terminal of the user
// lost the focus, and their release may never arrive.
func (m *Model) leaveTerminal() {
	m.client.Ordered(func() {
		for _, g := range m.router.Leave() {
			m.gesture(g)
		}
		m.letGo("")
	})
}
