//go:build !windows

package ui

import tea "charm.land/bubbletea/v2"

// openInput returns the options for reading the terminal and what to call at
// the end.
func openInput() ([]tea.ProgramOption, func(), error) {
	return nil, func() {}, nil
}
