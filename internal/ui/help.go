package ui

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
)

const yourKeys = "Your commands"

// The groups of the page of keys, by where the keys work, in its order.
const (
	inTerminal = "In a terminal"
	inEditors  = "Editors"
	inFields   = "Text fields"
	inLists    = "Files, Git and lists"
	inFiles    = "Files"
	inGit      = "Git"
	inOverview = "Overview"
	byMouse    = "Mouse"
	inCopy     = "Copy mode"
	inResize   = "Resize mode"
	inNavigate = "Navigate mode"
)

// keyHelp is what one line of the page says.
type keyHelp struct {
	group      string
	text, keys string
}

// keyHelps lists every key in effect once, group after group. An action without a key is in the list of actions only.
func (m *Model) keyHelps() []keyHelp {
	out := m.terminalKeys()
	out = append(out, fixedHelps...)
	keys := m.keymap()
	for _, c := range keys.Commands {
		out = append(out, keyHelp{yourKeys, clean(commandLabel(c), false), keyLabel(keys, c.Key, c.Prefix)})
	}
	// The modes have the most keys and are the least used.
	return slices.Concat(out, m.copyKeys(), resizeHelps, m.navigateKeys())
}

// terminalKeys are those of a pane, with the actions the user has bound.
func (m *Model) terminalKeys() []keyHelp {
	var out []keyHelp
	add := func(text, names string) {
		if names != "" {
			out = append(out, keyHelp{inTerminal, text, names})
		}
	}
	open := m.actionsKeys()
	add("Actions, search for anything", open[0])
	add("The same", strings.Join(open[1:], ", "))
	add("Every other key", "goes to the program")
	add("Send one of these to the program", "press it twice")
	keys := m.keymap()
	for _, a := range config.Actions {
		if !a.Navigate {
			add(a.Help, keyNames(keys, a.Name))
		}
	}
	add("Edit the prompt of an agent, and apply it", m.promptKey())
	if m.sendsImages() && m.side.ImagePasteKey != nil {
		add("Paste an image on the other machine", m.side.ImagePasteKey())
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
