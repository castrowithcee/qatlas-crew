// The keys, the kill buffer and the word boundaries follow herdr
// (src/client/shell/text_editor.rs), Copyright herdr contributors, licensed
// under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

// Package line is the text of a one-line input with the keys of a shell.
package line

import (
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/rivo/uniseg"
)

// Line is what is typed into one line. The zero value is an empty one.
type Line struct {
	text     string
	cursor   int // bytes before it, always between two graphemes
	selected bool
	killed   string // what ctrl+y puts back

	Breaks bool // line breaks and tabs stay as they are
}

// New is a line with text and the cursor at its end.
func New(text string) Line {
	var l Line
	l.Insert(text)
	return l
}

// Selected is a line whose whole text what is typed replaces.
func Selected(text string) Line {
	l := New(text)
	l.selected = true
	return l
}

func (l *Line) String() string   { return l.text }
func (l *Line) IsSelected() bool { return l.selected }

// Before and After are the text on both sides of the cursor.
func (l *Line) Before() string { return l.text[:l.cursor] }
func (l *Line) After() string  { return l.text[l.cursor:] }

// Insert puts text at the cursor. Line breaks and tabs inside it become blanks,
// line breaks at its end, other control characters and direction marks are
// dropped. With Breaks the line breaks become plain ones and stay, like tabs.
func (l *Line) Insert(text string) {
	if text = strings.ReplaceAll(text, "\r\n", "\n"); l.Breaks {
		text = strings.ReplaceAll(text, "\r", "\n")
	} else {
		text = strings.TrimRight(text, "\r\n")
	}
	text = strings.Map(func(r rune) rune {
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
	if text == "" {
		return
	}
	if l.selected {
		l.clear()
	}
	l.text = l.text[:l.cursor] + text + l.text[l.cursor:]
	l.cursor += len(text)
	l.snap()
}

func (l *Line) clear() { l.text, l.cursor, l.selected = "", 0, false }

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
	before := graphemes(l.Before())
	if len(before) == 0 {
		return 0
	}
	return l.cursor - len(before[len(before)-1])
}

func (l *Line) next() int {
	cluster, _, _, _ := uniseg.FirstGraphemeClusterInString(l.After(), -1)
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
// blanks and one run of characters of the same class.
func (l *Line) word(backward bool) int {
	text := l.After()
	if backward {
		text = l.Before()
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

// remove deletes from start to end and keeps it for ctrl+y if asked.
func (l *Line) remove(start, end int, kill bool) {
	l.selected = false
	if start == end {
		return
	}
	if kill {
		l.killed = l.text[start:end]
	}
	l.text, l.cursor = l.text[:start]+l.text[end:], start
	l.snap()
}

type stroke struct {
	code rune
	mod  tea.KeyMod
}

var movements = map[stroke]func(*Line) int{
	{tea.KeyLeft, 0}: (*Line).previous, {'b', tea.ModCtrl}: (*Line).previous,
	{tea.KeyRight, 0}: (*Line).next, {'f', tea.ModCtrl}: (*Line).next,
	{tea.KeyHome, 0}: start, {'a', tea.ModCtrl}: start,
	{tea.KeyEnd, 0}: end, {'e', tea.ModCtrl}: end,
	{'b', tea.ModAlt}: func(l *Line) int { return l.word(true) },
	{'f', tea.ModAlt}: func(l *Line) int { return l.word(false) },
}

func start(*Line) int { return 0 }
func end(l *Line) int { return len(l.text) }

var edits = map[stroke]func(*Line){
	{tea.KeyBackspace, 0}: (*Line).backspace, {'h', tea.ModCtrl}: (*Line).backspace,
	{tea.KeyDelete, 0}: (*Line).delete,
	{'d', tea.ModCtrl}: func(l *Line) { l.remove(l.cursor, l.next(), false) },
	{'u', tea.ModCtrl}: func(l *Line) { l.remove(0, l.cursor, true) },
	{'k', tea.ModCtrl}: func(l *Line) { l.remove(l.cursor, len(l.text), true) },
	{'w', tea.ModCtrl}: killWordBack, {tea.KeyBackspace, tea.ModCtrl}: killWordBack,
	{tea.KeyBackspace, tea.ModAlt}: killWordBack,
	{'d', tea.ModAlt}:              func(l *Line) { l.remove(l.cursor, l.word(false), true) },
	{'y', tea.ModCtrl}:             func(l *Line) { l.Insert(l.killed) },
}

func killWordBack(l *Line) { l.remove(l.word(true), l.cursor, true) }

func (l *Line) backspace() {
	if l.selected {
		l.clear()
		return
	}
	l.remove(l.previous(), l.cursor, false)
}

func (l *Line) delete() {
	if l.selected {
		l.clear()
		return
	}
	l.remove(l.cursor, l.next(), false)
}

// Key takes a key that moves, deletes or types, and reports whether it was one.
// Enter and esc are for whoever owns the line.
func (l *Line) Key(k tea.Key) bool {
	s := stroke{k.Code, k.Mod & (tea.ModShift | tea.ModCtrl | tea.ModAlt | tea.ModMeta | tea.ModSuper | tea.ModHyper)}
	if k.BaseCode != 0 && s.code > unicode.MaxASCII {
		s.code = k.BaseCode // another layout than the Latin one
	}
	if move, ok := movements[s]; ok {
		l.cursor, l.selected = move(l), false
		return true
	}
	if edit, ok := edits[s]; ok {
		edit(l)
		return true
	}
	if k.Text == "" || k.Mod&(tea.ModCtrl|tea.ModAlt) != 0 {
		return false
	}
	l.Insert(k.Text)
	return true
}
