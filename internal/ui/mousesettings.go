// What the settings of the mouse change follows herdr (src/client/shell/mouse.rs, render.rs, tabs.rs and
// src/server/headless/render.rs), Copyright herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// mouseSettings are the settings of the mouse in effect.
func (m *Model) mouseSettings() config.Mouse {
	if m.side.Mouse == nil {
		return config.DefaultMouse()
	}
	return m.side.Mouse()
}

// mouseMode asks the terminal for the mouse. With mouse_capture off only a focused program that wants
// the mouse does, so that the terminal handles it otherwise.
func (m *Model) mouseMode() tea.MouseMode {
	if m.mouseSettings().Capture {
		return tea.MouseModeAllMotion
	}
	var s *proto.Screen
	switch {
	case m.float != nil:
		s = m.floatTile().screen
	case !m.covered():
		s = m.client.Screen(m.client.Focused())
	}
	if s != nil && s.Mouse != proto.MouseOff {
		return tea.MouseModeAllMotion
	}
	return tea.MouseModeNone
}

// withoutControls leaves out what the mouse does not work with mouse_capture off: all but the panes,
// messages, the button that folds the sidebar and the buttons of the narrow view.
func withoutControls(add func(Surface, target)) func(Surface, target) {
	return func(s Surface, t target) {
		switch t.kind {
		case onFrame, onScreen, onBar, onRetry, onSideToggle, onNotice, onToast, onMode, onUnfull, onPrompt,
			onSwitch, onBack, onModeKey:
			add(s, t)
		}
	}
}

var modifierKeys = map[string]api.Mods{
	"ctrl": api.ModCtrl, "alt": api.ModAlt, "super": api.ModSuper, "hyper": api.ModHyper, "meta": api.ModMeta,
}

// passModifiers are the keys that hand a right click to the program, 0 for none.
func (m *Model) passModifiers() (mods api.Mods) {
	for _, name := range m.mouseSettings().Passthrough() {
		mods |= modifierKeys[name]
	}
	return mods
}
