// Package vt is the only package that talks to libghostty. An Emulator holds
// the screen of one pane: it takes the program's output, answers its queries
// and gives the visible cells.
package vt

import (
	"errors"
	"sync"

	"go.mitchellh.com/libghostty"
)

const (
	// ScrollbackBytes is the scrollback limit of every emulator.
	ScrollbackBytes = 10_000_000
	// MaxClipboardBytes is the largest clipboard write a program may make.
	MaxClipboardBytes = 192 << 10
	// MinCols and MinRows are the smallest grid an emulator is resized to.
	MinCols, MinRows = 4, 2

	termName = "xterm-256color"
)

// Version returns the version of the linked libghostty-vt.
func Version() string { return libghostty.Version() }

// Emulator is the terminal state of one pane. All methods are safe for
// concurrent use: a lock serializes every access to libghostty.
type Emulator struct {
	mu    sync.Mutex
	term  *libghostty.Terminal
	rs    *libghostty.RenderState
	rows  *libghostty.RenderStateRowIterator
	cells *libghostty.RenderStateRowCells
	// images is nil unless EnableImages was called.
	images *libghostty.RenderStateImageIterator
	// sources is nil unless EnableImages was called.
	sources     *sourceScan
	sourcesHeld bool
	temporary   func() string // see AllowTemporary

	// out collects replies and events while libghostty runs callbacks.
	out    Output
	title  string
	size   libghostty.SizeReportSize
	scheme ColorScheme
	marks  marks
	// earlier is nil unless Reprint was called.
	earlier *earlier
	// marked are the rows of the last screen with matches on them.
	marked []bool
	// finding is held for a whole search of copy mode, mu only in chunks.
	finding sync.Mutex
	// painted is what the last update found in place of the cells' colors.
	painted repaint
}

// Output is what one call to Write produced, in the order of the stream.
type Output struct {
	// Replies are bytes to send back to the program.
	Replies []byte
	// Events are the notable effects of the output.
	Events []Event
	// Synchronized is true while the program holds rendering (mode 2026).
	Synchronized bool
}

// EventKind identifies an Event.
type EventKind int

// Event kinds.
const (
	// EventTitle carries the new window title.
	EventTitle EventKind = iota + 1
	// EventBell has no value.
	EventBell
	// EventDir carries the working directory the program reported.
	EventDir
	// EventClipboard carries text for the standard clipboard.
	EventClipboard
)

// Event is one effect of program output.
type Event struct {
	Kind  EventKind
	Value string
}

// ColorScheme is the host's light or dark appearance.
type ColorScheme int

// Color schemes. Queries stay unanswered while the scheme is unknown.
const (
	SchemeUnknown ColorScheme = iota
	SchemeDark
	SchemeLight
)

// New returns an emulator of the given size. Close releases it. lines, if
// given, limits the scrollback to so many lines.
func New(cols, rows uint16, lines ...int) (*Emulator, error) {
	cols, rows = max(cols, MinCols), max(rows, MinRows)
	e := &Emulator{size: libghostty.SizeReportSize{Columns: cols, Rows: rows}}
	var err error
	e.term, err = libghostty.NewTerminal(
		libghostty.WithSize(cols, rows),
		libghostty.WithModeDefault(libghostty.ModeGraphemeCluster, true),
	)
	if err != nil {
		return nil, err
	}
	if err := errors.Join(e.limitScrollback(lines), e.init()); err != nil {
		e.Close()
		return nil, err
	}
	e.term.VTWrite([]byte("\x1b[0 q")) // takes the default of init
	return e, nil
}

// limitScrollback limits what the emulator keeps. With a number of lines the
// byte limit grows along, so that it does not cut them short.
func (e *Emulator) limitScrollback(lines []int) error {
	size := uint(ScrollbackBytes)
	if len(lines) == 0 {
		return e.term.SetScrollbackMaxBytes(&size)
	}
	size, count := max(size, uint(lines[0])*1000), uint(lines[0])
	return errors.Join(e.term.SetScrollbackMaxBytes(&size), e.term.SetScrollbackMaxLines(&count))
}

func (e *Emulator) init() error {
	e.term.SetEffectWritePty(e.onReply)
	e.term.SetEffectBell(func(*libghostty.Terminal) { e.emit(EventBell, "") })
	e.term.SetEffectTitleChanged(e.onTitle)
	e.term.SetEffectPwdChanged(e.onPwd)
	e.term.SetEffectClipboardWrite(e.onClipboardWrite)
	e.term.SetEffectSize(e.onSize)
	e.term.SetEffectColorScheme(e.onColorScheme)
	e.term.SetEffectReset(e.onReset)
	// A shape no program can ask for tells that it has asked for none.
	none := libghostty.CursorStyleBlockHollow
	if err := e.term.SetDefaultCursorStyle(&none); err != nil {
		return err
	}
	if err := e.term.SetTerminfoName(termName); err != nil {
		return err
	}
	// The glyph protocol is not offered to programs, images only by EnableImages.
	if err := e.term.SetGlyphProtocol(false); err != nil {
		return err
	}
	var noImages uint64
	if err := e.term.SetKittyImageStorageLimit(&noImages); err != nil {
		return err
	}
	var err error
	if e.rs, err = libghostty.NewRenderState(); err != nil {
		return err
	}
	if e.rows, err = libghostty.NewRenderStateRowIterator(); err != nil {
		return err
	}
	e.cells, err = libghostty.NewRenderStateRowCells()
	return err
}

// Close releases the emulator. It must not be used afterwards, but a second
// Close does nothing.
func (e *Emulator) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.term == nil {
		return
	}
	e.releaseMarks()
	e.dropEarlier()
	e.images.Close()
	if e.cells != nil {
		e.cells.Close()
	}
	if e.rows != nil {
		e.rows.Close()
	}
	if e.rs != nil {
		e.rs.Close()
	}
	e.term.Close()
	e.term, e.cells, e.rows, e.rs, e.images = nil, nil, nil, nil, nil
}

// Write feeds program output to the emulator.
func (e *Emulator) Write(p []byte) Output {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.input(p)
	e.watchEarlier()
	out := e.take()
	out.Synchronized, _ = e.term.Mode(libghostty.ModeSynchronizedOutput)
	return out
}

// take returns and clears what the callbacks collected.
func (e *Emulator) take() Output {
	out := e.out
	e.out = Output{}
	return out
}

// Resize changes the grid and keeps the viewport's distance to the end of the
// output. Cell sizes in pixels may be zero when unknown, then size queries
// stay unanswered. It returns replies, such as an in-band size report.
func (e *Emulator) Resize(cols, rows uint16, cellWidth, cellHeight uint32) ([]byte, error) {
	cols, rows = max(cols, MinCols), max(rows, MinRows)
	e.mu.Lock()
	defer e.mu.Unlock()
	offset := e.scroll().OffsetFromBottom
	// The in-band size report is sent during the resize and reads the new size.
	old := e.size
	e.size = libghostty.SizeReportSize{Columns: cols, Rows: rows, CellWidth: cellWidth, CellHeight: cellHeight}
	// libghostty needs nonzero cell sizes, the size report keeps the real ones.
	if err := e.term.Resize(cols, rows, max(cellWidth, 1), max(cellHeight, 1)); err != nil {
		e.size = old
		e.take()
		return nil, err
	}
	if cols != old.Columns || rows != old.Rows {
		e.dropSelection()
	}
	e.setOffset(offset)
	return e.take().Replies, nil
}

// SetColorScheme sets the host appearance. It returns a report for the
// program if the program asked to follow changes (mode 2031).
func (e *Emulator) SetColorScheme(s ColorScheme) []byte {
	e.mu.Lock()
	defer e.mu.Unlock()
	changed := s != e.scheme
	e.scheme = s
	follow, _ := e.term.Mode(libghostty.ModeReportColorScheme)
	scheme, ok := e.onColorScheme(nil)
	if !changed || !follow || !ok {
		return nil
	}
	report, err := libghostty.ColorSchemeReportEncode(scheme)
	if err != nil {
		return nil
	}
	return report
}
