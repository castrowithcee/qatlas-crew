package ui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// Text of prompts goes over an update of this client in files of their own, which the next client reads and removes.
// Unlike drafts they open again as windows. Nothing is sent.

const heldPattern = "update-*.v1.json"

type heldPrompt struct {
	Machine   string   `json:"machine"`
	Target    string   `json:"target"`
	SSHConfig string   `json:"ssh_config"`
	Session   string   `json:"session"`
	Pane      state.ID `json:"pane"`
	Text      string   `json:"text"`
	Line      int      `json:"line"`   // of the cursor, from 1
	Column    int      `json:"column"` // in code points, from 1
	Took      string   `json:"took"`
	As        string   `json:"as"`
	Insert    bool     `json:"insert"`
	Placed    bool     `json:"placed"`
	Doubted   bool     `json:"doubted"`
	Owner     string   `json:"owner"` // see draftReports
}

// holdPrompts keeps the windows with text for the next client. What cannot be kept so is left to keepPrompts.
func (m *Model) holdPrompts() {
	p := m.side.Prompts
	if p == nil || p.Dir == "" {
		return
	}
	var held []heldPrompt
	var of []*promptWindow
	for _, w := range m.prompts {
		if w.editor == nil || w.gone || w.kept || w.blank() {
			continue
		}
		text, _ := w.editor.Snapshot()
		line, column := w.editor.Position()
		held = append(held, heldPrompt{w.home.id, w.home.target, w.home.sshConfig, w.home.session, w.pane, text, line, column,
			w.took, w.as, w.insert, w.placed || w.writing, w.doubted, m.drafts.owner(w.home.id)})
		of = append(of, w)
	}
	if len(held) == 0 || writeHeld(p.Dir, held) != nil {
		return
	}
	for _, w := range of {
		w.kept = true
	}
}

func writeHeld(dir string, held []heldPrompt) error {
	data, err := json.Marshal(held)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".update-*.tmp") // readable by the user only
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Sync(), f.Close()); err == nil {
		name := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f.Name()), "."), ".tmp") + ".v1.json"
		err = os.Rename(f.Name(), filepath.Join(dir, name))
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

// restorePrompts opens the windows again that an earlier client has held.
func (m *Model) restorePrompts() {
	p := m.side.Prompts
	if p == nil || p.Dir == "" {
		return
	}
	files, _ := filepath.Glob(filepath.Join(p.Dir, heldPattern))
	for _, file := range files {
		data, err := os.ReadFile(file)
		var held []heldPrompt
		if err != nil || json.Unmarshal(data, &held) != nil || os.Remove(file) != nil {
			continue // it stays for the user to look at
		}
		for _, h := range held {
			m.restorePrompt(h)
		}
	}
}

func (m *Model) restorePrompt(h heldPrompt) {
	editor, err := newPromptEditor("")
	at := cursorOffset(h.Text, h.Line, h.Column)
	// Loading what stands behind the cursor and pasting the rest before it leaves the cursor where it was.
	if err != nil || editor.Load(h.Text[at:]) != nil {
		return
	}
	editor.Paste(h.Text[:at])
	in := home{h.Machine, h.Target, h.SSHConfig, h.Session}
	h.As = config.PromptLayoutNamed(h.As)
	w := &promptWindow{pane: h.Pane, home: in, editor: editor, as: h.As, size: m.promptSizeOf(in, h.Pane),
		took: h.Took, insert: h.Insert, placed: h.Placed, doubted: h.Doubted, late: true, restored: true,
		idle: h.As == config.PromptSidebar}
	if h.Placed {
		w.note = "It is not known whether the text was sent."
	}
	m.prompts = append(m.prompts, w)
	m.adoptDrafts(h.Machine, h.Owner)
}

// cursorOffset is the byte of text where the cursor at line and column stands.
func cursorOffset(text string, line, column int) int {
	at := 0
	for ; line > 1; line-- {
		next := strings.IndexByte(text[at:], '\n')
		if next < 0 {
			return len(text)
		}
		at += next + 1
	}
	for i := range text[at:] {
		if column--; column < 1 || text[at+i] == '\n' {
			return at + i
		}
	}
	return len(text)
}
