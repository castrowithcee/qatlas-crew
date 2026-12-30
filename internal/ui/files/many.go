package files

import (
	"fmt"
	"path"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// named is how many entries a question or a report names.
const named = 8

type removeManyMsg struct {
	batch batch
	all   bool // a folder goes with all that is in it
}

type replaceMsg struct {
	batch batch
	into  string
}

func manyFailure(err error) string {
	if codeOf(err) == api.CodeUnknownMethod {
		return "the server there is too old"
	}
	return reason(err)
}

// answeredSeveral takes the choices about several entries.
func (a *Area) answeredSeveral(msg tea.Msg) {
	switch msg := msg.(type) {
	case undoMsg:
		a.host.Undo()
	case selectionMsg:
		a.selectionChoice(msg)
	case removeManyMsg:
		a.removeMany(msg.batch, msg.all)
	case packMsg:
		a.packAction(msg)
	case packNamedMsg:
		a.packNamed(msg)
	case replaceMsg:
		a.moveMany(msg.batch, msg.into, true)
	}
}

// askRemoveMany counts what the folders hold, then asks.
func (a *Area) askRemoveMany(b batch) {
	if len(b.entries) == 0 {
		a.tell(b.place, "These names cannot be used.")
		return
	}
	var folders []string
	for _, e := range b.entries {
		if e.kind == api.FileKindDir {
			folders = append(folders, b.path(e.name))
		}
	}
	a.countMany(b, folders, api.FileCount{})
}

func (a *Area) countMany(b batch, folders []string, sum api.FileCount) {
	if len(folders) == 0 {
		a.confirmRemoveMany(b, sum)
		return
	}
	direct(a, api.MethodFilesCount, api.FilesAt{Root: b.root, Path: folders[0]}, func(in api.FileCount, err error) {
		if err != nil && b.sudo { // which counts nothing
			b.uncounted = true
			a.confirmRemoveMany(b, sum)
			return
		}
		if err != nil {
			a.tell(b.place, "Could not read the folder: "+reason(err)+".")
			return
		}
		sum.Files, sum.Folders, sum.More = sum.Files+in.Files, sum.Folders+in.Folders, sum.More || in.More
		a.countMany(b, folders[1:], sum)
	})
}

func (a *Area) confirmRemoveMany(b batch, sum api.FileCount) {
	if !a.shown {
		return
	}
	title, lines := "Delete?", []string{"Delete " + entriesOf(b.entries) + "?"}
	if b.noTrash != "" {
		title, lines = "Delete for good?", b.forGood()
	}
	held := sum.Files+sum.Folders > 0 || sum.More || b.uncounted
	if b.uncounted {
		lines = append(lines, "What a folder holds goes too. Your rights are not enough to count it.")
	} else if held {
		more := ""
		if sum.More {
			more = "more than "
		}
		lines = append(lines, fmt.Sprintf("Folders hold %s%d files and %d folders.", more, sum.Files, sum.Folders))
	}
	if slices.ContainsFunc(b.entries, func(e batched) bool { return e.kind == api.FileKindLink }) {
		lines = append(lines, "Of a link only the link is removed.")
	}
	if out := b.leftOut(); out != "" {
		lines = append(lines, out)
	}
	if len(b.failed) > 0 {
		lines = append(append(lines, "Not deleted:"), shortened(b.failed)...)
	}
	a.host.Ask(ui.Question{Title: title, Lines: lines, Choices: []ui.Choice{
		{Label: "Delete", Msg: removeManyMsg{b, held}}, {Label: "Cancel"},
	}})
}

func (a *Area) removeMany(b batch, all bool) {
	b.place.unselect()
	c := &change[api.EntryRemoved]{area: a, verb: "Delete", root: b.root, paths: b.paths(),
		lacks: func(e api.EntryRemoved) bool { return e.NoRights }}
	c.send = func(which []int, sudo bool, _ string, done func([]api.EntryRemoved, string, error)) {
		req := api.FilesRemoveMany{FilesAt: api.FilesAt{Root: b.root}, Paths: only(c.paths, which), All: all, Sudo: sudo}
		direct(a, api.MethodFilesRemoveMany, req, func(res api.FilesRemoved, err error) { done(res.Entries, "", err) })
	}
	c.done = func(c *change[api.EntryRemoved]) {
		if c.ended(b.place) {
			a.removed(b, c)
			a.refresh(b.place)
		}
	}
	c.start(b.sudo)
}

func (a *Area) removed(b batch, c *change[api.EntryRemoved]) {
	var failed []string
	again := b // what was filled meanwhile
	again.entries, again.unnamed, again.linked, again.failed, again.sudo, again.uncounted = nil, 0, 0, nil, false, false
	for i, e := range c.entries[:min(len(c.entries), len(b.entries))] {
		switch e.Status {
		case api.FileGone:
		case api.FileNotEmpty:
			again.entries, again.sudo = append(again.entries, b.entries[i]), again.sudo || c.rooted[i]
		default:
			failed = append(failed, e.Path+": "+e.Reason)
		}
	}
	failed = c.unhelped(failed)
	switch {
	case len(again.entries) > 0 && len(failed) == 0 && a.shown:
		a.askRemoveMany(again)
	case len(again.entries)+len(failed) > 0: // one question or report at a time
		for _, e := range again.entries {
			failed = append(failed, b.path(e.name)+": the folder is not empty")
		}
		a.report(b.place, "Not deleted", failed)
	}
}

// report names what could not be done.
func (a *Area) report(p *place, title string, lines []string) {
	if !a.shown {
		a.tell(p, title+": "+strings.Join(lines, "; "))
		return
	}
	a.host.Ask(ui.Question{Title: title, Lines: shortened(lines), Choices: []ui.Choice{{Label: "OK"}}})
}

func shortened(lines []string) []string {
	if len(lines) <= named {
		return lines
	}
	return append(slices.Clone(lines[:named]), fmt.Sprintf("and %d more", len(lines)-named))
}

// moveMany moves the entries of b into the folder into and asks before it replaces what is there.
func (a *Area) moveMany(b batch, into string, replace bool) {
	b.place.unselect()
	c := &change[api.EntryMoved]{area: a, verb: "Move", root: b.root, paths: b.paths(),
		lacks: func(e api.EntryMoved) bool { return e.NoRights }}
	c.send = func(which []int, sudo bool, undo string, done func([]api.EntryMoved, string, error)) {
		req := api.FilesMove{FilesAt: api.FilesAt{Root: b.root}, Paths: only(c.paths, which), Into: into, Replace: replace,
			Sudo: sudo, Undo: undo}
		direct(a, api.MethodFilesMove, req, func(res api.FilesMoved, err error) { done(res.Entries, res.Undo, err) })
	}
	c.done = func(c *change[api.EntryMoved]) {
		if c.ended(b.place) {
			a.offerUndo(c.client, c.undo, movedSaid(c.entries, into, replace))
			a.movedMany(b, into, c)
			a.refresh(b.place)
		}
	}
	c.start(b.sudo)
}

// movedMany goes on with what became of the entries of b.
func (a *Area) movedMany(b batch, into string, c *change[api.EntryMoved]) {
	var failed, there []string
	var apart []api.FilesAt // on another file system
	apartSudo := false
	rest := b
	rest.entries, rest.unnamed, rest.linked, rest.sudo = nil, 0, 0, false
	for i, e := range c.entries[:min(len(c.entries), len(b.entries))] {
		switch e.Status {
		case api.FileMoved:
			if e.To != "" {
				a.moved(b.root, e.Path, e.To)
			}
			if e.Reason != "" {
				failed = append(failed, e.Path+": "+e.Reason)
			}
		case api.FileExists:
			rest.entries, rest.sudo = append(rest.entries, b.entries[i]), rest.sudo || c.rooted[i]
			there = append(there, path.Base(b.entries[i].name))
		case api.FileApart:
			apart = append(apart, api.FilesAt{Space: b.place.space, Root: b.root, Path: e.Path})
			apartSudo = apartSudo || c.rooted[i]
		default:
			failed = append(failed, e.Path+": "+e.Reason)
		}
	}
	failed = c.unhelped(failed)
	a.host.MoveFiles(apart, api.FilesAt{Root: b.root, Path: into}, apartSudo)
	switch {
	case len(rest.entries) > 0 && a.shown:
		a.askReplace(rest, into, there, failed)
	case len(rest.entries)+len(failed) > 0:
		for _, e := range rest.entries {
			failed = append(failed, b.path(e.name)+": the name is taken there")
		}
		a.report(b.place, "Not moved", failed)
	}
}

func whichFolder(path string) string {
	if path == "" {
		return "the top folder"
	}
	return "the folder " + path
}

func (a *Area) askReplace(rest batch, into string, there, failed []string) {
	lines := append([]string{"Already in " + whichFolder(into) + ":"}, shortened(there)...)
	if len(failed) > 0 {
		lines = append(append(lines, "Not moved:"), shortened(failed)...)
	}
	a.host.Ask(ui.Question{Title: "Replace?", Lines: lines, Choices: []ui.Choice{
		{Label: "Replace", Msg: replaceMsg{rest, into}}, {Label: "Skip"},
	}})
}
