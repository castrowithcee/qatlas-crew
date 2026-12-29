package look

import (
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
)

// The icons of qcrew that the kit does not name as they are used here. What shows one asks the styles for it, see
// NewIcons.
const (
	IconOverview = icons.LayoutGrid
	IconFiles    = icons.Folder
	IconGit      = tui.IconName("git-branch")
	IconTerminal = icons.Terminal
	IconSplit    = tui.IconName("split")
	IconStack    = tui.IconName("split-rows")
	IconPrompt   = icons.Edit
	IconMenu     = icons.Menu
	IconActions  = icons.Bolt
	IconUndo     = tui.IconName("undo")
	IconRedo     = tui.IconName("redo")
	IconRefresh  = tui.IconName("refresh")
	IconUp       = tui.IconName("arrow-up")
	IconDown     = tui.IconName("arrow-down")
	IconLeft     = tui.IconName("arrow-left")
	IconMove     = tui.IconName("move")
	IconInsert   = tui.IconName("insert")
	IconSelect   = tui.IconName("select")
	IconMore     = tui.IconName("more")
	IconClear    = tui.IconName("clear")
	IconAgent    = tui.IconName("agent")
	IconZoom     = tui.IconName("zoom")
	IconResize   = tui.IconName("resize")
	IconSnippet  = tui.IconName("snippet")
	IconDetach   = tui.IconName("detach")
	IconLine     = tui.IconName("layout-line")
	IconBelow    = tui.IconName("layout-below")
	IconBeside   = tui.IconName("layout-beside")
	IconFree     = tui.IconName("layout-free")
	IconLarge    = tui.IconName("layout-large")
	IconCollapse = tui.IconName("collapse")
	IconExpand   = tui.IconName("expand")
	IconMouse    = tui.IconName("mouse")
	IconAtRight  = tui.IconName("sidebar-right")
	IconAtTop    = tui.IconName("sidebar-top")
	IconAtBottom = tui.IconName("sidebar-bottom")

	IconFolder   = icons.Folder
	IconFile     = icons.File
	IconCode     = icons.FileCode
	IconText     = icons.FileText
	IconSettings = icons.FileSettings
)

// symbols replace those of the kit where it has none or one that does not fit here. Every icon of the table has one of
// one cell, and takes the color of its text.
var symbols = map[tui.IconName]string{
	IconOverview: "⊞", IconFiles: "▱", IconTerminal: "❯", IconPrompt: "✎", IconMenu: "≡", IconActions: "↯",
	IconFile: "▯", IconCode: "▯", IconText: "▯", IconSettings: "▯",
	icons.Plus: "+", icons.Search: "⌕", icons.Copy: "❐", icons.Trash: "⌫", icons.Cross: "✕", icons.Check: "✓",
	icons.Warning: "▲", icons.Help: "?", icons.Info: "i",
	icons.Key: "⚷", icons.Clock: "◷", icons.Archive: "▤", icons.Package: "▣", icons.Table: "▦",
	icons.SortDescending: "⇅", icons.Stack: "❖", icons.Exchange: "⇄", icons.Download: "⇩",
	icons.FileUpload: "⇧", icons.Files: "⧉", icons.Stop: "■", icons.SkipForward: "⇥", icons.CirclePlus: "⊕",
	icons.CircleMinus: "⊖", icons.CircleCross: "⊗", icons.Send: "➤", icons.Settings: "✲",
	icons.Location: "⌖", icons.Globe: "◍", icons.Shield: "⛨", icons.Tool: "⚒", icons.LayoutSidebar: "◧", icons.Sparkles: "✦",
	icons.Pin: "⚲", icons.Server: "▥", icons.Filter: "▽", icons.Home: "⌂", icons.ExternalLink: "↗", icons.FileDiff: "±",
	icons.Eye: "◉", icons.SkipBack: "⇤",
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
	own := func(name tui.IconName, symbol, nerd string, s shape) tui.Icon {
		return tui.Icon{Name: name, Symbol: symbol, NerdFont: nerd, Picture: tui.Picture{Mono: drawPicture(s)}}
	}
	return []tui.Icon{
		own(IconGit, "⎇", "\ue0a0", branchShape()),
		own(IconSplit, "◫", "\uf0db", boxShape(point{8, 2.5}, point{8, 13.5})),
		own(IconStack, "⊟", "\U000f0bcb", boxShape(point{1.5, 8}, point{14.5, 8})),
		own(IconUndo, "↶", "\U000f054c", undoShape()),
		own(IconRedo, "↷", "\U000f044e", undoShape().mirrored()),
		own(IconRefresh, "↻", "\U000f0450", refreshShape()),
		own(IconUp, "⇡", "\U000f005d", strokes("8,13 8,3", "4,7 8,3 12,7")),
		own(IconDown, "⇣", "\U000f0045", strokes("8,3 8,13", "4,9 8,13 12,9")),
		own(IconMove, "➜", "\U000f0054", strokes("2,8 13,8", "9.5,4.5 13,8 9.5,11.5")),
		own(IconInsert, "↦", "\U000f02fa", strokes("2,3 2,13", "5,8 14,8", "8,5 5,8 8,11")),
		own(IconSelect, "☐", "\U000f0135", strokes("2.5,2.5 13.5,2.5 13.5,13.5 2.5,13.5 2.5,2.5", "5,8 7.2,10.2 11,6")),
		own(IconMore, "⋯", "\U000f01d8", strokes("3.5,8 3.6,8", "8,8 8.1,8", "12.4,8 12.5,8")),
		own(IconClear, "⌦", "\U000f01fe", strokes("9,3 13.5,7.5 7.5,13.5 5,13.5 2.5,11 9,3", "6,6 10.5,10.5")),
		own(IconAgent, "⚇", "\U000f06a9", strokes("3,5.5 13,5.5 13,12.5 3,12.5 3,5.5", "8,5.5 8,2.5",
			"6,8.5 6,9.5", "10,8.5 10,9.5", "1.5,8 1.5,10.5", "14.5,8 14.5,10.5")),
		own(IconZoom, "⤢", "\U000f0616", strokes("9.5,2.5 13.5,2.5 13.5,6.5", "13.5,2.5 9,7",
			"6.5,13.5 2.5,13.5 2.5,9.5", "2.5,13.5 7,9")),
		own(IconResize, "↔", "\U000f084e", strokes("2,8 14,8", "5,5 2,8 5,11", "11,5 14,8 11,11")),
		own(IconSnippet, "§", "\U000f0169", strokes("6,2.5 4.5,3.5 4.5,6.5 2.5,8 4.5,9.5 4.5,12.5 6,13.5",
			"10,2.5 11.5,3.5 11.5,6.5 13.5,8 11.5,9.5 11.5,12.5 10,13.5")),
		own(IconDetach, "↪", "\U000f0343", strokes("9,2.5 3,2.5 3,13.5 9,13.5", "7,8 14,8", "11,5 14,8 11,11")),
		own(IconLine, "▁", "\U000f05b0", windowShape("1.5,11 14.5,11")),
		own(IconBelow, "▄", "\U000f10a9", windowShape("1.5,8 14.5,8", "4,10.7 12,10.7")),
		own(IconBeside, "▐", "\U000f10ab", windowShape("8.5,2.5 8.5,13.5", "10.5,5.5 12.5,5.5", "10.5,8 12.5,8")),
		own(IconFree, "❏", "\U000f05b2", windowShape("5,5.5 12,5.5 12,10.5 5,10.5 5,5.5", "5,7 12,7")),
		own(IconLarge, "□", "\U000f05af", windowShape("1.5,5 14.5,5")),
		own(IconAtRight, "◨", "\U000f06fe", windowShape("9,2.5 9,13.5", "11,8 13,8")),
		own(IconAtTop, "⬒", "\U000f06fc", windowShape("1.5,7 14.5,7", "8,4 8,5.5")),
		own(IconAtBottom, "⬓", "\U000f06fb", windowShape("1.5,9 14.5,9", "8,10.5 8,12")),
		own(IconCollapse, "⌃", "\U000f0143", strokes("4,10 8,6 12,10")),
		own(IconExpand, "⌄", "\U000f0140", strokes("4,6 8,10 12,6")),
		own(IconMouse, "◖", "\U000f037d", strokes("4,5 6,2.5 10,2.5 12,5 12,11 10,13.5 6,13.5 4,11 4,5", "8,2.5 8,7")),
		own(IconLeft, "⇠", "\U000f004d", strokes("14,8 3,8", "6.5,4.5 3,8 6.5,11.5")),
	}
}
