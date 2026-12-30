package overview

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// TipAt implements ui.Tipper. The filter field and the cards have no tooltip.
func (a *Area) TipAt(x, y int) (tui.Target, bool) {
	if t, ok := ui.TargetAt(a.keys, x, y); ok {
		if id, button := look.ActionClicked(tui.MouseResult{Item: t.Item}); button {
			t.Tip, t.TipKey = a.actionTip(id, t.Rect.Width)
		}
		return t, true
	}
	for _, s := range a.spots {
		if y == s.rect.Y && x >= s.rect.X && x < s.rect.X+s.rect.Width {
			text, key := spotTip(s.id)
			return tui.Target{Rect: s.rect, Zone: tui.ZoneRows, Item: s.id, Tip: text, TipKey: key}, true
		}
	}
	return tui.Target{}, false
}

// actionTip explains the action id above the list or the page.
func (a *Area) actionTip(id string, width int) (text, key string) {
	actions := pageActions()
	if !a.paged {
		actions = a.listActions(a.at)
	}
	i := slices.IndexFunc(actions, func(x look.Action) bool { return cmp.Or(x.ID, x.Key) == id })
	if i < 0 {
		return "", ""
	}
	name, _, _ := strings.Cut(actions[i].Label, ":")
	return ui.Tip(name, about[name], actions[i].Key, width)
}

// spotTip explains a column head, a quick selection or the way back.
func spotTip(id string) (text, key string) {
	if n, ok := strings.CutPrefix(id, spotBy); ok {
		if i, err := strconv.Atoi(n); err == nil && i < len(sortNames) {
			return "Order by " + strings.ToLower(sortNames[i]), ""
		}
	}
	if n, ok := strings.CutPrefix(id, spotOnly); ok {
		if i, err := strconv.Atoi(n); err == nil && i < len(quickNames) {
			return "Show only: " + quickNames[i], ""
		}
	}
	if id == spotBack {
		return ui.Tip("", about["Back"], "esc", 0)
	}
	return "", ""
}
