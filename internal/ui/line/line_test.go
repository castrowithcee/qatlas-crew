// The cases follow the tests of herdr (src/client/shell/text_editor.rs),
// Copyright herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package line

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func press(code rune, mod tea.KeyMod) tea.Key {
	k := tea.Key{Code: code, Mod: mod}
	if mod == 0 && code < 0x80 && code > ' ' {
		k.Text = string(code)
	}
	return k
}

func TestEveryKeyEditsAtTheCursor(t *testing.T) {
	const ctrl, alt = tea.ModCtrl, tea.ModAlt
	for _, c := range []struct {
		code          rune
		mod           tea.KeyMod
		before, after string
		killed        string
	}{
		{tea.KeyLeft, 0, "one", " two", ""},
		{'b', ctrl, "one", " two", ""},
		{tea.KeyRight, 0, "one t", "wo", ""},
		{'f', ctrl, "one t", "wo", ""},
		{tea.KeyHome, 0, "", "one two", ""},
		{'a', ctrl, "", "one two", ""},
		{tea.KeyEnd, 0, "one two", "", ""},
		{'e', ctrl, "one two", "", ""},
		{tea.KeyBackspace, 0, "one", "two", ""},
		{'h', ctrl, "one", "two", ""},
		{tea.KeyDelete, 0, "one ", "wo", ""},
		{'d', ctrl, "one ", "wo", ""},
		{'b', alt, "", "one two", ""},
		{'f', alt, "one two", "", ""},
		{'u', ctrl, "", "two", "one "},
		{'k', ctrl, "one ", "", "two"},
		{'w', ctrl, "", "two", "one "},
		{tea.KeyBackspace, alt, "", "two", "one "},
		{tea.KeyBackspace, ctrl, "", "two", "one "},
		{'d', alt, "one ", "", "two"},
		{'y', ctrl, "one ", "two", ""},
		{'X', 0, "one X", "two", ""},
	} {
		l := New("one two")
		l.cursor = 4
		if !l.Key(press(c.code, c.mod)) {
			t.Errorf("%c %v: not taken", c.code, c.mod)
		}
		if l.Before() != c.before || l.After() != c.after || l.killed != c.killed {
			t.Errorf("%c %v: %q|%q killed %q", c.code, c.mod, l.Before(), l.After(), l.killed)
		}
		var empty Line
		empty.Key(press(c.code, c.mod))
	}
}

func TestKillAndYank(t *testing.T) {
	l := Selected("one two")
	l.Key(press('w', tea.ModCtrl))
	if l.String() != "one " || l.IsSelected() {
		t.Fatalf("%q", l.String())
	}
	l.Key(press('k', tea.ModCtrl))
	l.Key(press(tea.KeyBackspace, 0))
	l.Key(press('y', tea.ModCtrl))
	l.Key(press('y', tea.ModCtrl))
	if l.String() != "onetwotwo" {
		t.Fatalf("%q", l.String())
	}
	s := Selected("old")
	s.Insert("new")
	if s.String() != "new" {
		t.Fatalf("%q", s.String())
	}
}

func TestWords(t *testing.T) {
	l := New("src/foo_bar.rs  é中 👩‍💻")
	for _, want := range []string{"src/foo_bar.rs  é中 ", "src/foo_bar.rs  ", "src/foo_bar.", "src/foo_bar", "src/", "src", ""} {
		l.Key(press('w', tea.ModCtrl))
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
}
