// The keys of a shell and the word boundaries follow herdr
// (src/client/shell/text_editor.rs), Copyright herdr contributors, licensed
// under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

// Package line is the text of a one-line input with the keys of desktop apps
// and some of a shell.
package line

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

// Line is what is typed into one line. The zero value is an empty one.
type Line struct {
	state
	history
	first int // bytes before what shows

	Breaks bool // line breaks and tabs stay as they are
	// Secret is for a password: it shows as dots, and neither the clipboard nor
	// the history ever gets it.
	Secret bool
	Max    int // the most characters it takes, 0 for any number
}

// state is what ctrl+z brings back.
type state struct {
	text string
	// Bytes before the cursor and before the other end of the selection, always
	// between two graphemes. They are the same without a selection.
	cursor, anchor int
}

// New is a line with text and the cursor at its end.
func New(text string) Line {
	var l Line
	l.Insert(text)
	l.history = history{}
	return l
}

// Selected is a line whose whole text what is typed replaces.
func Selected(text string) Line {
	l := New(text)
	l.anchor = 0
	return l
}

func (l *Line) String() string { return l.text }

// Selection is where the selected text starts and ends.
func (l *Line) Selection() (from, to int) {
	return min(l.cursor, l.anchor), max(l.cursor, l.anchor)
}

// Insert puts text in place of the selection or at the cursor. Line breaks and
// tabs inside it become blanks, line breaks at its end, other control
// characters and direction marks are dropped. With Breaks the line breaks
// become plain ones and stay, like tabs.
func (l *Line) Insert(text string) { l.insert(text, otherChange) }

func (l *Line) insert(text string, how change) {
	from, to := l.Selection()
	text = l.cleaned(text)
	if l.Max > 0 {
		room := l.Max - utf8.RuneCountInString(l.text[:from]) - utf8.RuneCountInString(l.text[to:])
		if r := []rune(text); len(r) > room {
			text = string(r[:max(room, 0)])
		}
	}
	if text != "" {
		l.replace(from, to, text, how)
	}
}

func (l *Line) cleaned(text string) string {
	if text = strings.ReplaceAll(text, "\r\n", "\n"); l.Breaks {
		text = strings.ReplaceAll(text, "\r", "\n")
	} else {
		text = strings.TrimRight(text, "\r\n")
	}
	return strings.Map(func(r rune) rune {
		switch {
		case l.Breaks && (r == '\n' || r == '\t'):
			return r
		case r == '\n' || r == '\r' || r == '\t':
			return ' '
		case unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control, unicode.Zl, unicode.Zp):
			return -1
		}
		return r
	}, text)
}

// replace puts text in the place of what is between two positions, with the
// cursor behind it.
func (l *Line) replace(from, to int, text string, how change) {
	if from == to && text == "" {
		return
	}
	l.remember(how)
	l.text = l.text[:from] + text + l.text[to:]
	l.cursor = from + len(text)
	l.snap()
	l.anchor = l.cursor
}

// snap moves the cursor behind the grapheme an edit has put it into.
func (l *Line) snap() {
	at, state := 0, -1
	for rest := l.text; at < l.cursor && rest != ""; {
		var cluster string
		cluster, rest, _, state = uniseg.FirstGraphemeClusterInString(rest, state)
		at += len(cluster)
	}
	l.cursor = at
}

// graphemes splits text into what a reader takes for one character each.
func graphemes(text string) (out []string) {
	for state := -1; text != ""; {
		var cluster string
		cluster, text, _, state = uniseg.FirstGraphemeClusterInString(text, state)
		out = append(out, cluster)
	}
	return out
}

func (l *Line) previous() int {
	before := graphemes(l.text[:l.cursor])
	if len(before) == 0 {
		return 0
	}
	return l.cursor - len(before[len(before)-1])
}

func (l *Line) next() int {
	cluster, _, _, _ := uniseg.FirstGraphemeClusterInString(l.text[l.cursor:], -1)
	return l.cursor + len(cluster)
}

// class tells blanks, words and punctuation apart.
func class(cluster string) int {
	r := []rune(cluster)[0]
	switch {
	case unicode.IsSpace(r):
		return 0
	case unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_':
		return 1
	}
	return 2
}

// word is where the word before the cursor starts, or the one behind it ends:
// blanks and one run of characters of the same class. A secret does not tell
// where its words are.
func (l *Line) word(backward bool) int {
	switch {
	case l.Secret && backward:
		return 0
	case l.Secret:
		return len(l.text)
	}
	text := l.text[l.cursor:]
	if backward {
		text = l.text[:l.cursor]
	}
	clusters := graphemes(text)
	size, run := 0, 0
	for i := range clusters {
		cluster := clusters[i]
		if backward {
			cluster = clusters[len(clusters)-1-i]
		}
		now := class(cluster)
		if run != 0 && now != run {
			break
		}
		run, size = now, size+len(cluster)
	}
	if backward {
		return l.cursor - size
	}
	return l.cursor + size
}
