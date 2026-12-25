package config

// The values of icons, the form of the icons before names and actions.
const (
	IconsAuto     = "auto"     // pictures where the terminal draws them, else symbols
	IconsNerdFont = "nerdfont" // pictures, else the glyphs of a Nerd Font
	IconsSymbols  = "symbols"  // symbols only
)

func knownIcons(s string) bool { return s == IconsAuto || s == IconsNerdFont || s == IconsSymbols }
