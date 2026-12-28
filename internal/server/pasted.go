package server

import (
	"bytes"
	"regexp"
	"slices"
	"sync"

	"github.com/castrowithcee/qatlas-crew/internal/promptedit"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

const (
	maxPastes      = 32
	maxPastedBytes = 512 << 10
)

// An Enter, not behind escape, which makes it a line break, or Ctrl+C, which
// empties the field.
var submitKeys = regexp.MustCompile(`(^|[^\x1b])\r|\x1b\[13u|\x03|\x1b\[99;5u`)

// pastes are the texts pasted into a pane since its prompt was last sent off,
// which an agent may show as blocks. They are content of the user: kept in
// memory only, and never part of a log, an error, an event or a saved session.
type pastes struct {
	mu    sync.Mutex
	texts []string // in order of pasting, "" for one that was not kept
	run   uint64   // of the agent they were pasted into, see pane.agentRun
	size  int
	lost  bool // some are not known, so that none can be told apart
	over  bool // the pane has ended
}

// splitPastes returns the texts of the bracketed pastes in b, and the rest of
// it. whole is false if one of them does not end in b.
func splitPastes(b []byte) (texts []string, rest []byte, whole bool) {
	for {
		before, after, found := bytes.Cut(b, pasteStart)
		rest = append(rest, before...)
		if !found {
			return texts, rest, true
		}
		text, behind, found := bytes.Cut(after, pasteEnd)
		if !found {
			return texts, rest, false
		}
		texts, b = append(texts, string(text)), behind
	}
}

// submits reports whether input sends off or empties a prompt.
func submits(b []byte) bool {
	_, rest, _ := splitPastes(b)
	return submitKeys.Match(rest)
}

// listOpen reports whether Enter would choose something in the agent.
func (p *pane) listOpen() bool {
	agent, _ := p.agentRun()
	if !promptedit.Supports(agent) {
		return false
	}
	open := false
	_ = p.withEmulator(func(emu *vt.Emulator) error {
		s, err := emu.Screen()
		open = err == nil && promptedit.ListOpen(s, promptedit.Kind(agent))
		return nil
	})
	return open
}

// notePasted takes note of input that the program of the pane has been given.
func (p *pane) notePasted(b []byte) {
	_, run := p.agentRun()
	texts, rest, whole := splitPastes(b)
	k := &p.pastes
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.over {
		return
	}
	if run != k.run || submitKeys.Match(rest) {
		k.texts, k.size, k.lost, k.run = nil, 0, false, run
	}
	// An Enter behind a paste in the same input has sent that off too.
	if submitKeys.Match(rest) {
		return
	}
	k.lost = k.lost || !whole
	for _, text := range texts {
		k.add(promptedit.Normalized(text))
	}
}

func (k *pastes) add(text string) {
	switch {
	case !promptedit.Folds(text):
		return
	case len(k.texts) == maxPastes:
		k.lost = true
		return
	case len(text) > maxPrompt:
		text = "" // too long to edit anyway
	}
	k.texts, k.size = append(k.texts, text), k.size+len(text)
	for i := 0; k.size > maxPastedBytes; i++ {
		k.size, k.texts[i] = k.size-len(k.texts[i]), ""
	}
}

func (k *pastes) forget() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.texts, k.size, k.lost = nil, 0, false
}

func (k *pastes) end() {
	k.forget()
	k.mu.Lock()
	defer k.mu.Unlock()
	k.over = true
}

// Pasted returns the texts pasted into the agent that runs now.
func (t *promptPane) Pasted() []string {
	k := &t.p.pastes
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.lost || k.run != t.run {
		return nil
	}
	return slices.Clone(k.texts)
}
