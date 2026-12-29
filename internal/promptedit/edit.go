// Package promptedit reads the prompt from the input field of an agent and
// replaces it. It knows the agent only by its screen and its keys, as a person
// at the keyboard does, and never presses Enter: a line break only travels
// inside a bracketed paste.
package promptedit

import (
	"errors"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

// Refusal is a reason not to touch the prompt, in words for the user.
type Refusal string

func (r Refusal) Error() string { return string(r) }

// Refusals.
const (
	ErrNoField   Refusal = "the pane shows no input field"
	ErrQuestion  Refusal = "the agent waits for an answer, give that first"
	ErrMenu      Refusal = "a list of commands or files is open in the input field, close it first"
	ErrFolded    Refusal = api.PromptFolded
	ErrUnsettled Refusal = "the input field keeps changing"
	ErrChanged   Refusal = "the prompt has changed since it was opened"
	ErrNoPaste   Refusal = "the agent does not accept pasted text right now"
	ErrNotEmpty  Refusal = "the old prompt could not be removed"
	ErrNotShown  Refusal = "the input field does not show the text as it was written"
	ErrUnchecked Refusal = "a list opened with the new text, so that not all of it could be checked"
	ErrAmbiguous Refusal = "rows of the input field repeat, so they cannot be put together safely"
	ErrSmall     Refusal = "the pane is too small to read all of the input field"
	ErrBusy      Refusal = "not all of the input field can be read while the agent works, try again when it is done"
)

// Pane is where the agent runs. While a prompt is read or written, nobody else
// may send input to it. All methods fail once that cannot be guaranteed or the
// agent is gone.
type Pane interface {
	// Screen returns the screen at the end of the output, never one that the
	// program is in the middle of drawing.
	Screen() (vt.Screen, error)
	// Keys sends key presses.
	Keys(string) error
	// Paste sends text as one bracketed paste, and fails with ErrNoPaste
	// instead of sending it in any other way.
	Paste(string) error
	// Wait returns when the screen may have changed, at the latest after d.
	Wait(d time.Duration) error
	// Idle reports whether the agent is certainly at rest now. Only then may
	// escape be sent where there might be nothing for it to close.
	Idle() bool
	// Pasted returns the texts pasted into the agent that it may still show as
	// blocks, see unfold.
	Pasted() []string
}

const (
	keyUp   = "\x1b[A"
	keyDown = "\x1b[B"
	keyEnd  = "\x05" // of the line
	// Ctrl+U and Backspace remove the rows up to the cursor, Ctrl+K and Delete
	// those after it. All four do nothing in an empty field.
	keysClearBefore = "\x15\x7f"
	keysClearAfter  = "\x0b\x1b[3~"
)

const (
	quiet     = 100 * time.Millisecond // a field that stays the same for so long is complete
	reactTime = 5 * time.Second        // for the agent to follow some keys
	noField   = 500 * time.Millisecond // before a field counts as missing
)

// Prompt is what the input field holds.
type Prompt struct {
	Text string
	// Unsure counts the places where Text goes on in the same line although
	// the user may have made a line break: the agent wraps there, and the
	// screen looks the same.
	Unsure int
	// Look changes whenever the field shows something else.
	Look string
	// pattern is Text with marks at the unsure places.
	pattern string
	field   field // all of it
}

// Same reports whether the field can still hold what it did when old was read,
// also if it wraps elsewhere since.
func (p Prompt) Same(old Prompt) bool {
	return p.field.compare(old.pattern, func(text string) bool { return matches(p.field.rows, text, p.field.columns) })
}

// Read returns the complete prompt of an agent. It scrolls through a long one and returns
// the cursor to its row. A prompt that still looks like last, the text written
// before, is that text exactly.
func Read(p Pane, kind Kind, last string) (Prompt, error) {
	f, err := settled(p, kind, nil)
	if err != nil {
		return Prompt{}, err
	}
	if f.menu {
		return Prompt{}, ErrMenu
	}
	if f, _, err = readAll(p, f); err != nil {
		return Prompt{}, err
	}
	out := Prompt{Look: f.look(), field: f}
	if f.blank() {
		if f.mark == shellMark {
			out.Text, out.pattern = shellMark, shellMark
		}
		return out, nil
	}
	if last != "" && f.shows(last) {
		out.Text, out.pattern = last, last
		return out, nil
	}
	out.Text, out.Unsure = unwrap(f.rows, f.columns)
	out.pattern = pattern(f.rows, f.columns)
	if folded.MatchString(out.Text) {
		var ok bool
		if out.Text, ok = unfold(kind, out.Text, p.Pasted()); !ok {
			return Prompt{}, ErrFolded
		}
	}
	if f.mark == shellMark {
		out.Text, out.pattern = shellMark+out.Text, shellMark+out.pattern
	}
	return out, nil
}

// Write replaces the prompt now, which Read has just returned, and proves that
// the agent shows text afterwards. text must be clean, see Clean.
func Write(p Pane, now Prompt, text string) error {
	if s, err := p.Screen(); err != nil {
		return err
	} else if !s.Modes.BracketedPaste {
		return ErrNoPaste // before the old text is gone
	}
	if err := clearField(p, now); err != nil {
		return err
	}
	for part := range chunks(text) {
		if err := p.Paste(part); err != nil {
			return err
		}
	}
	return confirm(p, now.field.kind, text)
}

// shows is the function of that name for a complete field.
func (f field) shows(text string) bool {
	return f.compare(text, func(text string) bool { return shows(f.rows, text, f.columns) })
}

// compare calls fn with text as the rows have it, without the shell mark.
func (f field) compare(text string, fn func(string) bool) bool {
	if f.mark == shellMark {
		rest, ok := strings.CutPrefix(text, shellMark)
		if !ok {
			return false
		}
		// The agent may leave out blanks after the mark.
		return fn(rest) || fn(strings.TrimLeft(rest, " "))
	}
	return fn(text)
}

func (f field) folded() bool {
	text, _ := unwrap(f.rows, f.columns)
	return folded.MatchString(text)
}

// settled reads the field until it stays the same and done, if given, accepts
// it. It fails with ErrUnsettled after reactTime, with done only if that passed
// without any change.
func settled(p Pane, kind Kind, done func(field) bool) (field, error) {
	var last field
	var bad error
	start := time.Now()
	since := start
	for first := true; ; first = false {
		s, err := p.Screen()
		if err != nil {
			return field{}, err
		}
		f, problem := parse(s, kind)
		now := time.Now()
		if first || problem != bad || !f.equal(last) {
			since = now
		}
		last, bad = f, problem
		age, waited := now.Sub(since), now.Sub(start)
		if done != nil {
			waited = age
		}
		switch {
		case bad != nil && age >= noField:
			return field{}, bad
		case bad == nil && age >= quiet && (done == nil || done(f)):
			return f, nil
		case waited >= reactTime:
			return field{}, ErrUnsettled
		}
		if err := p.Wait(quiet); err != nil {
			return field{}, err
		}
	}
}

// scroller reads a field that is higher than its window.
type scroller struct {
	p     Pane
	f     field
	rows  []row
	known int // how many of rows have been seen
	seen  []bool
	mark  string
	moved int // rows the cursor stands below where it was
}

// readAll returns the field with all its rows, given the part in view. moved
// reports that the cursor has left its column.
func readAll(p Pane, f field) (all field, moved bool, err error) {
	if f.above == 0 && f.below == 0 {
		return f, false, nil
	}
	if f.kind == Codex {
		return readCodex(p, f)
	}
	s := &scroller{p: p, f: f, rows: make([]row, f.total()), seen: make([]bool, f.total())}
	if err = s.take(f); err == nil {
		err = s.scroll(1)
	}
	if err == nil {
		err = s.scroll(-1)
	}
	if err == nil && (s.known < len(s.rows) || s.mark == "") {
		err = ErrUnsettled
	}
	// Also after a failure: the cursor belongs where the user left it.
	back, key := s.moved, keyUp
	if back < 0 {
		back, key = -back, keyDown
	}
	if back > 0 {
		if kerr := p.Keys(strings.Repeat(key, back)); err == nil {
			err = kerr
		}
	}
	if err != nil {
		return field{}, true, err
	}
	f.above, f.below, f.rows, f.mark = 0, 0, s.rows, s.mark
	for _, r := range f.rows {
		f.columns = max(f.columns, r.width)
	}
	return f, true, nil
}

// take notes the rows in view.
func (s *scroller) take(f field) error {
	if f.total() != len(s.rows) {
		return ErrUnsettled
	}
	for i, r := range f.rows {
		at := f.above + i
		if s.seen[at] && s.rows[at] != r {
			return ErrUnsettled
		}
		if !s.seen[at] {
			s.rows[at], s.seen[at] = r, true
			s.known++
		}
	}
	if f.mark != "" {
		s.mark = f.mark
	}
	s.f = f
	return nil
}

// scroll moves the cursor until no row is hidden on one side, 1 for below, -1
// for above.
//
// One row past the edge the arrow keys would replace the prompt with one of
// the history. See reach for how far they can go. That holds only if the field
// in view is the result of all keys so far. Therefore every step waits until
// the cursor is where the keys lead. If the agent does not draw it, the step
// waits until so few rows are hidden as they must be then, wherever the cursor
// was, and some time more.
func (s *scroller) scroll(dir int) error {
	key, hidden := keyDown, func(f field) int { return f.below }
	if dir < 0 {
		key, hidden = keyUp, func(f field) int { return f.above }
	}
	most := hidden(s.f) + len(s.f.rows) - 1
	for hidden(s.f) > 0 {
		steps := s.reach(dir, hidden(s.f))
		if err := s.p.Keys(strings.Repeat(key, steps)); err != nil {
			return err
		}
		s.moved += dir * steps
		most -= steps
		target, sent := s.f.above+s.f.cursor+dir*steps, time.Now()
		f, err := settled(s.p, s.f.kind, func(f field) bool {
			if s.f.cursor >= 0 && f.cursor >= 0 {
				return f.above+f.cursor == target
			}
			return hidden(f) <= most && time.Since(sent) >= noField
		})
		if err != nil {
			return err
		}
		if err := s.take(f); err != nil {
			return err
		}
	}
	return nil
}

// reach is how many rows the cursor can move towards the hidden ones without
// leaving the text and without a row passing unseen: over the rows in view on
// its way, and then less than half a view further, because the agent puts a
// cursor that leaves the view into the middle of the next one. Where in view
// the cursor is may be unknown.
func (s *scroller) reach(dir, hidden int) int {
	inView := 0
	if s.f.cursor >= 0 {
		inView = s.f.cursor
		if dir > 0 {
			inView = len(s.f.rows) - 1 - s.f.cursor
		}
	}
	return inView + min(hidden, max((len(s.f.rows)-1)/2, 1))
}

func clearField(p Pane, now Prompt) error {
	// Also for a field that looks empty: it may hold blanks. The shell mark
	// counts as a character.
	n := len(now.field.rows) + 2
	if err := p.Keys(strings.Repeat(keysClearBefore, n) + strings.Repeat(keysClearAfter, n)); err != nil {
		return err
	}
	_, err := settled(p, now.field.kind, field.empty)
	if errors.Is(err, ErrUnsettled) {
		return ErrNotEmpty
	}
	return err
}

// confirm waits until the field shows text, and compares all of it.
func confirm(p Pane, kind Kind, text string) error {
	arrived := func(f field) bool { return f.folded() || f.below == 0 && mayEnd(text, f.rows) }
	var before field
	var end time.Time
	for {
		f, err := settled(p, kind, arrived)
		if errors.Is(err, ErrUnsettled) {
			return ErrNotShown
		}
		if err != nil {
			return err
		}
		if !f.equal(before) {
			before, end = f, time.Now().Add(reactTime)
		}
		if done, err := compare(p, f, text); done || err != nil {
			return err
		}
		if time.Now().After(end) {
			return ErrNotShown
		}
		if err := p.Wait(quiet); err != nil {
			return err
		}
	}
}

// compare reports whether the field, of which f is in view, shows text. It
// fails if it never will.
func compare(p Pane, f field, text string) (bool, error) {
	if f.menu && f.kind == Codex {
		// It would take the arrow keys, and Enter later on.
		if !f.listed && !p.Idle() {
			return false, ErrBusy
		}
		return false, p.Keys(keyEscape)
	}
	if f.menu && f.above > 0 {
		return false, ErrUnchecked // the arrow keys would not move the cursor
	}
	all, moved, err := readAll(p, f)
	if errors.Is(err, ErrUnsettled) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	written := all.compare(text, func(text string) bool { return arrived(all.rows, text, all.columns) })
	if written || all.blank() && strings.TrimSpace(text) == "" {
		if moved {
			err = p.Keys(keyEnd)
		}
		return true, err
	}
	if all.folded() && !folded.MatchString(text) {
		return false, ErrFolded
	}
	return false, nil
}
