// Reading an image and finding a dropped file follow herdr
// (src/platform/linux.rs, macos.rs, src/client/clipboard_images.rs), Copyright
// herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package clipboard

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// imageTimeout allows for a slow start of a tool.
const imageTimeout = 5 * time.Second

var (
	// ErrNoImage means that there is no image, or none that can be read.
	ErrNoImage = errors.New("no image")
	// ErrTooLarge means that the image has more than api.MaxPasteImage bytes.
	ErrTooLarge = errors.New("the image is larger than 16 MiB")
)

// ReadImage returns the image on the clipboard of the machine the user sits
// at. wsl says that this process runs in WSL, where that is the one of Windows.
func ReadImage(wsl bool) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), imageTimeout)
	defer cancel()
	switch away := os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != ""; {
	case runtime.GOOS == "linux":
		return readLinux(ctx, wsl && !away, away, os.Getenv)
	case away: // it is the clipboard of the wrong machine
		return nil, ErrNoImage
	case runtime.GOOS == "darwin":
		return readMac(ctx, "osascript")
	}
	return readWindows()
}

// readLinux asks the tools of the display. Through SSH only a forwarded display
// is the one the user sits at.
func readLinux(ctx context.Context, wsl, away bool, env func(string) string) ([]byte, error) {
	if wsl {
		if data, err := capture(ctx, wslCommand...); !errors.Is(err, ErrNoImage) {
			return data, err
		}
	}
	if env("WAYLAND_DISPLAY") != "" && !away {
		data, err := readTool(ctx, []string{"wl-paste", "--list-types"}, "wl-paste", "--type")
		if !errors.Is(err, ErrNoImage) {
			return data, err
		}
	}
	if display := env("DISPLAY"); display != "" && (!away || !strings.HasPrefix(display, ":")) {
		return readTool(ctx, []string{"xclip", "-selection", "clipboard", "-o", "-t", "TARGETS"},
			"xclip", "-selection", "clipboard", "-o", "-t")
	}
	return nil, ErrNoImage
}

// readTool runs list for the types on the clipboard, and read with the first
// one that is an image.
func readTool(ctx context.Context, list []string, read ...string) ([]byte, error) {
	types, err := output(ctx, list...)
	if err != nil {
		return nil, ErrNoImage
	}
	offered := " " + strings.Join(strings.Fields(string(types)), " ") + " "
	for _, mime := range []string{"image/png", "image/jpeg", "image/jpg", "image/gif", "image/webp", "image/bmp"} {
		if !strings.Contains(offered, " "+mime+" ") {
			continue
		}
		if data, err := capture(ctx, append(read, mime)...); !errors.Is(err, ErrNoImage) {
			return data, err
		}
	}
	return nil, ErrNoImage
}

// wslCommand writes the image on the clipboard of Windows as PNG.
var wslCommand = []string{"powershell.exe", "-NoProfile", "-NonInteractive", "-STA", "-Command",
	"$ErrorActionPreference='Stop'; Add-Type -AssemblyName System.Windows.Forms; " +
		"Add-Type -AssemblyName System.Drawing; $image=[System.Windows.Forms.Clipboard]::GetImage(); " +
		"if ($null -eq $image) { exit 1 }; $stream=[System.IO.MemoryStream]::new(); " +
		"try { $image.Save($stream, [System.Drawing.Imaging.ImageFormat]::Png); " +
		"[Console]::OpenStandardOutput().Write($stream.GetBuffer(), 0, [int]$stream.Length) } " +
		"finally { $stream.Dispose(); $image.Dispose() }"}

// macScript writes the image as PNG into the file it is given.
var macScript = []string{
	"on run argv",
	"set png_data to (the clipboard as «class PNGf»)",
	"set fp to open for access (POSIX file (item 1 of argv)) with write permission",
	"write png_data to fp",
	"close access fp",
	"end run",
}

func readMac(ctx context.Context, osascript string) ([]byte, error) {
	dir, err := os.MkdirTemp("", "qcrew-clipboard-")
	if err != nil {
		return nil, ErrNoImage
	}
	defer func() { _ = os.RemoveAll(dir) }()
	file := filepath.Join(dir, "image.png")
	command := []string{osascript}
	for _, line := range macScript {
		command = append(command, "-e", line)
	}
	if _, err := output(ctx, append(command, file)...); err != nil {
		return nil, ErrNoImage
	}
	return ReadImageFile(file)
}

// limited keeps what is written up to one byte more than an image may have.
type limited struct{ bytes.Buffer }

func (l *limited) Write(p []byte) (int, error) {
	room := api.MaxPasteImage + 1 - l.Len()
	if len(p) <= room {
		return l.Buffer.Write(p)
	}
	n, _ := l.Buffer.Write(p[:room])
	return n, ErrTooLarge
}

// output returns the output of a command, with ErrTooLarge the beginning of it.
func output(ctx context.Context, command ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	var out limited
	cmd.Stdout, cmd.WaitDelay = &out, time.Second
	err := cmd.Run()
	if out.Len() > api.MaxPasteImage {
		err = ErrTooLarge
	}
	return out.Bytes(), err
}

// capture runs a command that writes an image. Some tools answer with text
// although they were asked for an image.
func capture(ctx context.Context, command ...string) ([]byte, error) {
	data, err := output(ctx, command...)
	return checked(data, err)
}

func checked(data []byte, err error) ([]byte, error) {
	switch {
	case api.ImageType(data) == "":
		return nil, ErrNoImage
	case errors.Is(err, ErrTooLarge) || len(data) > api.MaxPasteImage:
		return nil, ErrTooLarge
	case err != nil:
		return nil, ErrNoImage
	}
	return data, nil
}

// ReadImageFile returns the image in a file of this machine.
func ReadImageFile(path string) ([]byte, error) {
	// Opening anything else, such as a pipe, could wait for ever.
	if st, err := os.Stat(path); err != nil || !st.Mode().IsRegular() {
		return nil, ErrNoImage
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, ErrNoImage
	}
	defer func() { _ = f.Close() }()
	return checked(io.ReadAll(io.LimitReader(f, api.MaxPasteImage+1)))
}

// DroppedImage returns the path a terminal has typed for a file dropped on it,
// if text is that of an image and nothing else.
func DroppedImage(text string) (path string, ok bool) {
	return dropped(text, runtime.GOOS == "windows")
}

func dropped(text string, windows bool) (string, bool) {
	text = strings.TrimRight(text, " \r\n")
	if text == "" || strings.ContainsAny(text, "\r\n") {
		return "", false
	}
	if n := len(text); n > 1 && text[0] == text[n-1] && (text[0] == '\'' || text[0] == '"') {
		text = text[1 : n-1]
	}
	if !windows {
		text = unescape(text)
	}
	switch strings.ToLower(filepath.Ext(text)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp":
		return text, filepath.IsAbs(text)
	}
	return "", false
}

// unescape drops the backslashes a terminal puts before characters that mean
// something to a shell.
func unescape(text string) string {
	var out strings.Builder
	escaped := false
	for _, r := range text {
		if escaped = r == '\\' && !escaped; !escaped {
			out.WriteRune(r)
		}
	}
	if escaped {
		out.WriteByte('\\')
	}
	return out.String()
}
