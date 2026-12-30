package ui

import (
	"path"
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
)

const (
	pickerTo    = "To machine "
	actPickSend = "send"
)

// sending are the entries of this machine that the picker finds a folder for, on another one.
type sending struct {
	at   []api.FilesAt
	done func(*Model)
	// with takes the folder or file to compare at[0] with, nil while sending. start is the folder the picker
	// begins in, file the name of the file that is looked for, "" for a folder.
	with        func(m *Model, machine string, at api.FilesAt)
	start, file string
}

func (s *sending) title() string {
	if s.with != nil {
		return `Compare "` + clean(path.Base(s.start+"/"+s.file), false) + `" with`
	}
	if len(s.at) == 1 {
		return `Send "` + clean(path.Base(s.at[0].Path), false) + `"`
	}
	return "Send " + strconv.Itoa(len(s.at)) + " entries"
}

// SendFiles opens the picker on the first machine that is connected.
func (h areaHost) SendFiles(at []api.FilesAt, sent tea.Msg) {
	if h.gone() || len(at) == 0 {
		return
	}
	m := h.m
	to := slices.DeleteFunc(m.pickable(), func(v *machineView) bool { return v.ID == machines.Own })
	if len(to) == 0 {
		m.hintSay("No other machine is connected")
		return
	}
	m.picker = &picker{send: &sending{at: at, done: h.sending(sent)}}
	m.pickOn(to[0])
}

// sendInto sends what the picker is for into a folder.
func (m *Model) sendInto(machine, folder string) {
	s := m.picker.send
	m.closePicker()
	if s.with != nil {
		s.with(m, machine, api.FilesAt{Root: folder})
		return
	}
	var paths []string
	for _, one := range s.at {
		paths = append(paths, one.Path)
	}
	from := transfer.Place{Machine: machines.Own, At: api.FilesAt{Root: s.at[0].Root}}
	if m.transfer(from, transfer.Place{Machine: machine, At: api.FilesAt{Root: folder}}, paths) {
		s.done(m)
	}
}

// manage is what else the window of a new space offers.
func (p *picker) manage() []windowButton {
	if p.send != nil {
		return nil
	}
	return []windowButton{{label: "Clone repository", surface: "pickclone", target: target{kind: onPicker, action: actPickClone}}}
}

// buttons are those of the window that sends. The one for a new space has none, its first row is what it is for.
func (p *picker) buttons() []windowButton {
	if p.send == nil {
		return nil
	}
	label := "Send"
	if p.send.with != nil {
		label = "Compare"
	}
	return []windowButton{
		{label: label, surface: "picksend", target: target{kind: onPicker, action: actPickSend}, main: true},
		{label: "Cancel", surface: "pickcancel", target: target{kind: onAway}, cancel: true},
	}
}
