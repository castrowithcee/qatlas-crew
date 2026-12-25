package clipboard

import (
	"context"
	"os"
	"runtime"
	"strings"
)

// Read returns the text on the clipboard of the machine the user sits at, ""
// without one that can be read. wsl says that this process runs in WSL, where
// that is the one of Windows.
func Read(wsl bool) string {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	away := os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != ""
	if runtime.GOOS == "windows" {
		if away {
			return ""
		}
		return readWindowsText()
	}
	for _, command := range readers(runtime.GOOS, wsl, away, os.Getenv) {
		if text, err := output(ctx, command...); err == nil && len(text) > 0 {
			return string(text)
		}
	}
	return ""
}

// wslText writes the text on the clipboard of Windows as UTF-8.
var wslText = []string{"powershell.exe", "-NoProfile", "-NonInteractive", "-STA", "-Command",
	"$ErrorActionPreference='Stop'; Add-Type -AssemblyName System.Windows.Forms; " +
		"$text=[System.Text.Encoding]::UTF8.GetBytes([System.Windows.Forms.Clipboard]::GetText()); " +
		"[Console]::OpenStandardOutput().Write($text, 0, $text.Length)"}

// readers lists the commands to try in order. Through SSH only a forwarded
// display is the one the user sits at.
func readers(goos string, wsl, away bool, env func(string) string) [][]string {
	if goos == "darwin" {
		if away {
			return nil
		}
		return [][]string{{"env", "LC_CTYPE=UTF-8", "pbpaste"}} // else it may write Mac OS Roman
	}
	var out [][]string
	if wsl && !away {
		out = append(out, wslText)
	}
	if env("WAYLAND_DISPLAY") != "" && !away {
		out = append(out, []string{"wl-paste", "--no-newline", "--type", "text"})
	}
	if display := env("DISPLAY"); display != "" && (!away || !strings.HasPrefix(display, ":")) {
		out = append(out, []string{"xclip", "-selection", "clipboard", "-o", "-t", "UTF8_STRING"},
			[]string{"xsel", "--clipboard", "--output"})
	}
	return out
}
