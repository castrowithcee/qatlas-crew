package files

import (
	"errors"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/line"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// maxQuery is the longest text to search for, in runes.
const maxQuery = 200

// textLabel is before the text to search for, in the first row.
const textHint = "text in the files below this folder"

// grep is a search of the contents of the files below a folder.
type grep struct {
	dir     []string
	input   line.Line
	typing  bool
	query   string // the one the matches are for
	running bool
	root    string
	matches []api.FileMatch
	list    *tui.List
}

// find asks for the names the browser wants.
func (a *Area) find(p *place, s tui.FileSearch) {
	p.finding = true
	req := api.FilesSearch{FilesAt: p.at(strings.Join(s.Dir, "/")), Query: s.Query}
	browser := p.browser
	ask(a, api.MethodFilesFind, req, func(res api.FileMatches, err error) {
		if p.browser != browser {
			return
		}
		var current bool
		if err != nil {
			current = browser.SetSearchError(s, errors.New(reason(err)))
		} else {
			current, _ = browser.SetMatches(s, found(res))
		}
		p.finding = p.finding && !current
	})
}

var kinds = map[string]tui.FileKind{api.FileKindDir: tui.FileDir, api.FileKindLink: tui.FileLink}

var ends = map[string]tui.FileSearchEnd{
	api.SearchEntries: tui.FileSearchEntryLimit, api.SearchTime: tui.FileSearchTimeLimit,
	api.SearchMatches: tui.FileSearchMatchLimit, api.SearchCanceled: tui.FileSearchCanceled,
}

func found(res api.FileMatches) tui.FileFound {
	out := tui.FileFound{End: ends[res.End], Limit: res.Limit}
	for _, m := range res.Matches {
		out.Matches = append(out.Matches, tui.FileMatch{
			Path: strings.Split(m.Path, "/"), Kind: kinds[m.Kind], Hidden: m.Hidden, Mark: fileMark(m.Mark, m.Kind == api.FileKindDir),
		})
	}
	return out
}

func (a *Area) newGrep(dir []string) *grep {
	list, err := tui.NewList(tui.ListSpec{
		Columns: []tui.Column{{Title: textColumnMatch}, {Title: textColumnText, Optional: true, Dimmed: true}},
		Keys: tui.ListKeys{
			Up: keyUp, Down: keyDown, PageUp: keyPageUp, PageDown: keyPageDown, First: keyFirst, Last: keyLast,
			Left: keyLeft, Right: keyRight, Enter: keyEnter, Search: tui.ActionSearch, Back: tui.ActionBack,
		},
		Empty: textNoMatch,
	}, a.keys, a.text)
	if err != nil {
		panic("the list of matches: " + err.Error())
	}
	list.SetFocused(true)
	list.SetEmpty("")
	return &grep{dir: dir, input: line.Line{Max: maxQuery}, typing: true, list: list}
}

// inSearch lets the left button put the cursor into the text to search for and select there, and reports whether it did.
func (a *Area) inSearch(p *place, g ui.Gesture) bool {
	_, y := g.Origin()
	if p.grep == nil || y < a.searchBox.Y || y >= a.searchBox.Y+a.searchBox.Height {
		return false
	}
	x, _, _ := look.SearchText(a.iconStyles(), a.searchBox.Width, a.searchBox.Height)
	if !ui.LineGesture(&p.grep.input, g, x, look.FieldWidth) {
		return false
	}
	p.grep.typing = true
	return true
}

// run searches for what was typed.
func (a *Area) run(p *place) {
	g := p.grep
	if g.input.String() == "" {
		return
	}
	g.query, g.typing, g.running, g.matches = g.input.String(), false, true, nil
	_ = g.list.SetItems(nil)
	g.list.SetEmpty("Searching…")
	g.list.SetNote("", false)
	query := g.query
	req := api.FilesSearch{FilesAt: p.at(strings.Join(g.dir, "/")), Query: query}
	ask(a, api.MethodFilesGrep, req, func(res api.FileMatches, err error) {
		if p.grep == g && g.query == query {
			a.grepped(g, res, err)
		}
	})
}

func (a *Area) grepped(g *grep, res api.FileMatches, err error) {
	g.running = false
	if err != nil {
		g.list.SetEmpty(tui.Escape("The search failed: " + reason(err)))
		return
	}
	g.root, g.matches = res.Root, res.Matches
	items := make([]tui.ListItem, len(res.Matches))
	for i, m := range res.Matches {
		text := strings.TrimSpace(strings.ReplaceAll(m.Text, "\t", " "))
		items[i] = tui.ListItem{ID: tui.ItemID(strconv.Itoa(i)), Cells: []string{m.Path + ":" + strconv.Itoa(m.Line), text}}
	}
	_ = g.list.SetItems(items)
	g.list.SetEmpty(a.text.Lookup(textNoMatch))
	if res.End != "" {
		g.list.SetNote(a.endNote(res), true)
	}
}

func (a *Area) endNote(res api.FileMatches) string {
	switch ends[res.End] {
	case tui.FileSearchEntryLimit:
		return a.text.Lookup(tui.TextFileSearchEntries, res.Limit)
	case tui.FileSearchTimeLimit:
		return a.text.Lookup(tui.TextFileSearchTime, res.Limit)
	case tui.FileSearchMatchLimit:
		return a.text.Lookup(tui.TextFileSearchMatches, res.Limit)
	case tui.FileSearchCanceled:
		return a.text.Lookup(tui.TextFileSearchCanceled)
	}
	return a.text.Lookup(tui.TextFileSearchStopped)
}

// hasText implements textArea.
func (a *Area) hasText() bool { return a.at.grep != nil && a.at.grep.query != "" }

// scrollRow implements textArea.
func (a *Area) scrollRow(step int) { a.at.grep.list.Wheel(step) }

// openMatch opens the file of a match at its line.
func (a *Area) openMatch(p *place, id tui.ItemID) {
	i, err := strconv.Atoi(string(id))
	if g := p.grep; err == nil && i >= 0 && i < len(g.matches) {
		m := g.matches[i]
		a.openFile(g.root, m.Path, ui.FileSpot{Line: m.Line, Query: g.query})
	}
}
