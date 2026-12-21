package vt

import (
	"net/url"
	"path/filepath"
	"strings"

	"go.mitchellh.com/libghostty"
)

// The callbacks below run inside libghostty calls, while e.mu is held.

func (e *Emulator) emit(kind EventKind, value string) {
	e.out.Events = append(e.out.Events, Event{Kind: kind, Value: value})
}

func (e *Emulator) onReply(_ *libghostty.Terminal, data []byte) {
	e.out.Replies = append(e.out.Replies, data...)
}

// onTitle reports only real changes: programs often repeat their title.
func (e *Emulator) onTitle(t *libghostty.Terminal) {
	title, err := t.Title()
	if err != nil || title == e.title {
		return
	}
	e.title = title
	e.emit(EventTitle, title)
}

func (e *Emulator) onPwd(t *libghostty.Terminal) {
	pwd, err := t.Pwd()
	if err != nil {
		return
	}
	if dir := reportedDir(pwd); dir != "" {
		e.emit(EventDir, dir)
	}
}

// reportedDir turns a reported directory (OSC 7 file URL or plain path) into
// a local path, or "" if there is none.
func reportedDir(value string) string {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "file://") {
		u, err := url.Parse(value)
		if err != nil || u.Path == "" {
			return ""
		}
		p := u.Path
		// file:///C:/dir carries a Windows drive after the slash.
		if len(p) > 2 && p[0] == '/' && p[2] == ':' {
			p = p[1:]
		}
		return filepath.FromSlash(p)
	}
	return strings.Trim(value, `"`)
}

// onClipboardWrite accepts only plain text for the standard clipboard up to
// MaxClipboardBytes. Programs can never read the clipboard: the emulator has
// no read handler.
func (e *Emulator) onClipboardWrite(_ *libghostty.Terminal, w libghostty.ClipboardWrite) libghostty.ClipboardWriteReply {
	text, result := clipboardText(w)
	if result == libghostty.ClipboardWriteSuccess && text != "" {
		e.emit(EventClipboard, text)
	}
	return libghostty.ClipboardWriteReply{Result: result}
}

func clipboardText(w libghostty.ClipboardWrite) (string, libghostty.ClipboardWriteResult) {
	if w.Location != libghostty.ClipboardLocationStandard {
		return "", libghostty.ClipboardWriteUnsupported
	}
	switch {
	case len(w.Contents) == 0:
		// A request to clear the clipboard is ignored.
		return "", libghostty.ClipboardWriteSuccess
	case len(w.Contents) > 1:
		return "", libghostty.ClipboardWriteUnsupported
	}
	c := w.Contents[0]
	mime, _, _ := strings.Cut(c.MIME, ";")
	if !strings.EqualFold(strings.TrimSpace(mime), "text/plain") || len(c.Data) == 0 {
		return "", libghostty.ClipboardWriteUnsupported
	}
	if len(c.Data) > MaxClipboardBytes {
		return "", libghostty.ClipboardWriteInvalidData
	}
	return string(c.Data), libghostty.ClipboardWriteSuccess
}

// onSize answers size queries only when the cell size in pixels is known.
func (e *Emulator) onSize(*libghostty.Terminal) (libghostty.SizeReportSize, bool) {
	s := e.size
	return s, s.Columns > 0 && s.Rows > 0 && s.CellWidth > 0 && s.CellHeight > 0
}

func (e *Emulator) onColorScheme(*libghostty.Terminal) (libghostty.ColorScheme, bool) {
	switch e.scheme {
	case SchemeDark:
		return libghostty.ColorSchemeDark, true
	case SchemeLight:
		return libghostty.ColorSchemeLight, true
	}
	return 0, false
}

// RGB is a color with 8 bits per channel.
type RGB struct{ R, G, B uint8 }

// Theme holds the host terminal's colors. Programs query them with OSC 4, 10,
// 11 and 12. A nil color and a missing palette entry keep the built-in value.
type Theme struct {
	Foreground, Background, Cursor *RGB
	Palette                        map[uint8]RGB
}

// SetTheme sets the default colors programs see and may override.
func (e *Emulator) SetTheme(t Theme) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.term.SetColorForeground(ghosttyRGB(t.Foreground)); err != nil {
		return err
	}
	if err := e.term.SetColorBackground(ghosttyRGB(t.Background)); err != nil {
		return err
	}
	if err := e.term.SetColorCursor(ghosttyRGB(t.Cursor)); err != nil {
		return err
	}
	palette := libghostty.DefaultPalette()
	for i, c := range t.Palette {
		palette[i] = libghostty.ColorRGB{R: c.R, G: c.G, B: c.B}
	}
	return e.term.SetColorPalette(&palette)
}

func ghosttyRGB(c *RGB) *libghostty.ColorRGB {
	if c == nil {
		return nil
	}
	return &libghostty.ColorRGB{R: c.R, G: c.G, B: c.B}
}
