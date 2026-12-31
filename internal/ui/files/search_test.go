package files

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func TestSearchNames(t *testing.T) {
	d := demo()
	d.matches = api.FileMatches{
		Matches: []api.FileMatch{{Path: "docs/guide.md", Kind: api.FileKindFile}},
		End:     api.SearchMatches, Limit: 1,
	}
	f := opened(t, 90, 20, d)
	f.click("Find")
	f.requests()
	f.type_("gui")
	if got := f.requests(); !slices.Contains(got, api.MethodFilesFind) {
		t.Errorf("asked %v", got)
	}
	f.see("docs/guide.md", "Only the first 1 matches are shown.")
	f.snapshot("find_name")
	f.refresh()
	f.see("docs/guide.md")
	f.open("docs/guide.md")
	f.see("⟨ Source") // formatted, as Markdown opens

	f.listed()
	f.click("Find")
	f.type_("gui")
	f.press(esc) // leaves the matches and opens nothing
	f.gone("⟨ Source")
}

func TestSearchContents(t *testing.T) {
	d := demo()
	body := strings.Repeat("filler\n", 40) + "the needle here\n" + strings.Repeat("filler\n", 40)
	d.files[key(d.root, "main.go")] = text(body)
	d.matches = api.FileMatches{
		Matches: []api.FileMatch{{Path: "main.go", Kind: api.FileKindFile, Line: 41, Text: "\tthe needle here"}},
		End:     api.SearchTime, Limit: 10,
	}
	f := opened(t, 90, 20, d)
	f.more("Find text")
	f.type_("needlx")
	f.press(tea.Key{Code: tea.KeyBackspace})
	f.type_("e")
	f.click("Search")
	f.see("main.go:41", "the needle here", "Stopped after 10 seconds, more may exist.")
	f.snapshot("find_text")
	f.refresh()
	f.open("main.go:41")
	f.see("the needle here", "match 1/1", " 41 ")
	f.press(esc) // clears the search of the text
	f.gone("match 1/1")
	f.listed()
	f.see("main.go:41")
	f.press(enter) // finds it again in the same tab
	f.see("match 1/1")
	if len(f.opened) != 1 {
		t.Errorf("%d tabs for one file", len(f.opened))
	}
	f.listed()
	f.press(esc)
	f.see("Find")
}

func TestStopAndEmptySearch(t *testing.T) {
	d := demo()
	f := opened(t, 90, 20, d)
	f.more("Find text")
	f.send(tea.PasteMsg{Content: "no\x1bthing"})
	f.requests()
	f.press(enter)
	f.see("No match.")

	f.click("New search")
	f.type_("x")
	f.send(tea.KeyPressMsg(enter)) // the answer is not taken in yet
	f.see("Searching…")
	f.server.Requests()
	f.click("Stop")
	f.click("‹ Files")
	f.see("Find")
}

func TestEscapeGivesTheKeyboardBackAtLast(t *testing.T) {
	f := opened(t, 90, 20, demo())
	f.open("main.go")
	f.requests()
	f.press(esc)
	f.press(tea.Key{Code: 'x', Text: "x"})
	if got := f.requests(); !slices.Contains(got, api.MethodPaneKey) {
		t.Errorf("the terminal got no key: %v", got)
	}
}

func TestFindNameStartsAnewAndTakesAPaste(t *testing.T) {
	d := demo()
	d.matches = api.FileMatches{Matches: []api.FileMatch{{Path: "docs/guide.md", Kind: api.FileKindFile}}}
	f := opened(t, 90, 20, d)
	f.click("Find")
	f.type_("old")
	f.press(esc, esc) // while typing the bar offers only what applies to the filter
	f.click("Find")
	f.requests()
	f.send(tea.PasteMsg{Content: "guide"})
	if got := f.requests(); !slices.Equal(got, []string{api.MethodFilesFind}) {
		t.Errorf("a paste asked %v", got)
	}
	f.see("*guide", "docs/guide.md")
	f.gone("*old")
}

func TestLongSearchTextStaysInItsRow(t *testing.T) {
	f := opened(t, 90, 20, demo())
	f.more("Find text")
	f.type_(strings.Repeat("abcdefghij", 15))
	f.press(tea.Key{Code: tea.KeyHome})
	for _, line := range f.screen() {
		if strings.Contains(line, "⌕ ") {
			if !strings.Contains(line, "⌕ abc") {
				t.Errorf("row %q", line)
			}
			return
		}
	}
	t.Error("no row of the search")
}
