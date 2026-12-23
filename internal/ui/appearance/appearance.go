// Package appearance learns from the terminal of the client whether it is
// light or dark, and which colors it draws with by default. Run its Request
// once, hand every message to Update and write Stop to the terminal at the end.
//
// The queries and the change reports follow herdr (src/terminal_theme.rs),
// Copyright herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.
package appearance

import (
	"image/color"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

// Scheme says whether the terminal is light or dark.
type Scheme uint8

const (
	// Unknown is the scheme of a terminal that has not answered.
	Unknown Scheme = iota
	Dark
	Light
)

const (
	// start turns the reports of scheme changes on and asks for the scheme.
	start = "\x1b[?2031h\x1b[?996n"
	// Stop turns the reports of scheme changes off.
	Stop = "\x1b[?2031l"
)

// State is what the terminal has told so far.
type State struct {
	Scheme Scheme
	// Foreground and Background are the default colors, nil until reported.
	Foreground, Background color.Color
}

// Request asks the terminal for its scheme and colors.
func Request() tea.Cmd { return tea.Batch(tea.Raw(start), colors()) }

func colors() tea.Cmd { return tea.Batch(tea.RequestForegroundColor, tea.RequestBackgroundColor) }

// Update takes in a message. It reports whether the state changed, and returns
// what to ask the terminal next, nil for nothing.
func (s *State) Update(msg tea.Msg) (changed bool, ask tea.Cmd) {
	before := *s
	switch msg := msg.(type) {
	case tea.ForegroundColorMsg:
		s.Foreground = msg.Color
	case tea.BackgroundColorMsg:
		if msg.Color != nil {
			s.Background, s.Scheme = msg.Color, Light
			if msg.IsDark() {
				s.Scheme = Dark
			}
		}
	case uv.DarkColorSchemeEvent:
		s.Scheme, ask = Dark, colors()
	case uv.LightColorSchemeEvent:
		s.Scheme, ask = Light, colors()
	case tea.FocusMsg: // not every terminal reports a change
		ask = colors()
	}
	return *s != before, ask
}
