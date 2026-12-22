package ui

import (
	"errors"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/browser"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/clipboard"
	"github.com/castrowithcee/qatlas-crew/internal/state"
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

	width, height int
	method        ansi.Method // how the renderer measures text
	room          api.Size    // told to the server
	started       bool        // there was a tab to show

	prefix    bool
	swallowed map[rune]bool // keys whose press did not go to the program
	lastText  string        // typed by the last key press

	targets map[string]target // what the surfaces of the router stand for
	drag    drag
	mark    marking
	link    *linkPress // a Ctrl+click the server has not answered yet

	clip  string    // text for the clipboard of the user's terminal
	later []tea.Cmd // waits to start
	after func(time.Duration, func(time.Time) tea.Msg) tea.Cmd
	open  func(url string) error
	copy  func(text string) // to the clipboard of this machine

	syncing bool // the surfaces may be older than the state
	bell    bool
	done    bool
	err     error // why it ended, nil after detaching

	dirty bool
	view  tea.View
}

// NewModel returns a user interface for c, which has the given room for panes.
func NewModel(c *client.Client, room api.Size) *Model {
	return &Model{
		client: c, router: NewRouter(time.Now), now: time.Now, method: ansi.WcWidth, room: room,
		swallowed: map[rune]bool{}, dirty: true, after: tea.Tick, open: browser.Open, copy: clipboard.Write,
	}
}

// PaneRoom is the room for panes in a terminal of the given size. The server
// lays the panes out in it.
func PaneRoom(width, height int) api.Size {
	area := paneArea(width, height)
	return api.Size{Cols: max(area.Width, 1), Rows: max(area.Height, 1)}
}

// paneArea is the part of the terminal that shows panes. What other areas take
// goes off here.
func paneArea(width, height int) Rect { return Rect{0, 0, width, height} }

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd { return nil }

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case wakeMsg:
		m.sync()
	case quitMsg:
		m.quit(nil)
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
	case tea.ModeReportMsg:
		if msg.Mode == ansi.ModeUnicodeCore && msg.Value != ansi.ModeNotRecognized && msg.Value != ansi.ModePermanentlyReset {
			m.method, m.dirty = ansi.GraphemeWidth, true
		}
	case tea.KeyPressMsg:
		m.keyPress(tea.Key(msg))
	case tea.KeyReleaseMsg:
		m.keyRelease(tea.Key(msg))
	case tea.PasteMsg:
		m.paste(msg.Content)
	case tea.FocusMsg:
		m.client.Send(api.MethodClientFocus, api.ClientFocus{Focused: true})
	case tea.BlurMsg:
		m.client.Send(api.MethodClientFocus, api.ClientFocus{Focused: false})
	case tea.MouseMsg:
		m.mouse(msg)
	case timerMsg:
		msg.fire(m)
	}
	return m, m.finish()
}

func (m *Model) finish() tea.Cmd {
	if m.done {
		return tea.Quit
	}
	cmds := m.later
	m.later = nil
	if m.clip != "" {
		text, local := m.clip, m.copy
		cmds = append(cmds,
			tea.SetClipboard(text), // OSC 52, which also crosses SSH
			func() tea.Msg { local(text); return nil })
		m.clip = ""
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
	m.bell = m.bell || m.client.Refused()
	if text, ok := m.client.Copied(); ok {
		m.clip = text
	}
	if _, tab := m.client.Tab(); tab != nil {
		m.started = true
	} else if m.started && len(m.client.Spaces()) == 0 {
		m.quit(ErrNoSpace)
	}
	m.placeSurfaces()
}

func (m *Model) resize(width, height int) {
	m.width, m.height, m.dirty = width, height, true
	if room := PaneRoom(width, height); room != m.room {
		m.room = room
		m.client.SendLatest("size", api.MethodClientResize, room)
	}
	m.placeSurfaces()
}

func (m *Model) keyPress(k tea.Key) {
	k = repairShift(k, m.lastText)
	m.lastText = k.Text
	name := keyName(k)
	if k.Code < tea.KeyLeftShift || k.Code > tea.KeyIsoLevel5Shift {
		m.clearSelection()
	}
	switch {
	case k.IsRepeat && m.swallowed[k.Code]:
	case m.prefix && k.Code >= tea.KeyLeftShift && k.Code <= tea.KeyIsoLevel5Shift:
		m.swallowed[k.Code] = true // some terminals report Shift itself
	case m.prefix:
		m.prefix = false
		if name == prefixKey {
			m.sendKey(k, false)
			return
		}
		m.swallowed[k.Code] = true
		if action, ok := prefixKeys[name]; ok {
			m.do(action)
		}
	case name == prefixKey:
		m.prefix, m.swallowed[k.Code] = true, true
	default:
		delete(m.swallowed, k.Code)
		m.sendKey(k, false)
	}
}

func (m *Model) keyRelease(k tea.Key) {
	if m.swallowed[k.Code] {
		delete(m.swallowed, k.Code)
		return
	}
	m.sendKey(repairShift(k, ""), true)
}

// toFocused runs fn with the pane that has the focus once everything before
// has taken effect.
func (m *Model) toFocused(fn func(state.ID)) {
	m.client.Ordered(func() {
		if id := m.client.Focused(); id != "" {
			fn(id)
		}
	})
}

func (m *Model) sendKey(k tea.Key, release bool) {
	if key, ok := wireKey(k, release); ok {
		m.toFocused(func(id state.ID) { m.client.Send(api.MethodPaneKey, api.PaneKey{Pane: id, Key: key}) })
	}
}

func (m *Model) paste(text string) {
	m.clearSelection()
	m.toFocused(func(id state.ID) {
		for len(text) > 0 {
			n := min(len(text), pasteChunk)
			for n < len(text) && !utf8.RuneStart(text[n]) {
				n--
			}
			m.client.Send(api.MethodPanePaste, api.PanePaste{Pane: id, Text: text[:n]})
			text = text[n:]
		}
	})
}

// View implements tea.Model.
func (m *Model) View() tea.View {
	if !m.dirty {
		return m.view
	}
	m.dirty = false
	c := newCanvas(m.width, m.height, m.method)
	tiles := m.tiles(paneArea(m.width, m.height))
	m.drawPanes(c, tiles)
	v := tea.NewView(c.render())
	v.AltScreen, v.ReportFocus, v.MouseMode = true, true, tea.MouseModeAllMotion
	v.KeyboardEnhancements.ReportEventTypes, v.KeyboardEnhancements.ReportAlternateKeys = true, true
	v.Cursor = m.cursor(tiles)
	m.view = v
	return v
}
