// Package appearance learns from the terminal of the client whether it is
// light or dark, and which colors it draws with. Run the Request of a State
// once, hand every message to Update and write Stop to the terminal at the end.
//
// The queries and the change reports follow herdr (src/terminal_theme.rs),
// Copyright herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.
package appearance

import (
	"image/color"
	"regexp"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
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
	// Named is the scheme the terminal reported itself, unlike Scheme never
	// guessed from the background.
	Named Scheme
	// Foreground, Background and Cursor are the default colors, nil until
	// reported.
	Foreground, Background, Cursor color.Color
	// Palette says to ask for the 256 colors of the palette too.
	Palette bool
}

// Request asks the terminal for its scheme and colors.
func (s State) Request() tea.Cmd { return tea.Batch(tea.Raw(start), s.colors()) }

func (s State) colors() tea.Cmd {
	cmds := []tea.Cmd{tea.RequestForegroundColor, tea.RequestBackgroundColor, tea.RequestCursorColor}
	if s.Palette {
		cmds = append(cmds, tea.Raw(paletteQuery()))
	}
	return tea.Batch(cmds...)
}

// paletteQuery ends each query with BEL, which the answer repeats: an answer
// cut within a two byte terminator would leave a key behind.
func paletteQuery() string {
	var b strings.Builder
	for i := range 256 {
		b.WriteString("\x1b]4;" + strconv.Itoa(i) + ";?\a")
	}
	return b.String()
}

// PaletteAnswer is the pattern of the terminal's answer about one color of its
// palette.
const PaletteAnswer = "\x1b\\]4;([0-9]{1,3});" +
	"(rgb:[0-9a-fA-F]{1,4}/[0-9a-fA-F]{1,4}/[0-9a-fA-F]{1,4}|#[0-9a-fA-F]{6})(\a|\x1b\\\\)"

var paletteAnswer = regexp.MustCompile("^" + PaletteAnswer + "$")

// PaletteColor takes the terminal's answer about one color of its palette.
func PaletteColor(msg tea.Msg) (index uint8, c color.Color, ok bool) {
	seq, ok := msg.(uv.UnknownOscEvent)
	if !ok {
		return 0, nil, false
	}
	m := paletteAnswer.FindStringSubmatch(string(seq))
	if m == nil {
		return 0, nil, false
	}
	n, err := strconv.ParseUint(m[1], 10, 8)
	c = ansi.XParseColor(m[2])
	return uint8(n), c, err == nil && c != nil
}

// Update takes in a message. It reports whether the state changed, and returns
// what to ask the terminal next, nil for nothing.
func (s *State) Update(msg tea.Msg) (changed bool, ask tea.Cmd) {
	before := *s
	switch msg := msg.(type) {
	case tea.ForegroundColorMsg:
		if msg.Color != nil {
			s.Foreground = msg.Color
		}
	case tea.CursorColorMsg:
		if msg.Color != nil {
			s.Cursor = msg.Color
		}
	case tea.BackgroundColorMsg:
		if msg.Color != nil {
			s.Background, s.Scheme = msg.Color, Light
			if msg.IsDark() {
				s.Scheme = Dark
			}
		}
	case uv.DarkColorSchemeEvent:
		s.Scheme, s.Named, ask = Dark, Dark, s.colors()
	case uv.LightColorSchemeEvent:
		s.Scheme, s.Named, ask = Light, Light, s.colors()
	case tea.FocusMsg: // not every terminal reports a change
		ask = s.colors()
	}
	return *s != before, ask
}
