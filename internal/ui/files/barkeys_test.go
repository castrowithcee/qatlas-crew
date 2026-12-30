package files

import (
	"slices"
	"strings"
	"testing"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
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

// entry clicks the button of the head or the foot whose key is key.
func (f *fixture) entry(key string) {
	f.t.Helper()
	f.screen() // the targets are those of the last drawing
	for _, t := range f.front().targets {
		if got, ok := look.ActionClicked(tui.MouseResult{Item: t.Item}); ok && got == key {
			x, y := f.areaAt()
			f.tap(x+t.Rect.X, y+t.Rect.Y)
			f.settle()
			return
		}
	}
	f.t.Fatalf("no entry %q\n%s", key, strings.Join(f.screen(), "\n"))
}

// areaAt is where the area starts on the screen.
func (f *fixture) areaAt() (x, y int) {
	out, _ := f.front().area.View(f.front().width, f.front().height, true)
	first := []rune(strings.TrimRight(ansi.Strip(strings.Split(out, "\n")[0]), " "))
	for y, line := range f.screen() {
		if y == 0 {
			continue // the tabs, one of which may be called the same
		}
		on := []rune(line)
		for x := 0; x+len(first) <= len(on); x++ {
			// The icons are placed later, so that any glyph stands for their placeholder.
			if slices.EqualFunc(first, on[x:x+len(first)], func(a, b rune) bool { return a == b || unicode.Is(unicode.Co, a) }) {
				return x, y
			}
		}
	}
	f.t.Fatalf("the area is not on the screen")
	return 0, 0
}

func (f *fixture) offered() (keys []string) {
	buttons := f.area.buttons()
	if file := f.file(); file != nil {
		buttons = file.buttons()
	}
	for _, b := range buttons {
		if b.Key != barMore && b.Key != "" { // its menu opens at the pointer, one without a key has none to press
			keys = append(keys, b.Key)
		}
	}
	return keys
}

func TestEveryShownKeyDoesWhatItsClickDoes(t *testing.T) {
	states := map[string]func(t *testing.T) *fixture{
		"list": func(t *testing.T) *fixture {
			f := opened(t, 100, 30, demo())
			f.press(tea.Key{Code: tea.KeyEnd})
			return f
		},
		"file": func(t *testing.T) *fixture {
			f := opened(t, 100, 30, demo())
			f.open(mainGo)
			return f
		},
		"editor": func(t *testing.T) *fixture {
			f := editing(t, 100, 30, demo(), mainGo)
			f.type_("mine ")
			return f
		},
		"conflict": func(t *testing.T) *fixture {
			f, _ := changedOnDisk(t)
			f.refresh()
			return f
		},
		"search typed": func(t *testing.T) *fixture {
			f := opened(t, 100, 30, demo())
			f.more("Find text")
			f.type_("needle")
			return f
		},
	}
	for name, set := range states {
		for _, key := range set(t).offered() {
			t.Run(name+" "+key, func(t *testing.T) {
				pressed, clicked := set(t), set(t)
				pressed.methods()
				clicked.methods()
				pressed.press(tea.Key(look.Press(key)))
				clicked.entry(key)
				// What the pointer rests on keeps the blanks at its end, so these do not count.
				blank := func(l []string) []string {
					for i := range l {
						l[i] = strings.TrimRight(l[i], " ")
					}
					return l
				}
				if a, b := blank(pressed.screen()), blank(clicked.screen()); !slices.Equal(a, b) {
					t.Errorf("key:\n%s\nclick:\n%s", strings.Join(a, "\n"), strings.Join(b, "\n"))
				}
				if a, b := pressed.methods(), clicked.methods(); !slices.Equal(a, b) {
					t.Errorf("the key asked %v, the click %v", a, b)
				}
			})
		}
	}
}

func TestEditFromTheList(t *testing.T) {
	f := opened(t, 100, 30, demo())
	f.click(mainGo)
	f.press(tea.Key{Code: 'e', Text: "e"})
	if f.editor() == nil {
		t.Fatalf("no editor\n%s", strings.Join(f.screen(), "\n"))
	}
}

func TestTypingDoesNothingOfTheBar(t *testing.T) {
	f := opened(t, 100, 30, demo())
	f.press(tea.Key{Code: '/', Text: "/"})
	f.methods()
	f.type_("enmfubt")
	if got := f.methods(); slices.ContainsFunc(got, func(m string) bool { return m != api.MethodFilesFind }) {
		t.Errorf("a filter asked %v", got)
	}
	f.see("enmfubt")
	if f.file() != nil {
		t.Error("typing opened something")
	}

	f = opened(t, 100, 30, demo())
	f.more("Find text")
	f.type_("enmfubx")
	if f.area.at.grep.input.String() != "enmfubx" {
		t.Errorf("searched text %q", f.area.at.grep.input.String())
	}

	g := editing(t, 100, 30, demo(), mainGo)
	g.type_("enmfubx")
	if !strings.HasPrefix(g.text(), "enmfubx") {
		t.Errorf("the editor holds %q", g.text())
	}
}

func TestChosenColumnsKeepTheKeys(t *testing.T) {
	f := opened(t, 100, 30, demo())
	f.press(tea.Key{Code: 'v', Text: "v"})
	if !f.area.at.choosing() {
		t.Fatalf("no choice of columns\n%s", strings.Join(f.screen(), "\n"))
	}
	f.methods()
	for _, r := range "efubn" {
		f.press(tea.Key{Code: r, Text: string(r)})
	}
	if got := f.methods(); len(got) > 0 || !f.area.at.choosing() || f.file() != nil {
		t.Errorf("a key of the list acted: %v\n%s", got, strings.Join(f.screen(), "\n"))
	}
	f.entry("esc")
	if f.area.at.choosing() {
		t.Error("still choosing")
	}
	f.see("Find")
}
