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
func (a *Area) TipAt(x, y int) (tui.Target, bool) {
	t, ok := ui.TargetAt(a.targets, x, y)
	if !ok || a.current() == nil {
		return t, ok
	}
	if id, button := look.Clicked(tui.MouseResult{Item: t.Item}); button {
		t.Tip, t.TipKey = a.footTip(id, t.Rect.Width)
	} else if id, button = look.ActionClicked(tui.MouseResult{Item: t.Item}); button {
		t.Tip, t.TipKey = a.headTip(id, t.Rect.Width)
	}
	return t, ok
}

func (a *Area) footTip(id string, width int) (text, key string) {
	buttons := a.bottom()
	i := slices.IndexFunc(buttons, func(b look.Button) bool { return b.ID == id })
	if i < 0 {
		return "", ""
	}
	label := buttons[i].Label
	if id == "c" {
		return ui.Tip(label, about[label].Desc, id, width)
	}
	return ui.Tip(label, footSentences[label], buttonKeys[id], width)
}

// headTip explains the action above, or the part of the title, that does id.
func (a *Area) headTip(id string, width int) (text, key string) {
	switch id {
	case keyRepo:
		return ui.Tip("", "Choose the repository", keyRepo, 0)
	}
	actions := a.barActions(a.drawn)
	i := slices.IndexFunc(actions, func(x look.Action) bool { return cmp.Or(x.ID, x.Key) == id })
	if i < 0 {
		if id == buttonBack {
			return ui.Tip("", about["Back"].Desc, "esc", 0)
		}
		return "", ""
	}
	name, _, _ := strings.Cut(actions[i].Label, " ↑")
	name, _, _ = strings.Cut(name, " ↓")
	if _, known := about[name]; !known {
		return "", ""
	}
	d := describe(actions[i])
	return ui.Tip(d.Label, d.Desc, d.Key, width)
}
