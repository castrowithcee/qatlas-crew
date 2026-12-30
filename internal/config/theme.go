package config

import (
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// ThemeAuto is the default of theme: it follows light and dark of the terminal.
const ThemeAuto = "auto"

// themes are the values of theme. The package of the colors draws them.
var themes = []string{
	ThemeAuto, "qatlas dark", "qatlas pastel", "qatlas light", "terminal",
	"catppuccin mocha", "catppuccin latte", "nord", "atom one dark", "atom one light", "rose pine", "rose pine dawn",
	"selenized dark", "selenized light", "tomorrow night",
	"tokyo night", "tokyo night day", "dracula", "gruvbox", "gruvbox light", "solarized", "solarized light",
	"kanagawa", "kanagawa lotus", "vesper",
}

// Themes returns the values of theme.
func Themes() []string { return slices.Clone(themes) }

func (c *Config) setTheme(v *yaml.Node) string {
	var s string
	if err := v.Decode(&s); err != nil || !slices.Contains(themes, s) {
		return fmt.Sprintf("unknown theme %q. Use one of %s, or delete the line to use %q.",
			v.Value, strings.Join(themes, ", "), c.Theme)
	}
	c.Theme = s
	return ""
}
