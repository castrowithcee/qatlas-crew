// The colors of these themes come from herdr (src/app/state.rs), Copyright
// herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md. Themes of herdr that the kit also has are left to
// the kit.

package look

import "github.com/castrowithcee/qatlas-kit/tui"

// herdrColors are the colors of a theme of herdr that a scheme takes.
type herdrColors struct {
	name                                   string
	fg, bg, surface, muted                 tui.Color
	accent, red, green, yellow, mauve, cya tui.Color
}

var herdrThemes = []herdrColors{
	{"tokyo night", "#c0caf5", "#1a1b26", "#24283b", "#565f89", "#7aa2f7", "#f7768e", "#9ece6a", "#e0af68", "#bb9af7", "#7dcfff"},
	// herdr's text #3760bf leaves no room for fills; this is a slightly darker blue.
	{"tokyo night day", "#3358b0", "#e1e2e7", "#c4c8da", "#8990b3", "#2e7de9", "#f52a65", "#587539", "#8c6c3e", "#7847bd", "#118c74"},
	{"dracula", "#f8f8f2", "#282a36", "#44475a", "#6272a4", "#bd93f9", "#ff5555", "#50fa7b", "#f1fa8c", "#ff79c6", "#8be9fd"},
	{"gruvbox", "#ebdbb2", "#282828", "#3c3836", "#928374", "#d79921", "#fb4934", "#b8bb26", "#fabd2f", "#d3869b", "#8ec07c"},
	{"gruvbox light", "#3c3836", "#fbf1c7", "#ebdbb2", "#928374", "#076678", "#9d0006", "#79740e", "#b57614", "#8f3f71", "#427b58"},
	{"solarized", "#93a1a1", "#002b36", "#073642", "#586e75", "#268bd2", "#dc322f", "#859900", "#b58900", "#d33682", "#2aa198"},
	// herdr writes its text in #657b83, which reads below 4.5:1; this is the next darker tone of Solarized.
	{"solarized light", "#586e75", "#fdf6e3", "#eee8d5", "#93a1a1", "#268bd2", "#dc322f", "#859900", "#b58900", "#d33682", "#2aa198"},
	{"kanagawa", "#dcd7ba", "#1f1f28", "#2a2a37", "#727169", "#7e9cd8", "#c34043", "#76946a", "#c0a36e", "#957fb8", "#7fb4ca"},
	{"kanagawa lotus", "#545464", "#f2ecbc", "#dcd5ac", "#a09cac", "#4d699b", "#c84053", "#6f894e", "#77713f", "#624c83", "#4e8ca2"},
	{"vesper", "#ffffff", "#1a1a1a", "#232323", "#5c5c5c", "#ffc799", "#ff8080", "#99ffe4", "#ffc799", "#ffd1a8", "#66ddcc"},
}

// themes returns them as themes of the kit: the accent takes the slot of blue,
// from which the kit reads it.
func themes() []tui.Theme {
	out := make([]tui.Theme, len(herdrThemes))
	for i, c := range herdrThemes {
		normal := [8]tui.Color{c.surface, c.red, c.green, c.yellow, c.accent, c.mauve, c.cya, c.fg}
		s := &tui.TerminalColors{Foreground: c.fg, Background: c.bg}
		copy(s.ANSI[:8], normal[:])
		copy(s.ANSI[8:], normal[:])
		s.ANSI[8] = c.muted
		out[i] = tui.Theme{Name: c.name, Scheme: s}
	}
	return out
}
