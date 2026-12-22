// Wrapping pasted text and the line endings for ConPTY follow herdr
// (src/pane.rs, src/app/api_helpers.rs and src/platform/windows.rs),
// Copyright herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package vt

import (
	"strings"
	"unicode/utf8"

	"go.mitchellh.com/libghostty"
)

const (
	pasteStart = "\x1b[200~"
	pasteEnd   = "\x1b[201~"
)

// EncodePaste returns the bytes that paste text into the program. The text is
// untrusted. With bracketed paste it loses every character that could start
// the sequence ending the paste, without it the text is passed on unchanged.
func (e *Emulator) EncodePaste(text string, t Target) ([]byte, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.encodePaste(text, t)
}

// EncodeSubmit returns a pasted prompt and the Enter that submits it. The
// caller writes them separately, so the program does not take the Enter for
// part of the paste.
func (e *Emulator) EncodeSubmit(text string, t Target) (paste, enter []byte, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if paste, err = e.encodePaste(text, t); err != nil {
		return nil, nil, err
	}
	if enter, err = e.encodeKey(Key{Code: KeyEnter}, t); err != nil {
		return nil, nil, err
	}
	return paste, enter, nil
}

func (e *Emulator) encodePaste(text string, t Target) ([]byte, error) {
	bracketed, err := e.term.Mode(libghostty.ModeBracketedPaste)
	if err != nil {
		return nil, err
	}
	if bracketed {
		text = withoutEscapes(text)
	}
	if t == TargetConPTY {
		text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n")
	}
	if bracketed {
		text = pasteStart + text + pasteEnd
	}
	return []byte(text), nil
}

// withoutEscapes drops ESC, the C1 control CSI and bytes that are not UTF-8,
// which includes a raw 0x9B. Removing characters, not sequences, leaves
// nothing that could join into a new end sequence.
func withoutEscapes(text string) string {
	var b strings.Builder
	for len(text) > 0 {
		r, size := utf8.DecodeRuneInString(text)
		if r != '\x1b' && r != '\u009b' && (r != utf8.RuneError || size > 1) {
			b.WriteString(text[:size])
		}
		text = text[size:]
	}
	return b.String()
}
