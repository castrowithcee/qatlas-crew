package ui

import (
	"fmt"
	"path"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
)

// packOrder is a job on a machine, in the folder of the entries of at, which all have one.
func packOrder(machine string, at []api.FilesAt, work transfer.Work) transfer.Order {
	from := api.FilesAt{Space: at[0].Space, Root: at[0].Root}
	o := transfer.Order{From: transfer.Place{Machine: machine, At: from}, Work: work}
	for _, one := range at {
		o.Paths = append(o.Paths, one.Path)
	}
	dir := path.Dir(o.Paths[0])
	if dir == "." {
		dir = ""
	}
	o.To = o.From
	o.To.At.Path = dir
	return o
}

// PackFiles implements Host.
func (h areaHost) PackFiles(at []api.FilesAt, name, format string, sent tea.Msg) {
	if h.gone() || len(at) == 0 {
		return
	}
	o := packOrder(h.view().ID, at, transfer.WorkPack)
	o.Name, o.Format = name, format
	if h.m.order(o) {
		h.sending(sent)(h.m)
	}
}

// UnpackFiles implements Host.
func (h areaHost) UnpackFiles(at api.FilesAt) {
	if !h.gone() {
		h.m.order(packOrder(h.view().ID, []api.FilesAt{at}, transfer.WorkUnpack))
	}
}

// DownloadZip implements Host.
func (h areaHost) DownloadZip(at []api.FilesAt, name string, sent tea.Msg) {
	if h.Elsewhere() == "" || len(at) == 0 {
		return
	}
	h.m.download(h.view().ID, at, func(o *transfer.Order) { o.Work, o.Name = transfer.WorkZip, name }, func(m *Model) {
		if !h.gone() {
			h.sending(sent)(m)
		}
	})
}

// copying are the running jobs that end with this client. The others go on at their machine.
func (s *transferState) copying() (out []transfer.Job) {
	for _, j := range s.running() {
		if j.Order.Work != transfer.WorkPack && j.Order.Work != transfer.WorkUnpack {
			out = append(out, j)
		}
	}
	return out
}

// stays reports that a job goes on at its machine when this client is gone.
func stays(o transfer.Order) bool {
	return o.Work == transfer.WorkPack || o.Work == transfer.WorkUnpack
}

// packStand says how a job stands that packs or unpacks. ok is false where the words of a copy fit.
func packStand(j transfer.Job) (text string, bad, ok bool) {
	work := j.Order.Work
	if work == transfer.WorkCopy || work == transfer.WorkWithin {
		return "", false, false
	}
	doing := "Packing"
	if work == transfer.WorkUnpack {
		doing = "Unpacking"
	}
	switch j.State {
	case transfer.Preparing:
		if work == transfer.WorkZip && j.Entries > 0 {
			return "", false, false // the archive is being copied
		}
		return "Starting", false, true
	case transfer.Packing:
		return fmt.Sprintf("%s on %s, %d of %s, %s of %s", doing, j.Order.From.Name, j.EntriesDone,
			counted(j.Entries, "file", "files"), sizeText(j.BytesDone), sizeText(j.Bytes)), false, true
	}
	if work == transfer.WorkZip {
		return zipStand(j)
	}
	return madeStand(j)
}

// zipStand is about what the archive of a download lacks, where the archive itself has arrived.
func zipStand(j transfer.Job) (text string, bad, ok bool) {
	switch {
	case j.State == transfer.Done && j.Trouble > 0 && j.EntriesDone == j.Entries:
		return "Downloaded, " + counted(j.Trouble, "entry was", "entries were") + " left out:", true, true
	case j.State == transfer.Failed && j.Unread > 0:
		return unreadStand(j), true, true
	}
	return "", false, false
}

func unreadStand(j transfer.Job) string {
	return "No archive was made, " + counted(j.Unread, "entry", "entries") + " cannot be read (packing never uses sudo):"
}

func madeStand(j transfer.Job) (text string, bad, ok bool) {
	what, nothing := "Packed into", "Stopped, no archive was made"
	if j.Order.Work == transfer.WorkUnpack {
		what, nothing = "Unpacked into", "Stopped, nothing was unpacked"
	}
	switch {
	case j.State == transfer.Stopped:
		return nothing, false, true
	case j.State == transfer.Failed && j.Unread > 0:
		return unreadStand(j), true, true
	case j.State == transfer.Failed:
		return "Not finished: " + transferProblem(j.Err), true, true
	}
	text = what + " " + path.Base(j.Made)
	if j.Trouble > 0 {
		text += ", " + counted(j.Trouble, "entry was", "entries were") + " left out:"
	}
	if j.Leftover {
		text += " A temporary folder could not be removed there."
	}
	return text, j.Trouble > 0 || j.Leftover, true
}

// madeHint says in a few words how a job went that packed or unpacked.
func (m *Model) madeHint(j transfer.Job) {
	text, _, _ := madeStand(j)
	switch {
	case j.State == transfer.Stopped:
		m.hintSay(text)
	case j.State == transfer.Failed && j.Unread > 0:
		m.hintRefused("Not packed: " + counted(j.Unread, "entry", "entries") + " cannot be read, see Transfers")
	case j.State == transfer.Failed:
		m.hintRefused(notDone(j.Order) + ": " + transferProblem(j.Err))
	case j.Trouble > 0 || j.Leftover:
		m.hintRefused(clean(strings.TrimSuffix(text, ":"), false) + ", see Transfers")
	default:
		m.hintSay(clean(text, false))
	}
}

// notDone heads what is said about a transfer that did not work.
func notDone(o transfer.Order) string {
	switch {
	case o.Move:
		return "Not moved"
	case o.Work == transfer.WorkPack:
		return "Not packed"
	case o.Work == transfer.WorkUnpack:
		return "Not unpacked"
	}
	return "Not copied"
}

// trouble ends the hint of a transfer that lacks entries.
func trouble(j transfer.Job) string {
	if j.Order.Work == transfer.WorkZip && j.EntriesDone == j.Entries {
		return " left out, see Transfers"
	}
	return " not copied"
}
