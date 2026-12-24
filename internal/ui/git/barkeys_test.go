package git

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// methods are the names of what was asked of the server since the last call.
func (f *fixture) methods() []string {
	var out []string
	for _, r := range f.server.Requests() {
		out = append(out, r.Method)
	}
	slices.Sort(out)
	return out
}

// entry clicks the entry of the bar with key, which stands after two blanks.
func (f *fixture) entry(key string) {
	f.t.Helper()
	screen := f.screen()
	for y := len(screen) - 1; y >= 0; y-- {
		if at := strings.LastIndex(screen[y], "  "+key+" "); at >= 0 {
			x := len([]rune(screen[y][:at])) + 2
			f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y}, tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
			f.settle()
			return
		}
	}
	f.t.Fatalf("no entry %q\n%s", key, strings.Join(screen, "\n"))
}

func (f *fixture) offered(width int) (keys []string) {
	for _, b := range f.area.barActions(width) {
		keys = append(keys, b.Key)
	}
	return keys
}

// paneWidth is the width the area was drawn in.
func (f *fixture) paneWidth() int {
	f.screen()
	return f.area.drawn
}

func TestEveryShownKeyDoesWhatItsClickDoes(t *testing.T) {
	shown := func(width int, then ...rune) func(t *testing.T) *fixture {
		return func(t *testing.T) *fixture {
			f := opened(t, width, 30, demo())
			for _, r := range then {
				if r == '\r' {
					f.press(tea.Key{Code: tea.KeyEnter})
				} else {
					f.press(letter(r))
				}
			}
			return f
		}
	}
	states := map[string]func(t *testing.T) *fixture{
		"changes":  shown(120),
		"staged":   func(t *testing.T) *fixture { return opened(t, 120, 30, staged()) },
		"diff":     shown(80, '\r'),
		"message":  shown(120, 'c'),
		"history":  shown(120, '2'),
		"commit":   shown(120, '2', '\r'),
		"branches": shown(120, '3'),
		"stashes":  shown(120, '4'),
	}
	for name, set := range states {
		first := set(t)
		for _, key := range first.offered(first.paneWidth()) {
			t.Run(name+" "+key, func(t *testing.T) {
				pressed, clicked := set(t), set(t)
				pressed.methods()
				clicked.methods()
				pressed.screen() // the program draws before a key arrives
				pressed.press(tea.Key(look.Press(key)))
				clicked.entry(key)
				if a, b := pressed.screen(), clicked.screen(); !slices.Equal(a, b) && key != keyRepo {
					t.Errorf("key:\n%s\nclick:\n%s", strings.Join(a, "\n"), strings.Join(b, "\n"))
				}
				if a, b := pressed.methods(), clicked.methods(); !slices.Equal(a, b) {
					t.Errorf("the key asked %v, the click %v", a, b)
				}
			})
		}
	}
}

func TestTypingAMessageDoesNothingOfTheBar(t *testing.T) {
	f := opened(t, 120, 30, staged())
	f.press(letter('c'))
	f.methods()
	for _, r := range "c1234rdmsS" {
		f.press(letter(r))
	}
	if got := f.methods(); len(got) > 0 {
		t.Errorf("typing asked %v", got)
	}
	m := f.changes().writing
	if m == nil {
		t.Fatal("the message is gone")
	}
	if text, _ := m.editor.Snapshot(); text != "c1234rdmsS" {
		t.Errorf("the message is %q", text)
	}
}
