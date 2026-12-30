package files

import (
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

// Every search field has one frame, where there is room, and a click puts the cursor where it was.
func TestSearchFieldsHaveOneFrame(t *testing.T) {
	for size, at := range map[string][2]int{"high": {100, 30}, "low": {100, 13}, "narrow": {44, 30}} {
		for name, open := range map[string]func(t *testing.T) *fixture{
			"list": func(t *testing.T) *fixture {
				f := opened(t, at[0], at[1], demo())
				f.press(tea.Key{Code: '/', Text: "/"})
				return f
			},
			"viewer": func(t *testing.T) *fixture {
				f := opened(t, at[0], at[1], demo())
				f.open("main.go")
				f.press(tea.Key{Code: '/', Text: "/"})
				return f
			},
			"editor": func(t *testing.T) *fixture {
				f := editing(t, at[0], at[1], demo(), mainGo)
				f.press(ctrl('f'))
				return f
			},
		} {
			t.Run(name+" "+size, func(t *testing.T) {
				f := open(t)
				f.screen()
				f.type_("abc")
				screen := f.screen()
				// The editor has a second field to replace with.
				if frames := strings.Count(strings.Join(screen, "\n"), "╭"); frames > 1 && name != "editor" ||
					frames > 2 || size == "high" && frames == 0 {
					t.Fatalf("%d frames\n%s", frames, strings.Join(screen, "\n"))
				}
				for y, line := range screen {
					before, _, found := strings.Cut(line, "abc")
					if !found {
						continue
					}
					f.tap(utf8.RuneCountInString(before)+1, y)
					f.type_("X")
					f.see("aXbc")
					return
				}
				t.Fatalf("no field with the text\n%s", strings.Join(screen, "\n"))
			})
		}
	}
}
