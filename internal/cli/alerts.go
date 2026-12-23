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

// alerts is how the client of s tells about agents. The settings are those of
// this machine, where the user sits. The server reports what is wrong in them.
// It hands them to side and returns whether to look for new versions.
func alerts(s *session.Session, stdout io.Writer, side *ui.Sidebar) (updateCheck func() bool) {
	// The server keeps the texts that never arrived in the same folder.
	side.Prompts = &ui.Prompts{Dir: filepath.Join(s.StateDir(), "prompts")}
	settings, _, err := config.Open(s.ConfigFile())
	if err != nil {
		fmt.Fprintf(stdout, "Notifications are off: %v\n", err)
		return nil
	}
	side.Prompts.Key = func() string { return settings.Config().PromptKey }
	side.Prompts.Keys = func() *config.Keymap { return settings.Config().Keymap() }
	side.Alerts = &ui.Alerts{
		Settings: func() config.Notify { return settings.Config().Notify },
		Reload:   func() { settings.Reload() },
		Dir:      filepath.Dir(s.ConfigFile()),
		Env:      os.Getenv,
		System:   notify.NewSystem(),
	}
	side.Narrow = func() int { return settings.Config().NarrowWidth }
	side.StatusLine = func() bool { return settings.Config().StatusLine }
	side.Tabs = func() config.Tabs { return settings.Config().Tabs }
	side.Settings = func() config.SidebarSettings { return settings.Config().Sidebar }
	side.Theme = func() string { return settings.Config().Theme }
	return func() bool { return settings.Config().UpdateCheck }
}
