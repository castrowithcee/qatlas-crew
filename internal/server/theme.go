package server

import (
	"encoding/hex"
	"reflect"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

// hostTheme is what a client reported of its terminal. It does not change once
// made.
type hostTheme struct {
	colors vt.Theme
	scheme vt.ColorScheme
}

var schemes = map[string]vt.ColorScheme{"": vt.SchemeUnknown, api.SchemeDark: vt.SchemeDark, api.SchemeLight: vt.SchemeLight}

// parseTheme checks a report. It returns nil for one that names nothing.
func parseTheme(p api.ClientTheme) (*hostTheme, error) {
	scheme, ok := schemes[p.Scheme]
	if !ok {
		return nil, invalid("scheme %q", truncate(p.Scheme, 16))
	}
	t := &hostTheme{scheme: scheme}
	var err error
	color := func(s string) *vt.RGB {
		var b [3]byte
		if len(s) == 7 && s[0] == '#' {
			if _, e := hex.Decode(b[:], []byte(s[1:])); e == nil {
				return &vt.RGB{R: b[0], G: b[1], B: b[2]}
			}
		}
		err = invalid("color %q", truncate(s, 16))
		return nil
	}
	optional := func(s string) *vt.RGB {
		if s == "" {
			return nil
		}
		return color(s)
	}
	t.colors.Foreground, t.colors.Background = optional(p.Foreground), optional(p.Background)
	t.colors.Cursor = optional(p.Cursor)
	for i, s := range p.Palette {
		if c := color(s); c != nil {
			if t.colors.Palette == nil {
				t.colors.Palette = map[uint8]vt.RGB{}
			}
			t.colors.Palette[i] = *c
		}
	}
	if err != nil || reflect.DeepEqual(t, &hostTheme{}) {
		return nil, err
	}
	return t, nil
}

func (c *client) clientTheme(p api.ClientTheme) (any, error) {
	t, err := parseTheme(p)
	if err != nil {
		return nil, err
	}
	return nil, c.s.update(launch{}, func() error {
		if !c.attached {
			return errNotAttached
		}
		c.theme = t
		if c.s.active == nil && c.inFront() { // the one that acted last has gone
			c.s.retheme(c)
		}
		return nil
	})
}

// retheme puts the colors of c in force, if it has named any. The caller holds
// s.mu. Each pane applies them on its own.
func (s *Server) retheme(c *client) {
	if c == nil || c.theme == nil || reflect.DeepEqual(c.theme, s.theme.Load()) {
		return
	}
	s.theme.Store(c.theme)
	for _, p := range s.panes {
		poke(p.themed)
	}
	for o := range s.clients {
		if o.popup != nil {
			poke(o.popup.themed)
		}
	}
}

// restyle gives the emulator the colors in force. It returns the report for a
// program that follows the appearance.
func (p *pane) restyle() []byte {
	t := p.s.theme.Load()
	if t == nil {
		return nil // keeps what a continued screen has
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.emu == nil {
		return nil
	}
	// The colors come first: a program asks for them when it gets the report.
	if err := p.emu.SetTheme(t.colors); err != nil {
		p.s.log.Warn("setting the colors failed", "pane", p.id, "err", cause(err))
	}
	p.dirty = true // a changed or reversed screen may show them
	return p.emu.SetColorScheme(t.scheme)
}
