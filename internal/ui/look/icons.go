package look

import (
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
)

// The icons of the areas and actions of qcrew, by name. What shows them asks the styles for one, see NewIcons.
const (
	IconOverview = icons.LayoutGrid
	IconFiles    = icons.Folder
	IconGit      = tui.IconName("git-branch")
	IconTerminal = icons.Terminal
	IconSplit    = tui.IconName("split")
	IconStack    = tui.IconName("split-rows")
	IconPrompt   = icons.Edit
	IconActions  = icons.Menu

	IconFolder   = icons.Folder
	IconFile     = icons.File
	IconCode     = icons.FileCode
	IconText     = icons.FileText
	IconSettings = icons.FileSettings
)

// symbols replace those of the kit where it has none or one that does not fit here.
var symbols = map[tui.IconName]string{
	IconOverview: "⊞", IconFiles: "▱", IconTerminal: "❯", IconPrompt: "✎", IconActions: "≡",
	IconFile: "▯", IconCode: "▯", IconText: "▯", IconSettings: "▯",
}

// NewIcons returns the icon set of the terminal environ describes: that of the kit and what it lacks. Every icon takes
// the color of its text, so that hover and the active state reach it. The application passes every message to Update,
// draws with Current().Kit.WithIcons and lets Place finish the icons.
func NewIcons(environ []string) *tui.Icons {
	base := icons.General()
	for i, ic := range base {
		if symbol := symbols[ic.Name]; symbol != "" {
			base[i].Symbol, base[i].Boxes, base[i].Filled, base[i].Role = symbol, "", "", nil
		}
	}
	set, err := tui.NewIcons(tui.IconsSpec{Icons: base, Own: ownIcons(), Environ: environ})
	if err != nil {
		panic(err) // the icons are built in, which a test covers
	}
	return set
}

// ownIcons are those the kit lacks, drawn after the outlines of the design.
func ownIcons() []tui.Icon {
	return []tui.Icon{
		{Name: IconGit, Symbol: "⎇", NerdFont: "\ue0a0", Picture: tui.Picture{Mono: drawPicture(branchShape())}},
		{Name: IconSplit, Symbol: "◫", NerdFont: "\uf0db", Picture: tui.Picture{Mono: drawPicture(boxShape(point{8, 2.5}, point{8, 13.5}))}},
		{Name: IconStack, Symbol: "⊟", NerdFont: "\U000f0bcb", Picture: tui.Picture{Mono: drawPicture(boxShape(point{1.5, 8}, point{14.5, 8}))}},
	}
}
