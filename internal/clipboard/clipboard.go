// Package clipboard puts text on the clipboard of the machine of the client
// with the tools of its system, for terminals that do not know OSC 52.
package clipboard

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"runtime"
	"time"
	"unicode/utf16"
)

// timeout ends a tool that hangs, for example without a display server.
const timeout = 3 * time.Second

// Write copies text if the user sits at this machine and it has a tool for
// that. It says nothing about failures: the terminal gets the text as well.
func Write(text string) {
	for _, command := range tools(runtime.GOOS, os.Getenv) {
		if run(command, encode(runtime.GOOS, text)) == nil {
			return
		}
	}
}

func run(command []string, input []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Stdin = bytes.NewReader(input)
	if command[0] == "pbcopy" { // else it may read the text as Mac OS Roman
		cmd.Env = append(os.Environ(), "LC_CTYPE=UTF-8")
	}
	return cmd.Run()
}

// tools lists the commands to try in order, none through SSH: they would reach
// the clipboard of the wrong machine.
func tools(goos string, env func(string) string) [][]string {
	if env("SSH_CONNECTION") != "" || env("SSH_TTY") != "" {
		return nil
	}
	switch goos {
	case "darwin":
		return [][]string{{"pbcopy"}}
	case "windows":
		return [][]string{{"clip.exe"}}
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

// encode returns UTF-8, but for clip.exe UTF-16 with a byte order mark, without
// which it reads the code page of the console.
func encode(goos, text string) []byte {
	if goos != "windows" {
		return []byte(text)
	}
	out := []byte{0xff, 0xfe}
	for _, u := range utf16.Encode([]rune(text)) {
		out = append(out, byte(u), byte(u>>8))
	}
	return out
}
