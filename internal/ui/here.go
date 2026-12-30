package ui

import (
	"cmp"
	"context"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
)

// Here is the machine this client runs on, whose files go to other machines and come from them. The zero value is the
// computer of the user without a desktop.
type Here struct {
	// Name is that of a machine the user may not sit at, "" for the computer of the user.
	Name string
	// Dialog lets the user choose files, or one folder, in a dialog of the system, starting in the folder start or
	// "". It returns absolute paths, none if the user has canceled, and an error if there is no dialog. It ends with
	// ctx. Nil if the system shows none.
	Dialog func(ctx context.Context, title string, folder bool, start string) ([]string, error)
	// Show shows the first of the names that is in the folder dir in the file manager, nil if there is none.
	Show func(dir string, names []string) error
}

const (
	// hereFiles stands for the files of this machine that the client reads and writes itself, in place of the id of a
	// machine. A session of --remote has no server here.
	hereFiles = "."
	// dialogEnd is how long the end waits for a dialog to close.
	dialogEnd = 3 * time.Second
)

// hereState is the dialog of the system, of which there is one at a time.
type hereState struct {
	stop   context.CancelFunc // ends the open dialog, nil if none is
	ended  chan struct{}      // closed once it has closed
	broken bool               // the system could not show one, so the window of qcrew takes its place
}

// close ends the dialog and waits until nothing is left of it.
func (s *hereState) close() {
	if s.stop == nil {
		return
	}
	s.stop()
	select {
	case <-s.ended:
	case <-time.After(dialogEnd):
	}
}

func (m *Model) here() Here {
	if m.side.Here != nil {
		return *m.side.Here
	}
	return Here{}
}

func (h Here) name() string { return cmp.Or(clean(h.Name, false), "this computer") }

// choice is what the user is asked for: files, or a folder.
type choice struct {
	title  string
	folder bool
	start  string                 // where the dialog starts, "" for where the system wants
	own    func(*Model)           // opens the window of qcrew instead
	take   func(*Model, []string) // gets absolute paths
}

// chosenMsg is the answer of a dialog of the system.
type chosenMsg struct {
	choice
	paths []string
	err   error
}

func (c chosenMsg) fire(m *Model) {
	m.hereNow.stop()
	m.hereNow.stop = nil
	switch {
	case c.err != nil:
		if m.hereNow.broken = true; m.free() {
			c.own(m)
		} else { // the user has gone on
			m.hintRefused("The file dialog did not open, try again")
		}
	case len(c.paths) > 0:
		c.take(m, c.paths)
	}
}

// choose asks in the dialog of the system, or in a window where there is none.
func (m *Model) choose(c choice) {
	s, dialog := &m.hereNow, m.here().Dialog
	switch {
	case dialog == nil || s.broken:
		c.own(m)
		return
	case s.stop != nil:
		m.hintSay("The file dialog is open already")
		return
	}
	ctx, stop := context.WithCancel(context.Background())
	ended, answer := make(chan struct{}), make(chan chosenMsg, 1)
	s.stop, s.ended = stop, ended
	go func() { // not as a command, which might never start
		defer close(ended)
		paths, err := dialog(ctx, c.title, c.folder, c.start)
		answer <- chosenMsg{c, paths, err}
	}()
	m.later = append(m.later, func() tea.Msg { return <-answer })
}

// upload copies files of this machine, or with folder one folder, into the folder in of another one.
func (m *Model) upload(machine string, in api.FilesAt, folder bool) {
	to := transfer.Place{Machine: machine, At: in}
	if why := m.reach(&to); why != "" { // before the user has chosen in vain
		m.cannotReach(m.pop, "Not copied", to, why)
		return
	}
	title := "Upload from " + m.here().name() + " to " + to.Name
	take := func(m *Model, paths []string) { m.uploadChosen(to, paths) }
	m.choose(choice{title: title, folder: folder, take: take, own: func(m *Model) {
		m.show(m.ownPicker(title, "Into "+clean(folderOf(in), false)+" on "+to.Name+".", false, take))
	}})
}

// isHere reports that a machine is the one this client runs on.
func (m *Model) isHere(machine string) bool {
	return machine == machines.Own && (m.machine.all != nil || m.side.Host == "")
}

func (m *Model) uploadChosen(to transfer.Place, paths []string) {
	from := hereFiles
	if m.isHere(to.Machine) {
		from = machines.Own // nothing leaves this machine
	}
	all, unfit := transfer.Choose(paths)
	for _, one := range all {
		if !m.transfer(transfer.Place{Machine: from, At: api.FilesAt{Root: one.Root}}, to, one.Paths) {
			return
		}
	}
	if unfit > 0 {
		m.hintRefused(counted(unfit, "entry", "entries") + " cannot be copied: a whole drive, or a name that is not valid text")
	}
}

// download copies entries of one root of a machine into a folder of this one. adjust, unless nil, changes the order,
// and done runs once that begins.
func (m *Model) download(machine string, at []api.FilesAt, adjust func(*transfer.Order), done func(*Model)) {
	from := transfer.Place{Machine: machine, At: api.FilesAt{Root: at[0].Root}}
	if why := m.reach(&from); why != "" {
		m.cannotReach(m.pop, "Not copied", from, why)
		return
	}
	var paths []string
	for _, one := range at {
		paths = append(paths, one.Path)
	}
	what := counted(len(paths), "entry", "entries")
	if len(paths) == 1 {
		what = m.method.Truncate(clean(path.Base(paths[0]), false), dialogWidth/2, "…")
	}
	title := "Download from " + from.Name + " to " + m.here().name()
	take := func(m *Model, into []string) {
		o := transfer.Order{From: from, To: transfer.Place{Machine: hereFiles, At: api.FilesAt{Root: into[0]}}, Paths: paths}
		if adjust != nil {
			adjust(&o)
		}
		if m.order(o) {
			done(m)
		}
	}
	m.choose(choice{title: title, folder: true, start: downloads(), take: take, own: func(m *Model) {
		m.show(m.ownPicker(title, "Choose the folder for "+what+".", true, take))
	}})
}

// downloads is the usual folder for that, "" if there is none.
func downloads() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	dir := filepath.Join(home, "Downloads")
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return ""
	}
	return dir
}

// transferVerb is what a transfer is called, by whether this machine sends or gets the files.
func transferVerb(o transfer.Order) string {
	switch {
	case o.Work == transfer.WorkPack:
		return "Pack"
	case o.Work == transfer.WorkUnpack:
		return "Unpack"
	case o.Move:
		return "Move"
	case o.From.Machine == hereFiles:
		return "Upload"
	case o.To.Machine == hereFiles:
		return "Download"
	}
	return "Copy"
}

// canShow reports that the file manager can show what a transfer has brought here.
func (m *Model) canShow(j transfer.Job) bool {
	return m.here().Show != nil && j.Order.To.Machine == hereFiles && j.State == transfer.Done && j.EntriesDone > 0 && len(j.Names) > 0
}

type shownMsg struct{ err error }

func (s shownMsg) fire(m *Model) {
	if s.err != nil {
		m.hintRefused("The file manager could not show it")
	}
}

func (m *Model) showInFolder(j transfer.Job) {
	show := m.here().Show
	m.later = append(m.later, func() tea.Msg { return shownMsg{show(folderOf(j.Order.To.At), j.Names)} })
}

// Elsewhere implements Host.
func (h areaHost) Elsewhere() string {
	if h.gone() || h.m.isHere(h.view().ID) {
		return ""
	}
	return h.m.here().name()
}

// FoldersApart implements Host.
func (h areaHost) FoldersApart() bool { return h.m.here().Dialog != nil && !h.m.hereNow.broken }

// UploadFiles implements Host.
func (h areaHost) UploadFiles(in api.FilesAt, marked string, folder bool) {
	if h.Elsewhere() != "" {
		in.Path = path.Join(in.Path, marked)
		h.m.upload(h.view().ID, in, folder)
	}
}

// DownloadFiles implements Host.
func (h areaHost) DownloadFiles(at []api.FilesAt, sent tea.Msg) {
	if h.Elsewhere() == "" || len(at) == 0 {
		return
	}
	h.m.download(h.view().ID, at, nil, func(m *Model) {
		if !h.gone() { // the user may have gone to another machine meanwhile
			h.sending(sent)(m)
		}
	})
}

func markedLabel(label string, n int) string {
	if n == 0 {
		return label
	}
	return label + " " + strconv.Itoa(n)
}
