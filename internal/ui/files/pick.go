package files

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The keys of the choice of a folder.
const barMoveHere = "h"

// picker is the choice of the folder entries are moved to: a list of the folders below the root.
type picker struct {
	batch   batch
	browser *tui.FileBrowser
}

func (pk *picker) footButtons() []look.Action {
	if pk.browser.Input() == tui.InputText {
		return confirm("Apply")
	}
	return []look.Action{{Key: "esc", Label: "Cancel"}, {Key: barMoveHere, Label: "Move here", Active: true}}
}

// startPick asks where to move the entries of b.
func (a *Area) startPick(b batch) {
	if len(b.entries) == 0 {
		a.tell(b.place, "These names cannot be used.")
		return
	}
	pk := &picker{batch: b, browser: a.newBrowser(b.root)}
	b.place.pick = pk
	if res := pk.browser.Load(b.dir); res.Load != nil {
		a.pickList(pk, *res.Load, 0, nil)
	}
}

// pickList reads the folders of the folder load asks for, in its parts.
func (a *Area) pickList(pk *picker, load tui.FileLoad, offset int, got []api.FileEntry) {
	p := pk.batch.place
	at := api.FilesAt{Space: p.space, Root: pk.batch.root, Path: strings.Join(load.Dir, "/")}
	ask(a, api.MethodFilesList, api.FilesList{FilesAt: at, Offset: offset}, func(res api.FileList, err error) {
		switch {
		case p.pick != pk:
		case err != nil:
			pk.browser.SetError(load, errors.New(reason(err)))
		case res.Next > 0:
			a.pickList(pk, load, res.Next, append(got, res.Entries...))
		default:
			_, _ = pk.browser.SetEntries(load, names{}.convert(pk.folders(load.Dir, append(got, res.Entries...)), marks{}))
		}
	})
}

// folders are those of dir that the entries can be moved into: none of them themselves.
func (pk *picker) folders(dir []string, entries []api.FileEntry) (out []api.FileEntry) {
	same := slices.Equal(dir, pk.batch.dir)
	for _, e := range entries {
		moved := same && slices.ContainsFunc(pk.batch.entries, func(x batched) bool { return x.name == e.Name })
		if e.Kind == api.FileKindDir && !moved {
			out = append(out, e)
		}
	}
	return out
}

func (a *Area) pickKey(p *place, msg tea.KeyPressMsg) {
	pk := p.pick
	typing := pk.browser.Input() == tui.InputText
	switch {
	case !typing && a.keys.Is(msg, tui.ActionBack, tui.InputNavigation):
		p.pick = nil
	case !typing && msg.String() == barMoveHere:
		a.moveHere(p, pk)
	case !typing && msg.Keystroke() == "space":
		// Folders are not selected here.
	default:
		if res, _ := pk.browser.Update(msg); res.Load != nil {
			a.pickList(pk, *res.Load, 0, nil)
		}
	}
}

func (a *Area) pickClick(p *place, r tui.MouseResult) {
	if strings.HasPrefix(r.Item, boxTarget) {
		return
	}
	if res, _ := p.pick.browser.Click(r); res.Load != nil {
		a.pickList(p.pick, *res.Load, 0, nil)
	}
}

func (a *Area) moveHere(p *place, pk *picker) {
	p.pick = nil
	into := strings.Join(pk.browser.Dir(), "/")
	if into == strings.Join(pk.batch.dir, "/") {
		a.tell(p, "They are in that folder already.")
		return
	}
	a.moveMany(pk.batch, into, false)
}

func (a *Area) viewPick(g *page, pk *picker) {
	a.headed(g, func(room int) (string, []tui.Target) {
		what := fmt.Sprintf("Move %d entries to", len(pk.batch.entries))
		if len(pk.batch.entries) == 1 {
			what = "Move " + tui.Escape(pk.batch.entries[0].name) + " to"
		}
		return a.styles.Render(tui.StyleTitle, a.styles.Truncate(what, room)), nil
	})
	view, targets := a.entries(&place{browser: pk.browser}, g.width, g.room())
	g.body(look.Unbarred(a.styles, view), targets)
}
