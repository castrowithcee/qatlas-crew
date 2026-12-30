package ui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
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
	if m.viewWithKeys() == kindPrompt {
		return m.herePrompt()
	}
	for _, p := range m.promptPlaces() {
		if p.as != config.PromptSidebar && p.w.pane == m.client.Focused() && (p.covers || !p.w.idle && !m.answers(p.w)) {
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
	at := homeOf(m.machine.now)
	w := &promptWindow{pane: id, home: at, as: m.promptLayout(), size: m.promptSizeOf(at, id)}
	if m.side.Dock.holds(kindPrompt) && m.promptRoom() {
		w.as = config.PromptSidebar
	}
	m.prompts = append(m.prompts, w)
	return w
}

// removePrompt closes a window. The caller lays out the screen again.
func (m *Model) removePrompt(w *promptWindow) {
	if i := slices.Index(m.prompts, w); i >= 0 {
		m.prompts = slices.Delete(m.prompts, i, i+1)
		m.tellInset(w, 0, 0)
		m.dirty = true
	}
}

// callPrompt sends a request of a window. Its answer counts whatever shows by then, as long as the window is open.
func (m *Model) callPrompt(w *promptWindow, method string, params any, done func(json.RawMessage, error)) {
	w.asked = m.machineOf(w)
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

// checkPrompts follows the panes of the windows. A window closes with its pane, and changed text goes to a file.
func (m *Model) checkPrompts() {
	var ended []*promptWindow
	for _, w := range slices.Clone(m.prompts) {
		c := m.promptClient(w)
		// A restored window waits for the state of its machine before it can tell that its pane is gone.
		if c == nil || w.writing || w.gone || hasPane(c, w.pane) || w.restored && len(c.Spaces()) == 0 {
			continue
		}
		w.gone = true
		if w.modified() {
			ended = append(ended, w)
		} else {
			m.removePrompt(w)
		}
	}
	m.keepEnded(ended)
	for _, p := range m.promptPlaces() {
		if p.w.refused != nil && m.free() {
			if m.pop = p.w.refused; p.w.late {
				p.w.refused = nil
			} else {
				m.removePrompt(p.w)
			}
		}
	}
}

// keepEnded saves the texts of windows whose panes have closed and says where they are, over whatever shows. A text
// that cannot be saved stays with its window, out of sight, and is tried again when the client ends.
func (m *Model) keepEnded(of []*promptWindow) {
	if len(of) == 0 {
		return
	}
	var lines, texts []string
	failed := false
	for _, w := range of {
		text, _ := w.editor.Snapshot()
		texts = append(texts, text)
		if w.note != "" {
			lines = append(lines, w.note) // a failed write may name a file of the server
		}
		lines = append(lines, m.keepPrompts([]*promptWindow{w})...)
		if w.kept {
			m.removePrompt(w)
		} else {
			failed = true
		}
	}
	copyAll := func(m *Model) { m.clip = strings.Join(texts, "\n\n") }
	d := &dialog{title: "Pane closed", buttons: []string{"Close", "Copy text"}, picks: []func(*Model){nil, copyAll}, under: m.pop}
	if failed { // the dialog is the only way to the text
		lines = append(lines, "Copy the text before you close this.")
		d.buttons, d.picks = []string{"Copy text", "Close"}, []func(*Model){copyAll, nil}
	}
	d.lines = textLines(lines...)
	m.pop = d
}

// promptsWithin counts the changed windows of the panes of c that are id or close with it: a pane, tab, worktree
// group or space.
func (m *Model) promptsWithin(c *client.Client, id state.ID) (n int) {
	for _, w := range m.prompts {
		if !w.modified() || w.gone || m.promptClient(w) != c {
			continue
		}
		for _, sp := range c.Spaces() {
			for _, t := range sp.Tabs {
				if t.Pane.ID == w.pane && (id == w.pane || id == t.ID || id == t.Group || id == sp.ID) {
					n++
				}
			}
		}
	}
	return n
}

// promptNote is what a closing question adds about the prompts that close with id.
func (m *Model) promptNote(id state.ID) []string {
	return unsentNote(m.promptsWithin(m.client.Client, id))
}

func unsentNote(n int) []string {
	switch n {
	case 0:
		return nil
	case 1:
		return []string{"An unsent prompt will be kept in a file."}
	}
	return []string{strconv.Itoa(n) + " unsent prompts will be kept in files."}
}

// draftSign marks the row of an agent, space or worktree group with a changed prompt.
func (m *Model) draftSign(c *client.Client, id state.ID) span {
	if m.promptsWithin(c, id) == 0 {
		return span{}
	}
	return span{"✎ ", look.Current().Accent}
}

func hasPane(c *client.Client, id state.ID) bool {
	return slices.ContainsFunc(c.Spaces(), func(sp *state.Space) bool {
		return slices.ContainsFunc(sp.Tabs, func(t *state.Tab) bool { return t.Pane.ID == id })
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
		text, _ := w.editor.Snapshot()
		file, err := writeDraft(p.Dir, text)
		if err != nil {
			p.Lost = errors.Join(p.Lost, err)
			said = append(said, "Your prompt text could not be kept: "+err.Error())
			continue
		}
		w.kept = true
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

// insetTold is what a server knows about the room a window takes from its pane.
type insetTold struct {
	by         *client.Client
	cols, rows int
}

// tellInsets has the programs of panes with a window beside them or a line that stays become smaller, but not while the
// prompt is read, which depends on where it wraps, nor while the window is dragged. A pane that does not show keeps its
// size.
func (m *Model) tellInsets() {
	for _, p := range m.promptPlaces() {
		if p.w.editor != nil && m.drag.prompt.w != p.w {
			m.tellInset(p.w, p.inset, p.rows)
		}
	}
}

func (m *Model) tellInset(w *promptWindow, cols, rows int) {
	c := m.promptClient(w)
	now := insetTold{c, cols, rows}
	if c == nil || w.gone || w.told == now || now == (insetTold{by: c}) && w.told.by != c {
		return
	}
	w.told = now
	c.SendLatest("inset:"+string(w.pane), api.MethodPaneInset, api.PaneInset{Pane: w.pane, Cols: cols, Rows: rows})
}
