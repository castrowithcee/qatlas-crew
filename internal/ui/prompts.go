package ui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// home is a machine as the windows of prompts know it. One that was changed under its ID is another one.
type home struct{ id, target, sshConfig, session string }

func homeOf(one machines.Machine) home { return home{one.ID, one.Target, one.SSHConfig, one.Session} }

// promptOf is the window of a pane of the machine that shows, nil for none.
func (m *Model) promptOf(id state.ID) *promptWindow {
	for _, w := range m.prompts {
		if w.pane == id && !w.gone && w.home == homeOf(m.machine.now) {
			return w
		}
	}
	return nil
}

// prompt is the window that gets what is typed, nil while its agent or anything else does. A menu or dialog over it
// does not count.
func (m *Model) prompt() *promptWindow {
	if m.picker != nil || m.rename != nil || m.mode.kind != noMode || m.areaHasKeys() {
		return nil
	}
	for _, p := range m.promptPlaces() {
		if p.w.gone || p.w.pane == m.client.Focused() && (p.covers || !p.w.idle) {
			return p.w
		}
	}
	return nil
}

// promptClient is the client of the machine of a window, nil without one.
func (m *Model) promptClient(w *promptWindow) *client.Client {
	for _, one := range m.machines() {
		if homeOf(one) == w.home {
			return one.Client
		}
	}
	return nil
}

func (m *Model) addPrompt(id state.ID) *promptWindow {
	w := &promptWindow{pane: id, home: homeOf(m.machine.now), as: m.promptLayout()}
	m.prompts = append(m.prompts, w)
	return w
}

// removePrompt closes a window. The caller lays out the screen again.
func (m *Model) removePrompt(w *promptWindow) {
	if i := slices.Index(m.prompts, w); i >= 0 {
		m.prompts = slices.Delete(m.prompts, i, i+1)
		m.tellInset(w, 0)
		m.dirty = true
	}
}

// callPrompt sends a request of a window. Its answer counts whatever shows by then, as long as the window is open.
func (m *Model) callPrompt(w *promptWindow, method string, params any, done func(json.RawMessage, error)) {
	w.asked = m.client.Client
	w.asked.Call(method, params, func(res json.RawMessage, err error) {
		w.asked = nil
		if slices.Contains(m.prompts, w) {
			done(res, err)
			m.relayout()
		}
	})
}

// followPrompts answers what windows wait for from connections that ended while another machine shows, and puts away
// the windows of machines that are gone.
func (m *Model) followPrompts() {
	for _, w := range slices.Clone(m.prompts) {
		if w.asked != nil && w.asked != m.client.Client {
			w.asked.GiveUp()
		}
	}
	if said := m.strayPrompts(); len(said) > 0 {
		m.informOver(m.pop, "A machine is gone", said...)
	}
}

// strayPrompts closes the windows of machines that are gone and says where their changed texts are.
func (m *Model) strayPrompts() []string {
	known := map[home]bool{}
	for _, one := range m.machines() {
		known[homeOf(one)] = true
	}
	var stray []*promptWindow
	m.prompts = slices.DeleteFunc(m.prompts, func(w *promptWindow) bool {
		if !known[w.home] {
			stray = append(stray, w)
		}
		return !known[w.home]
	})
	return m.keepPrompts(stray)
}

// checkPrompts follows the panes of the windows. Changed text stays on the screen when its pane has closed.
func (m *Model) checkPrompts() {
	for _, w := range slices.Clone(m.prompts) {
		c := m.promptClient(w)
		if c == nil || w.writing || w.gone || hasPane(c, w.pane) {
			continue
		}
		if !w.modified() {
			m.removePrompt(w)
			continue
		}
		w.lost()
	}
	for _, p := range m.promptPlaces() {
		if p.w.refused != nil && m.free() {
			m.removePrompt(p.w)
			m.pop = p.w.refused
		}
	}
}

func hasPane(c *client.Client, id state.ID) bool {
	return slices.ContainsFunc(c.Spaces(), func(sp *state.Space) bool {
		return slices.ContainsFunc(sp.Tabs, func(t *state.Tab) bool { return t.Pane(id) != nil })
	})
}

// changedPrompts reports whether a window has text that is nowhere else.
func (m *Model) changedPrompts() bool {
	return slices.ContainsFunc(m.prompts, (*promptWindow).modified)
}

// keepPrompts saves the changed texts of windows and says where each one is.
func (m *Model) keepPrompts(of []*promptWindow) (said []string) {
	p := m.side.Prompts
	for _, w := range of {
		if p == nil || !w.modified() || w.kept {
			continue
		}
		w.kept = true
		text, _ := w.editor.Snapshot()
		file, err := writeDraft(p.Dir, text)
		if err != nil {
			p.Lost = errors.Join(p.Lost, err)
			said = append(said, "Your prompt text could not be kept: "+err.Error())
			continue
		}
		p.Kept = append(p.Kept, file)
		said = append(said, "Your prompt text is kept in "+file)
	}
	return said
}

// writeDraft stores text in a new file only the user can read.
func writeDraft(dir, text string) (string, error) {
	if dir == "" {
		return "", errors.New("there is no folder to keep it in")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, time.Now().Format("2006-01-02-150405")+"-client-*.v1.md")
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(text)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return filepath.Abs(f.Name())
}

// insetTold is what a server knows about the columns a window takes from its pane.
type insetTold struct {
	by   *client.Client
	cols int
}

// tellInsets has the programs of panes with a window beside them become narrower, but not while the prompt is read,
// which depends on where it wraps. A pane that does not show keeps its size.
func (m *Model) tellInsets() {
	for _, p := range m.promptPlaces() {
		if p.w.editor != nil {
			m.tellInset(p.w, p.inset)
		}
	}
}

func (m *Model) tellInset(w *promptWindow, cols int) {
	c := m.promptClient(w)
	now := insetTold{c, cols}
	if c == nil || w.gone || w.told == now || cols == 0 && (w.told.by != c || w.told.cols == 0) {
		return
	}
	w.told = now
	c.SendLatest("inset:"+string(w.pane), api.MethodPaneInset, api.PaneInset{Pane: w.pane, Cols: cols})
}
