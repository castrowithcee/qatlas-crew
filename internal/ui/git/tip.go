package git

import (
	"cmp"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// buttonKeys are the keys of the buttons below that are not their own name.
var buttonKeys = map[string]string{buttonCancel: "esc", buttonSubmit: "ctrl+s", "esc": "esc", "c": "c"}

// footSentences say what the buttons below do, by their labels.
var footSentences = map[string]string{
	"Commit": "Create the commit", "Amend": "Add what is staged to the last commit",
	"Cancel": "Go back without it", "Close": "Close the report",
}

// TipAt implements ui.Tipper. Entries and text have no tooltip.
func (a *Area) TipAt(x, y int) (t tui.Target, name string, ok bool) {
	t, ok = ui.TargetAt(a.targets, x, y)
	if !ok || a.current() == nil {
		return t, "", ok
	}
	if id, button := look.Clicked(tui.MouseResult{Item: t.Item}); button {
		name, t.Tip, t.TipKey = a.footTip(id)
	} else if id, button = look.ActionClicked(tui.MouseResult{Item: t.Item}); button {
		name, t.Tip, t.TipKey = a.headTip(id)
	}
	return t, name, ok
}

func (a *Area) footTip(id string) (name, sentence, key string) {
	buttons := a.bottom()
	i := slices.IndexFunc(buttons, func(b look.Button) bool { return b.ID == id })
	if i < 0 {
		return "", "", ""
	}
	label := buttons[i].Label
	if id == "c" {
		return label, about[label].Desc, id
	}
	return label, footSentences[label], buttonKeys[id]
}

// headTip explains the action above, or the part of the title, that does id.
func (a *Area) headTip(id string) (name, sentence, key string) {
	switch id {
	case keyRepo:
		return look.RepoName(a.at.root, a.at.repo), "Choose the repository", keyRepo
	}
	actions := a.barActions(a.drawn)
	i := slices.IndexFunc(actions, func(x look.Action) bool { return cmp.Or(x.ID, x.Key) == id })
	if i < 0 {
		if id == buttonBack {
			return a.current().way(a.drawn), about["Back"].Desc, "esc"
		}
		return "", "", ""
	}
	name, _, _ = strings.Cut(actions[i].Label, " ↑")
	name, _, _ = strings.Cut(name, " ↓")
	if _, known := about[name]; !known {
		return "", "", ""
	}
	d := describe(actions[i])
	return name, d.Desc, d.Key
}
