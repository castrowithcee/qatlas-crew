package overview

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// entry clicks the entry of the bar with key, which stands after two blanks.
func (f *fixture) entry(key string) {
	f.t.Helper()
	screen := f.screen()
	for y := len(screen) - 1; y >= 0; y-- {
		if at := strings.LastIndex(screen[y], "  "+key+" "); at >= 0 {
			x := len([]rune(screen[y][:at])) + 2
			f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y}, tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
			f.sync()
			return
		}
	}
	f.t.Fatalf("no entry %q\n%s", key, strings.Join(screen, "\n"))
}

func (f *fixture) offered() (keys []string) {
	for _, t := range f.area.keys {
		if key, ok := look.ActionClicked(tui.MouseResult{Item: t.Item}); ok {
			keys = append(keys, key)
		}
	}
	return keys
}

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

func TestEveryShownKeyDoesWhatItsClickDoes(t *testing.T) {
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
		for _, key := range set(t).offered() {
			t.Run(name+" "+key, func(t *testing.T) {
				pressed, clicked := set(t), set(t)
				pressed.methods()
				clicked.methods()
				pressed.key(key)
				clicked.entry(key)
				if a, b := pressed.screen(), clicked.screen(); !slices.Equal(a, b) {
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
	for _, r := range "vscmxgfoy" {
		f.key(string(r))
	}
	if !f.area.at.typing || f.area.at.query.String() != "vscmxgfoy" || f.area.at.only != 0 || f.area.at.order != 0 {
		t.Errorf("typing %v, query %q, selection %d, order %d", f.area.at.typing, f.area.at.query.String(), f.area.at.only, f.area.at.order)
	}
}
