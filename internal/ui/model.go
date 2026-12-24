package ui

import (
	"errors"
	"os"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/browser"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/clipboard"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// pasteChunk keeps a paste below the size of a request however it is encoded.
const pasteChunk = 256 << 10

// ErrNoSpace ends a client when the last space has closed.
var ErrNoSpace = errors.New("the last space was closed")

type (
	// wakeMsg says that the client has something to take in.
	wakeMsg struct{}
	// quitMsg ends the user interface from outside.
	quitMsg struct{}
)

// Model is the user interface of an attached client.
type Model struct {
	client *client.Client
	router *Router
	now    func() time.Time

	hostname      string // of this machine
	title         windowTitle
	width, height int
	method        ansi.Method // how the renderer measures text
	room          api.Size    // told to the server
	cell          cellSize
	home          string // of the server's user, "" if unknown
	pixels        pixelMouse
	started       bool // there was a tab to show

	prefix    bool
	keys      keyBar        // over the screen while the prefix waits
	mode      keyMode       // copy or resize mode
	swallowed map[rune]bool // keys whose press did not go to the program
	lastText  string        // typed by the last key press
	kbd       keyboard

	targets   map[string]target // what the surfaces of the router stand for
	areas     areaState
	side      sideState
	alerts    alertState
	picker    *picker       // nil unless the user picks a folder
	prompt    *promptWindow // over the panes, nil if closed
	rename    *renaming     // the tab name being edited, nil if none
	tabDrop   *tabDrop      // where a dragged tab would go, nil if nowhere
	tabFirst  int           // the first tab the row shows
	tabSeen   sideSeen      // the tab and room the row was last scrolled to
	full      bool          // only the terminals show
	peek      bool          // the way out of full screen shows
	drag      drag
	pop       overlay           // the open menu or dialog, nil if none
	grip      BarGrip           // of the bars over everything and of the prompt window
	float     *floating         // the popup of an own command, nil if none
	passRight map[state.ID]bool // panes whose program gets the right button
	mark      marking
	link      *linkPress // a Ctrl+click the server has not answered yet
	hover     linkHover  // the link under the pointer while Ctrl is held
	unwanted  string     // the notice the user has closed
	problems  []string   // of the settings files, until closed

	clip  string    // text for the clipboard of the user's terminal
	hint  copyHint  // says that it was copied
	later []tea.Cmd // waits to start
	after func(time.Duration, func(time.Time) tea.Msg) tea.Cmd
	open  func(url string) error
	copy  func(text string) // to the clipboard of this machine
	image imagePaste

	syncing  bool // the surfaces may be older than the state
	leaving  bool // detaching once unsaved work is kept
	signaled bool // the terminal may be gone, so nothing is asked
	bell     bool
	done     bool
	err      error // why it ended, nil after detaching

	colors colorState
	images imageState
	host   hostCursor
	ime    inputSource
	dirty  bool
	view   tea.View
}

// NewModel returns a user interface for c, which has the given room for panes,
// the sidebar as side says, and offers the areas on the right of the tab row.
func NewModel(c *client.Client, room api.Size, side *Sidebar, areas ...Area) *Model {
	m := &Model{
		areas:  areaState{list: areas},
		side:   sideState{Sidebar: side, tabs: map[state.ID]state.ID{}, changed: map[state.ID]int{}},
		client: c, router: NewRouter(time.Now), now: time.Now, method: ansi.WcWidth, room: room,
		swallowed: map[rune]bool{}, dirty: true, after: tea.Tick, open: browser.Open, copy: clipboard.Write,
		image: imagePaste{read: func() ([]byte, error) { return clipboard.ReadImage(runsInWSL()) }},
	}
	side.start()
	// Without side.Host the client runs on the server's machine as its user: they
	// talk over a local socket, so this home is the server's.
	if m.hostname = side.Host; side.Host == "" {
		m.home, _ = os.UserHomeDir()
		m.hostname, _ = os.Hostname()
	}
	m.colors.profile = tui.ProfileANSI16 // until Run knows better
	m.restyle()
	m.attach()
	m.watchAlerts() // what is so now is no news
	m.checkConfig()
	return m
}

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(m.askPixelMouse(), m.quietLook(), m.colors.terminal.Request(), tea.RequestImageSupport)
}

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if !m.noteTerminal(msg) {
		m.take(msg)
	}
	return m, m.finish()
}

func (m *Model) take(msg tea.Msg) {
	switch msg := msg.(type) {
	case wakeMsg:
		m.sync()
	case quitMsg:
		m.signaled = true
		m.detach()
	case tea.WindowSizeMsg:
		m.readCell(msg.Width, msg.Height)
		m.resize(msg.Width, msg.Height)
	case tea.ModeReportMsg:
		m.pixelReport(msg)
		if msg.Mode == ansi.ModeUnicodeCore && msg.Value != ansi.ModeNotRecognized && msg.Value != ansi.ModePermanentlyReset {
			m.method, m.dirty = ansi.GraphemeWidth, true
		}
	case tea.KeyPressMsg:
		m.keyPress(hostKey{Key: tea.Key(msg)})
	case tea.KeyReleaseMsg:
		m.keyRelease(hostKey{Key: tea.Key(msg)})
	case tea.PasteMsg:
		m.paste(msg.Content)
	case tea.FocusMsg:
		m.focusGained()
	case tea.BlurMsg:
		m.alerts.unfocused = true
		m.leaveTerminal()
		m.endHover()
		m.cancelDrag() // the release may never arrive
		m.client.Send(api.MethodClientFocus, api.ClientFocus{Focused: false})
	case tea.MouseMsg:
		m.mouse(msg)
	case timerMsg:
		msg.fire(m)
	default:
		m.other(msg)
	}
}

// focusGained follows the terminal getting the focus. It may have lost what it showed, so all is drawn again
// unless redraw_on_focus_gained is off.
func (m *Model) focusGained() {
	m.alerts.unfocused = false
	if m.side.redrawOnFocus() {
		m.later = append(m.later, tea.ClearScreen)
	}
	m.client.Send(api.MethodClientFocus, api.ClientFocus{Focused: true})
}

// other takes the keys of a Windows console, the terminal's answers about its
// size, and any message the frame does not know: of the editor of the prompt or
// of an area.
func (m *Model) other(msg tea.Msg) {
	if k, ok := msg.(consoleKey); ok {
		m.consoleKey(k)
	} else if !m.cellMessage(msg) && !m.imageMessage(msg) && !m.promptMessage(msg) {
		m.broadcast(msg)
	}
}

func (m *Model) finish() tea.Cmd {
	m.tryLeave()
	if m.done {
		m.letGo("")
		m.releaseHost()
		return tea.Quit
	}
	m.followKeyboard()
	m.noteHidden()
	m.switchPixels()
	m.noteTitle()
	m.observeCursor()
	m.reconcileInputSource()
	cmds := m.later
	m.later = nil
	if m.prompt != nil && m.prompt.editor != nil {
		if cmd := m.prompt.editor.Recolor(); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	if m.clip != "" {
		text, local := m.clip, m.copy
		cmds = append(cmds,
			tea.SetClipboard(text), // OSC 52, which also crosses SSH
			func() tea.Msg { local(text); return nil })
		m.clip = ""
		cmds = append(cmds, m.hintCopied())
	}
	if _, by := m.edge(); by != 0 && !m.mark.ticking {
		m.mark.ticking = true
		cmds = append(cmds, m.after(autoscrollInterval, func(time.Time) tea.Msg { return autoscrollMsg{} }))
	}
	if m.bell {
		m.bell = false
		cmds = append(cmds, tea.Raw("\a"))
	}
	if m.drag.ratio != nil && !m.drag.ticking {
		m.drag.ticking = true
		cmds = append(cmds, m.after(ratioInterval, func(time.Time) tea.Msg { return ratioMsg{} }))
	}
	return tea.Batch(cmds...)
}

func (m *Model) quit(err error) {
	if !m.done {
		m.done, m.err = true, err
		m.keepPrompt()
	}
}

func (m *Model) sync() {
	m.dirty, m.syncing = true, true
	err := m.client.Sync()
	m.syncing = false
	if err != nil {
		m.quit(err)
		return
	}
	m.bell = m.client.Rang() || m.bell
	m.refused(m.client.Refused())
	if text, ok := m.client.Copied(); ok {
		m.clip = text
	}
	if _, tab := m.client.Tab(); tab != nil {
		m.started = true
	} else if m.started && len(m.client.Spaces()) == 0 {
		m.quit(ErrNoSpace)
	}
	if m.unwanted != m.client.Notice() {
		m.unwanted = "" // it shows again, even with the same text
	}
	m.commandsEnded()
	m.takeNotifications()
	m.noteAgents()
	m.watchAlerts()
	m.relayout()
	m.askHover()
	m.toArea(AreaSynced{})
}

func (m *Model) resize(width, height int) {
	m.width, m.height = width, height
	m.relayout()
	m.welcome()
	m.greetNews()
}

func (m *Model) keyPress(k hostKey) {
	if m.cutKey(k.Key) {
		return
	}
	k.Key = repairShift(plainKey(k.Key), m.lastText)
	m.hoverKey(k.Key, true)
	if k.dead || loneModifier(k.Code) {
		m.modifierPress(k)
		return
	}
	m.lastText = k.Text
	name := keyName(k.Key)
	if m.copyKept(k.Key) {
		m.swallowed[k.Code] = true
		return
	}
	m.clearSelection()
	if m.peek {
		m.peek, m.dirty = false, true
	}
	switch {
	case m.floatKey(k):
	case m.modalKey(k.Key, name):
	case k.IsRepeat && m.swallowed[k.Code] && !m.areaHasKeys():
	case m.prefix:
		m.afterPrefix(k, name)
	case m.keymap().IsPrefix(name):
		m.swallowed[k.Code] = true
		m.startPrefix()
	case m.directKey(k.Key, name):
	case m.opensPrompt(name):
		m.swallowed[k.Code] = true
		m.client.Ordered(func() { m.editOrType(k) })
	default:
		delete(m.swallowed, k.Code)
		m.typed(k)
	}
}

// modalKey gives the key to what has the keyboard alone, if anything has.
func (m *Model) modalKey(k tea.Key, name string) bool {
	switch {
	case m.pop != nil:
		m.pop.key(m, k)
	case m.prompt != nil:
		m.promptKeyPress(k)
	case m.picker != nil:
		m.pickerKey(k)
	case m.rename != nil:
		m.editRename(k)
	case m.mode.kind != noMode && !m.prefixInCopy(name):
		m.modeKey(k, name)
	default:
		return false
	}
	m.swallowed[k.Code] = true
	return true
}

func (m *Model) afterPrefix(k hostKey, name string) {
	m.endPrefix()
	if m.keymap().IsPrefix(name) {
		m.typed(k)
		return
	}
	m.swallowed[k.Code] = true
	t, ok := m.keymap().Prefixed(name)
	if !ok {
		t, ok = m.keymap().Direct(name)
	}
	switch {
	case ok:
		m.perform(t)
	case name == m.promptKey() && m.useful(actPrompt):
		m.barAction(actPrompt)
	}
}

// keymap is the keys of the settings.
func (m *Model) keymap() *config.Keymap {
	if p := m.side.Prompts; p != nil && p.Keys != nil {
		return p.Keys()
	}
	return config.DefaultKeymap()
}

// directKey runs what a key without prefix does, if the terminal has the
// keyboard.
func (m *Model) directKey(k tea.Key, name string) bool {
	t, ok := m.keymap().Direct(name)
	if !ok || m.areaHasKeys() {
		return false
	}
	m.swallowed[k.Code] = true
	m.perform(t)
	return true
}

func (m *Model) paste(text string) {
	m.clearSelection()
	switch {
	case m.pop != nil:
		m.pop.paste(m, text)
		return
	case m.float != nil:
		m.floatPaste(text)
		return
	case m.prompt != nil:
		m.promptPaste(text)
		return
	case m.picker != nil:
		m.pickerPaste(text)
		return
	case m.mode.kind != noMode:
		m.modePaste(text)
		return
	case m.rename != nil:
		m.rename.Insert(text)
		m.relayout()
		return
	case m.areaHasKeys():
		m.client.Ordered(func() { m.toArea(tea.PasteMsg{Content: text}) })
		return
	}
	m.toFocused(func(id state.ID) { m.pasteInto(id, text) })
}

// pasteText sends a paste in pieces.
func (m *Model) pasteText(id state.ID, text string) {
	for len(text) > 0 {
		n := min(len(text), pasteChunk)
		for n < len(text) && !utf8.RuneStart(text[n]) {
			n--
		}
		m.client.Send(api.MethodPanePaste, api.PanePaste{Pane: id, Text: text[:n]})
		text = text[n:]
	}
}

// View implements tea.Model.
func (m *Model) View() tea.View {
	if !m.dirty {
		return m.view
	}
	m.dirty = false
	c := newCanvas(m.width, m.height, m.method)
	c.profile = m.colors.profile
	c.paint(look.Current().Ground)
	cursor, at := m.placeCursor(c, m.draw(c))
	v := tea.NewView(c.render())
	m.host.put(at, v.Content != m.view.Content)
	v.AltScreen, v.ReportFocus, v.MouseMode = true, true, m.mouseMode()
	v.KeyboardEnhancements = tea.KeyboardEnhancements{
		ReportEventTypes: true, ReportAlternateKeys: true,
		ReportAllKeysAsEscapeCodes: m.kbd.allKeys, ReportAssociatedText: m.kbd.allKeys,
	}
	v.Cursor = cursor
	v.Images = m.frameImages(c)
	v.WindowTitle = m.title.set
	m.view = v
	return v
}

// draw draws the screen and returns where the cursor is.
func (m *Model) draw(c *canvas) *tea.Cursor {
	l := m.layout()
	var cursor *tea.Cursor
	if !m.covered() {
		tiles := m.tiles(l.panes)
		m.drawPanes(c, tiles)
		m.placeImages(c, tiles)
		if !m.areaHasKeys() {
			cursor = m.cursor(tiles)
		}
	}
	if at := m.drawArea(c, l); at != nil {
		cursor = at
	}
	said := [...]Rect{m.drawNotice(c, l.panes), m.drawToast(c, l.panes), m.drawMode(c, l.panes), m.keyBarBox(), l.foot}
	cursor = uncovered(cursor, said[:]...)
	if x, editing := m.drawBar(c, l); editing {
		cursor = tea.NewCursor(x, l.row.Y)
	}
	m.drawSide(c, l)
	m.drawStatusLine(c, l.status)
	m.drawFoot(c, l)
	if m.full && m.peek {
		c.text(0, 0, fullWidth, " ⤢ ", look.Current().Button)
	}
	if m.picker != nil {
		cursor = m.drawPicker(c)
	}
	if m.prompt != nil {
		cursor = nil // the editor draws its own
		m.drawPrompt(c)
	}
	if m.float != nil {
		cursor = m.drawFloat(c)
	}
	m.drawKeyBar(c)
	cursor = uncovered(cursor, m.drawCopied(c, l.panes, said[:]))
	if m.pop != nil {
		cursor = m.pop.draw(m, c)
	}
	m.drawScrollbars(c)
	return cursor
}
