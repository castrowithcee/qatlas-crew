package release

import (
	"fmt"
	"strings"
	"unicode"
)

// cleanError drops from the text of an error what could act on a terminal. It can quote a server.
type cleanError struct{ err error }

func clean(doing string, err error) error { return cleanError{fmt.Errorf("%s: %w", doing, err)} }

func (e cleanError) Unwrap() error { return e.err }

func (e cleanError) Error() string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t':
			return ' '
		case unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == '\u2028' || r == '\u2029':
			return -1
		}
		return r
	}, e.err.Error())
}
