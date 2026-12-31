package ui

import (
	"cmp"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	undoShown = 8 * time.Second
	undoNamed = 8 // entries a question or report about an undo names
	undoWord  = "Undo"
	undoing   = "Undoing"
)

// UndoHost is the part of Host for changes of files that can be taken back.
type UndoHost interface {
	// OfferUndo shows a hint that takes back a change of files which c, the connection that made it, names. Undo takes
	// back the last change of the shown machine, and CanUndo reports that there is one.
	OfferUndo(c *client.Client, u UndoOffer)
	Undo()
	CanUndo() bool
	// TrashChoice is the menu entry that shows the trash of the machine.
	TrashChoice() Choice
}

// UndoOffer is a change of files that can be taken back with files.undo. Said may hold untrusted names.
type UndoOffer struct{ ID, Said string }

type undoStep struct {
	client   *client.Client // the connection that made the change, the only one that can take it back
	id, said string
	stayed   bool // the last try has taken nothing back
	transfer int  // whose change it is, 0 for none; files may move back from another disk, which takes a while
}

type undoState struct {
	steps []*undoStep            // oldest first
	shows *undoStep              // the one the hint is about
	note  string                 // what the hint says instead of the step, "" for nothing
	n     int                    // counts hints, so that a late wait leaves a newer one alone
	busy  map[*client.Client]int // presses that wait while an undo of the connection runs
}

type undoGone struct{ n int }

func (u undoGone) fire(m *Model) {
	if u.n == m.undos.n {
		m.undos.shows, m.undos.note, m.dirty = nil, "", true
		m.relayout()
	}
}

func (h areaHost) OfferUndo(c *client.Client, u UndoOffer) {
	h.m.offerUndo(&undoStep{client: c, id: u.ID, said: u.Said}) // also while the machine of the change does not show
}

func (m *Model) offerUndo(s *undoStep) {
	m.undos.steps = append(m.undos.steps, s)
	m.showUndo(s, "")
}

// showUndo shows the hint for a while, about the step s or with note.
func (m *Model) showUndo(s *undoStep, note string) {
	m.undos.shows, m.undos.note, m.dirty = s, note, true
	m.undos.n++
	n := m.undos.n
	after := m.after
	if m.side.UndoAfter != nil {
		after = m.side.UndoAfter
	}
	m.later = append(m.later, after(undoShown, func(time.Time) tea.Msg { return undoGone{n} }))
	m.relayout()
}

func (h areaHost) Undo() {
	if !h.gone() {
		h.m.undoLast(h.view().c)
	}
}

func (h areaHost) CanUndo() bool { return !h.gone() && h.m.lastUndo(h.view().c) != nil }

// undoMachine is the machine c is the connection of, false once that has ended.
func (m *Model) undoMachine(c *client.Client) (machines.Machine, bool) {
	all := m.machines()
	i := slices.IndexFunc(all, func(one machines.Machine) bool { return one.Client == c && one.State == machines.Connected })
	if i < 0 {
		return machines.Machine{}, false
	}
	return all[i], true
}

// lastUndo is the latest change c can take back. Changes of connections that have ended are dropped on the way.
func (m *Model) lastUndo(c *client.Client) *undoStep {
	m.undos.steps = slices.DeleteFunc(m.undos.steps, func(s *undoStep) bool {
		_, live := m.undoMachine(s.client)
		return !live
	})
	for i := len(m.undos.steps) - 1; i >= 0; i-- {
		if m.undos.steps[i].client == c {
			return m.undos.steps[i]
		}
	}
	return nil
}

func (m *Model) undoLast(c *client.Client) {
	if n, busy := m.undos.busy[c]; busy {
		m.undos.busy[c] = n + 1 // the server would run them side by side
		return
	}
	if s := m.lastUndo(c); s != nil {
		m.runUndo(s, undoTry{}, 0)
		return
	}
	m.showUndo(nil, "Nothing to undo")
}

func (m *Model) clickUndo() {
	s := m.undos.shows
	if s == nil {
		return
	}
	m.undos.shows, m.undos.note = nil, ""
	if _, busy := m.undos.busy[s.client]; !busy && slices.Contains(m.undos.steps, s) {
		m.runUndo(s, undoTry{}, 0)
	}
	m.relayout()
}

// undoTry is one request to undo a change.
type undoTry struct {
	drop  bool // delete what no trash takes
	sudo  bool
	fresh bool // sudo was just opened for it
}

// runUndo takes back s and then as many earlier changes as queued says.
func (m *Model) runUndo(s *undoStep, try undoTry, queued int) {
	if m.undos.busy == nil {
		m.undos.busy = map[*client.Client]int{}
	}
	m.undos.busy[s.client] = queued
	if m.undos.shows == s {
		m.undos.shows, m.undos.note = nil, ""
		m.relayout()
	}
	if s.transfer != 0 {
		m.showUndo(nil, undoing)
	}
	req := api.FilesUndo{Undo: s.id, Delete: try.drop, Sudo: try.sudo}
	s.client.Call(api.MethodFilesUndo, req, func(res json.RawMessage, err error) {
		var out api.FilesUndone
		if err == nil {
			err = json.Unmarshal(res, &out)
		}
		if m.dirty = true; m.undos.note == undoing {
			m.undos.note = ""
		}
		if !try.sudo && refusedWith(err, api.CodeNoRights) || try.sudo && !try.fresh && refusedWith(err, api.CodeSudoClosed) {
			m.undoWithSudo(s, try)
			return
		}
		queued := m.undos.busy[s.client]
		delete(m.undos.busy, s.client)
		if err != nil {
			m.undoFailed(s, err)
			return
		}
		if !m.undone(s, out, try.sudo) && queued > 0 {
			if next := m.lastUndo(s.client); next != nil {
				m.runUndo(next, undoTry{}, queued-1)
			}
		}
		m.relayout()
	})
}

// undoWithSudo undoes a change that was made with sudo. Until then the change can still be undone, which the hint goes
// on to offer.
func (m *Model) undoWithSudo(s *undoStep, try undoTry) {
	if try.sudo {
		s.client.Sudo.Open = false
	}
	m.withSudoOn(s.client, Unlock{
		About: undoWord + ": " + s.said, Verb: undoWord,
		Run: func(fresh bool) {
			m.runUndo(s, undoTry{drop: try.drop, sudo: true, fresh: fresh}, m.undos.busy[s.client])
		},
		Fail: func(why string) {
			delete(m.undos.busy, s.client)
			m.showUndo(s, "Not undone: "+cmp.Or(why, "it was done with sudo"))
		},
	})
}

func (m *Model) forgetUndo(s *undoStep) {
	m.undos.steps = slices.DeleteFunc(m.undos.steps, func(x *undoStep) bool { return x == s })
}

func (m *Model) undoFailed(s *undoStep, err error) {
	var e *proto.Error
	switch {
	case !errors.As(err, &e):
		m.showUndo(nil, "Not undone: "+err.Error())
	case e.Code == api.CodeNotFound:
		m.forgetUndo(s)
		m.showUndo(nil, "Not undone: the change can no longer be undone")
	default:
		m.showUndo(s, "Not undone: "+cmp.Or(e.Message, err.Error()))
	}
}

// undone takes in what became of the change s and reports whether something of it stays, which the user is asked or
// told about. sudo says that it was allowed.
func (m *Model) undone(s *undoStep, out api.FilesUndone, sudo bool) (stays bool) {
	var moved []transfer.Moved
	var kept, noTrash, replaced []string
	back := 0
	for _, e := range out.Entries {
		switch e.Status {
		case api.FileUndone:
			back++
			if e.To != "" && e.To != e.Path { // what was in the trash is back at its own path
				moved = append(moved, transfer.Moved{From: e.Path, To: e.To})
			}
			if e.Replaced {
				replaced = append(replaced, e.Path)
			}
		case api.FileNoTrash:
			noTrash = append(noTrash, e.Path)
		default:
			kept = append(kept, e.Path+": "+e.Reason)
		}
	}
	m.tellUndone(s.client, FilesArrived{Root: out.Root, Moved: moved})
	stays = len(kept)+len(noTrash) > 0
	stuck := back == 0 && !slices.ContainsFunc(out.Entries, func(e api.EntryUndone) bool { return e.NoRights }) // which may still go
	switch {
	case !stays:
		m.forgetUndo(s)
	case len(noTrash) > 0:
		m.askDelete(s, noTrash, kept, sudo)
	default:
		if s.stayed && stuck {
			m.forgetUndo(s) // or it would stand before all earlier changes
			kept = append(kept, "Undo does not offer this change any more.")
		}
		s.stayed = stuck
		m.show(&dialog{title: "Not undone", lines: undoLines(kept), buttons: []string{"OK"}, under: m.pop})
	}
	switch {
	case len(replaced) > 0:
		m.showUndo(nil, "Undone. Replaced and gone: "+strings.Join(replaced, ", "))
	case !stays:
		m.showUndo(nil, "Undone")
	}
	return stays
}

// askDelete asks before the new entries that no trash takes are deleted for good.
func (m *Model) askDelete(s *undoStep, noTrash, kept []string, sudo bool) {
	lines := append([]string{"No trash takes these. Delete them for good?"}, noTrash...)
	if len(noTrash) == 1 {
		lines = []string{"No trash takes " + noTrash[0] + ". Delete it for good?"}
	}
	if len(kept) > 0 {
		lines = append(append(lines, "Not undone:"), kept...)
	}
	m.show(&dialog{
		title: "Delete for good?", lines: undoLines(lines), under: m.pop, buttons: []string{"Delete", "Cancel"},
		picks: []func(*Model){
			func(m *Model) {
				if _, live := m.undoMachine(s.client); live && slices.Contains(m.undos.steps, s) {
					m.runUndo(s, undoTry{drop: true, sudo: sudo}, 0)
				}
			},
			func(m *Model) { m.forgetUndo(s) }, // the user keeps the entry
		},
	})
}

func undoLines(lines []string) []string {
	if len(lines) > undoNamed+1 {
		lines = append(slices.Clone(lines[:undoNamed+1]), "and more")
	}
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = clean(line, false)
	}
	return out
}

// tellUndone has the areas of the machine of c follow what has moved back, also those of one that does not show.
func (m *Model) tellUndone(c *client.Client, msg FilesArrived) {
	m.tellFiles(func(f *filesTab) bool { return f.client == c }, msg)
	if c == m.client.Client {
		m.broadcast(msg)
		return
	}
	for _, p := range m.areas.parked {
		if p.client == c {
			for _, a := range p.views {
				m.deliver(a, msg)
			}
		}
	}
}

// undoBox is where the hint with Undo shows in area, its line and whether it has the word to click: near the lower
// right, in the narrow view at the upper right, past what is said there.
func (m *Model) undoBox(area Rect) (r Rect, said string, button bool) {
	said, extra := m.undos.note, 3 // a mark and two blanks
	if step := m.undos.shows; step != nil {
		one, live := m.undoMachine(step.client)
		if !live {
			return Rect{}, "", false
		}
		if said, button = cmp.Or(said, step.said), true; one.ID != m.facing().ID {
			said += " on " + machineName(one)
		}
		extra += len(undoWord) + 2
	}
	if said == "" || area.Width <= extra || area.Height < 1 {
		return Rect{}, "", false
	}
	said = m.method.Truncate(clean(said, false), area.Width-extra, "…")
	width := m.method.StringWidth(said) + extra
	top := m.narrow()
	r = Rect{area.X + area.Width - width, area.Y, width, 1}
	if !top {
		r.Y += max(area.Height-3, 0) // above the row of switches of Files
	}
	notice, _ := m.noticeBox(area)
	toast, _ := m.toastBox(area)
	mode, _ := m.modeBox(area)
	if r = pastSaid(r, top, []Rect{notice, toast, mode}); r.Y < area.Y || r.Y >= area.Y+area.Height {
		return Rect{}, "", false
	}
	return r, said, button
}

func (m *Model) drawUndo(c *canvas, area Rect) Rect {
	r, said, button := m.undoBox(area)
	if r.Height == 0 {
		return r
	}
	theme := look.Current()
	ground := theme.Selected
	word := ground
	word.Fg, word.Attrs = theme.Accent.Fg, word.Attrs|uv.AttrBold
	c.text(r.X, r.Y, r.Width, strings.Repeat(" ", r.Width), ground)
	c.text(r.X, r.Y, 1, "▌", word)
	c.text(r.X+2, r.Y, r.Width-2, said, ground)
	if button {
		c.text(r.X+r.Width-len(undoWord)-1, r.Y, len(undoWord), undoWord, word)
	}
	return r
}

// filesHaveKeys reports that the keyboard is in a view of the files.
func (m *Model) filesHaveKeys() bool {
	if m.inFiles() {
		return true
	}
	if k := m.viewWithKeys(); k != "" {
		return k == state.KindFiles
	}
	_, tab := m.client.Tab()
	return tab != nil && tab.Kind == state.KindFiles
}

func (m *Model) placeUndo(area Rect, add func(Surface, target)) {
	if r, _, button := m.undoBox(area); button {
		at := target{kind: onUndo, name: undoWord, tip: "Take back this change"}
		if m.filesHaveKeys() { // elsewhere ctrl+z goes to the program or to another view
			at.tipKey = "ctrl+z"
		}
		add(Surface{ID: "undo", Rect: r}, at)
	}
}
