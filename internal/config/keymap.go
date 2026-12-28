package config

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"
)

// Target is what a key does. Index counts from 1 for indexed actions.
type Target struct {
	Action string
	Index  int
}

// Bound is one key of the keymap, Key named as the client names it.
type Bound struct {
	Target
	Key      string
	Prefix   bool // follows the prefix
	navigate bool
}

// Keymap is which keys do what.
type Keymap struct {
	Prefixes []string
	Bound    []Bound // in the order of Actions
	Commands []CustomCommand
	Navigate []Bound // the keys of the mode of workspace_picker

	prefixed, direct, navigate map[string]Target
}

// IsPrefix reports whether key opens the keys after the prefix.
func (k *Keymap) IsPrefix(key string) bool { return slices.Contains(k.Prefixes, key) }

// Prefixed returns what key does after the prefix.
func (k *Keymap) Prefixed(key string) (Target, bool) {
	t, ok := k.prefixed[key]
	return t, ok
}

// Direct returns what key does without the prefix.
func (k *Keymap) Direct(key string) (Target, bool) {
	t, ok := k.direct[key]
	return t, ok
}

// InNavigate returns what key does in the mode of workspace_picker.
func (k *Keymap) InNavigate(key string) (Target, bool) {
	t, ok := k.navigate[key]
	return t, ok
}

// DefaultKeymap is the keymap without a "keys" setting: the prefix and the keys
// of navigate mode. Do not change it.
func DefaultKeymap() *Keymap { return defaultKeymap() }

var defaultKeymap = sync.OnceValue(func() *Keymap {
	k, _ := buildKeymap(nil, nil, "", 0, func(int, string) {})
	return k
})

// userBinding is an entry of the "keys" setting.
type userBinding struct {
	action      string
	line        int // of the name
	items       []*yaml.Node
	wrongFormat bool
}

// keymapBuilder collects bindings. What the user sets is taken first, then the
// defaults fill the keys that are still free.
type keymapBuilder struct {
	out   *Keymap
	lines map[string]int // of a taken key, 0 for a default
	fail  func(line int, msg string)
}

// buildKeymap makes the keymap of the "keys" and "commands" nodes. promptKey is prompt_key,
// set on promptLine, 0 for the default, which gives way to what the user binds. It returns the keymap and the prompt
// key, "" if it cannot be used.
func buildKeymap(node, commands *yaml.Node, promptKey string, promptLine int, fail func(int, string)) (*Keymap, string) {
	b := &keymapBuilder{out: &Keymap{prefixed: map[string]Target{}, direct: map[string]Target{},
		navigate: map[string]Target{}},
		lines: map[string]int{}, fail: fail}
	prefix, users := b.split(node)
	b.out.Prefixes = b.prefixes(prefix)
	if b.out.IsPrefix(promptKey) && promptLine > 0 {
		fail(promptLine, fmt.Sprintf("prompt_key %q is the prefix. Choose another key.", promptKey))
		promptKey = ""
	} else if promptKey != "" {
		b.lines[promptKey] = promptLine
	}
	done := map[string]bool{}
	for _, u := range users {
		done[u.action] = b.user(u)
	}
	b.commands(commands)
	if _, bound := b.out.direct[promptKey]; promptLine == 0 && (bound || b.out.IsPrefix(promptKey)) {
		promptKey = ""
	}
	for _, a := range Actions {
		if !done[a.Name] {
			b.defaults(a)
		}
	}
	b.sort()
	return b.out, promptKey
}

// split reads the "keys" node into the prefix and the actions.
func (b *keymapBuilder) split(node *yaml.Node) (prefix *userBinding, users []userBinding) {
	if node == nil {
		return nil, nil
	}
	if node.Kind != yaml.MappingNode {
		if node.Tag != "!!null" {
			b.fail(node.Line, "keys must be a list of \"action: key\" settings. None of it is used.")
		}
		return nil, nil
	}
	seen := map[string]int{}
	for i := 0; i+1 < len(node.Content); i += 2 {
		k, v := node.Content[i], node.Content[i+1]
		u := userBinding{action: k.Value, line: k.Line}
		switch v.Kind {
		case yaml.ScalarNode:
			u.items = []*yaml.Node{v}
		case yaml.SequenceNode:
			u.items = v.Content
		default:
			u.wrongFormat = true
		}
		if first, twice := seen[k.Value]; twice {
			b.fail(k.Line, fmt.Sprintf("%q is set already on line %d. Put all its keys in one list.", k.Value, first))
			continue
		}
		seen[k.Value] = k.Line
		switch _, known := actionByName(k.Value); {
		case k.Value == "prefix":
			prefix = &u
		case gone[k.Value] != "":
			b.fail(k.Line, fmt.Sprintf("%s does nothing any more: %s. Delete the line.", k.Value, gone[k.Value]))
		case !known:
			b.fail(k.Line, fmt.Sprintf("unknown action %q in keys. Delete the line or check the spelling.", k.Value))
		case u.wrongFormat:
			b.fail(k.Line, fmt.Sprintf("%s must be a key or a list of keys. The line has no effect.", k.Value))
		default:
			users = append(users, u)
		}
	}
	return prefix, users
}

func (b *keymapBuilder) prefixes(u *userBinding) []string {
	if u == nil {
		return []string{DefaultPrefix}
	}
	var out []string
	for _, item := range u.items {
		if item.Kind == yaml.ScalarNode && item.Value == "" {
			continue
		}
		name, ok := prefixName(item.Value)
		if item.Kind != yaml.ScalarNode || !ok {
			b.fail(item.Line, fmt.Sprintf("prefix %q is not allowed: %s.", item.Value, prefixRule))
			continue
		}
		out = append(out, name)
	}
	if len(out) == 0 {
		if !slices.ContainsFunc(u.items, func(n *yaml.Node) bool { return n.Value != "" }) {
			b.fail(u.line, "the prefix cannot be switched off. "+DefaultPrefix+" is in use.")
		}
		return []string{DefaultPrefix}
	}
	return out
}

const prefixRule = "use a key with ctrl or alt, or f1 to f12"

// prefixName reads a key of the prefix.
func prefixName(s string) (string, bool) {
	c, ok := parseChord(s)
	if !ok || c.key == rangeMark || !c.direct() {
		return "", false
	}
	return c.name(), true
}

// user takes the keys of one entry. It reports whether the entry replaces the
// default: it does not if none of its keys is usable.
func (b *keymapBuilder) user(u userBinding) bool {
	a, _ := actionByName(u.action)
	taken, wrong := 0, 0
	for _, item := range u.items {
		if item.Kind == yaml.ScalarNode && strings.TrimSpace(item.Value) == "" {
			continue // switched off
		}
		keys, why := resolve(a, item.Value)
		if item.Kind != yaml.ScalarNode {
			why = "expected a key"
		}
		if why == "" {
			why = b.clash(keys)
		}
		if why != "" {
			b.fail(item.Line, fmt.Sprintf("%s: %q %s.", a.Name, item.Value, why))
			wrong++
			continue
		}
		for _, k := range keys {
			b.add(k, item.Line)
		}
		taken++
	}
	return taken > 0 || wrong == 0
}

func (b *keymapBuilder) defaults(a Action) {
	for _, s := range a.Defaults {
		keys, _ := resolve(a, s)
		for _, k := range keys {
			if b.clash([]Bound{k}) == "" {
				b.add(k, 0)
			}
		}
	}
}

// resolve reads one binding of a, several keys for a range.
func resolve(a Action, s string) ([]Bound, string) {
	if a.Navigate {
		return resolveNavigate(a, s)
	}
	s = strings.TrimSpace(s)
	after := len(s) > len(prefixMark) && strings.EqualFold(s[:len(prefixMark)], prefixMark)
	if after {
		s = s[len(prefixMark):]
	}
	c, ok := parseChord(s)
	switch {
	case !ok:
		return nil, "is no key"
	case c.symbolWithShift() && c.key != rangeMark:
		return nil, "never arrives: write the character it types, without shift"
	case (c.key == rangeMark) != a.Indexed:
		if a.Indexed {
			return nil, "needs the range 1..9, such as \"prefix+1..9\""
		}
		return nil, "has a range, which this action does not take"
	case !after && !c.direct():
		return nil, "would take a key from the programs: write \"prefix+...\", or add ctrl or alt"
	}
	if c.key != rangeMark {
		return []Bound{{Target: Target{a.Name, 0}, Key: c.name(), Prefix: after}}, ""
	}
	var out []Bound
	for i := 1; i <= 9; i++ {
		c.key = strconv.Itoa(i)
		out = append(out, Bound{Target: Target{a.Name, i}, Key: c.name(), Prefix: after})
	}
	return out, ""
}

// clash says why one of keys is not free, "" if all are.
func (b *keymapBuilder) clash(keys []Bound) string {
	for _, k := range keys {
		if b.out.IsPrefix(k.Key) {
			return "is the prefix"
		}
		if k.navigate {
			if why := b.clashNavigate(k); why != "" {
				return why
			}
			continue
		}
		table, at := b.out.direct, k.Key
		if k.Prefix {
			table, at = b.out.prefixed, prefixMark+k.Key
		}
		if other, ok := table[k.Key]; ok {
			return b.used(other.Action, b.lines[at])
		}
		if line := b.lines[at]; !k.Prefix && line > 0 {
			return b.used("prompt_key", line)
		}
	}
	return ""
}

func (b *keymapBuilder) used(by string, line int) string {
	if by == CommandAction {
		by = "a command"
	}
	if line > 0 {
		return fmt.Sprintf("is used already by %s on line %d", by, line)
	}
	return "is used already by " + by
}

func (b *keymapBuilder) add(k Bound, line int) {
	if k.navigate {
		b.addNavigate(k, line)
		return
	}
	table, at := b.out.direct, k.Key
	if k.Prefix {
		table, at = b.out.prefixed, prefixMark+k.Key
	}
	table[k.Key], b.lines[at] = k.Target, line
	b.out.Bound = append(b.out.Bound, k)
}

func (b *keymapBuilder) sort() {
	order := map[string]int{}
	for i, a := range Actions {
		order[a.Name] = i
	}
	byAction := func(x, y Bound) int { return order[x.Action] - order[y.Action] }
	slices.SortStableFunc(b.out.Bound, byAction)
	slices.SortStableFunc(b.out.Navigate, byAction)
}
