package ui

import (
	"fmt"
	"image/color"
	"maps"
	"os"
	"runtime"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/appearance"
)

// The wait for the background after a change between light and dark follows
// herdr (src/app/theme_sync.rs), and which terminals are asked for their palette
// src/platform. Copyright herdr contributors, licensed under the Apache License
// 2.0. See THIRD_PARTY_NOTICES.md.

const (
	// schemeWait is how long a change between light and dark waits for the
	// background that matches it.
	schemeWait = 750 * time.Millisecond
	// paletteWait gathers the many answers about the palette into one report.
	paletteWait = 100 * time.Millisecond
	// replyWait is how long the rest of an answer cut in two may take.
	replyWait = time.Second
)

// colorReport is what the server hears about the colors of the terminal. It
// never depends on the theme of the user interface.
type colorReport struct {
	palette map[uint8]string
	// wanted is the scheme of the terminal, held the one to report.
	wanted, held appearance.Scheme
	deadline     time.Time // of the wait for the background, zero without
	gathering    bool      // the report of the palette is due
	apart        bool      // paletteInput has every answer about the palette
	sent         api.ClientTheme
	cut          time.Time // until then keys may be the rest of an answer
}

type (
	schemeDueMsg  struct{}
	paletteDueMsg struct{}
)

func (schemeDueMsg) fire(m *Model) {
	m.releaseScheme()
	m.reportColors()
}

func (paletteDueMsg) fire(m *Model) {
	m.colors.report.gathering = false
	m.reportColors()
}

func (m *Model) wait(d time.Duration, msg tea.Msg) {
	m.later = append(m.later, m.after(d, func(time.Time) tea.Msg { return msg }))
}

// followScheme takes in a change between light and dark. A second change does
// not extend the wait.
func (m *Model) followScheme() {
	r, t := &m.colors.report, m.colors.terminal
	scheme := t.Named
	if scheme == appearance.Unknown {
		scheme = t.Scheme
	}
	starts := false
	if scheme != r.wanted {
		if r.wanted != appearance.Unknown && r.deadline.IsZero() {
			r.deadline, starts = m.now().Add(schemeWait), true
		}
		r.wanted = scheme
	}
	m.releaseScheme()
	if starts && !r.deadline.IsZero() {
		m.wait(schemeWait, schemeDueMsg{})
	}
}

// releaseScheme ends the wait once the background matches or time is up.
func (m *Model) releaseScheme() {
	r := &m.colors.report
	if bg := m.colors.terminal.Background; !r.deadline.IsZero() {
		matches := bg != nil && (tea.BackgroundColorMsg{Color: bg}).IsDark() == (r.wanted == appearance.Dark)
		if !matches && m.now().Before(r.deadline) {
			return
		}
		r.deadline = time.Time{}
	}
	r.held = r.wanted
}

func (m *Model) notePalette(index uint8, c color.Color) {
	r := &m.colors.report
	if r.palette[index] == hexColor(c) {
		return
	}
	if r.palette == nil {
		r.palette = map[uint8]string{}
	}
	r.palette[index] = hexColor(c)
	if !r.gathering {
		r.gathering = true
		m.wait(paletteWait, paletteDueMsg{})
	}
}

// reportColors tells the server all that is known, if that is news.
func (m *Model) reportColors() {
	r, t := &m.colors.report, m.colors.terminal
	theme := api.ClientTheme{
		Foreground: hexColor(t.Foreground), Background: hexColor(t.Background), Cursor: hexColor(t.Cursor),
		Palette: maps.Clone(r.palette),
	}
	switch r.held {
	case appearance.Dark:
		theme.Scheme = api.SchemeDark
	case appearance.Light:
		theme.Scheme = api.SchemeLight
	}
	same := func(a, b api.ClientTheme) bool {
		return a.Foreground == b.Foreground && a.Background == b.Background && a.Cursor == b.Cursor &&
			a.Scheme == b.Scheme && maps.Equal(a.Palette, b.Palette)
	}
	if !same(theme, r.sent) {
		r.sent = theme
		m.client.SendLatest("theme", api.MethodClientTheme, theme)
	}
}

// hexColor writes c as the server expects it, "" for none.
func hexColor(c color.Color) string {
	if c == nil {
		return ""
	}
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
}

// noteReply notices an answer of the terminal that stalls: it arrives as an
// unknown sequence, and its rest as plain keys.
func (m *Model) noteReply(msg tea.Msg) {
	r := &m.colors.report
	switch msg := msg.(type) {
	case uv.UnknownEvent:
		if strings.HasPrefix(string(msg), "\x1b]") {
			r.cut = m.now().Add(replyWait)
		}
	case tea.ForegroundColorMsg, tea.BackgroundColorMsg, tea.CursorColorMsg:
		r.cut = time.Time{}
	}
}

// cutKey keeps the rest of such an answer from the program.
func (m *Model) cutKey(k tea.Key) bool {
	r := &m.colors.report
	if !m.now().Before(r.cut) {
		return false
	}
	// The end of the sequence, BEL or ST, reads as a key too.
	if k.Mod == tea.ModCtrl && k.Code == 'g' || k.Mod == tea.ModAlt && k.Code == '\\' {
		r.cut = time.Time{}
		return true
	}
	if k.Text != "" && strings.Trim(k.Text, "0123456789abcdefABCDEFrg:/;#") == "" {
		return true
	}
	r.cut = time.Time{}
	return false
}

// asksPalette says whether the terminal is asked for its palette. As in herdr,
// only those of Linux and macOS are, but not that of WSL.
func asksPalette() bool {
	switch runtime.GOOS {
	case "darwin":
		return true
	case "linux":
		_, err := os.Stat("/run/WSL")
		return err != nil && !insideWSL(os.ReadFile, os.Getenv)
	}
	return false
}

func insideWSL(read func(string) ([]byte, error), env func(string) string) bool {
	for _, path := range []string{"/proc/sys/kernel/osrelease", "/proc/version"} {
		text, _ := read(path)
		if s := strings.ToLower(string(text)); strings.Contains(s, "microsoft") || strings.Contains(s, "wsl") {
			return true
		}
	}
	return env("WSL_DISTRO_NAME") != "" || env("WSL_INTEROP") != ""
}
