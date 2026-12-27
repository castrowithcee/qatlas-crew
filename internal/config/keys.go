// The syntax of bindings follows herdr (src/config/keybinds.rs), Copyright
// herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package config

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

const (
	// defaultPromptKey is the value of prompt_key if none is set. Agents open an editor with it themselves.
	defaultPromptKey = "ctrl+g"
	// defaultImagePasteKey is the value of image_paste_key if none is set.
	defaultImagePasteKey = "ctrl+v"
	// DefaultPrefix opens the list of actions if no prefix is set.
	DefaultPrefix = "ctrl+b"

	prefixMark = "prefix+"
	rangeMark  = "1..9"
)

var namedKeys = []string{
	"enter", "tab", "space", "backspace", "delete", "insert", "home", "end", "pgup", "pgdown",
	"up", "down", "left", "right", "esc",
}

var keyAliases = map[string]string{
	"minus": "-", "plus": "+", "escape": "esc", "return": "enter", "pageup": "pgup", "pagedown": "pgdown", "del": "delete",
}

// Modifiers in the order in which the client names them.
var modifierNames = []string{"ctrl", "alt", "shift", "super"}

var modifierAliases = map[string]string{
	"ctrl": "ctrl", "control": "ctrl", "alt": "alt", "option": "alt", "meta": "alt", "shift": "shift",
	"super": "super", "cmd": "super", "command": "super",
}

// chord is a key with its modifiers, key "1..9" for a range.
type chord struct {
	mods []string
	key  string
}

func (c chord) name() string { return strings.Join(append(slices.Clone(c.mods), c.key), "+") }

func (c chord) has(mod string) bool { return slices.Contains(c.mods, mod) }

// direct reports whether c may act without the prefix: it must not take a
// character away from the programs.
func (c chord) direct() bool {
	return c.has("ctrl") || c.has("alt") || c.has("super") || functionKey(c.key)
}

// parseChord reads a key such as "ctrl+shift+e", "?" or "minus".
func parseChord(s string) (chord, bool) {
	s = strings.TrimSpace(s)
	if s == "+" || strings.HasSuffix(s, "++") {
		s = strings.TrimSuffix(s, "+") + "plus"
	}
	parts := strings.Split(s, "+")
	var c chord
	c.key = strings.TrimSpace(parts[len(parts)-1])
	upper := false
	if r, n := utf8.DecodeRuneInString(c.key); n == len(c.key) && unicode.IsUpper(r) {
		upper = true
	}
	c.key = strings.ToLower(c.key)
	if a, ok := keyAliases[c.key]; ok {
		c.key = a
	}
	if !validKey(c.key) {
		return chord{}, false
	}
	var mods []string
	for _, p := range parts[:len(parts)-1] {
		m, ok := modifierAliases[strings.ToLower(strings.TrimSpace(p))]
		if !ok {
			return chord{}, false
		}
		mods = append(mods, m)
	}
	if upper {
		mods = append(mods, "shift")
	}
	for _, m := range modifierNames {
		if slices.Contains(mods, m) {
			c.mods = append(c.mods, m)
		}
	}
	return c, true
}

func validKey(key string) bool {
	if key == rangeMark || functionKey(key) || slices.Contains(namedKeys, key) {
		return true
	}
	r, n := utf8.DecodeRuneInString(key)
	return n > 0 && n == len(key) && unicode.IsGraphic(r) && !unicode.IsSpace(r)
}

// symbolWithShift reports a chord the client never sees: a symbol or digit is
// named by what it types, whatever keys that takes.
func (c chord) symbolWithShift() bool {
	r, n := utf8.DecodeRuneInString(c.key)
	return n == len(c.key) && !unicode.IsLetter(r) && slices.Equal(c.mods, []string{"shift"})
}

// setKey takes a key that has a setting of its own.
func (c *Config) setKey(name string, v *yaml.Node) string {
	to, such := &c.PromptKey, defaultPromptKey
	if name == "image_paste_key" {
		to, such = &c.ImagePasteKey, defaultImagePasteKey
	}
	var s string
	if err := v.Decode(&s); err == nil {
		if key, ok := promptKeyName(s); ok {
			*to = key
			return ""
		}
	}
	return fmt.Sprintf("%s must be a key with ctrl or alt, or f1 to f12, such as %q, and not the prefix. Fix the value, "+
		`set "" for no key or delete the line to use %q.`, name, such, such)
}

// promptKeyName returns a key as the client names it, such as "ctrl+shift+e".
// ok is false for what would take a character away from the programs. An empty
// name is no key.
func promptKeyName(s string) (name string, ok bool) {
	if s == "" {
		return "", true
	}
	c, ok := parseChord(strings.ToLower(s))
	if !ok || c.key == rangeMark || c.has("super") || !c.direct() {
		return "", false
	}
	return c.name(), true
}

// promptKey is the key of the prompt set on line, 0 for the default, which gives way to image_paste_key.
func (c *Config) promptKey(line int) string {
	if line == 0 && c.PromptKey == c.ImagePasteKey {
		return ""
	}
	return c.PromptKey
}

func functionKey(key string) bool {
	number, ok := strings.CutPrefix(key, "f")
	n, err := strconv.Atoi(number)
	return ok && err == nil && n >= 1 && n <= 12 && number == strconv.Itoa(n)
}

// checkImageKey reports an image_paste_key of the file, which starts at root,
// that does something else already and keeps doing that.
func (c *Config) checkImageKey(root *yaml.Node, fail func(line int, msg string) Problem) []Problem {
	key := c.ImagePasteKey
	if _, bound := c.Keymap().Direct(key); key == "" || !bound && !c.Keymap().IsPrefix(key) && key != c.PromptKey {
		return nil
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "image_paste_key" {
			return []Problem{fail(root.Content[i+1].Line,
				fmt.Sprintf("image_paste_key %q is used already for something else. Choose another key.", key))}
		}
	}
	return nil
}
