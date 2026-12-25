// Package desktop uses the desktop of the machine of the client, where the user can see it: the file dialogs of the
// system and its file manager. Names of files are untrusted, and no program is started through a shell.
package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/ncruces/zenity"
)

// ErrNoDialog means that the system could not show a dialog.
var ErrNoDialog = errors.New("no file dialog")

// Far reports that the user has come to this machine through SSH, so sits at another one.
func Far() bool { return far(os.Getenv) }

func far(env func(string) string) bool { return env("SSH_CONNECTION") != "" || env("SSH_TTY") != "" }

// Shown reports whether a window opened here reaches the user.
func Shown() bool { return shown(runtime.GOOS, os.Getenv) }

// Windows of Windows and macOS always open on the machine itself, also with a forwarded X11 display.
func shown(goos string, env func(string) string) bool {
	if goos == "windows" || goos == "darwin" {
		return !far(env)
	}
	return env("DISPLAY") != "" || env("WAYLAND_DISPLAY") != ""
}

// HasDialog reports whether Choose has what it needs. On Linux that is zenity, matedialog or qarma.
func HasDialog() bool { return Shown() && zenity.IsAvailable() }

// Choose shows the file dialog of the system until the user is done or ctx ends. It asks for files, or for one folder,
// starting in the folder start if that is not "". It returns absolute paths, none if the user has canceled.
func Choose(ctx context.Context, title string, folder bool, start string) ([]string, error) {
	options := []zenity.Option{zenity.Context(ctx), zenity.Title(title)}
	if info, err := os.Stat(start); start != "" && err == nil && info.IsDir() {
		options = append(options, zenity.Filename(filepath.Clean(start)+string(filepath.Separator)))
	}
	asked := time.Now()
	if !folder {
		paths, err := zenity.SelectFileMultiple(options...)
		return answered(runtime.GOOS, time.Since(asked), paths, err)
	}
	path, err := zenity.SelectFile(append(options, zenity.Directory())...)
	return answered(runtime.GOOS, time.Since(asked), []string{path}, err)
}

// tooSoon is before anybody could have used a dialog.
const tooSoon = 300 * time.Millisecond

// answered reads the answer of a dialog that took so long. The programs of Linux end as if the user had canceled when
// they cannot reach the display, for example one that SSH no longer forwards.
func answered(goos string, took time.Duration, paths []string, err error) ([]string, error) {
	switch {
	case errors.Is(err, zenity.ErrCanceled) && (took >= tooSoon || goos == "windows" || goos == "darwin"):
		return nil, nil
	case err != nil:
		return nil, errors.Join(ErrNoDialog, err)
	}
	return slices.DeleteFunc(paths, func(p string) bool { return !filepath.IsAbs(p) }), nil
}
