package config

import (
	"errors"

	"go.yaml.in/yaml/v3"
)

// CursorSettings say how a client shows the cursor of programs and helps input
// methods.
type CursorSettings struct {
	// Host says which cursor shows: CursorAuto, CursorNative or CursorDrawn.
	Host string `yaml:"host_cursor"`
	// RevealHidden shows the cursor of the terminal where a program hides it,
	// so that input methods for Chinese, Japanese or Korean follow it.
	RevealHidden bool `yaml:"reveal_hidden_cursor_for_cjk_ime"`
	// ASCIIInPrefix switches the input source to ASCII while keys go to qcrew.
	ASCIIInPrefix bool `yaml:"switch_ascii_input_source_in_prefix"`
}

// The values of host_cursor. Auto draws the cursor on Windows and WSL and uses
// that of the terminal elsewhere.
const (
	CursorAuto   = "auto"
	CursorNative = "native"
	CursorDrawn  = "drawn"
)

// DefaultCursor returns the cursor settings used when nothing else is set.
func DefaultCursor() CursorSettings { return CursorSettings{Host: CursorAuto} }

func knownHostCursor(s string) bool {
	return s == CursorAuto || s == CursorNative || s == CursorDrawn
}

// set takes one setting of the cursor, unknownSetting for any other.
func (c *CursorSettings) set(name string, v *yaml.Node) string {
	switch name {
	case "host_cursor":
		return setOneOf(name, v, &c.Host, knownHostCursor, `"auto", "native" or "drawn"`)
	case "reveal_hidden_cursor_for_cjk_ime":
		return setSwitch(name, v, &c.RevealHidden)
	case "switch_ascii_input_source_in_prefix":
		return setSwitch(name, v, &c.ASCIIInPrefix)
	}
	return unknownSetting
}

func (c CursorSettings) validate() error {
	if !knownHostCursor(c.Host) {
		return errors.New("host_cursor unknown")
	}
	return nil
}
