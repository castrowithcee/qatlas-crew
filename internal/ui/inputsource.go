package ui

// inputSource switches the input source of the system to ASCII while keys go to
// qcrew, as switch_ascii_input_source_in_prefix asks for.
type inputSource struct {
	// apply switches to ASCII and returns how to go back, nil if it changed
	// nothing. It is nil without a system to switch.
	apply   func() (restore func())
	on      bool
	restore func()
}

// wantsASCII reports whether keys are commands of qcrew, not text.
func (m *Model) wantsASCII() bool {
	switch p := m.pop.(type) {
	case *dialog:
		return p.input == nil
	case *contextMenu, *switcher, *treeList:
		return true
	case *searchList:
		return p.scope != nil && p.input.String() == "" // where the first key may be one after the prefix
	case nil:
		return m.mode.kind != noMode
	}
	return false
}

func (m *Model) reconcileInputSource() {
	// Without the focus the keys of a switch would go to another window.
	if !m.alerts.unfocused {
		m.setASCIIInput(m.cursorSettings().ASCIIInPrefix && m.wantsASCII())
	}
}

func (m *Model) setASCIIInput(on bool) {
	s := &m.ime
	if on == s.on {
		return
	}
	s.on = on
	switch {
	case on && s.apply != nil:
		s.restore = s.apply()
	case !on && s.restore != nil:
		s.restore()
		s.restore = nil
	}
}
