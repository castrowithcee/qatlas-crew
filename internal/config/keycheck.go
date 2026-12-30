package config

import (
	"slices"
	"strings"
)

// The targets of a key that are no action, and what else can hold one.
const (
	TargetPrefix = "prefix"
	TargetPrompt = "prompt_key"
	// HolderImagePaste is the image_paste_key setting.
	HolderImagePaste = "image_paste_key"
	// HolderActions is ctrl+space, which opens the list of actions unless something else takes it.
	HolderActions = "actions"

	actionsChord = "ctrl+space"
	promptRule   = "must be a key with ctrl or alt, or f1 to f12"
)

// KeyHolder is something that has one of the keys asked about.
type KeyHolder struct {
	// Name is an action, TargetPrefix, TargetPrompt, HolderImagePaste, HolderActions or CommandAction.
	Name string
	// Spec is its binding as in config.yaml, such as "prefix+1..9" for a whole range.
	Spec string
	// Command is the shell text of a CommandAction.
	Command string
	// Movable says that the key can be taken from it.
	Movable bool
}

// KeyCheck is what a key would mean for a target.
type KeyCheck struct {
	// Spec is the binding as it is written, such as "prefix+1..9".
	Spec string
	// Invalid says why the key cannot be used, "" if it can.
	Invalid string
	// Present says that the target has the key already.
	Present bool
	// Holders have the key now. The target gets it only if they give it up.
	Holders []KeyHolder
	// Warnings are reasons to think twice, which do not forbid the key.
	Warnings []string

	keys []Bound
}

// CheckKey reads spec, a binding as in config.yaml, for target: an action,
// TargetPrefix or TargetPrompt. It takes the rules that reading the file has.
// A number from 1 to 9 for an action with a range stands for the range.
func (c Config) CheckKey(target, spec string) KeyCheck {
	out := KeyCheck{Spec: spec}
	out.keys, out.Invalid = readSpec(target, spec)
	if out.Invalid != "" {
		return out
	}
	out.Spec = specOf(out.keys)
	out.Present = slices.Contains(c.specs(target), out.Spec)
	for _, h := range c.holders(target, out.keys) {
		if h.Name != target {
			out.Holders = append(out.Holders, h)
		}
	}
	out.Warnings = warnings(target, out.keys[0])
	return out
}

// readSpec returns the keys spec stands for, several for a range, or why it is
// not allowed.
func readSpec(target, spec string) ([]Bound, string) {
	switch target {
	case TargetPrefix:
		name, ok := prefixName(spec)
		if !ok {
			return nil, "is not allowed: " + prefixRule
		}
		return []Bound{{Target: Target{Action: target}, Key: name}}, ""
	case TargetPrompt:
		name, ok := promptKeyName(spec)
		if !ok || name == "" {
			return nil, promptRule
		}
		return []Bound{{Target: Target{Action: target}, Key: name}}, ""
	}
	a, ok := actionByName(target)
	if !ok {
		return nil, "has no action of the name " + target
	}
	if a.Indexed {
		spec = asRange(spec)
	}
	return resolve(a, spec)
}

// asRange turns a key with a number from 1 to 9 into the range.
func asRange(spec string) string {
	mark, rest := "", strings.TrimSpace(spec)
	if len(rest) > len(prefixMark) && strings.EqualFold(rest[:len(prefixMark)], prefixMark) {
		mark, rest = prefixMark, rest[len(prefixMark):]
	}
	c, ok := parseChord(rest)
	if !ok || len(c.key) != 1 || c.key < "1" || c.key > "9" {
		return spec
	}
	c.key = rangeMark
	return mark + c.name()
}

// specOf writes the keys of one binding.
func specOf(keys []Bound) string {
	s := keys[0].Key
	if len(keys) > 1 {
		s = strings.TrimSuffix(s, "1") + rangeMark
	}
	if keys[0].Prefix {
		s = prefixMark + s
	}
	return s
}

// specs are the bindings in effect of target.
func (c Config) specs(target string) (out []string) {
	km := c.Keymap()
	switch target {
	case TargetPrefix:
		return slices.Clone(km.Prefixes)
	case TargetPrompt:
		if c.PromptKey != "" {
			return []string{c.PromptKey}
		}
		return nil
	}
	for _, b := range slices.Concat(km.Bound, km.Navigate) {
		switch {
		case b.Action != target || b.Index > 1:
		case b.Index == 1:
			out = append(out, specOf([]Bound{b, b}))
		default:
			out = append(out, specOf([]Bound{b}))
		}
	}
	return out
}

// holders are what has one of keys, which target wants.
func (c Config) holders(target string, keys []Bound) []KeyHolder {
	var out []KeyHolder
	add := func(h KeyHolder) {
		if !slices.Contains(out, h) {
			out = append(out, h)
		}
	}
	km := c.Keymap()
	for _, k := range keys {
		if km.IsPrefix(k.Key) {
			add(KeyHolder{Name: TargetPrefix, Spec: k.Key, Movable: len(km.Prefixes) > 1})
		}
		switch {
		case k.navigate:
			c.tableHolder(km.navigate, k.Key, false, add)
		case target == TargetPrefix:
			c.tableHolder(km.direct, k.Key, false, add)
			c.tableHolder(km.prefixed, k.Key, true, add)
			c.tableHolder(km.navigate, k.Key, false, add)
		case k.Prefix:
			c.tableHolder(km.prefixed, k.Key, true, add)
			continue
		default:
			c.tableHolder(km.direct, k.Key, false, add)
		}
		if !k.navigate {
			c.fixedHolders(k.Key, add)
		}
	}
	return out
}

func (c Config) tableHolder(table map[string]Target, key string, prefixed bool, add func(KeyHolder)) {
	t, ok := table[key]
	if !ok {
		return
	}
	h := KeyHolder{Name: t.Action, Spec: key, Movable: true}
	if a, known := actionByName(t.Action); known && a.Indexed {
		b := Bound{Key: strings.TrimSuffix(key, key[len(key)-1:]) + "1"}
		h.Spec = specOf([]Bound{b, b})
	}
	if prefixed {
		h.Spec = prefixMark + h.Spec
	}
	if t.Action == CommandAction {
		h.Command, h.Movable = c.Keymap().Commands[t.Index-1].Command, false
	}
	add(h)
}

// fixedHolders are the settings with a key and ctrl+space.
func (c Config) fixedHolders(key string, add func(KeyHolder)) {
	free := true
	if key == c.PromptKey {
		add(KeyHolder{Name: TargetPrompt, Spec: key, Movable: true})
		free = false
	}
	if key == c.ImagePasteKey {
		add(KeyHolder{Name: HolderImagePaste, Spec: key, Movable: true})
		free = false
	}
	if _, bound := c.Keymap().Direct(key); key == actionsChord && free && !bound && !c.Keymap().IsPrefix(key) {
		add(KeyHolder{Name: HolderActions, Spec: key, Movable: true})
	}
}

// warnings for a key k of target.
func warnings(target string, k Bound) (out []string) {
	switch {
	case k.Prefix || k.navigate:
	case target == TargetPrompt:
		out = append(out, "Programs of agents no longer get this key.")
	default:
		out = append(out, "Programs in panes no longer get this key.")
	}
	switch {
	case strings.HasSuffix(k.Key, "ctrl+enter"):
		out = append(out, "Many terminals report ctrl+enter as enter.")
	case k.Key == actionsChord:
		out = append(out, "Some systems keep ctrl+space for themselves, such as macOS and VS Code.")
	}
	return out
}

// KeyRow is a line of the list of keys.
type KeyRow struct {
	// Name is an action, TargetPrefix, TargetPrompt or, for an own command, CommandAction.
	Name  string
	Group Group
	Help  string
	Desc  string
	Also  string
	// Keys are the bindings in effect, as in config.yaml.
	Keys []string
	// Changed says that they differ from the defaults.
	Changed bool
	// Indexed and Navigate are those of the Action.
	Indexed, Navigate bool
}

// KeyRows lists the prefix, the key of the prompt editor, all actions in the
// order of Actions and the own commands, which only the file changes.
func (c Config) KeyRows() []KeyRow {
	defaults := Default()
	rows := []KeyRow{
		{Name: TargetPrefix, Group: Everywhere, Help: "Prefix", Desc: "Opens the list of actions"},
		{Name: TargetPrompt, Group: Everywhere, Help: "Prompt editor", Desc: "In a pane with an agent"},
	}
	for _, a := range Actions {
		rows = append(rows, KeyRow{Name: a.Name, Group: a.Group, Help: a.Help, Desc: a.Desc, Also: a.Also,
			Indexed: a.Indexed, Navigate: a.Navigate})
	}
	for i := range rows {
		rows[i].Keys = c.specs(rows[i].Name)
		rows[i].Changed = !slices.Equal(rows[i].Keys, defaults.specs(rows[i].Name))
	}
	for _, cmd := range c.Keymap().Commands {
		help := cmd.Description
		if help == "" {
			help = cmd.Command
		}
		spec := specOf([]Bound{{Key: cmd.Key, Prefix: cmd.Prefix}})
		rows = append(rows, KeyRow{Name: CommandAction, Group: Everywhere, Help: help, Desc: cmd.Command,
			Keys: []string{spec}})
	}
	return rows
}
