package integration

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
)

// sessionStart is the name most agents give the event of a new session.
const sessionStart = "SessionStart"

type hookGroup struct {
	Matcher string      `json:"matcher,omitempty"`
	Hooks   []hookEntry `json:"hooks"`
}

type hookEntry struct {
	Name    string `json:"name,omitempty"`
	Type    string `json:"type"`
	Command string `json:"command"`
	Timeout int    `json:"timeout"`
	Quiet   bool   `json:"quiet,omitempty"`
	// OnFailure "block" has Claude Code refuse the call if the hook fails.
	OnFailure string `json:"onFailure,omitempty"`
	// FailClosed does the same for Grok.
	FailClosed bool `json:"failClosed,omitempty"`
}

// hookSpec is what an integration adds to a file with hooks.
type hookSpec struct {
	events  []string
	command string
	// mine recognises own entries, also those of other versions; nil for the
	// ones that run command.
	mine    func(command string) bool
	item    any  // what the list of each event gets
	grouped bool // item is a group with a list of hooks of its own
	version bool // the file needs "version": 1, as that of Cursor
	flat    bool // the events are at the root, not under "hooks", as in MastraCode
	loose   bool // "hooks" holds settings beside the events, as that of Droid
}

// grouped is a spec in the shape of Claude Code.
func grouped(command, matcher string, timeout int, events ...string) hookSpec {
	group := hookGroup{Matcher: matcher, Hooks: []hookEntry{{Type: "command", Command: command, Timeout: timeout}}}
	return hookSpec{events: events, command: command, item: group, grouped: true}
}

var byteOrderMark = []byte("\ufeff")

// hooksDocument is a settings file with hooks: {"hooks": {EVENT: [...]}}. The
// list holds hooks, or groups such as {"matcher": M, "hooks": [{...}]}.
type hooksDocument struct {
	data  []byte
	root  *jsonNode
	hooks *jsonNode // nil without one
}

func readHooks(data []byte, spec hookSpec) (hooksDocument, error) {
	d := hooksDocument{data: data}
	root, err := parseJSON(data)
	if err != nil {
		return d, err
	}
	if root.kind != '{' {
		return d, errors.New("the file does not hold a JSON object")
	}
	d.root, d.hooks = root, root.get("hooks")
	if spec.flat {
		// Other keys of the root may hold anything.
		for _, event := range spec.events {
			if list := root.get(event); list != nil && list.kind != '[' {
				return d, fmt.Errorf("the hooks of %q are not a list", event)
			}
		}
		d.hooks = root
		return d, nil
	}
	if d.hooks == nil {
		return d, nil
	}
	if d.hooks.kind != '{' {
		return d, errors.New(`"hooks" is not an object`)
	}
	for _, event := range d.hooks.items {
		if event.val.kind != '[' && (!spec.loose || slices.Contains(spec.events, event.key)) {
			return d, fmt.Errorf("the hooks of %q are not a list", event.key)
		}
	}
	return d, nil
}

// ownHook is where an entry with the command of qcrew is.
type ownHook struct {
	event, item int
	entry       int // in the group, -1 if the item is the hook itself
}

// runs reports whether the hook at n is one of spec.
func (d hooksDocument) runs(n *jsonNode, spec hookSpec) bool {
	var h struct{ Type, Command, Bash, Powershell any }
	if json.Unmarshal(d.data[n.start:n.end], &h) != nil || h.Type != nil && h.Type != "command" {
		return false
	}
	if spec.mine != nil {
		return slices.ContainsFunc([]any{h.Command, h.Bash, h.Powershell}, func(v any) bool {
			command, ok := v.(string)
			return ok && spec.mine(command)
		})
	}
	return h.Command == spec.command || h.Bash == spec.command || h.Powershell == spec.command
}

func (d hooksDocument) own(spec hookSpec) []ownHook {
	var out []ownHook
	if d.hooks == nil {
		return nil
	}
	for e, event := range d.hooks.items {
		if event.val.kind != '[' {
			continue
		}
		for i, item := range event.val.items {
			if d.runs(item.val, spec) {
				out = append(out, ownHook{e, i, -1})
				continue
			}
			list := item.val.get("hooks")
			if list == nil || list.kind != '[' {
				continue
			}
			for j, hook := range list.items {
				if d.runs(hook.val, spec) {
					out = append(out, ownHook{e, i, j})
				}
			}
		}
	}
	return out
}

// strip takes every entry of spec out, with the group and the event that are
// empty then. With keep the events of spec stay.
func strip(data []byte, spec hookSpec, keep bool) ([]byte, error) {
	for {
		d, err := readHooks(data, spec)
		if err != nil {
			return nil, err
		}
		found := d.own(spec)
		if len(found) == 0 {
			return data, nil
		}
		at := found[0]
		event := d.hooks.items[at.event]
		var list *jsonNode
		if at.entry >= 0 {
			list = event.val.items[at.item].val.get("hooks")
		}
		switch {
		case list != nil && len(list.items) > 1:
			data = removeItem(data, list, at.entry)
		case len(event.val.items) > 1 || keep && slices.Contains(spec.events, event.key):
			data = removeItem(data, event.val, at.item)
		default:
			data = removeItem(data, d.hooks, at.event)
		}
	}
}

// installed reports whether exactly the entries of spec are there, each once.
func (d hooksDocument) installed(spec hookSpec) bool {
	found := d.own(spec)
	if len(found) != len(spec.events) || spec.version && d.root.get("version") == nil {
		return false
	}
	want, err := json.Marshal(spec.item)
	if err != nil {
		return false
	}
	seen := map[string]bool{}
	for _, at := range found {
		event := d.hooks.items[at.event]
		node := event.val.items[at.item].val
		if seen[event.key] || !slices.Contains(spec.events, event.key) || (at.entry >= 0) != spec.grouped ||
			!sameJSON(d.data[node.start:node.end], want) {
			return false
		}
		seen[event.key] = true
	}
	return true
}

// addHook returns the file with the entries of spec. All other bytes stay. A
// nil file does not exist yet.
func addHook(file []byte, spec hookSpec) ([]byte, error) {
	if file == nil {
		file = []byte("{\n}\n")
	}
	data, marked := bytes.CutPrefix(file, byteOrderMark)
	d, err := readHooks(data, spec)
	if err != nil {
		return nil, err
	}
	if d.installed(spec) {
		return file, nil
	}
	if data, err = strip(data, spec, true); err != nil {
		return nil, err
	}
	if spec.version {
		if data, err = setVersion(data); err != nil {
			return nil, err
		}
	}
	for _, event := range spec.events {
		if data, err = appendHook(data, spec, event); err != nil {
			return nil, err
		}
	}
	return withMark(data, marked), nil
}

func setVersion(data []byte) ([]byte, error) {
	d, err := readHooks(data, hookSpec{})
	if err != nil || d.root.get("version") != nil {
		return data, err
	}
	return appendItem(data, d.root, "version", 1)
}

func appendHook(data []byte, spec hookSpec, event string) ([]byte, error) {
	item := spec.item
	d, err := readHooks(data, spec)
	switch {
	case err != nil:
		return nil, err
	case d.hooks == nil:
		return appendItem(data, d.root, "hooks", map[string]any{event: []any{item}})
	case d.hooks.get(event) == nil:
		return appendItem(data, d.hooks, event, []any{item})
	}
	return appendItem(data, d.hooks.get(event), "", item)
}

// removeHook returns the file without the entries of spec.
func removeHook(file []byte, spec hookSpec) ([]byte, error) {
	data, marked := bytes.CutPrefix(file, byteOrderMark)
	data, err := strip(data, spec, false)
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

func planHooks(path string, spec hookSpec, remove bool) (*edit, error) {
	return planFile(path, remove,
		func(file []byte) ([]byte, error) { return addHook(file, spec) },
		func(file []byte) ([]byte, error) { return removeHook(file, spec) })
}

// rewrite makes a file into another one.
type rewrite func([]byte) ([]byte, error)

// planFile plans a settings file: add puts the own entries in, drop takes them
// out.
func planFile(path string, remove bool, add, drop rewrite) (*edit, error) {
	f, err := readConfig(path)
	if err != nil {
		return nil, err
	}
	if remove {
		err = f.planRemoval(add, drop)
	} else {
		f.data, err = add(f.old)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return f, nil
}

// planRemoval takes the own entries out. If the file is what installing made
// of a backup, or of no file, that is restored to the byte.
func (f *edit) planRemoval(add, drop rewrite) error {
	f.data = f.old
	if !f.exists {
		return nil
	}
	rest, err := drop(f.old)
	if err != nil || bytes.Equal(rest, f.old) {
		return err
	}
	f.data = rest
	installs := func(before []byte) bool {
		after, err := add(before)
		return err == nil && bytes.Equal(after, f.old)
	}
	backups, err := f.store.Backups()
	if err != nil {
		return err
	}
	for _, b := range backups {
		before, err := f.store.ReadBackup(b.Name)
		if err != nil {
			return err
		}
		if clean, err := drop(before); err == nil && bytes.Equal(clean, before) && installs(before) {
			f.data = before
			return nil
		}
	}
	if info, err := os.Lstat(f.path); err == nil && info.Mode().IsRegular() && installs(nil) {
		f.remove = true
	}
	return nil
}
