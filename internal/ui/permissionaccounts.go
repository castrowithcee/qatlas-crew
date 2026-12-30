package ui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// accountList are the names suggested below the field that somebody has gone into.
type accountList struct {
	users, groups []string
	at            string // the key of the field, "" for none
	entered       string // its text then: all names show until it differs
}

// enter opens the list below the field of key. A part that is no such field, nor one of the names, closes it.
func (a *accountList) enter(key string, in *renaming) {
	switch {
	case in != nil:
		a.at, a.entered = key, in.String()
	case !strings.HasPrefix(key, permName):
		a.at = ""
	}
}

// keyed follows the keyboard from the part before to focus. Enter and space press a button, which is not going
// into a field.
func (a *accountList) keyed(m *Model, before, focus string, k tea.Key, in *renaming) {
	pressed := k.Code == tea.KeyEnter || k.Code == tea.KeyKpEnter || k.Code == tea.KeySpace
	if focus != before && !pressed {
		a.enter(focus, in)
		m.relayout()
	}
}

// clicked opens the list also for a field that has the keyboard already.
func (a *accountList) clicked(m *Model, key string, in *renaming) {
	if in != nil {
		a.enter(key, in)
		m.relayout()
	}
}

// typed opens the list for a field that is typed into.
func (a *accountList) typed(key string) {
	if a.at != key {
		a.at, a.entered = key, ""
	}
}

func (a *accountList) build(b *partBuild, w *partsWindow, key string, in *renaming, names []string) {
	own := permName + key + ":"
	if a.at != key || b.focus != key && !strings.HasPrefix(b.focus, own) {
		return
	}
	typed := ""
	if in.String() != a.entered {
		typed = in.String()
	}
	found := accountsLike(names, typed)
	var chips []formChip
	for _, name := range found[:min(len(found), permSuggest)] {
		chips = append(chips, formChip{key: own + name, label: " " + b.m.accountIn(name, b.width-2) + " ",
			style: look.Current().Button, act: func() {
				*in = field(name)
				a.at, w.focus = "", key
			}})
	}
	if len(chips) > 0 {
		b.chips(chips)
	}
	if more := len(found) - len(chips); more > 0 {
		b.label(fmt.Sprintf("%d more, type to find them", more))
	}
}

// accountsLike are the names with typed in them in any case, those that begin with it first, and none once it is one of
// them.
func accountsLike(names []string, typed string) []string {
	typed = strings.TrimSpace(typed)
	if typed == "" {
		return names
	}
	if slices.Contains(names, typed) {
		return nil
	}
	typed = strings.ToLower(typed)
	var first, rest []string
	for _, name := range names {
		switch low := strings.ToLower(name); {
		case strings.HasPrefix(low, typed):
			first = append(first, name)
		case strings.Contains(low, typed):
			rest = append(rest, name)
		}
	}
	return append(first, rest...)
}
