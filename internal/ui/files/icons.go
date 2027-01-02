package files

import (
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// iconOf is the icon of an entry. The arrow before a folder says whether it is open.
func iconOf(e tui.FileEntry, _ bool) tui.IconName {
	switch {
	case e.Size == archiveSize && (e.Kind == tui.FileDir || e.OpenLink):
		return icons.Archive
	case e.Kind == tui.FileDir || e.OpenLink:
		return look.IconFolder
	}
	return look.FileIcon(e.Name)
}

// Icons implements ui.IconArea.
func (a *base) Icons() map[tui.IconName]uv.Style {
	theme := look.Current()
	out := map[tui.IconName]uv.Style{}
	for _, name := range append(look.MessageIcons(), look.IconNames()...) {
		out[name] = uv.Style{} // they take the style of their button
	}
	out[look.IconFolder], out[look.IconFile], out[look.IconCode] = theme.Accent, theme.Quiet, theme.Quiet
	out[look.IconText], out[look.IconSettings], out[icons.Archive] = theme.Quiet, theme.Quiet, theme.Quiet
	return out
}
