package ui

import (
	"encoding/json"
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/highlight/code"
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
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
	// FromServer says that Key and Keys are those of the server, not of the settings file here.
	FromServer bool
	// Layout is the prompt_layout setting, nil for the default.
	Layout func() string
	// Always is the prompt_always_open setting, nil for off.
	Always func() bool
	Dir    string // where text that was not written is kept when the client ends

	// Kept are the files of all such texts, and Lost is why others have none.
	Kept []string
	Lost error
}

// promptWindow is the window that edits the prompt of a pane. It stays with the pane while the user works elsewhere.
type promptWindow struct {
	home    home
	pane    state.ID
	editor  *tui.Editor // nil while the prompt is read
	state   string      // for writing
	unsure  int
	writing bool
	leaving bool    // cancelled while the prompt is read, which holds up the pane
	refused *dialog // why the prompt was not read, until the user sees it
	gone    bool    // the pane has closed, the window does not show any more
	note    string  // why the last write failed, or what else went wrong
	kept    bool    // the text was given to a file of the client
	insert  bool    // the field is not read, the text is pasted into it
	placed  bool    // a send has left the text in the field, or may have sent it
	// doubted says that the connection ended while text was written, so the agent may have it already.
	doubted bool
	// restored is set for text that came over an update and is nowhere else yet.
	restored bool
	idle     bool   // the agent has the keyboard, not the window
	as       string // the layout the user wants for it
	whole    bool   // in the narrow view it covers the screen, where a line stands for the sidebar
	view     paneView
	size     *promptSize
	asked    *client.Client // whose answer it waits for, nil for none
	told     insetTold

	// of a line that stays under its agent, see followAlways
	stays  bool
	late   bool          // the field is read when the text is written, not before
	took   string        // what the field held when it was last read, which the user has seen
	joined bool          // took was put in front of the text
	given  bool          // the user gave the keyboard to the agent for as long as it asks something
	behind []typedBehind // what was typed while the text is written

	// of the last drawing, for what is under the pointer
	fit       lineFit
	edits     int // counts the changes of the text
	inLine    bool
	targets   []tui.Target
	closeSign Rect
}

func (w *promptWindow) modified() bool {
	if w.editor == nil || !w.editor.Modified() && !w.joined && !w.restored {
		return false
	}
	if !w.late || w.as != config.PromptLine && w.as != config.PromptSidebar {
		return true
	}
	if w.blank() || w.took == "" {
		return !w.blank()
	}
	text, _ := w.editor.Snapshot()
	return text != w.took
}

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

// promptButton reports that the frame has the button "Edit prompt", also while a view of the second sidebar has the
// keyboard: no button moves for that.
func (m *Model) promptButton() bool {
	return !m.away() && !m.inFiles() && editsPrompt(m.client.Pane(m.client.Focused()).Agent)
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

// openPrompt reads the prompt of a pane, or goes to the window that is open for it. key is what asked for it, nil for
// a menu.
func (m *Model) openPrompt(id state.ID, key *hostKey) {
	had := m.prompt()
	m.commitRename()
	m.clearSelection()
	m.leaveMode()
	m.focusPane(id)
	if w := m.promptOf(id); w != nil {
		m.goToPrompt(w, had == w)
		return
	}
	w := m.addPrompt(id)
	m.callPrompt(w, api.MethodPromptOpen, api.PromptOpen{Pane: id}, func(res json.RawMessage, err error) {
		if w.leaving {
			m.dropPrompt(w)
			return
		}
		var out api.PromptOpened
		if err == nil {
			err = json.Unmarshal(res, &out)
		}
		if err == nil {
			w.insert, w.took = out.Insert, out.Text
			w.editor, err = newPromptEditor(out.Text)
		}
		if err != nil {
			m.failedPrompt(w, key, err)
			return
		}
		w.state, w.unsure = out.State, out.Unsure
	})
	m.enterPrompt(w)
}

func (m *Model) failedPrompt(w *promptWindow, key *hostKey, err error) {
	var e *proto.Error
	if errors.As(err, &e) && e.Code == api.CodeNoAgent && key != nil {
		if m.prompt() == w {
			delete(m.swallowed, key.Code) // its release is the program's again
			m.giveKey(w.pane, *key, false)
		}
		m.removePrompt(w)
		return
	}
	why := reason(err)
	if unknownMethod(err) {
		m.removePrompt(w)
		m.tellOutdated(w.home.id, "Editing a prompt")
		return
	}
	if errors.Is(err, tui.ErrEditorTooLarge) {
		why = "the text is too long to edit"
	}
	w.refused = m.refusedPrompt(w.pane, e, clean(why, false))
}

// refusedPrompt says why the field was not read and, while the pane has an
// agent, offers to write new text for it.
func (m *Model) refusedPrompt(id state.ID, e *proto.Error, why string) *dialog {
	first := "Not possible: " + why
	if why == api.PromptFolded { // nothing is broken, the user can help
		first = strings.ToUpper(why[:1]) + why[1:] + "."
	}
	d := &dialog{title: "Edit prompt", lines: []string{first}}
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
	m.focusPane(id)
	if m.promptOf(id) == nil {
		w := m.addPrompt(id)
		w.insert, w.editor = true, editor
		m.enterPrompt(w)
	}
	m.relayout()
}

// unknownMethod reports that the server is too old to know what it was asked.
func unknownMethod(err error) bool {
	var e *proto.Error
	return errors.As(err, &e) && e.Code == api.CodeUnknownMethod
}

// reason is what the server says about an error.
func reason(err error) string {
	var e *proto.Error
	if errors.As(err, &e) {
		return e.Message
	}
	return err.Error()
}

// promptHighlight colors the text of a prompt as markdown. Tests in a bubble of synctest replace it, as the clock of
// the pattern matching does not stop in one.
var promptHighlight = func() func(string) [][]tui.TextSpan {
	syntax := code.New()
	return func(s string) [][]tui.TextSpan { return syntax.Highlight("prompt.md", s) }
}

func newPromptEditor(text string) (*tui.Editor, error) {
	keys, ids := look.EditorKeys()
	translator, err := tui.NewTranslator(i18n.English, i18n.Catalogs[tui.TextID]{}, keys)
	if err != nil {
		return nil, err
	}
	e, err := tui.NewEditor(tui.EditorSpec{
		Keys: ids, MaxBytes: maxPrompt, Wrap: true, Lists: true,
		Highlight: promptHighlight(),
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
func (m *Model) writePrompt(w *promptWindow, send bool) {
	if w.editor == nil || w.writing || w.placed || m.away() {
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
	if w.late {
		m.readFirst(w, text, send)
	} else {
		m.putPrompt(w, text, send)
	}
	m.relayout()
}

func (m *Model) putPrompt(w *promptWindow, text string, send bool) {
	method, req, failed := w.request(text, send)
	done := func(err error) {
		w.writing = false
		w.editor.SetReadOnly(false)
		var e *proto.Error
		w.doubted = w.doubted || err != nil && !errors.As(err, &e)
		switch {
		case err == nil:
			m.closePrompt(w)
		case send:
			m.failedSend(w, err)
		case unknownMethod(err):
			w.note = failed + "the server there is too old"
			m.tellOutdated(w.home.id, "Writing a prompt")
		default:
			w.note = failed + reason(err)
		}
		m.catchUp(w, err == nil)
	}
	m.callPrompt(w, method, req, func(_ json.RawMessage, err error) {
		var e *proto.Error
		if send && errors.As(err, &e) && e.Code == api.CodeUnknownMethod {
			m.sendInSteps(w, text, done)
			return
		}
		done(err)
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
func (m *Model) failedSend(w *promptWindow, err error) {
	var e *proto.Error
	switch {
	case !errors.As(err, &e):
		w.placed, w.note = true, "It is not known whether the text was sent: "+err.Error()
	case e.Code == api.CodeUnknownMethod:
		w.note = "Not sent: the server there is too old"
		m.tellOutdated(w.home.id, "Sending a prompt")
	default:
		w.placed, w.note = e.Code == api.CodePromptUnsent, "Not sent: "+e.Message
	}
	if !w.stays || !w.placed {
		return
	}
	// The line reads the field before it writes there again, or asks where it cannot, so nothing is put there twice.
	if note := w.note; e != nil {
		m.closePrompt(w) // the text is in the field
		w.note = note
	}
	w.placed = false
}

// cancelPrompt closes the window, asking first if that would lose text. While
// the prompt is read the pane takes no input, so the window stays until then.
func (m *Model) cancelPrompt(w *promptWindow) {
	switch {
	case w.writing:
	case w.editor == nil && w.refused == nil:
		w.leaving, m.dirty = true, true
	case !w.modified():
		m.dropPrompt(w)
		m.relayout()
	default:
		m.show(&dialog{
			title: "Discard changes?", lines: []string{"Your changes to the prompt will be lost."},
			buttons: []string{"Keep editing", "Discard"}, lost: w.hidden,
			picks: []func(*Model){nil, func(m *Model) {
				m.dropPrompt(w)
				m.relayout()
			}},
		})
	}
}
