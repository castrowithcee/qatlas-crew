package integration

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
)

// hookEvent is the only event an integration hooks.
const hookEvent = "SessionStart"

type hookGroup struct {
	Matcher string      `json:"matcher,omitempty"`
	Hooks   []hookEntry `json:"hooks"`
}

type hookEntry struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Timeout int    `json:"timeout"`
}

func newGroup(matcher, command string) hookGroup {
	return hookGroup{Matcher: matcher, Hooks: []hookEntry{{Type: "command", Command: command, Timeout: 10}}}
}

func (g hookGroup) command() string { return g.Hooks[0].Command }

var byteOrderMark = []byte("\ufeff")

// hooksDocument is a settings file with hooks in the shape of Claude Code and
// Codex: {"hooks": {EVENT: [{"matcher": M, "hooks": [{...}]}]}}.
type hooksDocument struct {
	data  []byte
	root  *jsonNode
	hooks *jsonNode // nil without one
}

func readHooks(data []byte) (hooksDocument, error) {
	d := hooksDocument{data: data}
	root, err := parseJSON(data)
	if err != nil {
		return d, err
	}
	if root.kind != '{' {
		return d, errors.New("the file does not hold a JSON object")
	}
	d.root, d.hooks = root, root.get("hooks")
	if d.hooks == nil {
		return d, nil
	}
	if d.hooks.kind != '{' {
		return d, errors.New(`"hooks" is not an object`)
	}
	for _, event := range d.hooks.items {
		if event.val.kind != '[' {
			return d, fmt.Errorf("the hooks of %q are not a list", event.key)
		}
	}
	return d, nil
}

// ownHook is where an entry with the command of qcrew is.
type ownHook struct {
	event, group, entry int
}

func (d hooksDocument) own(command string) []ownHook {
	var out []ownHook
	if d.hooks == nil {
		return nil
	}
	for e, event := range d.hooks.items {
		for g, group := range event.val.items {
			list := group.val.get("hooks")
			if list == nil || list.kind != '[' {
				continue
			}
			for i, item := range list.items {
				var h struct{ Type, Command any }
				if json.Unmarshal(d.data[item.val.start:item.val.end], &h) == nil && h.Type == "command" && h.Command == command {
					out = append(out, ownHook{e, g, i})
				}
			}
		}
	}
	return out
}

// strip takes every entry with command out, with the group and the event
// that are empty then. The event keep stays.
func strip(data []byte, command, keep string) ([]byte, error) {
	for {
		d, err := readHooks(data)
		if err != nil {
			return nil, err
		}
		found := d.own(command)
		if len(found) == 0 {
			return data, nil
		}
		at := found[0]
		event := d.hooks.items[at.event]
		list := event.val.items[at.group].val.get("hooks")
		switch {
		case len(list.items) > 1:
			data = removeItem(data, list, at.entry)
		case len(event.val.items) > 1 || event.key == keep:
			data = removeItem(data, event.val, at.group)
		default:
			data = removeItem(data, d.hooks, at.event)
		}
	}
}

// installed reports whether exactly the entry of group is there, once.
func (d hooksDocument) installed(group hookGroup) bool {
	found := d.own(group.command())
	if len(found) != 1 || d.hooks.items[found[0].event].key != hookEvent {
		return false
	}
	node := d.hooks.items[found[0].event].val.items[found[0].group].val
	var have, want any
	wanted, err := json.Marshal(group)
	if err != nil || json.Unmarshal(wanted, &want) != nil || json.Unmarshal(d.data[node.start:node.end], &have) != nil {
		return false
	}
	return reflect.DeepEqual(have, want)
}

// addHook returns the file with the entry of group. All other bytes stay. A
// nil file does not exist yet.
func addHook(file []byte, group hookGroup) ([]byte, error) {
	if file == nil {
		file = []byte("{\n}\n")
	}
	data, marked := bytes.CutPrefix(file, byteOrderMark)
	d, err := readHooks(data)
	if err != nil {
		return nil, err
	}
	if d.installed(group) {
		return file, nil
	}
	if data, err = strip(data, group.command(), hookEvent); err != nil {
		return nil, err
	}
	if d, err = readHooks(data); err != nil {
		return nil, err
	}
	switch {
	case d.hooks == nil:
		data, err = appendItem(data, d.root, "hooks", map[string]any{hookEvent: []hookGroup{group}})
	case d.hooks.get(hookEvent) == nil:
		data, err = appendItem(data, d.hooks, hookEvent, []hookGroup{group})
	default:
		data, err = appendItem(data, d.hooks.get(hookEvent), "", group)
	}
	if err != nil {
		return nil, err
	}
	return withMark(data, marked), nil
}

// removeHook returns the file without the entry of group.
func removeHook(file []byte, group hookGroup) ([]byte, error) {
	data, marked := bytes.CutPrefix(file, byteOrderMark)
	data, err := strip(data, group.command(), "")
	if err != nil {
		return nil, err
	}
	return withMark(data, marked), nil
}

func withMark(data []byte, marked bool) []byte {
	if marked {
		return append(bytes.Clone(byteOrderMark), data...)
	}
	return data
}
