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
func (a *Area) TipAt(x, y int) (t tui.Target, name string, ok bool) {
	if t, ok = ui.TargetAt(a.keys, x, y); ok {
		if id, button := look.ActionClicked(tui.MouseResult{Item: t.Item}); button {
			name, t.Tip, t.TipKey = a.actionTip(id)
		}
		return t, name, true
	}
	for _, s := range a.limits {
		if s.holds(x, y) {
			return tui.Target{Rect: s.rect, Zone: tui.ZoneRows, Item: "large:limit", Tip: s.id}, "", true
		}
	}
	for _, s := range a.spots {
		if y == s.rect.Y && x >= s.rect.X && x < s.rect.X+s.rect.Width {
			name, text, key := spotTip(s.id)
			return tui.Target{Rect: s.rect, Zone: tui.ZoneRows, Item: s.id, Tip: text, TipKey: key}, name, true
		}
	}
	return tui.Target{}, "", false
}

// actionTip explains the action id above the list or the page.
func (a *Area) actionTip(id string) (name, sentence, key string) {
	actions := pageActions()
	switch {
	case a.large:
		actions = a.largeActions()
	case !a.paged:
		actions = a.listActions(a.at)
	}
	i := slices.IndexFunc(actions, func(x look.Action) bool { return cmp.Or(x.ID, x.Key) == id })
	if i < 0 {
		return "", "", ""
	}
	short, _, _ := strings.Cut(actions[i].Label, ":")
	return actions[i].Label, about[short], actions[i].Key
}

// spotTip explains a column head, a quick selection or the way back, which alone is a button.
func spotTip(id string) (name, sentence, key string) {
	if n, ok := strings.CutPrefix(id, spotBy); ok {
		if i, err := strconv.Atoi(n); err == nil && i < len(sortNames) {
			return "", "Order by " + strings.ToLower(sortNames[i]), ""
		}
	}
	if n, ok := strings.CutPrefix(id, spotOnly); ok {
		if i, err := strconv.Atoi(n); err == nil && i < len(quickNames) {
			return "", "Show only: " + quickNames[i], ""
		}
	}
	if id == spotBack {
		return "Overview", about["Back"], "esc"
	}
	if strings.HasPrefix(id, spotLargeView) {
		return "", "Show these", ""
	}
	if strings.HasPrefix(id, spotLargeSort) {
		return "", "Order by this column", ""
	}
	if id == spotLargeAll {
		return "", "Check all or none", "ctrl+a"
	}
	return "", "", ""
}
