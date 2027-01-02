package promptedit

import "github.com/castrowithcee/qatlas-crew/internal/vt"

// ErrHolds means that something is in the field that must stay as it is.
const ErrHolds Refusal = "the input field is not empty"

// Empty reports whether the screen shows a field that certainly holds nothing. It judges by the screen alone: the cursor
// gives away blanks, which look like nothing.
func Empty(s vt.Screen, kind Kind) bool {
	f, err := parse(s, kind)
	return err == nil && f.empty() && !f.menu && (f.cursor < 0 || f.cursor == 0 && f.column == 0)
}

// Ends reports whether the end of text is at the end of the field, and where all of the field is in view that it holds
// nothing else. It tells soon after Fill that nothing was added, and needs no key for that.
func Ends(s vt.Screen, kind Kind, text string) bool {
	f, err := parse(s, kind)
	if err != nil || f.menu || f.below > 0 {
		return false
	}
	if f.above == 0 {
		return f.holds(text)
	}
	return mayEnd(text, f.rows)
}

// holds reports whether a complete field shows text that was just written, and nothing else.
func (f field) holds(text string) bool {
	return f.compare(text, func(text string) bool { return arrived(f.rows, text, f.columns) })
}

// Fill puts text into a field that is empty and proves that the agent shows it and nothing else. Unlike Write it sends
// nothing before the text. text must be clean, see Clean.
func Fill(p Pane, kind Kind, text string) error {
	if _, err := settled(p, kind, nil); err != nil {
		return err
	}
	s, err := p.Screen()
	switch {
	case err != nil:
		return err
	case !Empty(s, kind):
		return ErrHolds
	case !s.Modes.BracketedPaste:
		return ErrNoPaste
	}
	for part := range chunks(text) {
		if err := p.Paste(part); err != nil {
			return err
		}
	}
	return confirm(p, kind, text)
}

// Remove empties a field that shows text and nothing else, and touches no other.
func Remove(p Pane, kind Kind, text string) error {
	f, err := settled(p, kind, nil)
	if err == nil && f.menu {
		err = ErrMenu
	}
	if err == nil {
		f, _, err = readAll(p, f)
	}
	if err != nil {
		return err
	}
	if !f.holds(text) {
		return ErrChanged
	}
	return clearField(p, Prompt{field: f})
}
