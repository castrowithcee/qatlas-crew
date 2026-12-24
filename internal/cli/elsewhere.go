package cli

import "os"

// elsewhere reports whether the command runs outside of the panes of the
// session of l. A pane ID means nothing in another one.
func (l *link) elsewhere() bool {
	return os.Getenv(envPane) == "" || os.Getenv(envSession) != l.session
}
