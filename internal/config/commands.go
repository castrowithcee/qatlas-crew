// The fields of own commands and the sizes of a popup follow herdr
// (src/config/model.rs, src/popup_size.rs), Copyright herdr contributors,
// licensed under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package config

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// CommandAction is the Target of an own command, Index counting Keymap.Commands
// from 1.
const CommandAction = "command"

// The values of the type of an own command.
const (
	CommandShell = "shell" // runs in the background
	CommandPane  = "pane"  // in a new pane
	CommandPopup = "popup" // in a window over the panes
)

// CustomCommand is a command of the "commands" setting.
type CustomCommand struct {
	Key           string // named as the client names it
	Prefix        bool   // follows the prefix
	Type          string
	Command       string // shell text
	Description   string
	Width, Height PopupSize // of a popup, zero for the default
}

// PopupSize is a number of cells, or with Percent a share of the screen.
type PopupSize struct {
	N       int
	Percent bool
}

// Of returns the size in a screen of the given size, 0 if none is set.
func (s PopupSize) Of(available int) int {
	if s.Percent {
		return available * s.N / 100
	}
	return s.N
}

const maxCells = 1<<16 - 1

var commandFields = []string{"key", "command", "type", "description", "width", "height"}

func parsePopupSize(v *yaml.Node) (PopupSize, bool) {
	text, percent := strings.CutSuffix(v.Value, "%")
	n, err := strconv.Atoi(text)
	most := maxCells
	if percent {
		most = 100
	}
	// As in herdr, a share is written as text and a number of cells as a number.
	if err != nil || n < 1 || n > most || !percent && v.Tag != "!!int" {
		return PopupSize{}, false
	}
	return PopupSize{n, percent}, true
}

// commands takes the "commands" node. A wrong entry is left out.
func (b *keymapBuilder) commands(node *yaml.Node) {
	if node == nil || node.Tag == "!!null" {
		return
	}
	if node.Kind != yaml.SequenceNode {
		b.fail(node.Line, "commands must be a list of entries with \"key\" and \"command\".")
		return
	}
	for _, entry := range node.Content {
		b.command(entry)
	}
}

func (b *keymapBuilder) command(entry *yaml.Node) {
	c, key, why := readCommand(entry)
	if why != "" {
		b.fail(entry.Line, "commands: "+why+". The entry is left out.")
		return
	}
	keys, why := resolve(Action{Name: CommandAction}, key.Value)
	if why == "" {
		why = b.clash(keys)
	}
	if why != "" {
		b.fail(key.Line, fmt.Sprintf("commands: %q %s.", key.Value, why))
		return
	}
	c.Key, c.Prefix = keys[0].Key, keys[0].Prefix
	b.out.Commands = append(b.out.Commands, c)
	table, at := b.out.direct, c.Key
	if c.Prefix {
		table, at = b.out.prefixed, prefixMark+c.Key
	}
	table[c.Key], b.lines[at] = Target{CommandAction, len(b.out.Commands)}, key.Line
}

// readCommand reads one entry. It returns the node of its key, or what is
// wrong.
func readCommand(entry *yaml.Node) (c CustomCommand, key *yaml.Node, why string) {
	if entry.Kind != yaml.MappingNode {
		return c, nil, "an entry is a list of \"name: value\""
	}
	fields := map[string]*yaml.Node{}
	for i := 0; i+1 < len(entry.Content); i += 2 {
		name, v := entry.Content[i].Value, entry.Content[i+1]
		switch {
		case !slices.Contains(commandFields, name):
			return c, nil, fmt.Sprintf("unknown field %q", name)
		case v.Kind != yaml.ScalarNode:
			return c, nil, name + " must be a single value"
		}
		fields[name] = v
	}
	text := func(name string) string {
		if v := fields[name]; v != nil && v.Tag != "!!null" {
			return strings.TrimSpace(v.Value)
		}
		return ""
	}
	c = CustomCommand{Type: text("type"), Command: text("command"), Description: text("description")}
	if c.Type == "" {
		c.Type = CommandShell
	}
	switch {
	case text("key") == "":
		return c, nil, "key is missing"
	case c.Command == "" || strings.ContainsRune(c.Command, 0):
		return c, nil, "command is missing"
	case c.Type != CommandShell && c.Type != CommandPane && c.Type != CommandPopup:
		return c, nil, fmt.Sprintf("type must be %q, %q or %q", CommandShell, CommandPane, CommandPopup)
	}
	why = c.sizes(fields)
	return c, fields["key"], why
}

func (c *CustomCommand) sizes(fields map[string]*yaml.Node) string {
	for name, to := range map[string]*PopupSize{"width": &c.Width, "height": &c.Height} {
		v := fields[name]
		if v == nil {
			continue
		}
		if c.Type != CommandPopup {
			return name + " is only for the type popup"
		}
		size, ok := parsePopupSize(v)
		if !ok {
			return name + " must be a number of cells or a share such as \"80%\""
		}
		*to = size
	}
	return ""
}
