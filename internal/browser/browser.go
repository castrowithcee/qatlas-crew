// Package browser opens web addresses on the machine of the client. Addresses
// come from programs and are untrusted: only http and https ones are opened,
// and never through a shell.
package browser

import (
	"errors"
	"net/url"
	"strings"
	"unicode"
)

// maxURL is far more than browsers take.
const maxURL = 8 << 10

// ErrNoBrowser means that no browser can be shown to the user.
var ErrNoBrowser = errors.New("no browser to open the address with")

// Valid reports whether raw is a web address that may be opened. It starts with
// its scheme, so no program can read it as an option.
func Valid(raw string) bool {
	if len(raw) > maxURL || !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		return false
	}
	if strings.ContainsFunc(raw, func(r rune) bool { return !unicode.IsGraphic(r) || unicode.IsSpace(r) }) {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && u.Host != ""
}

// reachable reports whether a browser started here would be seen: not through
// SSH without a forwarded display, nor on a Unix system without one.
func reachable(goos string, env func(string) string) bool {
	if env("DISPLAY") != "" || env("WAYLAND_DISPLAY") != "" {
		return true
	}
	if env("SSH_CONNECTION") != "" || env("SSH_TTY") != "" {
		return false
	}
	return goos == "windows" || goos == "darwin"
}
