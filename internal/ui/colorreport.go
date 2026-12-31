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
)

// colorReport is what the server hears about the colors of the terminal, with
// those of the theme in place of the ones programs are shown in.
type colorReport struct {
	palette map[uint8]string
	// wanted is the scheme of the terminal, held the one to report.
	wanted, held appearance.Scheme
	deadline     time.Time // of the wait for the background, zero without
	gathering    bool      // the report of the palette is due
	apart        bool      // paletteInput has every answer about the palette
	sent         api.ClientTheme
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
	if m.colors.programs != nil {
		m.colors.programs.tell(&theme)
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
