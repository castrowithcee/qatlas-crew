package look

import (
	"path"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// fileIcons are the icons of files by the end of their names.
var fileIcons = func() map[string]tui.IconName {
	out := map[string]tui.IconName{}
	for icon, ends := range map[tui.IconName]string{
		IconCode: "bash bat c cc clj cpp cs css dart erl ex fish go h hpp hs html java js jsx kt lua m ml php pl " +
			"proto ps1 py r rb rs scala sh sql svelte swift tf ts tsx vue zig zsh",
		IconText:     "adoc md org rst tex txt",
		IconSettings: "cfg conf env ini json lock mod properties service sum toml xml yaml yml",
	} {
		for _, end := range strings.Fields(ends) {
			out["."+end] = icon
		}
	}
	return out
}()

// FileIcon is the icon of a file with that name.
func FileIcon(name string) tui.IconName {
	if icon := fileIcons[strings.ToLower(path.Ext(name))]; icon != "" {
		return icon
	}
	if strings.HasPrefix(name, ".") {
		return IconSettings
	}
	return IconFile
}
