package ui

import (
	"bytes"
	"io"
	"os"
	"sync"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// cursorOutput is the output of the program. While a program's cursor is
// parked, it goes back to where the renderer has it before anything is written,
// and returns to the program afterwards, within the synchronized update of a
// frame. The embedded file makes it a terminal for Bubble Tea.
type cursorOutput struct {
	*os.File
	w io.Writer
	// repeat places the cursor again after a synchronized update: some input
	// methods do not see moves inside one. Windows Terminal shows it as movement.
	repeat bool
	asked  *queries // told what the terminal is asked, may be nil

	mu     sync.Mutex
	at     *hostPlace // to park at, nil to leave the cursor alone
	parked bool       // the renderer's position is saved
	shape  int        // the DECSCUSR style set last
}

func newCursorOutput(f *os.File, w io.Writer, repeat bool) *cursorOutput {
	return &cursorOutput{File: f, w: w, repeat: repeat}
}

const (
	syncStart = ansi.SetModeSynchronizedOutput
	syncEnd   = ansi.ResetModeSynchronizedOutput
)

// Write writes one update of the renderer.
func (t *cursorOutput) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.asked != nil {
		t.asked.sent(p, time.Now()) // before the answer can come
	}
	if !t.parked && t.at == nil {
		return t.w.Write(p)
	}
	var out bytes.Buffer
	body, synced := p, false
	if rest, ok := bytes.CutPrefix(body, []byte(syncStart)); ok {
		out.WriteString(syncStart)
		body = rest
	}
	body, synced = bytes.CutSuffix(body, []byte(syncEnd))
	t.restore(&out)
	out.Write(body)
	place := t.place(&out)
	if synced {
		out.WriteString(syncEnd)
		if t.repeat {
			out.WriteString(place)
		}
	}
	if _, err := t.w.Write(out.Bytes()); err != nil {
		return 0, err
	}
	return len(p), nil
}

// WriteString keeps that of the file from going around Write.
func (t *cursorOutput) WriteString(s string) (int, error) { return t.Write([]byte(s)) }

// park puts the cursor at at, with the next write if a frame follows.
func (t *cursorOutput) park(at *hostPlace, frameFollows bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	same := at == nil && t.at == nil || at != nil && t.at != nil && *at == *t.at
	t.at = at
	var out bytes.Buffer
	switch {
	case at == nil && t.parked:
		t.restore(&out)
		if t.shape != 0 {
			out.WriteString(ansi.SetCursorStyle(0))
			t.shape = 0
		}
	case at != nil && !frameFollows && !(same && t.parked):
		t.restore(&out)
		t.place(&out)
	default:
		return
	}
	_, _ = t.w.Write(out.Bytes()) // the terminal may be gone
}

// restore hides the cursor and takes it back to where the renderer left it.
func (t *cursorOutput) restore(out *bytes.Buffer) {
	if t.parked {
		out.WriteString(ansi.ResetModeTextCursorEnable + ansi.RestoreCursor)
		t.parked = false
	}
}

// place saves the renderer's position and parks the cursor. It returns how to
// place it again.
func (t *cursorOutput) place(out *bytes.Buffer) string {
	at := t.at
	if at == nil {
		return ""
	}
	move := ansi.CursorPosition(at.x+1, at.y+1)
	visibility := ansi.ResetModeTextCursorEnable
	if at.visible {
		visibility = ansi.SetModeTextCursorEnable
	}
	out.WriteString(ansi.SaveCursor + move)
	// The renderer resets the style when its own cursor goes, so it is set
	// every time unless the program has none.
	if at.style != 0 || t.shape != 0 {
		out.WriteString(ansi.SetCursorStyle(at.style))
		t.shape = at.style
	}
	out.WriteString(visibility)
	t.parked = true
	return move + visibility
}
