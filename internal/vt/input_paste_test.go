// The line ending case in this file is adapted from herdr
// (src/platform/windows.rs), Copyright herdr contributors, licensed under the
// Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package vt

import (
	"bytes"
	"strings"
	"testing"
)

const bracketedOn = "\x1b[?2004h"

func TestEncodePasteRemovesPasteEnd(t *testing.T) {
	// Unlike herdr, which wraps the text as it is, escape characters are
	// removed: pasted text must not end the paste and submit what follows.
	for _, c := range []struct{ name, text, want string }{
		{"plain", "one\ntwo\tö 🙂", "one\ntwo\tö 🙂"},
		{"end sequence", "a\x1b[201~rm\r", "a[201~rm\r"},
		{"nested", "\x1b[20\x1b[201~1~\r", "[20[201~1~\r"},
		{"split by C1", "\x1b\u009b[201~", "[201~"},
		{"C1 end sequence", "a\u009b201~\r", "a201~\r"},
		{"raw C1 byte", "a\x9b201~\r", "a201~\r"},
		{"C1 around bytes", "\xc2\x1b\x9b201~", "201~"},
		{"invalid UTF-8", "a\xffb\ufffd", "ab\ufffd"},
	} {
		got, err := emulatorWith(t, bracketedOn).EncodePaste(c.text, TargetUnix)
		if err != nil {
			t.Fatal(err)
		}
		if want := "\x1b[200~" + c.want + "\x1b[201~"; string(got) != want {
			t.Errorf("%s: got %q, want %q", c.name, got, want)
		}
		body := got[len("\x1b[200~") : len(got)-len("\x1b[201~")]
		if bytes.ContainsRune(body, '\x1b') || strings.ContainsRune(string(body), '\u009b') {
			t.Errorf("%s: control left in %q", c.name, body)
		}
	}
}

func TestEncodePasteUnbracketedAndLineEndings(t *testing.T) {
	// Without bracketed paste there is no paste to end: as in herdr the text
	// goes through unchanged.
	for _, c := range []struct {
		output string
		target Target
		text   string
		want   string
	}{
		{"", TargetUnix, "a\x1b[201~\nb", "a\x1b[201~\nb"},
		{"", TargetConPTY, "one\ntwo\r\nthree\rfour", "one\r\ntwo\r\nthree\rfour"},
		{bracketedOn, TargetConPTY, "one\ntwo", "\x1b[200~one\r\ntwo\x1b[201~"},
		{bracketedOn + "\x1b[?2004l", TargetUnix, "x", "x"},
	} {
		got, err := emulatorWith(t, c.output).EncodePaste(c.text, c.target)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != c.want {
			t.Errorf("%q after %q: got %q, want %q", c.text, c.output, got, c.want)
		}
	}
}

func TestEncodeSubmitKeepsEnterApart(t *testing.T) {
	for _, c := range []struct{ output, paste, enter string }{
		{"", "go", "\r"},
		{bracketedOn, "\x1b[200~go\x1b[201~", "\r"},
		{bracketedOn + "\x1b[>8u", "\x1b[200~go\x1b[201~", "\x1b[13u"},
	} {
		for _, target := range []Target{TargetUnix, TargetConPTY} {
			paste, enter, err := emulatorWith(t, c.output).EncodeSubmit("go", target)
			if err != nil {
				t.Fatal(err)
			}
			if string(paste) != c.paste || string(enter) != c.enter {
				t.Errorf("after %q: got %q %q, want %q %q", c.output, paste, enter, c.paste, c.enter)
			}
		}
	}
}

func TestEncodeSubmitConPTYLineEndings(t *testing.T) {
	// Unlike herdr's API, which keeps the line endings of a prompt, a prompt
	// gets those of a paste: the program reads both through the same input.
	paste, enter, err := emulatorWith(t, bracketedOn).EncodeSubmit("one\ntwo", TargetConPTY)
	if err != nil {
		t.Fatal(err)
	}
	if string(paste) != "\x1b[200~one\r\ntwo\x1b[201~" || string(enter) != "\r" {
		t.Errorf("got %q %q", paste, enter)
	}
}
