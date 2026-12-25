package ui

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// keyColumn is how wide the column of keys is.
	keyColumn = 18
	notSet    = "not set"
	yourKeys  = "Your commands"
)

// keyHelp is what one line of the key list says.
type keyHelp struct {
	group      string
	keys, text string
}

// keyHelps lists every action with the keys in effect, one after the other as
// their groups follow.
func (m *Model) keyHelps() []keyHelp {
	keys := m.keymap()
	var out []keyHelp
	for _, group := range config.Groups {
		add := func(names, text string) {
			out = append(out, keyHelp{string(group), cmp.Or(names, notSet), text})
		}
		for _, a := range config.Actions {
			if a.Group == group {
				add(keyNames(keys, a.Name), a.Help)
			}
		}
		switch group {
		case config.Everywhere:
			for _, p := range m.actionsKeys() {
				add(p, "Find and do any action")
				add(p+" "+p, "Send "+p+" to the program")
			}
		case config.Panes:
			add(m.promptKey(), "Edit the prompt of an agent")
		}
	}
	for _, c := range keys.Commands {
		out = append(out, keyHelp{yourKeys, keyLabel(keys, c.Key, c.Prefix), clean(commandLabel(c), false)})
	}
	return out
}

// actionsKeys are the keys that open the list of actions, the one everybody has
// first unless the user has bound it.
func (m *Model) actionsKeys() []string {
	keys := m.keymap().Prefixes
	if m.isActionsKey(actionsKey) && !slices.Contains(keys, actionsKey) {
		return append([]string{actionsKey}, keys...)
	}
	return keys
}

// keyRows are the lines of the key list that hold all words, below their
// headings.
func (m *Model) keyRows(words []string, _, width int) []listRow {
	var out []listRow
	group := ""
	for _, h := range m.keyHelps() {
		if !holdsAll(h.keys+" "+h.text, words) {
			continue
		}
		if h.group != group {
			group = h.group
			out = append(out, listRow{spans: []span{{" " + group, look.Current().Head}}})
		}
		out = append(out, m.keyRow(h, width)...)
	}
	return out
}

// keyRow is h in as many lines as it needs: keys that are too long for their
// column stand above the text.
func (m *Model) keyRow(h keyHelp, width int) []listRow {
	style := look.Current().Accent
	if h.keys == notSet {
		style = look.Current().Quiet
	}
	column := min(keyColumn, width/2)
	text := strings.Split(m.method.Wrap(h.text, max(width-column-2, 1), ""), "\n")
	var out []listRow
	if m.method.StringWidth(h.keys) >= column {
		for _, line := range strings.Split(m.method.Wrap(h.keys, max(width-2, 1), ""), "\n") {
			out = append(out, listRow{spans: []span{{" " + line, style}}, more: len(out) > 0})
		}
		h.keys = ""
	}
	for i, line := range text {
		out = append(out, listRow{spans: []span{{" " + m.pad(h.keys, column), style}, {text: line}}, more: i > 0})
		h.keys = ""
	}
	return out
}

// keyNames names the keys of an action, a range of numbers in one. Those that
// work alone go before the prefix.
func keyNames(keys *config.Keymap, action string) string {
	names, first, last := map[bool][]string{}, map[bool]string{}, map[bool]string{}
	for _, b := range keys.Navigate {
		if b.Action == action {
			names[false] = append(names[false], b.Key)
		}
	}
	for _, b := range keys.Bound {
		switch {
		case b.Action != action:
		case b.Index > 0:
			first[b.Prefix] = cmp.Or(first[b.Prefix], b.Key)
			last[b.Prefix] = b.Key
		default:
			names[b.Prefix] = append(names[b.Prefix], b.Key)
		}
	}
	var out []string
	for _, after := range []bool{false, true} {
		slices.SortFunc(names[after], func(a, b string) int {
			return cmp.Or(cmp.Compare(len(a), len(b)), strings.Compare(a, b))
		})
		if first[after] != "" {
			names[after] = append(names[after], first[after]+" to "+last[after])
		}
		if len(names[after]) > 0 {
			out = append(out, keyLabel(keys, strings.Join(names[after], ", "), after))
		}
	}
	return strings.Join(out, " or ")
}

func keyLabel(keys *config.Keymap, key string, prefixed bool) string {
	if prefixed {
		return keys.Prefixes[0] + " " + key
	}
	return key
}

func (m *Model) showKeys() {
	m.show(&searchList{title: "Keys", hint: "Search key or action", rows: (*Model).keyRows})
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
			m.show(&dialog{title: "Config", lines: lines})
		} else {
			m.problems = problems
		}
		m.relayout()
	})
}
