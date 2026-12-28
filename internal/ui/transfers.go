package ui

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	statusTransfers = "transfers"
	// takenShown is how many names a question lists.
	takenShown    = 8
	transfersStop = "Files are still being copied, which stops. What is copied completely stays."
)

// transferState is the copying of files between machines. It belongs to none of them and goes on while the user looks
// at another one.
type transferState struct {
	all    *transfer.Manager
	jobs   []transfer.Job         // as all told last
	states map[int]transfer.State // of the jobs that were followed so far
	given  map[int]bool           // questions with an answer that the jobs do not show yet
	copied *copiedFiles           // what a paste in Files means, nil for nothing
	unseen string                 // says that one went wrong until the user looks at it
	label  string                 // as in the status line
}

// copiedFiles are entries of a machine to paste elsewhere.
type copiedFiles struct {
	machine, root string
	paths         []string
	text          string // what went to the clipboard, "" before the server has told
}

// FilesArrived tells the areas that a transfer to the machine that shows is over, so that its files may have changed.
type FilesArrived struct {
	Root  string           // of what has moved
	Moved []transfer.Moved // entries that have another place now
	Made  string           // the new archive or folder below Root, "" for none
}

func newTransferState() transferState {
	return transferState{all: transfer.New(), states: map[int]transfer.State{}, given: map[int]bool{}}
}

// transferMsg says that a transfer stands differently.
type transferMsg struct{}

func (transferMsg) fire(m *Model) { m.followTransfers() }

// followTransfers takes in how the transfers stand and draws only what that changes.
func (m *Model) followTransfers() {
	s := &m.transfers
	s.jobs = s.all.Jobs()
	for _, j := range s.jobs {
		if j.State != transfer.Asking {
			delete(s.given, j.ID)
		}
		if s.states[j.ID] != j.State {
			s.states[j.ID] = j.State
			if j.State.Over() {
				m.transferEnded(j)
			}
		}
	}
	if label := m.transferLabel(); label != s.label {
		s.label = label
		m.relayout()
	}
	if m.transfersShow() {
		m.relayout()
	}
}

func (m *Model) transfersShow() bool {
	_, ok := m.pop.(*transferWindow)
	return ok
}

// transferEnded says how a transfer went, and has the files that show read again.
func (m *Model) transferEnded(j transfer.Job) {
	here := j.Order.To.Machine == m.machine.now.ID
	if (here || j.Order.To.Machine == hereFiles && m.machine.now.ID == machines.Own) && !m.away() {
		root := j.Order.From.At.Root
		if j.Made != "" {
			root = j.MadeRoot
		}
		m.broadcast(FilesArrived{Root: root, Moved: j.Moved, Made: j.Made})
	}
	if j.State == transfer.Failed || j.Trouble > 0 {
		if m.transfers.unseen = ""; !m.transfersShow() {
			m.transfers.unseen = transferVerb(j.Order) + " incomplete"
		}
	}
	m.hintEnded(j, here)
	m.tellCopyOutdated(j)
}

// hintEnded says it in a few words. here is whether the machine shows that the files went to.
func (m *Model) hintEnded(j transfer.Job, here bool) {
	if stays(j.Order) {
		m.madeHint(j)
		return
	}
	switch {
	case j.State == transfer.Failed:
		m.hintRefused(notDone(j.Order) + ": " + transferProblem(j.Err))
	case j.Order.Move && (j.State == transfer.Stopped || j.Trouble > 0):
		m.hintUnmoved(j)
	case j.State == transfer.Stopped:
		m.hintSay("Stopped, nothing half copied is left")
	case j.Trouble > 0:
		m.hintRefused(counted(j.Trouble, "entry was", "entries were") + trouble(j))
	case j.Entries == 0:
		m.hintSay("Nothing " + strings.ToLower(strings.TrimPrefix(notDone(j.Order), "Not ")))
	case j.Order.To.Machine == hereFiles:
		m.hintSay("Saved in " + shortPath(j.Order.To.At.Root))
	case !here && j.Order.Move:
		m.hintSay("Moved on " + j.Order.To.Name)
	case !here:
		m.hintSay("Copied to " + j.Order.To.Name)
	case len(j.Order.Paths) == 1:
		m.hintSay(path.Base(j.Order.Paths[0]) + " is there")
	default:
		m.hintSay(strconv.Itoa(len(j.Order.Paths)) + " entries are there")
	}
}

func (m *Model) hintUnmoved(j transfer.Job) {
	if j.State == transfer.Stopped {
		m.hintSay("Stopped, what has not moved yet stays")
		return
	}
	m.hintRefused("Not all could be moved, see Transfers")
}

func counted(n int, one, more string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + more
}

// transferProblem says why a transfer could not go on. Parts of it are untrusted.
func transferProblem(err error) string {
	var e *transfer.Error
	if !errors.As(err, &e) {
		return clean(err.Error(), false)
	}
	switch {
	case errors.Is(err, transfer.ErrPackOutdated):
		return "qcrew on " + e.Name + " needs a newer version to pack and unpack files"
	case errors.Is(err, transfer.ErrOutdated):
		return needsNewer(e.Name)
	case errors.Is(err, transfer.ErrLost):
		return "the connection to " + e.Name + " has ended"
	}
	why, _, _ := strings.Cut(e.Err.Error(), "\n")
	return clean(e.Name+": "+why, false)
}

func needsNewer(name string) string {
	return "qcrew on " + name + " needs a newer version to copy files"
}

// running lists the transfers that are not over.
func (s *transferState) running() []transfer.Job {
	return slices.DeleteFunc(slices.Clone(s.jobs), func(j transfer.Job) bool { return j.State.Over() })
}

// uses reports that files are being copied from or to a machine.
func (s *transferState) uses(machine string) bool {
	return slices.ContainsFunc(s.copying(), func(j transfer.Job) bool {
		return j.Order.From.Machine == machine || j.Order.To.Machine == machine
	})
}

// transferLabel is what the status line says, "" for nothing.
func (m *Model) transferLabel() string {
	on := m.transfers.running()
	if len(on) == 0 {
		return m.transfers.unseen
	}
	what, many := transferVerb(on[0].Order), "copies"
	all := transfer.Job{}
	for _, j := range on {
		verb := transferVerb(j.Order)
		if j.State == transfer.Asking {
			return verb + " waits for you"
		}
		if verb != "Copy" {
			many = "transfers"
		}
		all.Entries, all.EntriesDone = all.Entries+j.Entries, all.EntriesDone+j.EntriesDone
		all.Bytes, all.BytesDone = all.Bytes+j.Bytes, all.BytesDone+j.BytesDone
	}
	if len(on) > 1 {
		what = strconv.Itoa(len(on)) + " " + many
	}
	return fmt.Sprintf("%s %d %%", what, transferPercent(all))
}

// transferPercent is 100 only for one that is over.
func transferPercent(j transfer.Job) int {
	done, all := float64(j.BytesDone), float64(j.Bytes)
	switch {
	case j.State == transfer.Done && j.Trouble == 0:
		return 100
	case j.Bytes <= 0:
		done, all = float64(j.EntriesDone), float64(j.Entries)
	}
	if all <= 0 {
		return 0
	}
	return max(min(int(100*done/all), 99), 0)
}

// statusTransfer is the part of the status line that opens the transfers.
func (m *Model) statusTransfer() statusPart {
	label := m.transfers.label
	if label == "" {
		return statusPart{}
	}
	style := look.Current().Accent
	if len(m.transfers.running()) == 0 {
		style = behindStyle()
	}
	out := statusPart{action: statusTransfers, spans: []span{{" " + label + " ", style}}}
	out.at = Rect{Width: m.spansWidth(out.spans), Height: 1}
	return out
}

// copyFiles remembers entries of the machine that shows, and puts their paths on the clipboard. With say the hint
// tells that they can be pasted.
func (m *Model) copyFiles(at []api.FilesAt, say bool) {
	if len(at) == 0 {
		return
	}
	c := &copiedFiles{machine: m.machine.now.ID, root: at[0].Root}
	for _, one := range at {
		c.paths = append(c.paths, one.Path)
	}
	m.transfers.copied = c
	hint := strconv.Itoa(len(at)) + " copied, paste in any folder"
	if m.grouped() {
		hint += " on any machine"
	}
	m.copyPaths(at, nil, func(text string) {
		if c.text = text; say {
			m.copySaid = hint
		}
	})
}

// areCopied reports that a pasted text is that of the copied entries. Terminals may change its line breaks.
func (s *transferState) areCopied(text string) bool {
	return s.copied != nil && s.copied.text != "" && sameText(s.copied.text, text)
}

func sameText(copied, pasted string) bool {
	pasted = strings.ReplaceAll(strings.ReplaceAll(pasted, "\r\n", "\n"), "\r", "\n")
	return strings.TrimSpace(copied) == strings.TrimSpace(pasted)
}

// meansFiles reports that a paste of text is about the copied entries, not about their paths.
func (m *Model) meansFiles(text string) bool {
	a, ok := m.typesInto().(*areaTab)
	if !ok || a == nil {
		return false
	}
	l, ok := a.Area.(ActionLister)
	return ok && !l.Typing() && m.transfers.areCopied(text)
}

// pasteFiles copies the remembered entries into the folder marked of in, or into in itself if that is "". Pasting on
// one of the entries themselves puts the copy beside it.
func (m *Model) pasteFiles(in api.FilesAt, marked string) {
	c := m.transfers.copied
	if c == nil {
		m.hintSay("Nothing copied")
		return
	}
	if into := path.Join(in.Path, marked); marked != "" &&
		(c.machine != m.machine.now.ID || c.root != in.Root || !slices.Contains(c.paths, into)) {
		in.Path = into
	}
	m.transfer(transfer.Place{Machine: c.machine, At: api.FilesAt{Root: c.root}}, transfer.Place{Machine: m.machine.now.ID, At: in}, c.paths)
}

// moveFiles moves entries of the machine that shows to another of its file systems.
func (m *Model) moveFiles(at []api.FilesAt, into api.FilesAt) {
	if len(at) == 0 {
		return
	}
	machine := m.machine.now.ID
	o := transfer.Order{From: transfer.Place{Machine: machine, At: api.FilesAt{Root: at[0].Root}},
		To: transfer.Place{Machine: machine, At: into}, Move: true}
	for _, one := range at {
		o.Paths = append(o.Paths, one.Path)
	}
	if m.order(o) {
		m.hintSay("Moving to another file system, see Transfers")
	}
}

// transfer starts to copy, and reports whether it did.
func (m *Model) transfer(from, to transfer.Place, paths []string) bool {
	return m.order(transfer.Order{From: from, To: to, Paths: paths})
}

func (m *Model) order(o transfer.Order) bool {
	for _, p := range []*transfer.Place{&o.From, &o.To} {
		if why := m.reach(p); why != "" {
			m.cannotReach(m.pop, notDone(o), *p, why)
			return false
		}
	}
	for _, j := range m.transfers.jobs {
		if j.State == transfer.Done && j.Trouble == 0 { // there is nothing more to see
			m.transfers.all.Remove(j.ID)
			delete(m.transfers.states, j.ID)
		}
	}
	m.transfers.all.Start(o)
	m.followTransfers()
	return true
}

// reach fills in the way to the machine of p, or says why there is none.
func (m *Model) reach(p *transfer.Place) (why string) {
	if p.Machine == hereFiles {
		p.Name = m.here().name()
		p.Open = func(context.Context) (transfer.Side, error) { return transfer.Local(), nil }
		return ""
	}
	v, ok := m.viewOf(p.Machine)
	if !ok {
		return "That machine is no longer there"
	}
	if p.Name = machineName(v.Machine); m.machine.all == nil && m.side.Host != "" {
		p.Name = clean(m.side.Host, false)
	}
	dial := m.side.Extra
	if m.machine.all != nil {
		dial, _ = m.machine.all.Extra(p.Machine) // it is among its machines
	}
	switch {
	case v.State != machines.Connected:
		return "There is no connection to " + p.Name
	case !v.c.Can(proto.CapTransfer):
		return needsNewer(p.Name)
	case dial == nil:
		return "This qcrew cannot copy files"
	}
	p.Open = func(ctx context.Context) (transfer.Side, error) {
		conn, err := dial(ctx)
		if err != nil {
			return nil, err
		}
		return transfer.Over(conn)
	}
	return ""
}

// askTaken asks what to do about names that are taken, as soon as nothing else has the keyboard.
func (m *Model) askTaken() {
	if !m.free() && !m.transfersShow() {
		return
	}
	for _, j := range m.transfers.jobs {
		if j.State == transfer.Asking && !m.transfers.given[j.ID] {
			m.show(m.takenDialog(j))
			return
		}
	}
}

func (m *Model) takenDialog(j transfer.Job) *dialog {
	title, lines := counted(len(j.Taken), "", "entries are there already"), []string{}
	if len(j.Taken) == 1 {
		title = `"` + m.method.Truncate(clean(j.Taken[0].Name, false), dialogWidth/2, "…") + `" is there already`
	} else {
		for _, t := range j.Taken[:min(len(j.Taken), takenShown)] {
			lines = append(lines, clean(t.Name, false))
		}
		if more := len(j.Taken) - takenShown; more > 0 {
			lines = append(lines, "and "+strconv.Itoa(more)+" more")
		}
		lines = append(lines, "")
	}
	lines = append(lines, "In "+clean(folderOf(j.Order.To.At), false)+" on "+j.Order.To.Name+".")
	what := "it"
	if len(j.Taken) > 1 {
		what = "them"
	}
	answer := func(c transfer.Choice) func(*Model) {
		return m.about(j.ID, func(m *Model) { m.transfers.all.Answer(j.ID, c) })
	}
	return &dialog{
		title: title, lines: append(lines, "What should happen with "+what+"?"), under: m.pop,
		note:    "Replace takes the place of files and joins folders.",
		buttons: []string{"Keep both", "Replace", "Skip", "Cancel"},
		picks:   []func(*Model){answer(transfer.KeepBoth), answer(transfer.Replace), answer(transfer.Skip), nil},
		refused: m.about(j.ID, func(m *Model) { m.transfers.all.Stop(j.ID) }),
		lost: func(m *Model) bool {
			return !slices.ContainsFunc(m.transfers.jobs, func(one transfer.Job) bool {
				return one.ID == j.ID && one.State == transfer.Asking
			})
		},
	}
}

// about is do for the question of a transfer, which is not asked again.
func (m *Model) about(job int, do func(*Model)) func(*Model) {
	return func(m *Model) {
		m.transfers.given[job] = true
		do(m)
		m.followTransfers()
	}
}

// folderOf is the whole path of a folder, as its machine writes it.
func folderOf(at api.FilesAt) string {
	separator := "/"
	if !strings.HasPrefix(at.Root, "/") && strings.Contains(at.Root, `\`) {
		separator = `\`
	}
	if at.Path == "" {
		return at.Root
	}
	return strings.TrimSuffix(at.Root, separator) + separator + strings.ReplaceAll(at.Path, "/", separator)
}

// stopLost stops what is copied from or to a machine that was removed or switched off.
func (m *Model) stopLost() {
	for _, j := range m.transfers.running() {
		for _, machine := range []string{j.Order.From.Machine, j.Order.To.Machine} {
			if _, ok := m.viewOf(machine); !ok && machine != hereFiles {
				if stays(j.Order) {
					m.transfers.all.Drop(j.ID)
				} else {
					m.transfers.all.Stop(j.ID)
				}
			}
		}
	}
	m.stopLostPreview()
}

// stopsWith reports that closing a space ends the user interface and so what is being copied.
func (m *Model) stopsWith(space state.ID) bool {
	return space != "" && len(m.transfers.copying()) > 0 && m.machine.now.ID == machines.Own && len(m.client.Spaces()) == 1
}

func (h areaHost) CopyFiles(at []api.FilesAt) {
	if !h.gone() {
		h.m.copyFiles(at, true)
	}
}

func (h areaHost) CopyPaths(at []api.FilesAt) {
	if !h.gone() {
		h.m.copyFiles(at, false)
	}
}

func (h areaHost) FilesCopied() bool { return !h.gone() && h.m.transfers.copied != nil }

func (h areaHost) AreCopied(text string) bool { return !h.gone() && h.m.transfers.areCopied(text) }

func (h areaHost) PasteFiles(in api.FilesAt, marked string) {
	if !h.gone() {
		h.m.pasteFiles(in, marked)
	}
}

func (h areaHost) MoveFiles(at []api.FilesAt, into api.FilesAt) {
	if !h.gone() {
		h.m.moveFiles(at, into)
	}
}

func (h areaHost) CanSend() bool {
	return !h.gone() && h.m.machine.all != nil && h.m.machine.now.ID == machines.Own && h.m.grouped()
}
