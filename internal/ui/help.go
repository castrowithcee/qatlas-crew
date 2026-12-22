package ui

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// actionHelp describes every action of the key table, in the order of the
// list. The numbered tabs are one line.
var actionHelp = []struct{ action, text string }{
	{actSplitRight, "Split right"}, {actSplitDown, "Split down"},
	{actFocusLeft, "Focus the pane on the left"}, {actFocusDown, "Focus the pane below"},
	{actFocusUp, "Focus the pane above"}, {actFocusRight, "Focus the pane on the right"},
	{actFocusNext, "Focus the next pane"},
	{actSwapLeft, "Swap with the pane on the left"}, {actSwapDown, "Swap with the pane below"},
	{actSwapUp, "Swap with the pane above"}, {actSwapRight, "Swap with the pane on the right"},
	{actZoom, "Zoom the pane"}, {actRenamePane, "Rename the pane"}, {actClosePane, "Close the pane"},
	{actNewTab, "New tab"}, {actNextTab, "Next tab"}, {actPrevTab, "Previous tab"},
	{actTab, "Tab by number"}, {actRenameTab, "Rename the tab"}, {actCloseTab, "Close the tab"},
	{actNewSpace, "New space"}, {actRenameSpace, "Rename the space"}, {actCloseSpace, "Close the space"},
	{actSidebar, "Show or hide the sidebar"}, {actFullscreen, "Full screen"},
	{actArea, "Next area"}, {actBeside, "Area beside the panes"},
	{actReload, "Reload config"}, {actHelp, "Keys"}, {actDetach, "Detach"},
}

// keyLines lists the keys in effect.
func keyLines() []string {
	keys := map[string][]string{}
	for key, action := range prefixKeys {
		if strings.HasPrefix(action, actTab) {
			action = actTab
		}
		keys[action] = append(keys[action], key)
	}
	out := []string{"All keys follow " + prefixKey + "."}
	for _, h := range actionHelp {
		names := keys[h.action]
		if len(names) == 0 {
			continue
		}
		slices.SortFunc(names, func(a, b string) int {
			if len(a) != len(b) {
				return len(a) - len(b)
			}
			return strings.Compare(a, b)
		})
		name := strings.Join(names, ", ")
		if h.action == actTab {
			name = names[0] + " to " + names[len(names)-1]
		}
		out = append(out, name+strings.Repeat(" ", max(14-len(name), 1))+h.text)
	}
	return append(out, prefixKey+strings.Repeat(" ", 14-len(prefixKey))+"Send "+prefixKey+" to the program")
}

func (m *Model) showKeys() {
	lines := keyLines()
	if key := m.promptKey(); key != "" {
		lines = append(lines, key+strings.Repeat(" ", max(14-len(key), 1))+"Edit the prompt, without "+prefixKey)
	}
	m.show(&dialog{title: "Keys", lines: lines})
}

// reloadConfig has the server read the settings file again and shows how that
// went.
func (m *Model) reloadConfig() {
	if a := m.side.Alerts; a != nil && a.Reload != nil {
		a.Reload()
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
		case len(out.Problems) > 0:
			lines = nil
			for _, p := range out.Problems {
				lines = append(lines, clean(p, false))
			}
		}
		if m.pop == nil && m.picker == nil {
			m.show(&dialog{title: "Config", lines: lines, buttons: []string{"OK"}})
		}
	})
}
