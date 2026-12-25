package ui

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/clipboard"
)

// dropLimit is how long to look for dropped files, which may be on a drive that does not answer.
const dropLimit = 5 * time.Second

// droppedFiles is what a pasted text says about files of this machine. A terminal does not tell a drop from a paste.
type droppedFiles struct {
	from  viewed
	into  api.FilesAt
	paths []string // none if the files are not here
	named bool     // the text can only mean files
}

// dropFiles asks to copy the files that text names, if they are on this machine, into the folder marked of in, or into
// in itself if that is "". Any other text does nothing.
func (m *Model) dropFiles(in api.FilesAt, marked, text string) {
	readings, named := clipboard.DroppedFiles(text, runsInWSL())
	if copied := m.machine.setup.copied; len(readings) == 0 && !named || copied.path && sameText(copied.text, text) {
		return // also for a path copied in qcrew, whose machine is known
	}
	out := droppedFiles{from: m.client, into: in, named: named}
	out.into.Path = path.Join(in.Path, marked)
	here, exists := m.machine.now.ID == machines.Own && !m.alone(), m.exists
	m.later = append(m.later, func() tea.Msg {
		found := make(chan []string, 1)
		go func() { found <- present(readings, exists) }()
		select {
		case out.paths = <-found:
		case <-time.After(dropLimit):
		}
		if here && slices.Contains(out.paths, filepath.FromSlash(folderOf(out.into))) {
			out.into.Path = in.Path // beside the marked folder, not into itself
		}
		return out
	})
}

// present returns the first reading whose files are all there.
func present(readings [][]string, exists func(string) bool) []string {
	for _, paths := range readings {
		if !slices.ContainsFunc(paths, func(p string) bool { return !exists(p) }) {
			return paths
		}
	}
	return nil
}

func onDisk(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func (d droppedFiles) fire(m *Model) {
	switch {
	case !d.from.still() || !m.free():
	case len(d.paths) > 0:
		m.askDropped(d)
	case d.named:
		where := "this computer"
		if v, ok := m.viewOf(machines.Own); ok && !m.alone() {
			where = machineName(v.Machine)
		}
		m.informOver(nil, "Not copied", "These files are not on "+where+", where this qcrew runs.",
			"To copy files of the computer you sit at, start qcrew there and add this machine to it.")
	}
}

func (m *Model) askDropped(d droppedFiles) {
	title, lines := counted(len(d.paths), "", "entries"), []string{}
	if len(d.paths) == 1 {
		title = `"` + m.method.Truncate(clean(filepath.Base(d.paths[0]), false), dialogWidth/2, "…") + `"`
	} else {
		for _, p := range d.paths[:min(len(d.paths), takenShown)] {
			lines = append(lines, clean(filepath.Base(p), false))
		}
		if more := len(d.paths) - takenShown; more > 0 {
			lines = append(lines, "and "+strconv.Itoa(more)+" more")
		}
		lines = append(lines, "")
	}
	to := m.machine.now
	name := machineName(to)
	if m.alone() {
		name = clean(m.side.Host, false)
	}
	m.show(&dialog{
		title: "Copy " + title + "?", lines: append(lines, "Into "+clean(folderOf(d.into), false)+" on "+name+"."),
		buttons: []string{"Copy", "Cancel"},
		lost:    func(m *Model) bool { return m.machine.now.ID != to.ID },
		accept: func(m *Model) {
			for _, from := range byFolder(d.paths) {
				if !m.transfer(m.ownFolder(from.root), transfer.Place{Machine: to.ID, At: d.into}, from.paths) {
					return
				}
			}
		},
	})
}

type inFolder struct {
	root  string
	paths []string
}

// byFolder sorts paths by the folder they are in. Mostly it is one.
func byFolder(paths []string) (out []inFolder) {
	for _, p := range paths {
		dir := filepath.Dir(p)
		i := slices.IndexFunc(out, func(f inFolder) bool { return f.root == dir })
		if i < 0 {
			i, out = len(out), append(out, inFolder{root: dir})
		}
		out[i].paths = append(out[i].paths, filepath.Base(p))
	}
	return out
}

// alone reports that the only machine is another one, as with --remote.
func (m *Model) alone() bool { return m.machine.all == nil && m.side.Host != "" }

// ownFolder is a folder of the machine that qcrew runs on.
func (m *Model) ownFolder(root string) transfer.Place {
	return transfer.Place{Machine: machines.Own, At: api.FilesAt{Root: root}}
}

func (h areaHost) DropFiles(in api.FilesAt, marked, text string) {
	if !h.gone() {
		h.m.dropFiles(in, marked, text)
	}
}
