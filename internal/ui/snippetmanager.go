package ui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetmanage"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsource"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// providedSources are offered and off until the person turns them on.
var providedSources = []snippetsource.Provided{{Name: "qatlas", Address: "https://github.com/castrowithcee/qatlas-snippets"}}

// snippetSources is the management of the sources of snippets. It is always
// that of this machine, whichever machine the window shows.
type snippetSources struct {
	manager *snippetsource.Manager
	// wrap stands in for the ways to a remote in tests.
	wrap  func(snippetsource.Folder) snippetsource.Folder
	panel *snippetmanage.Panel
	texts sourceTexts // of the panel
	err   error       // why there is no panel
	open  bool        // the panel shows in the settings
	stale bool        // a transfer changed what the panel shows
	sync  snippetTransfer
}

// snippetManager returns the manager of the snippet folder. It reads nothing.
func (m *Model) snippetManager() (*snippetsource.Manager, error) {
	s := &m.sources
	if s.manager != nil {
		return s.manager, nil
	}
	if m.side.SnippetsDir == "" {
		return nil, errors.New("There is no snippet folder here.")
	}
	folder, err := snippetsync.New(m.side.SnippetsDir)
	if err != nil {
		return nil, err
	}
	var f snippetsource.Folder = folder
	if s.wrap != nil {
		f = s.wrap(f)
	}
	s.manager, err = snippetsource.New(providedFolder{f}, snippetsource.Options{Own: ownSource, Provided: providedSources})
	return s.manager, err
}

func (m *Model) newSourcePanel() (*snippetmanage.Panel, error) {
	manager, err := m.snippetManager()
	if err != nil {
		return nil, err
	}
	keys, ids := sourceKeys()
	text, err := tui.NewTranslator(i18n.English, snippetmanage.Catalog(), keys)
	if err != nil {
		return nil, err
	}
	m.sources.texts = sourceTexts{text, m}
	return snippetmanage.New(snippetmanage.Spec{Keys: ids, Manager: manager, Changed: m.syncSnippetsSoon}, keys, m.sources.texts)
}

// followSources starts the panel when the settings show it and closes it when
// they no longer do, however they went.
func (m *Model) followSources() {
	s := &m.sources
	page, ok := m.pop.(*settingsPage)
	switch shows := ok && page.snippets(); {
	case !shows && s.open:
		s.open = false
		s.panel.Close()
	case shows && !s.open:
		if s.panel == nil {
			s.panel, s.err = m.newSourcePanel()
		}
		if s.panel != nil {
			s.open, page.inSources, s.stale = true, false, false
			s.panel.SetFocused(false)
			m.later = append(m.later, s.panel.Start())
			m.relayout()
		}
	case s.open:
		// The panel reads again only from its start, which would drop what is done in it.
		if s.stale && !page.inSources {
			s.stale = false
			m.later = append(m.later, s.panel.Start())
		}
		if cmd := s.panel.TakeCmd(); cmd != nil {
			m.later = append(m.later, cmd)
		}
	}
}

// sourceMessage hands the replies of the panel to it, also after it was closed.
func (m *Model) sourceMessage(msg tea.Msg) bool {
	if m.sources.panel == nil {
		return false
	}
	cmd, ok := m.sources.panel.Handle(msg)
	if ok {
		if cmd != nil {
			m.later = append(m.later, cmd)
		}
		m.relayout()
	}
	return ok
}

// sourceTexts gives the panel the icons of crew and names folders from the home
// folder. Buttons that also answer a question have no icon.
type sourceTexts struct {
	tui.Translator
	m *Model
}

var iconedSourceTexts = []tui.TextID{snippetmanage.TextButtonConnect, snippetmanage.TextButtonSync,
	snippetmanage.TextButtonAdd, snippetmanage.TextButtonAccess, snippetmanage.TextButtonShowKey,
	snippetmanage.TextButtonHostKey}

func (t sourceTexts) Lookup(id tui.TextID, args ...any) string {
	if (id == snippetmanage.TextCountOne || id == snippetmanage.TextCountMany) && len(args) == 2 {
		if folder, ok := args[1].(string); ok {
			args = []any{args[0], shortPath(folder)}
		}
	}
	text := t.Translator.Lookup(id, args...)
	if i := slices.Index(iconedSourceTexts, id); i >= 0 {
		if icon := t.icon(id); icon != "" {
			return standIn(i, ansi.StringWidth(icon)) + " " + text
		}
	}
	return text
}

func (t sourceTexts) icon(id tui.TextID) string {
	return t.m.iconStyles().Icon(look.ActionIcon(t.Translator.Lookup(id)))
}

// standIn is a printable character as wide as the icon of the text i, which hardly anybody writes: a sign of the
// Phaistos disc or a compatibility ideograph. The buttons of the kit mask an icon itself.
func standIn(i, width int) string {
	if width == 1 {
		return string(rune(0x101D0 + i))
	}
	return string(rune(0x2F800 + i))
}

// iconed puts the icons into view in place of what stands in for them.
func (t sourceTexts) iconed(view string) string {
	var pairs []string
	for i, id := range iconedSourceTexts {
		if icon := t.icon(id); icon != "" {
			// With the start of the name, so that the same character in an address stays.
			name := " " + t.Translator.Lookup(id)[:1]
			pairs = append(pairs, standIn(i, ansi.StringWidth(icon))+name, icon+name)
		}
	}
	return strings.NewReplacer(pairs...).Replace(view)
}

// sourcesView draws the panel of the sources.
func (m *Model) sourcesView(width, height int) (string, []tui.Target) {
	view, targets := m.sources.panel.View(m.iconStyles(), width, height)
	return m.sources.texts.iconed(view), targets
}

// sourceKeys are the keys of the panel.
func sourceKeys() (*tui.Keymap, snippetmanage.Keys) {
	actions := tui.StandardActions()
	add := func(id tui.ActionID, level tui.KeyLevel, help tui.TextID, key string) tui.ActionID {
		actions = append(actions, tui.Action{ID: id, Level: level, DefaultKeys: []string{key}, Help: help})
		return id
	}
	move := func(id tui.ActionID, help tui.TextID, key string) tui.ActionID {
		return add(id, tui.LevelMove, help, key)
	}
	ids := snippetmanage.Keys{
		Form: tui.FormKeys{
			Up: move("sources.up", tui.TextKeyUp, "up"), Down: move("sources.down", tui.TextKeyDown, "down"),
			Next: move("sources.next", tui.TextKeyNext, "tab"), Prev: move("sources.prev", tui.TextKeyPrevious, "shift+tab"),
			PageUp: move("sources.pageup", tui.TextKeyPageUp, "pgup"), PageDown: move("sources.pagedown", tui.TextKeyPageDown, "pgdown"),
			Left: move("sources.left", tui.TextKeyLeft, "left"), Right: move("sources.right", tui.TextKeyRight, "right"),
			First: move("sources.first", tui.TextKeyFirst, "home"), Last: move("sources.last", tui.TextKeyLast, "end"),
			Enter: move("sources.enter", tui.TextKeyEnter, "enter"), Toggle: move("sources.toggle", tui.TextKeyToggle, "space"),
			Save: tui.ActionSave, Back: tui.ActionBack,
		},
		Confirm: add("sources.yes", tui.LevelConfirm, tui.TextKeyYes, "y"),
		Cancel:  add("sources.no", tui.LevelConfirm, tui.TextKeyNo, "n"),
	}
	keys, err := tui.NewKeymap(actions, tui.CharsetUnicode)
	if err != nil {
		panic(fmt.Sprintf("the keys of the sources of snippets: %v", err))
	}
	return keys, ids
}
