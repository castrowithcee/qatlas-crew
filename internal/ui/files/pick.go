package files

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The keys of the choice of a folder.
const barMoveHere = "h"

// picker is the choice of the folder entries are moved to: a list of the folders below the root.
type picker struct {
	batch   batch
	browser *tui.FileBrowser
	finding bool // a search for folders is under way
}

func (pk *picker) footButtons() []look.Action {
	if pk.choosing() {
		return []look.Action{{Key: "esc", Label: "Done", Active: true}}
	}
	if pk.browser.Input() == tui.InputText {
		return confirm("Apply")
	}
	if pk.browser.Searching() {
		return []look.Action{{Key: "esc", Label: "Back"}, {Key: "enter", Label: "Open", Active: true}}
	}
	return []look.Action{{Key: "esc", Label: "Cancel"}, {Key: barMoveHere, Label: "Move here", Active: true}}
}

// startPick asks where to move the entries of b.
func (a *Area) startPick(b batch) {
	if !a.usable(b) {
		return
	}
	pk := &picker{batch: b, browser: a.newBrowser(b.root, nil)}
	b.place.pick = pk
	if res := pk.browser.Load(b.dir); res.Load != nil {
		a.pickList(pk, *res.Load, pickPart{})
	}
}

// pickPart is how far a folder of the choice is read.
type pickPart struct {
	offset      int
	got         []api.FileEntry
	sudo, fresh bool // as in fetch
}

// pickList reads the folders of the folder load asks for, in its parts. The user has just opened it, so sudo may be
// asked for.
func (a *Area) pickList(pk *picker, load tui.FileLoad, part pickPart) {
	p := pk.batch.place
	at := api.FilesAt{Space: p.space, Root: pk.batch.root, Path: strings.Join(load.Dir, "/")}
	ask(a, api.MethodFilesList, api.FilesList{FilesAt: at, Offset: part.offset, Sudo: part.sudo}, func(res api.FileList, err error) {
		switch {
		case p.pick != pk:
		case !part.sudo && codeOf(err) == api.CodeNoRights, !part.fresh && codeOf(err) == api.CodeSudoClosed:
			a.pickWithSudo(pk, load, err)
		case err != nil:
			pk.browser.SetError(load, errors.New(reason(err)))
		case res.Next > 0:
			part.offset, part.got = res.Next, append(part.got, res.Entries...)
			a.pickList(pk, load, part)
		default:
			_, _ = pk.browser.SetEntries(load, names{}.convert(pk.folders(load.Dir, append(part.got, res.Entries...)), marks{}, a.switches().ShowGit))
		}
	})
}

func (a *Area) pickWithSudo(pk *picker, load tui.FileLoad, err error) {
	if codeOf(err) == api.CodeSudoClosed {
		a.client.Sudo.Open = false
	}
	failed := func(why string) { pk.browser.SetError(load, errors.New(cmp.Or(why, reason(err)))) }
	a.host.WithSudo(ui.Unlock{
		About: "Folder: " + under(pk.batch.root, keyOf(load.Dir)), Verb: "Open",
		Wanted: func() bool { return a.shown && pk.batch.place.pick == pk },
		Run:    func(fresh bool) { a.pickList(pk, load, pickPart{sudo: true, fresh: fresh}) },
		Fail:   failed,
	})
}

// folders are those of dir that the entries can be moved into: none of them themselves.
func (pk *picker) folders(dir []string, entries []api.FileEntry) (out []api.FileEntry) {
	moved := pk.batch.paths()
	for _, e := range entries {
		if e.Kind == api.FileKindDir && !slices.Contains(moved, entryPath(dir, e.Name)) {
			out = append(out, e)
		}
	}
	return out
}

// pickFind asks for the folders below the shown one that the browser wants.
func (a *Area) pickFind(pk *picker, s tui.FileSearch) {
	pk.finding = true
	p := pk.batch.place
	at := api.FilesAt{Space: p.space, Root: pk.batch.root, Path: keyOf(s.Dir)}
	ask(a, api.MethodFilesFind, api.FilesSearch{FilesAt: at, Query: s.Query}, func(res api.FileMatches, err error) {
		if p.pick != pk {
			return
		}
		var current bool
		if err != nil {
			current = pk.browser.SetSearchError(s, errors.New(reason(err)))
		} else {
			res.Matches = pk.targets(res.Matches)
			current, _ = pk.browser.SetMatches(s, found(res))
		}
		pk.finding = pk.finding && !current
	})
}

// targets are the matches that the entries can be moved into: folders, but none of the entries and nothing in them.
func (pk *picker) targets(matches []api.FileMatch) (out []api.FileMatch) {
	moved := pk.batch.paths()
	for _, m := range matches {
		if m.Kind == api.FileKindDir && !slices.ContainsFunc(moved, func(path string) bool { return m.Path == path || below(m.Path, path) }) {
			out = append(out, m)
		}
	}
	return out
}

// closePick ends the choice, and a search in it.
func (a *Area) closePick(p *place) {
	if p.pick.finding {
		a.cancelSearch()
	}
	p.pick = nil
}

func (a *Area) pickKey(p *place, msg tea.KeyPressMsg) {
	pk := p.pick
	typing, searching := pk.browser.Input() == tui.InputText, pk.browser.Searching()
	back := !typing && a.keys.Is(msg, tui.ActionBack, tui.InputNavigation)
	switch {
	case pk.choosing():
		pk.browser.Update(msg)
	case back && !searching:
		a.closePick(p)
	case !typing && !searching && msg.String() == barMoveHere:
		a.moveHere(p, pk)
	case !typing && (msg.Keystroke() == "space" || msg.String() == barMoveHere):
		// Folders are not selected here, and while matches show it is not clear which folder is meant.
	default:
		var match []string
		if a.keys.Is(msg, keyEnter, pk.browser.Input()) {
			match = pk.match()
		}
		a.pickDo(pk, match, func() tui.FileResult {
			res, _ := pk.browser.Update(msg)
			if back {
				pk.browser.Act(tui.ActionBack) // the text of the search goes too
			}
			return res
		})
	}
}

// choosing reports that the list of the columns is open, which takes the keys.
func (pk *picker) choosing() bool { return (&place{browser: pk.browser}).choosing() }

// match is the path of the marked match.
func (pk *picker) match() []string { return (&place{browser: pk.browser}).match() }

// pickDo lets the browser do something and does what it asks for then. match is the one that may be opened by that:
// the browser would show the folder it lies in.
func (a *Area) pickDo(pk *picker, match []string, do func() tui.FileResult) {
	b := pk.browser
	searched, dir := b.Searching(), b.Dir()
	res := do()
	if searched && !b.Searching() && pk.finding {
		pk.finding = false
		a.cancelSearch()
	}
	if match != nil && res.Load != nil && len(res.Load.Dir) >= len(dir) {
		res = b.Load(match)
	}
	switch {
	case res.Load != nil:
		a.pickList(pk, *res.Load, pickPart{})
	case res.Search != nil:
		a.pickFind(pk, *res.Search)
	}
}

func (a *Area) pickPaste(pk *picker, text string) {
	a.pickDo(pk, nil, func() (res tui.FileResult) {
		pk.browser.Paste(text)
		if search, ok := pk.browser.TakeSearch(); ok {
			res.Search = &search
		}
		return res
	})
}

func (a *Area) pickClick(p *place, r tui.MouseResult) {
	if strings.HasPrefix(r.Item, boxTarget) {
		return
	}
	pk := p.pick
	var match []string
	if r.Double && pk.browser.Searching() {
		(&place{browser: pk.browser}).markRow(r.Item) // so that it is the match opened
		match = pk.match()
	}
	a.pickDo(pk, match, func() tui.FileResult { return clickBrowser(pk.browser, r) })
}

func (a *Area) moveHere(p *place, pk *picker) {
	a.closePick(p)
	into := keyOf(pk.browser.Dir())
	if !slices.ContainsFunc(pk.batch.paths(), func(path string) bool { return parentKey(path) != into }) {
		a.tell(p, "They are in that folder already.")
		return
	}
	a.moveMany(pk.batch, into, false)
}

func (a *Area) viewPick(g *page, pk *picker) {
	a.headed(g, a.headButtons(), func(room int) (string, []tui.Target) {
		what := fmt.Sprintf("Move %d entries to", len(pk.batch.entries))
		if len(pk.batch.entries) == 1 {
			what = "Move " + tui.Escape(pk.batch.entries[0].name) + " to"
		}
		return a.styles.Render(tui.StyleTitle, a.styles.Truncate(what, room)), nil
	})
	view, targets := a.entries(&place{browser: pk.browser}, g.width, g.room())
	g.body(look.Unbarred(a.styles, view), targets)
}
