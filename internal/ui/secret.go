package ui

import (
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/ui/line"
)

// maxSecret is the longest secret that can be typed. The buffer never grows, so no copy of it is left behind.
const maxSecret = 1023

// SecretQuestion asks for a password, or with NoInput only for consent. The frame shows a mark for each typed
// character, never the text, and adds the machine it is about. Exactly one of Answer and Cancel comes back to Update.
type SecretQuestion struct {
	Title   string
	Lines   []string // may hold untrusted names
	Problem string   // why it is asked again, "" at first
	Accept  string   // the label of the button that answers
	NoInput bool
	// Answer makes the message with what was typed, nil with NoInput. The bytes are overwritten once Update returns.
	Answer func(secret []byte) tea.Msg
	Cancel tea.Msg
}

// secretAsk is the window of a SecretQuestion.
type secretAsk struct {
	*dialog
	value  []byte // nil with NoInput and once it was answered
	answer func(*Model, []byte)
	cancel func(*Model)
}

// AskSecret implements Host.
func (h areaHost) AskSecret(q SecretQuestion) {
	if h.gone() {
		return
	}
	area, client := h.of, h.m.client.Client
	tell := func(m *Model, msg tea.Msg) {
		// The area itself, also once another machine shows, so that it can end what it started on its connection.
		if cmd, _ := area.Update(msg); cmd != nil {
			m.later = append(m.later, area.brings(cmd))
		}
		m.dirty = true
	}
	d := &dialog{title: q.Title, problem: q.Problem, buttons: []string{q.Accept, "Cancel"}}
	for _, l := range append(q.Lines, "Machine: "+machineName(h.m.machine.now)) {
		d.lines = append(d.lines, clean(l, false))
	}
	d.lost = func(m *Model) bool { return h.gone() || m.client.Client != client }
	s := &secretAsk{dialog: d,
		answer: func(m *Model, secret []byte) { tell(m, q.Answer(secret)) },
		cancel: func(m *Model) { tell(m, q.Cancel) },
	}
	if !q.NoInput {
		s.value, d.input = make([]byte, 0, maxSecret), &renaming{Line: line.Line{Secret: true}}
	}
	h.m.show(s)
	h.m.secret = s
}

// dropSecret wipes a question for a secret that left the screen without an answer, and tells who asked.
func (m *Model) dropSecret() {
	s := m.secret
	if s == nil {
		return
	}
	if m.pop == overlay(s) {
		if !s.lost(m) {
			return
		}
		m.closePopup()
	}
	m.secret = nil
	s.wipe()
	s.cancel(m)
}

func (s *secretAsk) wipe() { clear(s.value[:cap(s.value)]) }

func (s *secretAsk) submit(m *Model) {
	value := s.value
	s.value, m.secret = nil, nil
	m.closePopup()
	m.client.Ordered(func() {
		defer clear(value[:cap(value)])
		if !s.lost(m) {
			s.answer(m, value)
		}
	})
}

// add puts text in place of what is selected. The input holds a mark for each character instead: only marks ever go
// into a string.
func (s *secretAsk) add(m *Model, text string) {
	printable := func(r rune) bool { return !unicode.IsControl(r) }
	if s.input == nil || !strings.ContainsFunc(text, printable) {
		return
	}
	from, to := s.input.Selection()
	s.cut(from, to)
	at, n := s.offset(from), 0
	for _, r := range text {
		if !printable(r) {
			continue
		}
		size := utf8.RuneLen(r)
		if len(s.value)+size > cap(s.value) {
			break
		}
		s.value = s.value[:len(s.value)+size]
		copy(s.value[at+size:], s.value[at:])
		at, n = at+utf8.EncodeRune(s.value[at:], r), n+1
	}
	s.problem = ""
	if n == 0 && from != to {
		s.input.Key(tea.Key{Code: tea.KeyDelete}, ownClipboard{m})
	}
	s.input.Insert(strings.Repeat("*", n))
	m.relayout()
}

// offset is where a character starts, counted from 0.
func (s *secretAsk) offset(character int) (at int) {
	for range character {
		_, size := utf8.DecodeRune(s.value[at:])
		at += size
	}
	return at
}

// cut removes the characters between two positions and wipes what they leave behind.
func (s *secretAsk) cut(from, to int) {
	a, b := s.offset(from), s.offset(to)
	n := a + copy(s.value[a:], s.value[b:])
	clear(s.value[n:])
	s.value = s.value[:n]
}

// edit takes a key that moves, selects, deletes or pastes.
func (s *secretAsk) edit(m *Model, k tea.Key) {
	before := len(s.input.String())
	s.input.Key(k, ownClipboard{m})
	if gone := before - len(s.input.String()); gone > 0 {
		at, _ := s.input.Selection()
		s.cut(at, at+gone)
		s.problem = ""
	}
	m.relayout()
}

func (s *secretAsk) key(m *Model, k tea.Key) {
	switch {
	case k.Code == tea.KeyEscape:
		m.closePopup()
	case k.Code == tea.KeyEnter || k.Code == tea.KeyKpEnter:
		s.choose(m, s.at)
	case s.moveChoice(k):
		m.relayout()
	case s.input == nil:
	case k.Text != "" && k.Mod&(tea.ModCtrl|tea.ModAlt) == 0:
		s.add(m, k.Text)
	default:
		s.edit(m, k)
	}
}

func (s *secretAsk) paste(m *Model, text string) { s.add(m, strings.TrimRight(text, "\r\n")) }

func (s *secretAsk) choose(m *Model, button int) {
	if button == 0 {
		s.submit(m)
		return
	}
	m.closePopup()
}

func (s *secretAsk) gesture(m *Model, t target, g Gesture) {
	switch {
	case g.Kind == WheelStep && !g.Sideways:
		s.scroll(m, g.Steps*wheelRows)
	case t.action == actField && m.fieldGesture(s.input, g):
		m.relayout()
	case g.Kind == Click && t.kind == onOutside:
		m.closePopup()
	case g.Kind == Click && g.Button == Left && t.kind == onItem:
		s.choose(m, t.row)
	}
}
