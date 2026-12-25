package git

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

var _ ui.ActionLister = (*Area)(nil)

func (f *fixture) named() (actions, entries []string) {
	f.t.Helper()
	known := func(label string) {
		name, _, _ := strings.Cut(strings.NewReplacer(" ↑", "\n", " ↓", "\n").Replace(label), "\n")
		if _, ok := about[name]; !ok {
			f.t.Errorf("nothing says what %q does", label)
		}
	}
	for _, b := range f.area.barActions(f.paneWidth()) {
		if !opensMenu(b) {
			known(b.Label)
		}
	}
	for _, a := range f.area.Actions() {
		actions = append(actions, a.Label)
		if a.ID == "" || a.Desc == "" {
			f.t.Errorf("%+v is not whole", a)
		}
	}
	for _, e := range f.area.MenuEntries() {
		entries = append(entries, e.Label)
		if e.Label != "Copy path" {
			known(e.Label)
		}
		if e.Msg == nil || e.Desc == "" {
			f.t.Errorf("%+v is not whole", e)
		}
	}
	return actions, entries
}

func TestActionsAndTyping(t *testing.T) {
	for name, c := range map[string]struct {
		repo             *disk
		width            int
		keys             string
		actions, entries []string
		typing           bool
	}{
		"changes": {nil, 120, "", []string{"Stage file", "Commit", "History", "Branches", "Find"},
			[]string{"Stage file", "Stage all", "Amend last commit", "Copy path"}, false},
		"modified": {nil, 120, "jjj", []string{"Discard changes"}, []string{"Discard changes", "Unstage all"}, false},
		"diff":     {nil, 80, "\r", []string{"Stage file"}, []string{"Stage hunk", "Back"}, false},
		"message":  {staged(), 120, "c", []string{"Commit", "Cancel", "Discard message"}, nil, true},
		"history":  {longRepo(), 120, "2", []string{"Back"}, []string{"Show commit", "Copy hash"}, false},
		"commit":   {longRepo(), 120, "2\r", []string{"Copy hash"}, []string{"History of this file", "Back"}, false},
		"branches": {longRepo(), 120, "3", []string{"History of this branch", "New branch", "Fetch"}, []string{"Copy name"}, false},
		"stashes":  {longRepo(), 120, "4", []string{"Stash changes", "Apply and keep"}, []string{"Drop"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			if c.repo == nil {
				c.repo = demo()
			}
			f := opened(t, c.width, 30, c.repo)
			for _, r := range c.keys {
				if r == '\r' {
					f.press(tea.Key{Code: tea.KeyEnter})
				} else {
					f.press(letter(r))
				}
			}
			actions, entries := f.named()
			for _, want := range c.actions {
				if !slices.Contains(actions, want) {
					t.Errorf("no %q in %q", want, actions)
				}
			}
			for _, want := range c.entries {
				if !slices.Contains(entries, want) {
					t.Errorf("no %q in %q", want, entries)
				}
			}
			if c.entries == nil && entries != nil {
				t.Errorf("entries %q", entries)
			}
			if slices.Contains(actions, "More") || f.area.Typing() != c.typing {
				t.Errorf("typing %t, actions %q", f.area.Typing(), actions)
			}
		})
	}
}

func TestActionsAreDoneByTheirID(t *testing.T) {
	f := opened(t, 120, 30, longRepo())
	for _, c := range []struct{ id, view string }{{buttonHistory, "History"}, {buttonBack, "Changes"}, {buttonBranches, "Branches"}} {
		f.area.Update(ui.ActionMsg{ID: c.id})
		if got := f.area.current().name(); got != c.view {
			t.Errorf("%s shows %s, want %s", c.id, got, c.view)
		}
	}
}
