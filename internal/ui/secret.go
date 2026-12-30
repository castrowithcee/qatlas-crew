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

// secretQuestion asks for a password, or with noInput only for consent. The frame shows a mark for each typed
// character, never the text, and adds the machine it is about. Exactly one of answer and cancel is called.
type secretQuestion struct {
	title   string
	lines   []string // may hold untrusted names
	problem string   // why it is asked again, "" at first
	accept  string   // the label of the button that answers
	noInput bool
	refuses bool // Cancel is chosen at first
	// answer gets what was typed, nil with noInput. The bytes are overwritten once it returns.
	answer func(secret []byte)
	cancel func()
	lost   func() bool // nobody waits for it any more
}

// secretAsk is the window of a secretQuestion.
type secretAsk struct {
	*dialog
	value  []byte // nil with noInput and once it was answered
	answer func([]byte)
	cancel func()
}

// askSecret opens a question about the machine with that name, whose answer is never shown. It waits for the end of
// another one.
func (m *Model) askSecret(machine string, q secretQuestion) {
	if m.secret != nil {
		m.sudo.later = append(m.sudo.later, func() { m.askSecret(machine, q) })
		return
	}
	d := &dialog{title: q.title, problem: q.problem, buttons: []string{q.accept, "Cancel"}, tips: []string{"Go on with sudo"}, under: m.pop}
	for _, l := range append(q.lines, "Machine: "+machine) {
		d.lines = append(d.lines, clean(l, false))
	}
	d.lost = func(*Model) bool { return q.lost() }
	if q.refuses {
		d.at = 1
	}
	s := &secretAsk{dialog: d, answer: q.answer, cancel: q.cancel}
	if !q.noInput {
		s.value, d.input = make([]byte, 0, maxSecret), &renaming{Line: line.Line{Secret: true}}
	}
	m.show(s)
	m.secret = s
}

// dropSecret wipes a question for a secret that left the screen without an answer, and tells who asked. Then the next
// one shows.
func (m *Model) dropSecret() {
	m.dropLostSecret()
	for m.secret == nil && len(m.sudo.later) > 0 {
		next := m.sudo.later[0]
		m.sudo.later = m.sudo.later[1:]
		next()
		m.dropLostSecret() // nobody may wait for it any more
	}
}

func (m *Model) dropLostSecret() {
	s := m.secret
	if s == nil {
		return
	}
	if m.pop == overlay(s) {
		if !s.lost(m) {
			return
		}
		s.close(m)
	}
	m.secret = nil
	s.wipe()
	s.cancel()
	m.dirty = true
}

func (s *secretAsk) wipe() { clear(s.value[:cap(s.value)]) }

func (s *secretAsk) submit(m *Model) {
	value := s.value
	s.value, m.secret = nil, nil
	s.close(m)
	m.client.Ordered(func() {
		defer clear(value[:cap(value)])
		if s.lost(m) {
			s.cancel()
		} else {
			s.answer(value)
		}
		m.dirty = true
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
		s.close(m)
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
	s.close(m)
}

func (s *secretAsk) gesture(m *Model, t target, g Gesture) {
	switch {
	case g.Kind == WheelStep && !g.Sideways:
		s.scroll(m, g.Steps*wheelRows)
	case t.action == actField && m.fieldGesture(s.input, g):
		m.relayout()
	case g.Kind == Click && t.kind == onOutside:
		s.close(m)
	case g.Kind == Click && g.Button == Left && t.kind == onItem:
		s.choose(m, t.row)
	}
}
