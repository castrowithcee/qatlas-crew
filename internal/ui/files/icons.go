package files

import (
	"path"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// kindIcons are the icons of files by the end of their names.
var kindIcons = func() map[string]tui.IconName {
	out := map[string]tui.IconName{}
	for icon, ends := range map[tui.IconName]string{
		look.IconCode: "bash bat c cc clj cpp cs css dart erl ex fish go h hpp hs html java js jsx kt lua m ml php pl " +
			"proto ps1 py r rb rs scala sh sql svelte swift tf ts tsx vue zig zsh",
		look.IconText:     "adoc md org rst tex txt",
		look.IconSettings: "cfg conf env ini json lock mod properties service sum toml xml yaml yml",
	} {
		for _, end := range strings.Fields(ends) {
			out["."+end] = icon
		}
	}
	return out
}()

// iconOf is the icon of an entry. The arrow before a folder says whether it is open.
func iconOf(e tui.FileEntry, _ bool) tui.IconName {
	if e.Kind == tui.FileDir || e.OpenLink {
		return look.IconFolder
	}
	if icon := kindIcons[strings.ToLower(path.Ext(e.Name))]; icon != "" {
		return icon
	}
	if strings.HasPrefix(e.Name, ".") {
		return look.IconSettings
	}
	return look.IconFile
}

// Icons implements ui.IconArea.
func (a *Area) Icons() map[tui.IconName]uv.Style {
	theme := look.Current()
	return map[tui.IconName]uv.Style{
		look.IconFolder: theme.Accent, look.IconFile: theme.Quiet, look.IconCode: theme.Quiet, look.IconText: theme.Quiet,
		look.IconSettings: theme.Quiet,
	}
}
