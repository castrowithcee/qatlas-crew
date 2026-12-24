// The palette override rule in this file follows herdr (src/pane/terminal.rs),
// Copyright herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package vt

import (
	"errors"

	"go.mitchellh.com/libghostty"
)

// repaint is what the cells show in place of their default and palette colors
// because the program changed them or reversed the screen. A color the host
// reported is not a change: the host draws it itself. ColorDefault means
// unchanged.
type repaint struct {
	fg, bg  Color
	palette [libghostty.PaletteSize]Color
}

// update brings the render state up to date. all says that every line may look
// different, also one whose cells the program did not touch.
func (e *Emulator) update() (colors repaint, all bool, err error) {
	if err := e.rs.Update(e.term); err != nil {
		return colors, false, err
	}
	dirty, err := e.rs.Dirty()
	if err != nil {
		return colors, false, err
	}
	if colors, err = e.repaint(); err != nil {
		return colors, false, err
	}
	all = dirty == libghostty.RenderStateDirtyFull || colors != e.painted
	// A caller that fails later reads every line again.
	e.painted = colors
	return colors, all, nil
}

// repaint reads the changes in force. The render state must be up to date.
func (e *Emulator) repaint() (repaint, error) {
	var r repaint
	now, err := e.term.ColorPalette()
	if err != nil {
		return r, err
	}
	host, err := e.term.ColorPaletteDefault()
	if err != nil {
		return r, err
	}
	for i, c := range now {
		if c != host[i] {
			r.palette[i] = rgbColor(c)
		}
	}
	fg, fgErr := e.term.ColorForeground()
	bg, bgErr := e.term.ColorBackground()
	hostFg, hostFgErr := e.term.ColorForegroundDefault()
	hostBg, hostBgErr := e.term.ColorBackgroundDefault()
	reverse, reverseErr := e.term.Mode(libghostty.ModeReverseColors)
	if err := errors.Join(fgErr, bgErr, hostFgErr, hostBgErr, reverseErr); err != nil {
		return r, err
	}
	// Without both colors there is nothing to swap.
	if reverse && fg != nil && bg != nil {
		swapped, err := e.rs.Colors()
		if err != nil {
			return r, err
		}
		r.fg, r.bg = rgbColor(swapped.Foreground), rgbColor(swapped.Background)
		return r, nil
	}
	r.fg, r.bg = changedColor(fg, hostFg), changedColor(bg, hostBg)
	return r, nil
}

func changedColor(now, host *libghostty.ColorRGB) Color {
	if now == nil || (host != nil && *now == *host) {
		return Color{}
	}
	return rgbColor(*now)
}

func rgbColor(c libghostty.ColorRGB) Color {
	return Color{Kind: ColorRGB, RGB: RGB{c.R, c.G, c.B}}
}

// apply puts the changes into the colors of a cell.
func (r *repaint) apply(c *Cell) {
	c.Fg = r.resolve(c.Fg, r.fg)
	c.Bg = r.resolve(c.Bg, r.bg)
	c.UnderlineColor = r.resolve(c.UnderlineColor, Color{})
}

func (r *repaint) resolve(c, def Color) Color {
	switch {
	case c.Kind == ColorDefault:
		return def
	case c.Kind == ColorPalette && r.palette[c.Index].Kind != ColorDefault:
		return r.palette[c.Index]
	}
	return c
}
