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

// DefaultPromptKey is the value of prompt_key if none is set.
const DefaultPromptKey = "ctrl+e"

// prefix is the key that opens the other keys of qcrew.
const prefix = "ctrl+b"

var namedKeys = []string{
	"enter", "tab", "space", "backspace", "delete", "insert", "home", "end", "pgup", "pgdown",
	"up", "down", "left", "right",
}

func (c *Config) setPromptKey(v *yaml.Node) string {
	var s string
	if err := v.Decode(&s); err == nil {
		if name, ok := promptKeyName(s); ok {
			c.PromptKey = name
			return ""
		}
	}
	return fmt.Sprintf("prompt_key must be a key with ctrl or alt, or f1 to f12, such as %q, and not %q. "+
		`Fix the value, set "" for no key or delete the line to use %q.`, DefaultPromptKey, prefix, c.PromptKey)
}

// promptKeyName returns a key as the client names it, such as "ctrl+shift+e".
// ok is false for what would take a character away from the programs, and for
// the prefix. An empty name is no key.
func promptKeyName(s string) (name string, ok bool) {
	if s == "" {
		return "", true
	}
	parts := strings.Split(strings.ToLower(s), "+")
	key, mods := parts[len(parts)-1], parts[:len(parts)-1]
	var out []string
	for _, m := range []string{"ctrl", "alt", "shift"} {
		if slices.Contains(mods, m) {
			out = append(out, m)
		}
	}
	if len(out) != len(mods) {
		return "", false
	}
	modified := slices.Contains(mods, "ctrl") || slices.Contains(mods, "alt")
	r, n := utf8.DecodeRuneInString(key)
	character := n > 0 && n == len(key) && unicode.IsGraphic(r) && !unicode.IsSpace(r)
	if !functionKey(key) && (!modified || !character && !slices.Contains(namedKeys, key)) {
		return "", false
	}
	name = strings.Join(append(out, key), "+")
	return name, name != prefix
}

func functionKey(key string) bool {
	number, ok := strings.CutPrefix(key, "f")
	n, err := strconv.Atoi(number)
	return ok && err == nil && n >= 1 && n <= 12 && number == strconv.Itoa(n)
}
