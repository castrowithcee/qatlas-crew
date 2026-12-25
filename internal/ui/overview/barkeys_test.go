package overview

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// entry clicks the action above with id.
func (f *fixture) entry(id string) {
	f.t.Helper()
	for _, t := range f.area.keys {
		if got, ok := look.ActionClicked(tui.MouseResult{Item: t.Item}); ok && got == id {
			// the area stands right of the sidebar and below the tab row
			x, y := ansi.StringWidth(f.screen()[0])-f.area.width+t.Rect.X+1, t.Rect.Y+1
			f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y}, tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
			f.sync()
			return
		}
	}
	f.t.Fatalf("no action %q\n%s", id, strings.Join(f.screen(), "\n"))
}

func (f *fixture) offered() (ids []string) {
	for _, t := range f.area.keys {
		if id, ok := look.ActionClicked(tui.MouseResult{Item: t.Item}); ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// trimmed drops the blanks a line may or may not end in, which depends on what was drawn before.
func trimmed(lines []string) []string {
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return lines
}

// keyOf are the keys of the actions, which no button shows.
var keyOf = map[string]string{spotView: "v", spotRefresh: "r", spotSort: "s", spotClear: "x", spotBack: "esc",
	actionGit: "g", actionFiles: "f", actionSpace: "o", actionCopy: "y"}

func (f *fixture) key(key string) {
	f.t.Helper()
	k := tea.Key(look.Press(key))
	f.send(tea.KeyPressMsg(k), tea.KeyReleaseMsg(k))
	f.sync()
}

func (f *fixture) methods() []string {
	var out []string
	for _, r := range f.server.Requests() {
		out = append(out, r.Method)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func TestEveryActionDoesWhatItsKeyDoes(t *testing.T) {
	list := func(t *testing.T) *fixture {
		f := start(t, 100, 44, demo())
		f.open()
		f.wait("the repositories", func() bool { return f.shows("demo 3") })
		// The overview counts code lines on its own. The second request for them is never answered, so it is the last.
		f.wait("the last request of its own", func() bool {
			return f.area.running == 0 && f.area.counting && f.area.at.rows[""].codeFor != ""
		})
		f.sync()
		return f
	}
	states := map[string]func(t *testing.T) *fixture{
		"list": list,
		"filtered": func(t *testing.T) *fixture {
			f := list(t)
			f.key("/")
			f.key("o")
			f.key("enter")
			return f
		},
		"typing": func(t *testing.T) *fixture {
			f := list(t)
			f.key("/")
			f.key("o")
			return f
		},
		"page": func(t *testing.T) *fixture {
			f := list(t)
			f.key("down")
			f.key("enter")
			return f
		},
	}
	for name, set := range states {
		for _, id := range set(t).offered() {
			key := keyOf[id]
			t.Run(name+" "+id, func(t *testing.T) {
				if key == "" {
					t.Fatalf("no key for %q", id)
				}
				pressed, clicked := set(t), set(t)
				pressed.methods()
				clicked.methods()
				if pressed.area.at.typing {
					pressed.key("esc") // a key would go into the filter
				}
				pressed.key(key)
				clicked.entry(id)
				if a, b := trimmed(pressed.screen()), trimmed(clicked.screen()); !slices.Equal(a, b) {
					t.Errorf("key:\n%s\nclick:\n%s", strings.Join(a, "\n"), strings.Join(b, "\n"))
				}
				if a, b := pressed.methods(), clicked.methods(); !slices.Equal(a, b) {
					t.Errorf("the key asked %v, the click %v", a, b)
				}
			})
		}
	}
}

func TestTypingAFilterDoesNothingOfTheBar(t *testing.T) {
	f := start(t, 100, 44, demo())
	f.open()
	f.key("/")
	for _, r := range "vscmxgfoyr" {
		f.key(string(r))
	}
	if !f.area.at.typing || f.area.at.query.String() != "vscmxgfoyr" || f.area.at.only != 0 || f.area.at.order != 0 {
		t.Errorf("typing %v, query %q, selection %d, order %d", f.area.at.typing, f.area.at.query.String(), f.area.at.only, f.area.at.order)
	}
}
