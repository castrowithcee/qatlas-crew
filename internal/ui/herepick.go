package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	ownPickWidth  = 72
	ownPickHeight = 24

	// The rows of the window that are no entries. No name is like these.
	pickTake  = "/"
	pickAbove = "../"
)

// ownPick is the window with the files of this machine, for where the system shows no dialog: to mark some of them, or
// to choose a folder.
type ownPick struct {
	pathPick
	marked []string // absolute
	take   func(*Model, []string)
}

// ownPicker asks for a folder to download to, or for files and folders to upload. what is said below them.
func (m *Model) ownPicker(title, what string, folder bool, take func(*Model, []string)) *searchList {
	p := &ownPick{pathPick: pathPick{folders: folder}, take: take}
	label, help := "Upload", "Type a path, tab completes it. Space marks an entry, also a folder."
	if folder {
		label, help = "Download here", "Type a path, tab completes it."
	}
	p.list = &searchList{title: title, hint: "Path", width: ownPickWidth, height: ownPickHeight, under: m.pop,
		input: newRenaming("~/"), complete: p.complete, opens: true, below: []string{what, help},
		rows: func(*Model, []string, int, int) []listRow { return p.shown() }}
	if !folder {
		p.list.mark = p.mark
	}
	if name := m.here().Name; name != "" {
		p.list.below = append(p.list.below, "Crew runs on "+clean(name, false)+", so these are its files. For the files of the "+
			"computer you sit at, run qcrew there and add this machine.")
	}
	p.list.buttons = []listButton{
		{key: "enter", main: true, run: func(m *Model, _ *searchList, id string) { p.choose(m, id) }},
		{key: "ctrl+enter", label: label, main: true, free: true, run: func(m *Model, _ *searchList, _ string) { p.finish(m) }},
		{label: "Cancel", free: true, run: func(m *Model, s *searchList, _ string) { s.close(m) }},
	}
	return p.list
}

// at is the path of an entry of the shown folder.
func (p *ownPick) at(entry string) string {
	dir, _ := p.split()
	return filepath.Join(expandHome(dir), strings.TrimSuffix(entry, "/"))
}

func (p *ownPick) shown() (out []listRow) {
	quiet := look.Current().Quiet
	if dir, name := p.split(); name == "" {
		full := expandHome(dir)
		switch {
		case p.folders && full != "":
			out = append(out, listRow{id: pickTake, spans: []span{{text: " Download into this folder"}}})
		case p.folders:
		case len(p.marked) == 0: // it keeps the place of the row below
			out = append(out, listRow{spans: []span{{" Nothing marked yet", quiet}}})
		default:
			out = append(out, listRow{id: pickTake, head: true, spans: []span{{text: " Upload " + counted(len(p.marked), "entry", "entries")}}})
		}
		if full != "" && filepath.Dir(full) != full {
			out = append(out, listRow{id: pickAbove, head: true, spans: []span{{" " + pickAbove, look.Current().Accent}}})
		}
	}
	return append(out, p.rows(func(entry string) string {
		switch {
		case p.folders:
			return ""
		case slices.Contains(p.marked, p.at(entry)):
			return "■ "
		}
		return "□ "
	})...)
}

// mark marks an entry or takes that back. A space that is typed may also go on a name.
func (p *ownPick) mark(m *Model, id string, typed bool) bool {
	if _, name := p.split(); id == "" || id == pickTake || id == pickAbove ||
		typed && slices.ContainsFunc(p.all, func(e string) bool { return strings.HasPrefix(e, name+" ") }) {
		return false
	}
	full := p.at(id)
	if i := slices.Index(p.marked, full); i >= 0 {
		p.marked = slices.Delete(p.marked, i, i+1)
	} else {
		p.marked = append(p.marked, full)
	}
	p.list.buttons[1].label = markedLabel("Upload", len(p.marked))
	m.relayout()
	return true
}

// choose opens a folder, marks a file or is done.
func (p *ownPick) choose(m *Model, id string) {
	dir, _ := p.split()
	switch {
	case id == pickTake:
		p.finish(m)
	case id == pickAbove:
		up := shortPath(filepath.Dir(expandHome(dir)))
		if !os.IsPathSeparator(up[len(up)-1]) {
			up += "/"
		}
		p.set(m, up)
	case strings.HasSuffix(id, "/"):
		p.set(m, dir+id)
	default:
		p.mark(m, id, false)
	}
}

// into is the folder that is typed, "" if there is none of that name.
func (p *ownPick) into() string {
	dir, name := p.split()
	full := expandHome(dir)
	if full == "" {
		return ""
	}
	full = filepath.Join(full, name)
	if info, err := os.Stat(full); err != nil || !info.IsDir() {
		return ""
	}
	return full
}

func (p *ownPick) finish(m *Model) {
	paths := p.marked
	if p.folders {
		if paths = []string{p.into()}; paths[0] == "" {
			m.hintRefused("There is no such folder")
			return
		}
	}
	if len(paths) == 0 {
		m.hintSay("Mark a file or a folder first")
		return
	}
	p.list.close(m)
	p.take(m, paths)
}
