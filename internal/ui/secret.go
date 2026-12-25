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
	area, client := h.m.areas.list[h.i-1], h.m.client.Client
	tell := func(m *Model, msg tea.Msg) {
		// The area itself, also once another machine shows, so that it can end what it started on its connection.
		if cmd, _ := area.Update(msg); cmd != nil {
			m.later = append(m.later, ofSet(h.set, cmd))
		}
		m.dirty = true
	}
	d := &dialog{title: q.Title, buttons: []string{q.Accept, "Cancel"}}
	for _, l := range append(q.Lines, "Machine: "+machineName(h.m.machine.now)) {
		d.lines = append(d.lines, clean(l, false))
	}
	d.lost = func(m *Model) bool { return h.gone() || m.client.Client != client }
	s := &secretAsk{dialog: d,
		answer: func(m *Model, secret []byte) { tell(m, q.Answer(secret)) },
		cancel: func(m *Model) { tell(m, q.Cancel) },
	}
	if !q.NoInput {
		s.value, d.input = make([]byte, 0, maxSecret), &renaming{}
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

// mask shows a mark for each typed character. Only marks ever go into a string.
func (s *secretAsk) mask(m *Model) {
	s.input.Line = line.New(strings.Repeat("*", utf8.RuneCount(s.value)))
	m.relayout()
}

func (s *secretAsk) add(m *Model, text string) {
	if s.input == nil {
		return
	}
	for _, r := range text {
		if !unicode.IsControl(r) && len(s.value)+utf8.RuneLen(r) <= cap(s.value) {
			s.value = utf8.AppendRune(s.value, r)
		}
	}
	s.mask(m)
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
	case k.Code == 'v' && k.Mod == tea.ModCtrl:
		m.pasteKey()
	case k.Code == tea.KeyBackspace:
		_, n := utf8.DecodeLastRune(s.value)
		clear(s.value[len(s.value)-n:])
		s.value = s.value[:len(s.value)-n]
		s.mask(m)
	case k.Code == 'u' && k.Mod == tea.ModCtrl:
		s.wipe()
		s.value = s.value[:0]
		s.mask(m)
	default:
		s.add(m, k.Text)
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
		s.scroll(m, g.Steps)
	case g.Kind == Click && t.kind == onOutside:
		m.closePopup()
	case g.Kind == Click && g.Button == Left && t.kind == onItem:
		s.choose(m, t.row)
	}
}
