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
	here := m.machine.now.ID == machines.Own && m.side.Host == ""
	m.later = append(m.later, func() tea.Msg {
		found := make(chan []string, 1)
		go func() { found <- present(readings) }()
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
func present(readings [][]string) []string {
	for _, paths := range readings {
		if !slices.ContainsFunc(paths, func(p string) bool { return !onDisk(p) }) {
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
		m.informOver(nil, "Not copied", "These files are not on "+m.here().name()+", where qcrew runs.",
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
	to := transfer.Place{Machine: m.machine.now.ID, At: d.into}
	if why := m.reach(&to); why != "" {
		m.cannotReach(nil, "Not copied", to, why)
		return
	}
	m.show(&dialog{
		title: "Copy " + title + "?", lines: append(lines, "Into "+clean(folderOf(d.into), false)+" on "+to.Name+"."),
		buttons: []string{"Copy", "Cancel"},
		lost:    func(m *Model) bool { return m.machine.now.ID != to.Machine },
		accept:  func(m *Model) { m.uploadChosen(to, d.paths) },
	})
}

func (h areaHost) DropFiles(in api.FilesAt, marked, text string) {
	if !h.gone() {
		h.m.dropFiles(in, marked, text)
	}
}
