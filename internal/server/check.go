package server

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	// maxArea is the largest tab in cells. A full screen of that size fits a
	// frame once its texts are shortened, see shortenText.
	maxArea       = 130_000
	maxName       = 256
	maxTitle      = 256
	maxDir        = 4096
	maxLaunchList = 1024
)

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", state.ErrInvalid, fmt.Sprintf(format, a...))
}

func checkSize(s api.Size) error {
	if s.Cols < 1 || s.Rows < 1 || s.Cols > proto.MaxDim || s.Rows > proto.MaxDim || s.Cols*s.Rows > maxArea {
		return invalid("size %dx%d", s.Cols, s.Rows)
	}
	return nil
}

// checkName accepts an empty name, which the session replaces by a number.
func checkName(name string) error {
	if len(name) > maxName || !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl) {
		return invalid("name is too long or has control characters")
	}
	return nil
}

// checkClientEnv refuses what no environment of a program can hold.
func checkClientEnv(e *api.ClientEnv) error {
	if e == nil {
		return nil
	}
	for _, v := range []string{e.SSHAuthSock, e.Display, e.WaylandDisplay} {
		if len(v) > maxClientValue || strings.ContainsRune(v, 0) {
			return invalid("variable of the client")
		}
	}
	return nil
}

func checkLaunch(l api.Launch) error {
	switch {
	case len(l.Command) > maxLaunchList || len(l.Env) > maxLaunchList:
		return invalid("too many arguments or variables")
	case len(l.Command) > 0 && l.Command[0] == "":
		return invalid("empty command")
	case l.Dir != "" && !validDir(l.Dir):
		return invalid("the directory is not an absolute path")
	}
	for _, a := range l.Command {
		if strings.ContainsRune(a, 0) {
			return invalid("argument with a zero byte")
		}
	}
	for _, kv := range l.Env {
		if strings.IndexByte(kv, '=') < 1 || strings.ContainsRune(kv, 0) {
			return invalid("variable that is not KEY=value")
		}
	}
	return nil
}

func validDir(dir string) bool {
	return len(dir) <= maxDir && filepath.IsAbs(dir) && utf8.ValidString(dir) &&
		!strings.ContainsFunc(dir, unicode.IsControl)
}

// cleanText makes text from a program safe to show in one line.
func cleanText(s string, limit int) string {
	return truncate(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s), limit)
}
