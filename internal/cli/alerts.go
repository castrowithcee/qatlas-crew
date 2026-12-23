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
func alerts(s *session.Session, stdout io.Writer) (*ui.Alerts, *ui.Prompts, func() int, func() config.Tabs, func() bool, func() string) {
	// The server keeps the texts that never arrived in the same folder.
	prompts := &ui.Prompts{Dir: filepath.Join(s.StateDir(), "prompts")}
	settings, _, err := config.Open(s.ConfigFile())
	if err != nil {
		fmt.Fprintf(stdout, "Notifications are off: %v\n", err)
		return nil, prompts, nil, nil, nil, nil
	}
	prompts.Key = func() string { return settings.Config().PromptKey }
	prompts.Keys = func() *config.Keymap { return settings.Config().Keymap() }
	return &ui.Alerts{
			Settings: func() config.Notify { return settings.Config().Notify },
			Reload:   func() { settings.Reload() },
			Dir:      filepath.Dir(s.ConfigFile()),
			Env:      os.Getenv,
			System:   notify.NewSystem(),
		}, prompts, func() int { return settings.Config().NarrowWidth },
		func() config.Tabs { return settings.Config().Tabs },
		func() bool { return settings.Config().UpdateCheck },
		func() string { return settings.Config().Theme }
}
