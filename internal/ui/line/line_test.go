// The cases of the keys of a shell follow the tests of herdr
// (src/client/shell/text_editor.rs), Copyright herdr contributors, licensed
// under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package line

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rivo/uniseg"
)

const ctrl, alt, shift = tea.ModCtrl, tea.ModAlt, tea.ModShift

// board is a clipboard of a test.
type board struct {
	to     *Line
	copied string
	copies int
}

func (b *board) Copy(text string) { b.copied, b.copies = text, b.copies+1 }
func (b *board) Paste()           { b.to.Insert(b.copied) }

func press(code rune, mod tea.KeyMod) tea.Key {
	k := tea.Key{Code: code, Mod: mod}
	if mod == 0 && code < 0x80 && code >= ' ' {
		k.Text = string(code)
	}
	return k
}

// marked is the text with | at the cursor and the selection in brackets.
func (l *Line) marked() string {
	from, to := l.selection()
	switch {
	case from == to:
		return l.text[:from] + "|" + l.text[from:]
	case l.cursor == from:
		return l.text[:from] + "|[" + l.text[from:to] + "]" + l.text[to:]
	}
	return l.text[:from] + "[" + l.text[from:to] + "]|" + l.text[to:]
}

var everyKey = []struct {
	code rune
	mod  tea.KeyMod
	// Without a selection at "one |two", and with "e t" selected.
	plain, selected string
	copied          string // with the selection
}{
	{tea.KeyLeft, 0, "one| two", "on|e two", ""},
	{'b', ctrl, "one| two", "one |two", ""},
	{tea.KeyRight, 0, "one t|wo", "one t|wo", ""},
	{'f', ctrl, "one t|wo", "one tw|o", ""},
	{tea.KeyHome, 0, "|one two", "|one two", ""},
	{tea.KeyEnd, 0, "one two|", "one two|", ""},
	{'e', ctrl, "one two|", "one two|", ""},
	{'b', alt, "|one two", "one |two", ""},
	{'f', alt, "one two|", "one two|", ""},
	{tea.KeyLeft, shift, "one|[ ]two", "on[e ]|two", ""},
	{tea.KeyRight, shift, "one [t]|wo", "on[e tw]|o", ""},
	{tea.KeyHome, shift, "|[one ]two", "|[on]e two", ""},
	{tea.KeyEnd, shift, "one [two]|", "on[e two]|", ""},
	{tea.KeyBackspace, 0, "one|two", "on|wo", ""},
	{'h', ctrl, "one|two", "on|wo", ""},
	{tea.KeyDelete, 0, "one |wo", "on|wo", ""},
	{'d', ctrl, "one |wo", "on|wo", ""},
	{'u', ctrl, "|two", "on|wo", ""},
	{'k', ctrl, "one |", "on|wo", ""},
	{'w', ctrl, "|two", "on|wo", ""},
	{tea.KeyBackspace, alt, "|two", "on|wo", ""},
	{tea.KeyBackspace, ctrl, "|two", "on|wo", ""},
	{'d', alt, "one |", "on|wo", ""},
	{'X', 0, "one X|two", "onX|wo", ""},
	{' ', 0, "one  |two", "on |wo", ""},
	{'a', ctrl, "[one two]|", "[one two]|", ""},
	{'c', ctrl, "one |two", "on[e t]|wo", "e t"},
	{'x', ctrl, "one |two", "on|wo", "e t"},
	{'v', ctrl, "one new|two", "onnew|wo", ""},
	{'z', ctrl, "one |two", "on[e t]|wo", ""},
	{'y', ctrl, "one |two", "on[e t]|wo", ""},
	{tea.KeyUp, 0, "one |two", "on[e t]|wo", ""},
	{'q', ctrl, "one |two", "on[e t]|wo", ""},
	{'a', ctrl | shift, "one |two", "on[e t]|wo", ""},
}

func TestEveryKey(t *testing.T) {
	for _, c := range everyKey {
		plain, selected := New("one two"), New("one two")
		plain.goTo(4, false)
		selected.goTo(2, false)
		selected.goTo(5, true)
		for l, want := range map[*Line]string{&plain: c.plain, &selected: c.selected} {
			clip := &board{to: l, copied: "new"}
			l.Key(press(c.code, c.mod), clip)
			if l.marked() != want {
				t.Errorf("%c %v: %q, want %q", c.code, c.mod, l.marked(), want)
			}
			copied := "new"
			if l == &selected && c.copied != "" {
				copied = c.copied
			}
			if clip.copied != copied {
				t.Errorf("%c %v: copied %q, want %q", c.code, c.mod, clip.copied, copied)
			}
		}
		var empty Line
		empty.Key(press(c.code, c.mod), &board{to: &empty})
	}
}

func TestKeysOfAnotherLayout(t *testing.T) {
	l := New("one")
	l.Key(tea.Key{Code: 'ф', BaseCode: 'a', Mod: ctrl}, &board{})
	if l.marked() != "[one]|" {
		t.Errorf("%q", l.marked())
	}
}

func (l *Line) keys(clip Clipboard, keys ...tea.Key) {
	for _, k := range keys {
		l.Key(k, clip)
	}
}

func TestUndoGoesStepByStep(t *testing.T) {
	var l Line
	clip := &board{to: &l, copied: "in"}
	for _, r := range "one two" {
		l.Key(press(r, 0), clip)
	}
	undo, redo := press('z', ctrl), press('y', ctrl)
	l.keys(clip, press(tea.KeyBackspace, 0), press(tea.KeyBackspace, 0), press('v', ctrl), press('v', ctrl))
	steps := []string{"one tinin|", "one tin|", "one t|", "one two|", "one |", "|", "|"}
	for i, want := range steps {
		if l.marked() != want {
			t.Errorf("undone %d times: %q, want %q", i, l.marked(), want)
		}
		l.Key(undo, clip)
	}
	for _, want := range []string{"one |", "one two|", "one t|", "one tin|", "one tinin|", "one tinin|"} {
		if l.Key(redo, clip); l.marked() != want {
			t.Errorf("redone: %q, want %q", l.marked(), want)
		}
	}
	l.keys(clip, undo, press('!', 0), redo)
	if l.marked() != "one tin!|" {
		t.Errorf("a change ends what can be redone: %q", l.marked())
	}
	filled := New("name")
	if filled.Key(undo, clip); filled.String() != "name" {
		t.Errorf("undoing the text it started with: %q", filled.String())
	}
	for range 3 * maxSteps {
		filled.keys(&board{to: &filled, copied: "in"}, press('v', ctrl))
	}
	if len(filled.past) != maxSteps {
		t.Errorf("%d steps kept", len(filled.past))
	}
}

func TestTypingReplacesTheSelection(t *testing.T) {
	l := Selected("old")
	l.Insert("\x1b")
	if l.marked() != "[old]|" {
		t.Errorf("nothing to insert: %q", l.marked())
	}
	l.Insert("new")
	if l.marked() != "new|" {
		t.Errorf("%q", l.marked())
	}
	if l.Key(press('z', ctrl), &board{}); l.marked() != "[old]|" {
		t.Errorf("undone: %q", l.marked())
	}
}

func TestWords(t *testing.T) {
	l := New("src/foo_bar.rs  é中 👩‍💻")
	for _, want := range []string{"src/foo_bar.rs  é中 ", "src/foo_bar.rs  ", "src/foo_bar.", "src/foo_bar", "src/", "src", ""} {
		l.Key(press('w', ctrl), &board{})
		if l.String() != want {
			t.Fatalf("%q, want %q", l.String(), want)
		}
	}
}

func TestBreaksStayIfAsked(t *testing.T) {
	const text = "one\r\ntwo\rthree\tfour\x1b\n"
	if l := New(text); l.String() != "one two three four" {
		t.Errorf("%q", l.String())
	}
	l := Line{Breaks: true}
	if l.Insert(text); l.String() != "one\ntwo\nthree\tfour\n" {
		t.Errorf("%q", l.String())
	}
	if v := l.Show(40, uniseg.StringWidth); v.Before != "one⏎two⏎three four⏎" || v.Cursor != 19 {
		t.Errorf("%+v", v)
	}
}

func TestNoMoreThanItTakes(t *testing.T) {
	l := Line{Max: 5}
	l.Insert("one two")
	l.Key(press('!', 0), &board{})
	if l.marked() != "one t|" {
		t.Errorf("%q", l.marked())
	}
	l.keys(&board{}, press(tea.KeyLeft, shift), press(tea.KeyLeft, shift))
	if l.Insert("中文字"); l.marked() != "one中文|" {
		t.Errorf("%q", l.marked())
	}
}

// drawn is what shows, with | at the cursor and the selection in brackets.
func drawn(l *Line, w int) string {
	v := l.Show(w, uniseg.StringWidth)
	text := v.Before
	if v.Selected != "" {
		text += "[" + v.Selected + "]"
	}
	return text + v.After
}

func TestLongTextStaysWhereItIsWhileTheCursorIsInSight(t *testing.T) {
	l := New("abcdefghij")
	show := func(want string, column int) {
		t.Helper()
		if v := l.Show(5, uniseg.StringWidth); v.String() != want || v.Cursor != column {
			t.Errorf("shows %q with the cursor at %d, want %q at %d", v, v.Cursor, want, column)
		}
	}
	show("ghij", 4)
	l.Point(1, false, uniseg.StringWidth)
	show("ghij", 1)
	l.Point(-2, true, uniseg.StringWidth) // left of the field
	show("efghi", 0)
	if from, to := l.selection(); l.text[from:to] != "efg" {
		t.Errorf("selected %q", l.text[from:to])
	}
	l.Point(7, true, uniseg.StringWidth) // right of it
	show("ghij", 4)
	l.Key(press(tea.KeyHome, 0), &board{})
	show("abcde", 0)
	l.Key(press('k', ctrl), &board{})
	show("", 0)
	if v := l.Show(0, uniseg.StringWidth); v != (View{}) {
		t.Errorf("without room %+v", v)
	}
}

func TestWideCharacters(t *testing.T) {
	l := New("a中文👩‍💻b")
	for x, want := range []string{"|a中文👩‍💻b", "a|中文👩‍💻b", "a中|文👩‍💻b", "a中|文👩‍💻b", "a中文|👩‍💻b", "a中文|👩‍💻b", "a中文👩‍💻|b", "a中文👩‍💻|b", "a中文👩‍💻b|", "a中文👩‍💻b|"} {
		l.Show(20, uniseg.StringWidth)
		if l.Point(x, false, uniseg.StringWidth); l.marked() != want {
			t.Errorf("column %d: %q, want %q", x, l.marked(), want)
		}
	}
	l.keys(&board{}, press(tea.KeyLeft, shift), press(tea.KeyLeft, shift))
	if got := drawn(&l, 20); got != "a中文[👩‍💻b]" {
		t.Errorf("selected %q", got)
	}
	l.Key(press(tea.KeyRight, 0), &board{})
	if got := drawn(&l, 5); got != "👩‍💻b" { // half of a character shows nothing
		t.Errorf("shows %q", got)
	}
	l.Point(-1, true, uniseg.StringWidth)
	if got := drawn(&l, 6); got != "[文👩‍💻b]" {
		t.Errorf("dragged to the left: %q", got)
	}
}

func TestDoubleClickSelectsAWord(t *testing.T) {
	for x, want := range map[int]string{0: "[one]|  two.rs", 2: "[one]|  two.rs", 3: "one[  ]|two.rs", 4: "one[  ]|two.rs",
		5: "one  [two]|.rs", 8: "one  two[.]|rs", 9: "one  two.[rs]|", 40: "one  two.[rs]|"} {
		l := New("one  two.rs")
		l.Show(20, uniseg.StringWidth)
		if l.PointWord(x, uniseg.StringWidth); l.marked() != want {
			t.Errorf("column %d: %q, want %q", x, l.marked(), want)
		}
	}
	var empty Line
	empty.PointWord(0, uniseg.StringWidth)
}

// Nothing hands out a password, and nothing keeps what was one.
func TestSecret(t *testing.T) {
	const secret = "my pass word"
	l := Line{Secret: true}
	clip := &board{to: &l, copied: secret}
	l.Key(press('v', ctrl), clip)
	if l.String() != secret {
		t.Fatalf("pasting gave %q", l.String())
	}
	if v := l.Show(40, uniseg.StringWidth); v.String() != strings.Repeat("•", len(secret)) || v.Cursor != len(secret) {
		t.Errorf("shows %+v", v)
	}
	l.Point(4, false, uniseg.StringWidth)
	l.PointWord(4, uniseg.StringWidth)
	if from, to := l.selection(); from != 0 || to != len(secret) {
		t.Errorf("a double click shows a word: %d to %d", from, to)
	}
	for _, all := range [][]tea.Key{
		{press('a', ctrl)}, {press(tea.KeyHome, 0), press(tea.KeyEnd, shift)}, {press(tea.KeyLeft, 0), press(tea.KeyRight, shift)},
	} {
		l.keys(clip, append(all, press('c', ctrl), press('x', ctrl))...)
		if l.String() != secret || clip.copies != 0 {
			t.Errorf("text %q, copied %q", l.String(), clip.copied)
		}
	}
	l.Key(press('e', ctrl), clip)
	if l.Key(press('b', alt), clip); l.cursor != 0 {
		t.Errorf("a key shows a word: the cursor is at %d", l.cursor)
	}
	if l.Key(press('f', alt), clip); l.cursor != len(secret) {
		t.Errorf("a key shows a word: the cursor is at %d", l.cursor)
	}
}

func TestASecretCannotBeUndone(t *testing.T) {
	l := Line{Secret: true}
	clip := &board{to: &l, copied: "my pass word"}
	l.keys(clip, press('v', ctrl), press('!', 0), press(tea.KeyBackspace, 0), press('w', ctrl))
	if l.String() != "" {
		t.Errorf("deleting a word left %q", l.String())
	}
	l.keys(clip, press('z', ctrl), press('y', ctrl))
	if l.String() != "" || l.past != nil || l.future != nil {
		t.Errorf("text %q, kept %v and %v", l.String(), l.past, l.future)
	}
	l.keys(clip, press('s', 0), press('a', ctrl), press('t', 0))
	if l.String() != "t" {
		t.Errorf("typing over it: %q", l.String())
	}
}
