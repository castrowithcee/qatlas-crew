package ui

import (
	"encoding/json"
	"errors"
	"path"
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// withinMachines are the transfers that a machine does by itself, on the connection of the user interface.
type withinMachines struct {
	on      map[int]*client.Client // by transfer, the connection of its last try
	waiting []*waitingRequest
}

func newWithinMachines() withinMachines { return withinMachines{on: map[int]*client.Client{}} }

type waitingRequest struct {
	client *client.Client
	done   func(json.RawMessage, error)
}

// staysWithin reports that the machine can do o by itself, and prepares that. An older server cannot, nor is there a way
// for a move between two roots.
func (m *Model) staysWithin(o *transfer.Order) bool {
	v, ok := m.viewOf(o.From.Machine)
	if !ok || o.Work != transfer.WorkCopy || o.To.Machine != o.From.Machine || v.State != machines.Connected ||
		!v.c.Can(proto.CapFilesCopy) || len(o.Paths) > api.MaxCopyEntries || o.Move && o.From.At.Root != o.To.At.Root {
		return false
	}
	o.Work = transfer.WorkWithin
	o.From.Name = m.placeName(v)
	o.To.Name = o.From.Name
	return true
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

func (h areaHost) MoveFiles(at []api.FilesAt, into api.FilesAt) {
	if !h.gone() {
		h.m.moveFiles(at, into)
	}
}

func (m *Model) placeName(v *machineView) string {
	if m.machine.all == nil && m.side.Host != "" {
		return clean(m.side.Host, false)
	}
	return machineName(v.Machine)
}

func (m *Model) connected(machine string) bool {
	v, ok := m.viewOf(machine)
	return ok && v.State == machines.Connected
}

func (m *Model) forgetTransfer(id int) {
	m.transfers.all.Remove(id)
	m.passRequests() // while the connection of the transfer is known
	delete(m.transfers.states, id)
	delete(m.transfers.within.on, id)
}

// passRequests sends what the transfers ask their machines for.
func (m *Model) passRequests() {
	w := &m.transfers.within
	for _, r := range m.transfers.all.Requests() {
		method := r.Method
		if method == api.MethodFilesCopy || method == api.MethodFilesJobAgain {
			delete(w.on, r.Job)
			if v, ok := m.viewOf(r.Machine); ok && v.State == machines.Connected {
				w.on[r.Job] = v.c
			}
		}
		c := w.on[r.Job]
		if _, live := m.undoMachine(c); c == nil || !live {
			r.Done(nil, transfer.ErrLost)
			continue
		}
		one := &waitingRequest{client: c, done: r.Done}
		w.waiting = append(w.waiting, one)
		c.Call(method, r.Params, func(raw json.RawMessage, err error) {
			if i := slices.Index(w.waiting, one); i >= 0 { // else it was answered as lost
				w.waiting = slices.Delete(w.waiting, i, i+1)
				if errors.Is(err, client.ErrClosed) {
					err = transfer.ErrLost
				}
				one.done(raw, err)
			}
		})
	}
}

// answerLost ends the requests whose connection has ended.
func (m *Model) answerLost() {
	w := &m.transfers.within
	w.waiting = slices.DeleteFunc(w.waiting, func(one *waitingRequest) bool {
		_, live := m.undoMachine(one.client)
		if !live {
			one.done(nil, transfer.ErrLost)
		}
		return !live
	})
}

// offerTransferUndo shows the hint that takes back what a transfer within a machine has done, and reports whether that
// says all there is to say.
func (m *Model) offerTransferUndo(j transfer.Job) bool {
	c := m.transfers.within.on[j.ID]
	if j.Order.Work != transfer.WorkWithin || c == nil {
		return false
	}
	m.undos.steps = slices.DeleteFunc(m.undos.steps, func(s *undoStep) bool { return s.transfer == j.ID })
	if j.Undo == "" || !c.Can(proto.CapFilesUndo) {
		return false
	}
	m.offerUndo(&undoStep{client: c, id: j.Undo, said: transferSaid(j), transfer: j.ID})
	return j.State == transfer.Done && j.Trouble == 0
}

func transferSaid(j transfer.Job) string {
	done := "copied"
	if j.Order.Move {
		done = "moved"
	}
	said := "Partly " + done
	switch len(j.Names) {
	case 0:
	case 1:
		said = j.Names[0] + " " + done
	default:
		said = strconv.Itoa(len(j.Names)) + " entries " + done
	}
	if to := j.Order.To.At.Path; to != "" {
		said += " to " + path.Base(to)
	}
	if j.Replaced {
		said += ", replaced files stay gone"
	}
	return said
}
