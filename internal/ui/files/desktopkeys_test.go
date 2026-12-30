package files

import (
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// desk is a frame with a clipboard of its own.
type desk struct {
	ui.Host
	area   textArea
	copied string
}

func (d *desk) Copy(text string) { d.copied = text }
func (d *desk) Paste()           { d.area.(ui.Area).Update(tea.PasteMsg{Content: d.copied}) }

func TestDesktopKeysInTheFile(t *testing.T) {
	d := demo()
	d.files[key(d.root, mainGo)] = api.FileContent{Status: api.FileText, Text: "one", Size: 3}
	f := editing(t, 100, 24, d, mainGo)
	host := &desk{Host: f.front().host, area: f.front().area}
	f.front().host = host
	want := func(what, text, copied string) {
		t.Helper()
		if got, _ := f.editor().editor.Snapshot(); got != text || host.copied != copied {
			t.Errorf("%s: text %q, copied %q", what, got, host.copied)
		}
	}
	f.press(ctrl('c'))
	want("copying nothing", "one", "")
	f.press(ctrl('a'), ctrl('c'), ctrl('v'))
	want("copying, then pasting over it", "one", "one")
	f.press(ctrl('v'))
	want("pasting behind it", "oneone", "one")
	f.press(ctrl('a'), ctrl('x'))
	want("cutting", "", "oneone")
	f.press(ctrl('z'))
	want("undoing", "oneone", "oneone")
	f.press(ctrl('y'))
	want("redoing", "", "oneone")
	f.press(ctrl('v'), ctrl('f'))
	f.type_("x")
	want("typing into the search", "oneone", "oneone")
}

func TestDesktopKeysAndTheMouseInTheSearch(t *testing.T) {
	f := opened(t, 100, 24, demo())
	host := &desk{Host: f.front().host, area: f.front().area}
	f.front().host = host
	want := func(what, text, copied string) {
		t.Helper()
		if got := f.area.at.grep.input.String(); got != text || host.copied != copied {
			t.Errorf("%s: text %q, copied %q", what, got, host.copied)
		}
	}
	f.more("Find text")
	f.type_("one two")
	f.press(ctrl('c'))
	want("copying nothing", "one two", "")
	f.press(tea.Key{Code: tea.KeyLeft, Mod: tea.ModShift}, ctrl('c'))
	want("shift and an arrow", "one two", "o")
	f.press(ctrl('a'), ctrl('x'))
	want("cutting", "", "one two")
	f.press(ctrl('z'))
	want("undoing", "one two", "one two")
	f.press(ctrl('y'), ctrl('v'))
	want("redoing and pasting", "one two", "one two")

	x, y := f.at("one two")
	f.second = true
	f.tap(x+5, y)
	f.second = false
	f.press(ctrl('c'))
	want("a double click", "one two", "two")
	if v := f.model.View().Content; !strings.Contains(ansi.Strip(v), "⌕ one two") {
		t.Errorf("shows\n%s", v)
	}
	f.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.send(tea.MouseMotionMsg{Button: tea.MouseLeft, X: x + 3, Y: y + 2}, tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x + 3, Y: y + 2})
	f.press(ctrl('c'))
	want("dragging", "one two", "one")
	f.press(enter)
	f.tap(x+3, y) // back into the field
	f.type_("!")
	want("a click", "one! two", "one")
}

// desktopKeysIn types into a field of the kit and presses the keys of desktop apps.
func desktopKeysIn(f *fixture, query func() string) {
	f.t.Helper()
	host := &desk{Host: f.front().host, area: f.front().area}
	f.front().host = host
	want := func(what, text, copied string) {
		f.t.Helper()
		if got := query(); got != text || host.copied != copied {
			f.t.Errorf("%s: text %q, want %q, copied %q, want %q", what, got, text, host.copied, copied)
		}
	}
	f.type_("one two")
	f.press(ctrl('c'))
	want("copying nothing", "one two", "")
	f.press(ctrl('a'), ctrl('c'))
	want("copying", "one two", "one two")
	f.press(ctrl('v'), ctrl('v'))
	want("pasting over it and behind it", "one twoone two", "one two")
	host.copied = ""
	f.press(ctrl('a'), ctrl('x'))
	want("cutting", "", "one twoone two")
	f.press(ctrl('z'))
	want("undoing", "one twoone two", "one twoone two")
	f.press(ctrl('y'))
	want("redoing", "", "one twoone two")
	host.copied = "from elsewhere"
	f.press(ctrl('v'))
	want("pasting what another program copied", "from elsewhere", "from elsewhere")
	x, y := f.at("from elsewhere")
	f.tap(x+4, y)
	f.type_("!")
	want("a click", "from! elsewhere", "from elsewhere")
}

func TestDesktopKeysInFieldsOfTheKit(t *testing.T) {
	for name, field := range map[string]func(t *testing.T) (*fixture, func() string){
		"filter of the files": func(t *testing.T) (*fixture, func() string) {
			f := opened(t, 100, 24, demo())
			f.type_("/")
			return f, func() string { return f.fieldText(0) }
		},
		"filter of the folders to move to": func(t *testing.T) (*fixture, func() string) {
			f := opened(t, 100, 24, demo())
			f.click(mainGo)
			f.press(tea.Key{Code: tea.KeySpace, Text: " "})
			f.area.startPick(f.area.at.selected())
			f.type_("/")
			return f, func() string { return f.fieldText(0) }
		},
		"filter of the matches": func(t *testing.T) (*fixture, func() string) {
			d := demo()
			d.matches = api.FileMatches{Matches: []api.FileMatch{{Path: mainGo, Kind: api.FileKindFile, Line: 1, Text: "needle"}}}
			f := opened(t, 100, 24, d)
			f.more("Find text")
			f.type_("needle")
			f.press(enter)
			f.type_("/")
			return f, func() string { return f.area.at.grep.list.Query() }
		},
		"search in an open file": func(t *testing.T) (*fixture, func() string) {
			d := demo()
			d.files[key(d.root, mainGo)] = text("package main\n")
			f := opened(t, 100, 24, d)
			f.open(mainGo)
			f.press(ctrl('f'))
			return f, func() string { return f.file().doc.view.Query() }
		},
	} {
		t.Run(name, func(t *testing.T) {
			f, query := field(t)
			desktopKeysIn(f, query)
		})
	}
}

// fieldText reads a search box off the screen, for parts of the kit that do not tell what it holds. below counts the
// rows after the one with the magnifier.
func (f *fixture) fieldText(below int) string {
	f.t.Helper()
	screen := f.screen()
	// The frame of a focused search is heavy.
	for i, line := range screen {
		screen[i] = strings.ReplaceAll(line, "┃", "│")
	}
	for y, line := range screen {
		before, _, found := strings.Cut(line, "⌕ ")
		if found && strings.HasSuffix(before, "│ ") && y+below < len(screen) {
			// The text of the field starts in the column of the magnifier, or behind it.
			text := string([]rune(screen[y+below])[utf8.RuneCountInString(before):])
			text = strings.TrimPrefix(strings.TrimSpace(text), "⌕ ")
			text, _, _ = strings.Cut(text, "no matches")
			text, _, _ = strings.Cut(text, "│")
			if text = strings.TrimSpace(text); text == "Search…" || text == "Replace with…" {
				return "" // the hint of an empty field
			}
			return text
		}
	}
	f.t.Fatalf("no search box\n%s", strings.Join(screen, "\n"))
	return ""
}

func TestDesktopKeysInSearchAndReplace(t *testing.T) {
	for below, field := range []string{"search", "replace"} {
		t.Run(field, func(t *testing.T) {
			d := demo()
			d.files[key(d.root, mainGo)] = text("one\n")
			f := editing(t, 100, 24, d, mainGo)
			f.press(ctrl('f'))
			if field == "replace" {
				f.press(tea.Key{Code: tea.KeyTab})
			}
			desktopKeysIn(f, func() string { return f.fieldText(3 * below) }) // each field has a frame of three rows
			if got := f.text(); got != "one\n" {
				t.Errorf("the text became %q", got)
			}
		})
	}
}

func TestTheSearchTakesNoMoreThanTheServer(t *testing.T) {
	f := opened(t, 100, 24, demo())
	f.more("Find text")
	f.send(tea.PasteMsg{Content: strings.Repeat("x", maxQuery+1)})
	f.type_("y")
	if got := f.area.at.grep.input.String(); got != strings.Repeat("x", maxQuery) {
		t.Errorf("%d characters", len(got))
	}
}
