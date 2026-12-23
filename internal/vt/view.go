package vt

import (
	"strings"
	"unicode"

	"go.mitchellh.com/libghostty"
)

// The methods here take cells of the visible screen. They turn them into
// positions under the same lock as they act, so output cannot shift them in
// between.

// ViewPos is a cell of the visible screen.
type ViewPos struct{ Col, Row int }

// Modes are the modes of the program that decide how input is handled.
type Modes struct {
	// Mouse means the program asked for mouse reports, MouseMotion that it
	// also wants motion without a button.
	Mouse, MouseMotion bool
	// MousePixels is mode 1016: positions in pixels.
	MousePixels bool
	// Alternate means the alternate screen is shown.
	Alternate bool
	// ApplicationCursor and BracketedPaste are modes 1 and 2004.
	ApplicationCursor, BracketedPaste bool
	// AllKeys means the program asked for every key as an escape code.
	AllKeys bool
}

// Modes returns the program's input modes.
func (e *Emulator) Modes() Modes {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.modes()
}

func (e *Emulator) modes() Modes {
	on := func(m libghostty.Mode) bool {
		v, err := e.term.Mode(m)
		return err == nil && v
	}
	mouse, _ := e.mouseReporting()
	screen, err := e.term.ActiveScreen()
	keys, keysErr := e.term.KittyKeyboardFlags()
	return Modes{
		AllKeys: keysErr == nil && keys&libghostty.KittyKeyReportAll != 0,
		Mouse:   mouse, MouseMotion: on(libghostty.ModeMouseEventAny),
		MousePixels:       on(libghostty.ModeMouseFormatSGRPixels),
		Alternate:         err == nil && screen == libghostty.ScreenAlternate,
		ApplicationCursor: on(libghostty.ModeCursorKeys),
		BracketedPaste:    on(libghostty.ModeBracketedPaste),
	}
}

// EncodeFocus returns the focus report for the program, nil if it did not ask
// for them.
func (e *Emulator) EncodeFocus(gained bool) []byte {
	e.mu.Lock()
	defer e.mu.Unlock()
	if on, err := e.term.Mode(libghostty.ModeFocusEvent); err != nil || !on {
		return nil
	}
	event := libghostty.FocusLost
	if gained {
		event = libghostty.FocusGained
	}
	b, err := libghostty.FocusEncode(event)
	if err != nil {
		return nil
	}
	return b
}

func (e *Emulator) viewPos(p ViewPos) Pos {
	s := e.scroll()
	row := min(max(p.Row, 0), max(s.Rows-1, 0))
	return e.clamp(Pos{Row: s.MaxOffset - s.OffsetFromBottom + row, Col: p.Col})
}

// AnchorAt starts a selection at p. A selection of characters shows only once
// ExtendAt has left that cell, one of lines shows at once.
func (e *Emulator) AnchorAt(kind SelectionKind, p ViewPos) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	at := e.viewPos(p)
	if err := e.selectRange(kind, at, at); err != nil {
		return err
	}
	if e.marks.sel != nil {
		e.marks.sel.pending = kind == SelectChars
	}
	return nil
}

// ExtendAt moves the free end of the selection to p. It reports whether a
// selection is shown.
func (e *Emulator) ExtendAt(p ViewPos) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.moveHead(e.viewPos(p)) {
		return false
	}
	_, ok := e.shownSelection()
	return ok
}

// WordAt is SelectWord for a cell of the screen.
func (e *Emulator) WordAt(p ViewPos) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.selectWord(e.viewPos(p))
}

// LinkAt returns the http or https address at p, "" if there is none: the
// target of an OSC 8 hyperlink, else an address written in the text.
func (e *Emulator) LinkAt(p ViewPos) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	at := e.viewPos(p)
	ref, err := e.term.GridRef(screenPoint(at))
	if err != nil {
		return ""
	}
	url, err := ref.HyperlinkURI()
	if err != nil || url == "" {
		url = e.textURL(at)
	}
	web := strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://")
	if !web || strings.ContainsFunc(url, unicode.IsControl) {
		return ""
	}
	return url
}

func (e *Emulator) textURL(at Pos) string {
	cells, clicked := e.wordLine(at)
	if clicked < 0 {
		return ""
	}
	lo, hi, ok := urlSpan(cells, clicked)
	if !ok {
		return ""
	}
	var b strings.Builder
	for _, c := range cells[lo : hi+1] {
		b.WriteRune(c.ch)
	}
	return b.String()
}

// viewState fills in what a screen says besides its cells.
func (e *Emulator) viewState(s *Screen) {
	s.Scroll, s.Modes = e.scroll(), e.modes()
	sel, ok := e.shownSelection()
	top := s.Scroll.MaxOffset - s.Scroll.OffsetFromBottom
	start, end := sel.Start.Row-top, sel.End.Row-top
	if !ok || s.Rows == 0 || s.Cols == 0 || end < 0 || start >= s.Rows {
		return
	}
	s.Selected = true
	s.SelStart = ViewPos{Col: min(sel.Start.Col, s.Cols-1), Row: start}
	s.SelEnd = ViewPos{Col: min(sel.End.Col, s.Cols-1), Row: end}
	if start < 0 {
		s.SelStart = ViewPos{}
	}
	if end >= s.Rows {
		s.SelEnd = ViewPos{Col: s.Cols - 1, Row: s.Rows - 1}
	}
}
