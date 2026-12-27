package ui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/highlight/code"
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// maxPrompt is the longest text the server writes.
	maxPrompt = 128 << 10
)

// Prompts is what a client needs to edit prompts. Without it no key opens one
// and no text is kept when the client ends.
type Prompts struct {
	Key  func() string         // of the settings, "" for none
	Keys func() *config.Keymap // of the settings
	// Layout is the prompt_layout setting, nil for the default.
	Layout func() string
	Dir    string // where text that was not written is kept when the client ends

	// Kept and Lost are set by Run if it ended with such text.
	Kept string
	Lost error
}

// promptWindow is the window that edits the prompt of a pane.
type promptWindow struct {
	pane    state.ID
	editor  *tui.Editor // nil while the prompt is read
	state   string      // for writing
	unsure  int
	writing bool
	leaving bool   // cancelled while the prompt is read, which holds up the pane
	gone    bool   // the pane has closed
	note    string // why the last write failed, or what else went wrong
	kept    bool   // the text is in a file of the client
	insert  bool   // the field is not read, the text is pasted into it
	placed  bool   // a send has left the text in the field, or may have sent it
	views   map[state.ID]paneView

	// of the last drawing, for what is under the pointer
	targets   []tui.Target
	closeSign Rect
}

func newPromptWindow(id state.ID) *promptWindow {
	return &promptWindow{pane: id, views: map[state.ID]paneView{}}
}

func (w *promptWindow) modified() bool { return w.editor != nil && w.editor.Modified() }

func (m *Model) promptKey() string {
	if p := m.side.Prompts; p != nil && p.Key != nil {
		return p.Key()
	}
	return ""
}

func (m *Model) opensPrompt(name string) bool {
	return name != "" && name == m.promptKey() && !m.areaHasKeys()
}

// editsPrompt reports whether the prompt of an agent can be edited: that of
// every agent can.
func editsPrompt(agent string) bool { return agent != "" }

// offersPrompt reports that the pane with the keyboard has a prompt to edit.
func (m *Model) offersPrompt() bool {
	return !m.away() && !m.areaHasKeys() && editsPrompt(m.client.Pane(m.client.Focused()).Agent)
}

// editOrType opens the prompt of the focused pane, or passes the key on to a
// pane without an agent.
func (m *Model) editOrType(k hostKey) {
	id := m.client.Focused()
	if id != "" && editsPrompt(m.client.Pane(id).Agent) {
		m.openPrompt(id, &k)
		return
	}
	delete(m.swallowed, k.Code)
	m.sendKey(k, false)
}

// promptEntries are the lines a menu about the pane starts with.
func (m *Model) promptEntries(id state.ID) []entry {
	if id == "" || !editsPrompt(m.client.Pane(id).Agent) {
		return nil
	}
	return []entry{{label: "Edit prompt", run: func(m *Model) { m.openPrompt(id, nil) }, key: m.promptKey()}}
}

// openPrompt reads the prompt of a pane. key is what asked for it, nil for a
// menu.
func (m *Model) openPrompt(id state.ID, key *hostKey) {
	m.commitRename()
	m.clearSelection()
	if m.covered() {
		m.closeArea() // the output is there to be read meanwhile
	}
	w := newPromptWindow(id)
	m.prompt = w
	m.client.Call(api.MethodPromptOpen, api.PromptOpen{Pane: id}, func(res json.RawMessage, err error) {
		if m.prompt != w {
			return
		}
		if w.leaving {
			m.prompt = nil
			m.relayout()
			return
		}
		var out api.PromptOpened
		if err == nil {
			err = json.Unmarshal(res, &out)
		}
		if err == nil {
			w.insert = out.Insert
			w.editor, err = newPromptEditor(out.Text)
		}
		if err != nil {
			m.failedPrompt(id, key, err)
			return
		}
		w.state, w.unsure = out.State, out.Unsure
		m.relayout()
	})
	m.relayout()
}

func (m *Model) failedPrompt(id state.ID, key *hostKey, err error) {
	m.prompt = nil
	var e *proto.Error
	if errors.As(err, &e) && e.Code == api.CodeNoAgent && key != nil {
		delete(m.swallowed, key.Code) // its release is the program's again
		m.giveKey(id, *key, false)
		m.relayout()
		return
	}
	why := reason(err)
	if errors.Is(err, tui.ErrEditorTooLarge) {
		why = "the text is too long to edit"
	}
	m.show(m.refusedPrompt(id, e, clean(why, false)))
}

// refusedPrompt says why the field was not read and, while the pane has an
// agent, offers to write new text for it.
func (m *Model) refusedPrompt(id state.ID, e *proto.Error, why string) *dialog {
	d := &dialog{title: "Edit prompt", lines: []string{"Not possible: " + why}}
	if e != nil {
		switch e.Code {
		case api.CodeNoAgent, api.CodeNotFound, api.CodeNotRunning, api.CodePaneEnded, api.CodeStopping:
			return d
		}
	}
	d.lines = append(d.lines, "You can write new text here and paste it at the cursor of the agent.")
	d.buttons = []string{"Write text", "Cancel"}
	d.picks = []func(*Model){func(m *Model) { m.insertPrompt(id) }, nil}
	return d
}

// insertPrompt opens an empty window whose text is pasted into the field.
func (m *Model) insertPrompt(id state.ID) {
	editor, err := newPromptEditor("")
	if err != nil {
		m.hintRefused("Not possible: " + err.Error())
		return
	}
	m.prompt = newPromptWindow(id)
	m.prompt.insert, m.prompt.editor = true, editor
	m.relayout()
}

// reason is what the server says about an error.
func reason(err error) string {
	var e *proto.Error
	if errors.As(err, &e) {
		return e.Message
	}
	return err.Error()
}

func newPromptEditor(text string) (*tui.Editor, error) {
	keys, ids := look.EditorKeys()
	translator, err := tui.NewTranslator(i18n.English, i18n.Catalogs[tui.TextID]{}, keys)
	if err != nil {
		return nil, err
	}
	syntax := code.New()
	e, err := tui.NewEditor(tui.EditorSpec{
		Keys: ids, MaxBytes: maxPrompt, Wrap: true, Lists: true,
		Highlight: func(s string) [][]tui.TextSpan { return syntax.Highlight("prompt.md", s) },
	}, keys, translator)
	if err != nil {
		return nil, err
	}
	if err := e.Load(text); err != nil {
		return nil, err
	}
	e.Update(tea.KeyPressMsg{Code: tea.KeyEnd, Mod: tea.ModCtrl}) // to go on writing
	return e, nil
}

// writePrompt puts the text into the input field, or pastes it there, and with
// send sends it off. The window stays until the server says that it is done.
func (m *Model) writePrompt(send bool) {
	w := m.prompt
	if w.editor == nil || w.writing || w.gone || w.placed {
		return
	}
	text, _ := w.editor.Snapshot()
	m.dirty = true
	if send && strings.TrimSpace(text) == "" {
		w.note = "There is nothing to send."
		m.relayout()
		return
	}
	w.writing, w.note = true, ""
	w.editor.SetReadOnly(true)
	method, req, failed := w.request(text, send)
	m.client.Call(method, req, func(_ json.RawMessage, err error) {
		if m.prompt != w {
			return
		}
		w.writing = false
		w.editor.SetReadOnly(false)
		switch {
		case err == nil:
			m.prompt = nil
		case send:
			w.failedSend(err)
		default:
			w.note = failed + reason(err)
		}
		m.relayout()
	})
}

// request is what writes the text, and how a failure to do so begins.
func (w *promptWindow) request(text string, send bool) (method string, req any, failed string) {
	switch {
	case send:
		// PromptSend without a state pastes at the cursor.
		return api.MethodPromptSend, api.PromptSend{Pane: w.pane, State: w.state, Text: text}, "Not sent: "
	case w.insert:
		return api.MethodPromptInsert, api.PromptInsert{Pane: w.pane, Text: text}, "Not pasted: "
	}
	return api.MethodPromptWrite, api.PromptWrite{Pane: w.pane, State: w.state, Text: text}, "Not written: "
}

// failedSend notes why the text was not sent. Once it may be in the field, it
// is not put there again, else the agent would get it twice.
func (w *promptWindow) failedSend(err error) {
	var e *proto.Error
	switch {
	case !errors.As(err, &e):
		w.placed, w.note = true, "It is not known whether the text was sent: "+err.Error()
	case e.Code == api.CodeUnknownMethod:
		w.note = "Not sent: the server there is too old, update it"
	default:
		w.placed, w.note = e.Code == api.CodePromptUnsent, "Not sent: "+e.Message
	}
}

// cancelPrompt closes the window, asking first if that would lose text. While
// the prompt is read the pane takes no input, so the window stays until then.
func (m *Model) cancelPrompt() {
	w := m.prompt
	switch {
	case w.writing:
	case w.editor == nil && !w.gone:
		w.leaving, m.dirty = true, true
	case !w.modified():
		m.prompt = nil
		m.relayout()
	default:
		m.show(&dialog{
			title: "Discard changes?", lines: []string{"Your changes to the prompt will be lost."},
			buttons: []string{"Keep editing", "Discard"},
			picks: []func(*Model){nil, func(m *Model) {
				if m.prompt == w {
					m.prompt = nil
					m.relayout()
				}
			}},
		})
	}
}

// checkPrompt follows the pane of the window. Changed text stays on the screen
// when its pane has closed.
func (m *Model) checkPrompt() {
	w := m.prompt
	if w == nil || w.writing || w.gone {
		return
	}
	if _, tab := m.paneByID(w.pane); tab != nil {
		return
	}
	if !w.modified() {
		m.prompt = nil
		return
	}
	w.gone = true // the note of a failed write names a file and stays
	w.note = strings.TrimSpace(w.note + " The pane has closed. Your text is still here: copy it, then cancel.")
}

// keepPrompt saves changed text when the client ends.
func (m *Model) keepPrompt() {
	w, p := m.prompt, m.side.Prompts
	if w == nil || !w.modified() || w.kept || p == nil {
		return
	}
	text, _ := w.editor.Snapshot()
	p.Kept, p.Lost = writeDraft(p.Dir, text)
	w.kept = p.Lost == nil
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
