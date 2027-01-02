package files

import (
	"cmp"
	"slices"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// TipAt implements ui.Tipper. Rows and text have no tooltip of their own, a target of the kit explains itself.
func (a *base) TipAt(x, y int) (t tui.Target, name string, ok bool) {
	t, ok = ui.TargetAt(a.targets, x, y)
	if key, button := look.ActionClicked(tui.MouseResult{Item: t.Item}); ok && button {
		name, t.Tip, t.TipKey = a.buttonTip(key, t.Rect)
	}
	return t, name, ok
}

// TipAt implements ui.Tipper, with the options of the browser, which stand below the path line.
func (a *Area) TipAt(x, y int) (t tui.Target, name string, ok bool) {
	t, name, ok = a.base.TipAt(x, y)
	if ok && t.Item == findRegexp {
		name, t.Tip = "Regex", regexpTip
	}
	if ok && t.Item == optionTarget {
		name = a.optionNames[t.Action]
	}
	return t, name, ok
}

// buttonTip explains the button that sends key, drawn at r.
func (a *base) buttonTip(key string, r tui.Rect) (name, sentence, tipKey string) {
	all := a.drawn
	if key == "esc" && r.X == 0 && r.Y == 0 { // the way back above, not "Cancel" or "Done"
		d := a.describe(look.Action{Key: "esc", Label: "Back"})
		return a.wayBack, d.Desc, d.Key
	}
	i := slices.IndexFunc(all, func(x look.Action) bool { return cmp.Or(x.ID, x.Key) == key })
	if i < 0 {
		return "", "", ""
	}
	d := a.describe(all[i])
	if _, known := about[uncounted(d.Label)]; !known {
		return "", "", ""
	}
	return all[i].Label, d.Desc, d.Key
}
