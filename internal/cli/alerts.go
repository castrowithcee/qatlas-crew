package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/notify"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// readSettings has side follow the settings of this machine, where the user sits. The result reads them, nil without
// settings.
func readSettings(s *session.Session, side *ui.Sidebar, stdout io.Writer) func() config.Config {
	// The server keeps the texts that never arrived in the same folder.
	side.Prompts = &ui.Prompts{Dir: filepath.Join(s.StateDir(), "prompts")}
	settings, _, err := config.Open(s.ConfigFile())
	if err != nil {
		fmt.Fprintf(stdout, "Notifications are off: %v\n", err)
		return nil
	}
	side.Prompts.Key = func() string { return settings.Config().PromptKey }
	side.Prompts.Layout = func() string { return settings.Config().PromptLayout }
	side.Prompts.Always = func() bool { return settings.Config().PromptAlwaysOpen }
	side.Prompts.Keys = func() *config.Keymap { return settings.Config().Keymap() }
	side.Alerts = &ui.Alerts{
		Settings: func() config.Notify { return settings.Config().Notify },
		Reload:   func() { settings.Reload() },
		Problems: func() []config.Problem { _, p := settings.Reload(); return p },
		Dir:      filepath.Dir(s.ConfigFile()),
		Env:      os.Getenv,
		System:   notify.NewSystem(),
	}
	side.ImagePasteKey = func() string { return settings.Config().ImagePasteKey }
	side.Narrow = func() int { return settings.Config().NarrowWidth }
	side.StatusLine = func() bool { return settings.Config().StatusLine }
	side.Tabs = func() config.Tabs { return settings.Config().Tabs }
	side.Settings = func() config.SidebarSettings { return settings.Config().Sidebar }
	side.SnippetRun = func() bool { return settings.Config().SnippetRun }
	side.Panes = func() config.PaneSettings { return settings.Config().Panes }
	side.RedrawOnFocus = func() bool { return settings.Config().RedrawOnFocus }
	side.Tooltips = func() bool { return settings.Config().Tooltips }
	side.Mouse = func() config.Mouse { return settings.Config().Mouse }
	side.Cursor = func() config.CursorSettings { return settings.Config().Cursor }
	side.SudoKeep = func() string { return settings.Config().Sudo.Keep }
	side.SudoAskShared = func() bool { return settings.Config().Sudo.AskShared }
	side.PreviewPort = func() int { return settings.Config().Preview.Port }
	side.FileSwitches = func() config.FileSwitches { return settings.Config().Files }
	side.Theme = func() string { return settings.Config().Theme }
	side.TerminalColors = func() string { return settings.Config().TerminalColors }
	side.Icons = func() string { return settings.Config().Icons }
	side.WindowTitle = func() string { return settings.Config().WindowTitle }
	return settings.Config
}
