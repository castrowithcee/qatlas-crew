package files

import (
	"encoding/json"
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
		return "the server there is too old, update it"
	}
	return reason(err)
}

// answeredSeveral takes the choices about several entries, and passes on what is none.
func (a *Area) answeredSeveral(msg tea.Msg) {
	switch msg := msg.(type) {
	case selectionMsg:
		a.selectionChoice(msg)
	case removeManyMsg:
		a.removeMany(msg.batch, msg.all)
	case replaceMsg:
		a.moveMany(msg.batch, msg.into, true)
	default:
		a.colored(msg)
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
	lines := []string{fmt.Sprintf("Delete %d entries?", len(b.entries))}
	if len(b.entries) == 1 {
		lines = []string{"Delete " + b.entries[0].name + "?"}
	}
	held := sum.Files+sum.Folders > 0 || sum.More
	if held {
		more := ""
		if sum.More {
			more = "more than "
		}
		lines = append(lines, fmt.Sprintf("Folders hold %s%d files and %d folders.", more, sum.Files, sum.Folders))
	}
	if slices.ContainsFunc(b.entries, func(e batched) bool { return e.kind == api.FileKindLink }) {
		lines = append(lines, "Of a link only the link is removed.")
	}
	if a.dirtyUnder(b.root, b.paths()) {
		lines = append(lines, "Unsaved changes are lost with it.")
	}
	if out := b.leftOut(); out != "" {
		lines = append(lines, out)
	}
	a.host.Ask(ui.Question{Title: "Delete?", Lines: lines, Choices: []ui.Choice{
		{Label: "Delete", Msg: removeManyMsg{b, held}}, {Label: "Cancel"},
	}})
}

func (a *Area) dirtyUnder(root string, paths []string) bool {
	return slices.ContainsFunc(paths, func(path string) bool {
		return slices.ContainsFunc(a.under(root, path), (*buffer).dirty)
	})
}

// callMany sends a change of several entries, also while the area is off the screen.
func callMany[T any](a *Area, b batch, method string, params any, done func(T)) {
	a.client.Call(method, params, func(res json.RawMessage, err error) {
		var out T
		if err == nil {
			err = json.Unmarshal(res, &out)
		}
		if err != nil {
			a.tell(b.place, "Could not do that: "+manyFailure(err)+".")
			return
		}
		a.tell(b.place, "")
		done(out)
		a.refresh(b.place)
	})
}

func (a *Area) removeMany(b batch, all bool) {
	b.place.unselect()
	req := api.FilesRemoveMany{FilesAt: api.FilesAt{Root: b.root}, Paths: b.paths(), All: all}
	callMany(a, b, api.MethodFilesRemoveMany, req, func(res api.FilesRemoved) {
		var failed []string
		var filled []batched // meanwhile
		for _, e := range res.Entries {
			switch e.Status {
			case api.FileGone:
				for _, buf := range a.under(b.root, e.Path) {
					a.discard(buf)
				}
				a.client.Send(api.MethodDraftDrop, api.FilesAt{Root: b.root, Path: e.Path})
			case api.FileNotEmpty:
				if i := slices.IndexFunc(b.entries, func(x batched) bool { return b.path(x.name) == e.Path }); i >= 0 {
					filled = append(filled, b.entries[i])
				}
			default:
				failed = append(failed, e.Path+": "+e.Reason)
			}
		}
		switch {
		case len(filled) > 0 && len(failed) == 0 && a.shown:
			again := b
			again.entries, again.unnamed, again.linked = filled, 0, 0
			a.askRemoveMany(again)
		case len(filled)+len(failed) > 0: // one question or report at a time
			for _, e := range filled {
				failed = append(failed, b.path(e.name)+": the folder is not empty")
			}
			a.report(b.place, "Not deleted", failed)
		}
	})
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
	req := api.FilesMove{FilesAt: api.FilesAt{Root: b.root}, Paths: b.paths(), Into: into, Replace: replace}
	callMany(a, b, api.MethodFilesMove, req, func(res api.FilesMoved) {
		var failed, there []string
		var again []batched
		var apart []api.FilesAt // on another file system
		for _, e := range res.Entries {
			switch e.Status {
			case api.FileMoved:
				a.entryMoved(b.root, e, replace)
				if e.Reason != "" {
					failed = append(failed, e.Path+": "+e.Reason)
				}
			case api.FileExists:
				if i := slices.IndexFunc(b.entries, func(x batched) bool { return b.path(x.name) == e.Path }); i >= 0 {
					again = append(again, b.entries[i])
					there = append(there, path.Base(b.entries[i].name))
				}
			case api.FileApart:
				apart = append(apart, api.FilesAt{Space: b.place.space, Root: res.Root, Path: e.Path})
			default:
				failed = append(failed, e.Path+": "+e.Reason)
			}
		}
		a.host.MoveFiles(apart, api.FilesAt{Root: res.Root, Path: into})
		switch {
		case len(again) > 0 && a.shown:
			a.askReplace(b, again, into, there, failed)
		case len(again)+len(failed) > 0:
			for _, e := range again {
				failed = append(failed, b.path(e.name)+": the name is taken there")
			}
			a.report(b.place, "Not moved", failed)
		}
	})
}

// entryMoved takes the buffers along; what was replaced is gone.
func (a *Area) entryMoved(root string, e api.EntryMoved, replaced bool) {
	if e.To == "" || e.To == e.Path {
		return
	}
	if replaced {
		for _, buf := range a.under(root, e.To) {
			a.discard(buf)
		}
	}
	a.moved(root, e.Path, e.To)
}

func whichFolder(path string) string {
	if path == "" {
		return "the top folder"
	}
	return "the folder " + path
}

func (a *Area) askReplace(b batch, again []batched, into string, there, failed []string) {
	lines := append([]string{"Already in " + whichFolder(into) + ":"}, shortened(there)...)
	var targets []string
	for _, name := range there {
		targets = append(targets, strings.TrimPrefix(into+"/"+name, "/"))
	}
	if a.dirtyUnder(b.root, targets) {
		lines = append(lines, "Unsaved changes of them are lost.")
	}
	if len(failed) > 0 {
		lines = append(append(lines, "Not moved:"), shortened(failed)...)
	}
	rest := b
	rest.entries, rest.unnamed, rest.linked = again, 0, 0
	a.host.Ask(ui.Question{Title: "Replace?", Lines: lines, Choices: []ui.Choice{
		{Label: "Replace", Msg: replaceMsg{rest, into}}, {Label: "Skip"},
	}})
}
