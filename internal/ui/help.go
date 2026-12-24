package ui

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
)

// keyColumn is how wide the column of keys is.
const keyColumn = 14

// keyLines lists the keys in effect.
func keyLines(keys *config.Keymap) []string {
	prefix := strings.Join(keys.Prefixes, " or ")
	out := []string{"All keys follow " + prefix + "."}
	for _, a := range config.Actions {
		if a.Hidden {
			continue
		}
		if name := keyNames(keys, a.Name); name != "" {
			out = append(out, keyLine(name, a.Help))
		}
	}
	for _, c := range keys.Commands {
		out = append(out, keyLine(keyLabel(c.Key, c.Prefix), clean(commandLabel(c), false)))
	}
	return append(out, keyLine(keys.Prefixes[0], "Send "+keys.Prefixes[0]+" to the program"))
}

func keyLine(name, text string) string {
	return name + strings.Repeat(" ", max(keyColumn-len(name), 1)) + text
}

// keyNames names the keys of an action, a range of numbers in one.
func keyNames(keys *config.Keymap, action string) string {
	var names []string
	first, last := map[bool]string{}, map[bool]string{}
	for _, b := range keys.Navigate {
		if b.Action == action {
			names = append(names, b.Key)
		}
	}
	for _, b := range keys.Bound {
		switch {
		case b.Action != action:
		case b.Index > 0:
			if first[b.Prefix] == "" {
				first[b.Prefix] = b.Key
			}
			last[b.Prefix] = b.Key
		default:
			names = append(names, keyLabel(b.Key, b.Prefix))
		}
	}
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(cmp.Compare(len(a), len(b)), strings.Compare(a, b))
	})
	for _, after := range []bool{true, false} {
		if first[after] != "" {
			names = append(names, keyLabel(first[after]+" to "+last[after], after))
		}
	}
	return strings.Join(names, ", ")
}

func keyLabel(key string, prefixed bool) string {
	if prefixed {
		return key
	}
	return key + " alone"
}

func (m *Model) showKeys() {
	lines := keyLines(m.keymap())
	if key := m.promptKey(); key != "" {
		lines = append(lines, keyLine(key, "Edit the prompt, without "+m.keymap().Prefixes[0]))
	}
	m.show(&dialog{title: "Keys", lines: lines})
}

// reloadConfig has the server read the settings file again and shows how that
// went.
func (m *Model) reloadConfig() {
	if a := m.side.Alerts; a != nil && a.Reload != nil {
		a.Reload()
		m.restyle()
		m.relayout() // the width of the narrow view may differ
	}
	m.client.Call(api.MethodConfigReload, nil, func(res json.RawMessage, err error) {
		var out api.ConfigReloaded
		if err == nil {
			err = json.Unmarshal(res, &out)
		}
		lines := []string{"The settings were read again."}
		switch {
		case err != nil:
			lines = []string{"Not possible: " + clean(err.Error(), false)}
		}
		var problems []string
		if err == nil {
			if problems = m.configProblems(out.Problems); len(problems) > 0 {
				lines = problems
			}
		}
		if m.pop == nil && m.picker == nil {
			m.problems = nil // the dialog says them
			m.show(&dialog{title: "Config", lines: lines, buttons: []string{"OK"}})
		} else {
			m.problems = problems
		}
		m.relayout()
	})
}
