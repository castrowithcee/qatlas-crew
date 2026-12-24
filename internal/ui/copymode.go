// The keys of copy mode follow herdr (src/client/shell/copy_mode.rs), Copyright
// herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package ui

import (
	"encoding/json"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
)

// copyMotions are the keys that move the cursor, by name or typed character.
var copyMotions = map[string]string{
	"h": "left", "j": "down", "k": "up", "l": "right",
	"left": "left", "down": "down", "up": "up", "right": "right",
	"g": "top", "G": "bottom", "0": "line_start", "home": "line_start", "$": "line_end", "end": "line_end",
	"^": "first_non_blank", "{": "paragraph_up", "}": "paragraph_down",
	"w": "next_word", "b": "previous_word", "e": "word_end",
	"W": "next_big_word", "B": "previous_big_word", "E": "big_word_end",
	"pgup": "page_up", "pgdown": "page_down", "ctrl+b": "page_up", "ctrl+f": "page_down",
	"ctrl+u": "half_page_up", "ctrl+d": "half_page_down",
}

func (m *Model) startCopy() {
	m.leaveMode()
	m.clearSelection()
	m.mode = keyMode{kind: copyModeOn, pane: m.client.Focused()}
	m.copyStep(m.mode.pane, api.CopyStart)
	m.relayout()
}

// copyCommand is the typed character of a key, else its name.
func copyCommand(k tea.Key, name string) string {
	if k.Mod&^tea.ModShift == 0 && k.Text != "" && k.Text != " " {
		return k.Text
	}
	return name
}

func (m *Model) copyKey(k tea.Key, name string) {
	if k.Code >= tea.KeyLeftShift && k.Code <= tea.KeyIsoLevel5Shift {
		return
	}
	if m.mode.search != nil {
		m.searchKey(k)
		return
	}
	m.mode.missed = false
	command := copyCommand(k, name)
	if motion, ok := copyMotions[command]; ok {
		m.copyStep(m.mode.pane, motion)
	} else {
		m.copyAction(command)
	}
	m.relayout()
}

func (m *Model) copyAction(command string) {
	switch command {
	case "esc":
		m.copyEscape()
	case "q":
		m.leaveMode()
	case "v", "space", " ":
		m.mode.selecting = true
		m.copyStep(m.mode.pane, api.CopySelect)
	case "V":
		m.mode.selecting = true
		m.copyStep(m.mode.pane, api.CopySelectLines)
	case "enter", "y":
		// The search still running moves the cursor, so it goes first.
		if m.mode.yanking = m.mode.asked > m.mode.answered; !m.mode.yanking {
			m.yank()
		}
	case "/", "?":
		m.mode.search, m.mode.backward = new(string), command == "?"
	case "n", "N":
		if m.mode.query != "" {
			m.find(m.mode.backward != (command == "N"))
		}
	}
}

// copyEscape drops the selection and the search, and leaves if there is
// neither.
func (m *Model) copyEscape() {
	if !m.mode.selecting && m.mode.query == "" {
		m.leaveMode()
		return
	}
	if m.mode.selecting {
		m.mode.selecting = false
		m.copyStep(m.mode.pane, api.CopyUnselect)
	}
	if m.mode.query != "" {
		m.mode.query, m.mode.count, m.mode.yanking = "", api.CopyResult{}, false
		m.mode.answered = m.mode.asked
		m.copyStep(m.mode.pane, api.CopyFind) // without text it ends the search
	}
}

// yank copies the selection and leaves copy mode, which the server does with
// the same request.
func (m *Model) yank() {
	pane := m.mode.pane
	m.mode, m.dirty = keyMode{}, true
	m.client.Call(api.MethodPaneCopyMode, api.PaneCopy{Pane: pane, Do: api.CopyYank},
		func(res json.RawMessage, err error) {
			m.refused(client.Complaint(err))
			var out api.CopyResult
			if err == nil && json.Unmarshal(res, &out) == nil && out.Text != "" {
				m.clip = out.Text
			}
		})
}

func (m *Model) searchKey(k tea.Key) {
	text := m.mode.search
	switch k.Code {
	case tea.KeyEscape:
		m.mode.search = nil
	case tea.KeyEnter, tea.KeyKpEnter:
		m.mode.search = nil
		if *text != "" {
			m.mode.query = *text
			m.find(m.mode.backward)
		}
	case tea.KeyBackspace:
		if r := []rune(*text); len(r) > 0 {
			*text = string(r[:len(r)-1])
		}
	default:
		if k.Mod&^tea.ModShift == 0 {
			*text += clean(k.Text, false)
		}
	}
	m.relayout()
}

func (m *Model) find(backward bool) {
	pane := m.mode.pane
	req := api.PaneCopy{Pane: pane, Do: api.CopyFind, Text: m.mode.query, Backward: backward}
	m.mode.asked++
	n := m.mode.asked
	m.client.Call(api.MethodPaneCopyMode, req, func(res json.RawMessage, err error) {
		m.refused(client.Complaint(err))
		if m.mode.kind != copyModeOn || m.mode.pane != pane || n <= m.mode.answered {
			return
		}
		m.mode.answered = n
		var out api.CopyResult
		if err == nil && json.Unmarshal(res, &out) == nil {
			m.mode.missed, m.mode.count = !out.Found, out
			m.relayout()
		}
		if m.mode.yanking && n == m.mode.asked {
			m.yank()
		}
	})
}
