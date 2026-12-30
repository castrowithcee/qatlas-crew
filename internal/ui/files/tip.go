package files

import (
	"cmp"
	"slices"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// TipAt implements ui.Tipper. Rows and text have no tooltip of their own, a target of the kit explains itself.
func (a *base) TipAt(x, y int) (tui.Target, bool) {
	t, ok := ui.TargetAt(a.targets, x, y)
	if key, button := look.ActionClicked(tui.MouseResult{Item: t.Item}); ok && button {
		t.Tip, t.TipKey = a.buttonTip(key, t.Rect)
	}
	return t, ok
}

// buttonTip explains the button that sends key, drawn at r.
func (a *base) buttonTip(key string, r tui.Rect) (text, tipKey string) {
	all := a.drawn
	if key == "esc" && r.Y == 0 { // the way back above, not "Cancel" below
		all = []look.Action{{Key: "esc", Label: "Back"}}
	}
	i := slices.IndexFunc(all, func(x look.Action) bool { return cmp.Or(x.ID, x.Key) == key })
	if i < 0 {
		return "", ""
	}
	d := a.describe(all[i])
	if _, known := about[uncounted(d.Label)]; !known {
		return "", ""
	}
	return ui.Tip(all[i].Label, d.Desc, d.Key, r.Width)
}
