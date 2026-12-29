// Package clipboard puts text on the clipboard of the machine of the client
// with the means of its system, for terminals that do not know OSC 52.
package clipboard

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// timeout ends a tool that hangs, for example without a display server.
const timeout = 3 * time.Second

// Write copies text if the user sits at this machine and it has a tool for
// that. It says nothing about failures: the terminal gets the text as well.
func Write(text string) {
	if runtime.GOOS == "windows" {
		if !away(os.Getenv) {
			writeWindowsText(text)
		}
		return
	}
	for _, command := range tools(runtime.GOOS, os.Getenv) {
		if run(command, text) == nil {
			return
		}
	}
}

func run(command []string, input string) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Stdin = strings.NewReader(input)
	if command[0] == "pbcopy" { // else it may read the text as Mac OS Roman
		cmd.Env = append(os.Environ(), "LC_CTYPE=UTF-8")
	}
	return cmd.Run()
}

// away reports a user who sits at another machine.
func away(env func(string) string) bool { return env("SSH_CONNECTION") != "" || env("SSH_TTY") != "" }

// tools lists the commands to try in order, none through SSH: they would reach
// the clipboard of the wrong machine.
func tools(goos string, env func(string) string) [][]string {
	if away(env) {
		return nil
	}
	if goos == "darwin" {
		return [][]string{{"pbcopy"}}
	}
	var out [][]string
	if env("WAYLAND_DISPLAY") != "" {
		out = append(out, []string{"wl-copy", "--type", "text/plain;charset=utf-8"})
	}
	if env("DISPLAY") != "" {
		out = append(out, []string{"xclip", "-selection", "clipboard"}, []string{"xsel", "--clipboard", "--input"})
	}
	return out
}
