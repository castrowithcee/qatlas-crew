// Key names follow herdr (src/config/keybinds.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package cli

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

var keyModifiers = map[string]api.Mods{
	"ctrl": api.ModCtrl, "control": api.ModCtrl, "shift": api.ModShift,
	"alt": api.ModAlt, "option": api.ModAlt, "meta": api.ModAlt,
	"cmd": api.ModSuper, "command": api.ModSuper, "super": api.ModSuper, "hyper": api.ModHyper,
}

var namedKeys = map[string]api.KeyCode{
	"enter": api.KeyEnter, "return": api.KeyEnter, "esc": api.KeyEscape, "escape": api.KeyEscape,
	"tab": api.KeyTab, "backspace": api.KeyBackspace, "bs": api.KeyBackspace,
	"left": api.KeyLeft, "right": api.KeyRight, "up": api.KeyUp, "down": api.KeyDown,
	"home": api.KeyHome, "end": api.KeyEnd, "pageup": api.KeyPageUp, "pagedown": api.KeyPageDown,
	"insert": api.KeyInsert, "delete": api.KeyDelete, "del": api.KeyDelete,
}

var namedRunes = map[string]rune{
	"space": ' ', "minus": '-', "comma": ',', "period": '.', "slash": '/', "backslash": '\\',
	"quote": '\'', "double_quote": '"', "double-quote": '"', "semicolon": ';', "colon": ':',
	"percent": '%', "ampersand": '&', "backtick": '`', "plus": '+',
}

// parseKey reads a key such as "ctrl+c", "shift+tab", "f5" or "ö".
func parseKey(name string) (api.Key, bool) {
	s := strings.TrimSpace(name)
	switch s {
	case "C-c", "c-c":
		s = "ctrl+c"
	case "+":
		s = "plus"
	}
	if mods, ok := strings.CutSuffix(s, "++"); ok {
		s = mods + "+plus"
	}
	parts := strings.Split(s, "+")
	var k api.Key
	for _, p := range parts[:len(parts)-1] {
		mod, ok := keyModifiers[strings.ToLower(strings.TrimSpace(p))]
		if !ok {
			return api.Key{}, false
		}
		k.Mods |= mod
	}
	return withKey(k, strings.TrimSpace(parts[len(parts)-1]))
}

// withKey adds the key itself to the modifiers of k.
func withKey(k api.Key, name string) (api.Key, bool) {
	lower := strings.ToLower(name)
	if code, ok := namedKeys[lower]; ok {
		if code == api.KeyTab && k.Mods&api.ModShift != 0 {
			code, k.Mods = api.KeyBackTab, k.Mods&^api.ModShift
		}
		k.Code = code
		return k, true
	}
	if r, ok := namedRunes[lower]; ok {
		k.Rune = r
		return k, true
	}
	if r, n := utf8.DecodeRuneInString(name); n == len(name) && n > 0 {
		if r >= 'A' && r <= 'Z' {
			r, k.Mods = unicode.ToLower(r), k.Mods|api.ModShift
		}
		k.Rune = r
		return k, r != utf8.RuneError && !unicode.IsControl(r)
	}
	if n, ok := strings.CutPrefix(lower, "f"); ok {
		f, err := strconv.Atoi(n)
		k.Code = api.KeyF1 + api.KeyCode(f-1)
		return k, err == nil && f >= 1 && k.Code <= api.KeyF25
	}
	return api.Key{}, false
}

func parseKeys(names []string) ([]api.Key, error) {
	var keys []api.Key
	for _, name := range names {
		k, ok := parseKey(name)
		if !ok {
			return nil, cobracli.Syntax(fmt.Errorf("unknown key %q", visible(name, "")))
		}
		keys = append(keys, k)
	}
	return keys, nil
}

func (c *control) keysCommand(_ api.Method, cmd *cobra.Command) {
	cmd.Use += " PANE KEY..."
	cmd.Args = cobra.MinimumNArgs(2)
	cmd.Long = "Send key presses to a pane, encoded for the keyboard mode of its program. A KEY is a single\n" +
		"character or one of enter, esc, tab, space, backspace, up, down, left, right, home, end,\n" +
		"pageup, pagedown, insert, delete and f1 to f25, with ctrl+, alt+, shift+ or super+ before it.\n" +
		"Nothing is sent unless every name is known."
	cmd.RunE = func(_ *cobra.Command, args []string) error {
		keys, err := parseKeys(args[1:])
		if err != nil {
			return err
		}
		return c.withPane(args, func(l *link, pane state.ID) error {
			p := api.PaneKey{Pane: pane, Key: keys[0], More: keys[1:]}
			return l.call(api.MethodPaneKey, p, nil)
		})
	}
}
