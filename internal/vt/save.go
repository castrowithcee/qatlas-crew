package vt

import (
	"bytes"
	"compress/flate"
	"encoding/gob"
	"errors"
	"fmt"

	"go.mitchellh.com/libghostty"
)

var (
	// ErrUnfinished is returned by Save while the program is in the middle of
	// a character or a control sequence.
	ErrUnfinished = errors.New("vt: unfinished sequence")
	errTooLarge   = errors.New("vt: the state is too large")
)

// Saved is an emulator at one moment, without selection, copy mode, scroll
// position and images. gob skips fields that one side does not know, so fields can be
// added.
type Saved struct {
	Cols, Rows uint16
	Title, Dir string
	// Snapshot is the whole terminal with both screens. A later libghostty
	// may not read it.
	Snapshot []byte
	// Screen is for that case: the screen in view, with its scrollback and
	// modes, as output of a program. It lacks the main screen behind the
	// alternate one.
	Screen []byte
	// Earlier is what Reprint has put before the last EarlierRow rows.
	Earlier    string
	EarlierRow int
}

// Save returns what Restore needs to make the same emulator.
func (e *Emulator) Save() (*Saved, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if ground, err := e.term.VTGround(); err != nil || !ground {
		return nil, ErrUnfinished
	}
	s := &Saved{Cols: e.size.Columns, Rows: e.size.Rows}
	var err error
	if s.Title, err = e.term.Title(); err != nil {
		return nil, err
	}
	pwd, err := e.term.Pwd()
	if err != nil {
		return nil, err
	}
	s.Dir = reportedDir(pwd)
	var snapshot bytes.Buffer
	if _, err = e.term.SnapshotWriteTo(&imageStripper{w: &snapshot}); err != nil {
		return nil, err
	}
	s.Snapshot = snapshot.Bytes()
	s.Earlier, s.EarlierRow = e.earlierMark()
	f, err := libghostty.NewFormatter(e.term,
		libghostty.WithFormatterFormat(libghostty.FormatterFormatVT),
		libghostty.WithFormatterExtras(libghostty.FormatterExtrasAll&^(libghostty.FormatterExtraPwd|libghostty.FormatterExtraPalette)))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	screen, err := f.Format()
	if err != nil {
		return nil, err
	}
	own, err := e.ownColors()
	s.Screen = append(own, screen...)
	return s, err
}

// ownColors returns the colors the program has set itself, as output of it.
// The colors of the host must not become the program's.
func (e *Emulator) ownColors() ([]byte, error) {
	now, err := e.term.ColorPalette()
	if err != nil {
		return nil, err
	}
	host, err := e.term.ColorPaletteDefault()
	if err != nil {
		return nil, err
	}
	var out []byte
	for i, c := range now {
		if c != host[i] {
			out = appendColor(out, fmt.Sprintf("4;%d", i), c)
		}
	}
	for _, v := range []struct {
		code      string
		now, host func() (*libghostty.ColorRGB, error)
	}{
		{"10", e.term.ColorForeground, e.term.ColorForegroundDefault},
		{"11", e.term.ColorBackground, e.term.ColorBackgroundDefault},
		{"12", e.term.ColorCursor, e.term.ColorCursorDefault},
	} {
		now, err := v.now()
		if err != nil {
			return nil, err
		}
		host, err := v.host()
		if err != nil {
			return nil, err
		}
		if changedColor(now, host) != (Color{}) {
			out = appendColor(out, v.code, *now)
		}
	}
	return out, nil
}

func appendColor(out []byte, code string, c libghostty.ColorRGB) []byte {
	return fmt.Appendf(out, "\x1b]%s;rgb:%02x/%02x/%02x\x1b\\", code, c.R, c.G, c.B)
}

// Encode returns s in at most limit bytes. The snapshot is left out if it does
// not fit.
func (s *Saved) Encode(limit int) ([]byte, error) {
	b, err := s.encode()
	if err == nil && len(b) > limit {
		small := *s
		small.Snapshot = nil
		b, err = small.encode()
	}
	if err == nil && len(b) > limit {
		return nil, errTooLarge
	}
	return b, err
}

func (s *Saved) encode() ([]byte, error) {
	var out bytes.Buffer
	w, err := flate.NewWriter(&out, flate.BestSpeed)
	if err != nil {
		return nil, err
	}
	if err := errors.Join(gob.NewEncoder(w).Encode(s), w.Close()); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// Restore makes an emulator from what Encode returned. The events tell the title
// and the directory. lines is as for New.
func Restore(state []byte, lines ...int) (*Emulator, []Event, error) {
	var s Saved
	if err := gob.NewDecoder(flate.NewReader(bytes.NewReader(state))).Decode(&s); err != nil {
		return nil, nil, fmt.Errorf("vt: read a saved state: %w", err)
	}
	e, err := s.emulator(lines)
	if err != nil {
		return nil, nil, err
	}
	var events []Event
	if s.Title != "" {
		events = append(events, Event{Kind: EventTitle, Value: s.Title})
	}
	if s.Dir != "" {
		events = append(events, Event{Kind: EventDir, Value: s.Dir})
	}
	return e, events, nil
}

func (s *Saved) emulator(lines []int) (*Emulator, error) {
	e, err := s.restore(lines)
	if err == nil && s.Earlier != "" {
		_, total := e.gridSize()
		e.markEarlier(total-s.EarlierRow, s.Earlier)
	}
	return e, err
}

func (s *Saved) restore(lines []int) (*Emulator, error) {
	if e := s.fromSnapshot(lines); e != nil {
		return e, nil
	}
	e, err := New(s.Cols, s.Rows, lines...)
	if err != nil {
		return nil, err
	}
	e.Write(s.Screen)
	e.title = s.Title // before it is set, so that it is not reported as new
	return e, e.term.SetTitle(s.Title)
}

// fromSnapshot returns nil if this libghostty cannot use the snapshot.
func (s *Saved) fromSnapshot(lines []int) *Emulator {
	if len(s.Snapshot) == 0 {
		return nil
	}
	term, err := decodeSnapshot(s.Snapshot)
	if err != nil {
		return nil
	}
	e := &Emulator{term: term, title: s.Title, size: libghostty.SizeReportSize{Columns: s.Cols, Rows: s.Rows}}
	if err := e.adopt(lines); err != nil {
		e.Close()
		return nil
	}
	return e
}

func decodeSnapshot(b []byte) (*libghostty.Terminal, error) {
	d, err := libghostty.NewSnapshotDecoderBytes(b)
	if err != nil {
		return nil, err
	}
	defer d.Close()
	return d.Decode()
}

// adopt gives a restored terminal what New sets and a snapshot lacks.
func (e *Emulator) adopt(lines []int) error {
	clusters, err := e.term.Mode(libghostty.ModeGraphemeCluster)
	if err != nil {
		return err
	}
	return errors.Join(
		e.limitScrollback(lines),
		e.term.SetModeDefault(libghostty.ModeGraphemeCluster, true), // also sets the mode
		e.term.SetMode(libghostty.ModeGraphemeCluster, clusters),
		e.init(),
	)
}
