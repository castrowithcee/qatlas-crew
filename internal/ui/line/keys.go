package line

import (
	"unicode"

	tea "charm.land/bubbletea/v2"
)

// Clipboard is where the keys that copy and paste reach. Paste only asks: the
// text comes later, for Insert.
type Clipboard interface {
	Copy(text string)
	Paste()
}

type stroke struct {
	code rune
	mod  tea.KeyMod
}

var movements = map[stroke]func(*Line) int{
	{tea.KeyLeft, 0}: (*Line).previous, {'b', tea.ModCtrl}: (*Line).previous,
	{tea.KeyRight, 0}: (*Line).next, {'f', tea.ModCtrl}: (*Line).next,
	{tea.KeyHome, 0}: start,
	{tea.KeyEnd, 0}:  end, {'e', tea.ModCtrl}: end,
	{'b', tea.ModAlt}: func(l *Line) int { return l.word(true) },
	{'f', tea.ModAlt}: func(l *Line) int { return l.word(false) },
}

func start(*Line) int { return 0 }
func end(l *Line) int { return len(l.text) }

// deletions are how far the keys that delete reach from the cursor. A selection
// they delete instead.
var deletions = map[stroke]func(*Line) int{
	{tea.KeyBackspace, 0}: (*Line).previous, {'h', tea.ModCtrl}: (*Line).previous,
	{tea.KeyDelete, 0}: (*Line).next, {'d', tea.ModCtrl}: (*Line).next,
	{'u', tea.ModCtrl}: start, {'k', tea.ModCtrl}: end,
	{'w', tea.ModCtrl}: wordBack, {tea.KeyBackspace, tea.ModCtrl}: wordBack, {tea.KeyBackspace, tea.ModAlt}: wordBack,
	{'d', tea.ModAlt}: func(l *Line) int { return l.word(false) },
}

func wordBack(l *Line) int { return l.word(true) }

// Key takes a key that moves, selects, changes, copies or pastes text. Enter and
// esc are for whoever owns the line.
func (l *Line) Key(k tea.Key, clip Clipboard) {
	s := stroke{k.Code, k.Mod & (tea.ModShift | tea.ModCtrl | tea.ModAlt | tea.ModMeta | tea.ModSuper | tea.ModHyper)}
	if k.BaseCode != 0 && s.code > unicode.MaxASCII {
		s.code = k.BaseCode // another layout than the Latin one
	}
	if l.move(s) || l.erase(s) || l.command(s, clip) {
		return
	}
	if k.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
		l.insert(k.Text, typed)
	}
}

// move moves the cursor. With shift the selection follows it.
func (l *Line) move(s stroke) bool {
	extend := false
	switch s.code {
	case tea.KeyLeft, tea.KeyRight, tea.KeyHome, tea.KeyEnd:
		extend = s.mod == tea.ModShift
		s.mod &^= tea.ModShift
	}
	to, ok := movements[s]
	if !ok {
		return false
	}
	at := to(l)
	if from, to := l.selection(); from != to && !extend {
		switch s.code { // the arrows only leave the selection
		case tea.KeyLeft:
			at = from
		case tea.KeyRight:
			at = to
		}
	}
	l.goTo(at, extend)
	return true
}

func (l *Line) goTo(at int, extend bool) {
	l.cursor, l.last = at, otherChange
	if !extend {
		l.anchor = at
	}
}

func (l *Line) erase(s stroke) bool {
	reach, ok := deletions[s]
	if !ok {
		return false
	}
	from, to := l.selection()
	if from == to {
		at := reach(l)
		from, to = min(at, l.cursor), max(at, l.cursor)
	}
	how := otherChange
	if s.mod == 0 {
		how = deleted
	}
	l.replace(from, to, "", how)
	return true
}

func (l *Line) command(s stroke, clip Clipboard) bool {
	if s.mod != tea.ModCtrl {
		return false
	}
	switch s.code {
	case 'a':
		l.selectAll()
	case 'c', 'x':
		from, to := l.selection()
		if from == to || l.Secret {
			break
		}
		clip.Copy(l.text[from:to])
		if s.code == 'x' {
			l.replace(from, to, "", otherChange)
		}
	case 'v':
		clip.Paste()
	case 'z':
		l.undo()
	case 'y':
		l.redo()
	default:
		return false
	}
	return true
}

func (l *Line) selectAll() { l.anchor, l.cursor, l.last = 0, len(l.text), otherChange }
