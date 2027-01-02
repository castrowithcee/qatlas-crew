package ui

import (
	"errors"
	"os"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/clipboard"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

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
	client  viewed
	machine machineState
	router  *Router
	now     func() time.Time

	hostname      string // of this machine
	title         windowTitle
	width, height int
	method        ansi.Method // how the renderer measures text
	room          api.Size    // told to the server
	cell          cellSize
	home          string // of the server's user, "" if unknown
	pixels        pixelMouse
	started       bool // there was a tab to show

	mode      keyMode       // copy or resize mode
	swallowed map[rune]bool // keys whose press did not go to the program
	lastText  string        // typed by the last key press
	kbd       keyboard

	targets    map[string]target // what the surfaces of the router stand for
	areas      areaState
	dock       dockState
	larges     largeViews
	side       sideState
	alerts     alertState
	picker     *picker         // nil unless the user picks a folder
	prompts    []*promptWindow // of all machines, in the order they were opened
	promptAs   promptChoice
	standing   standingPrompts
	drafts     draftReports
	rename     *renaming              // the tab name being edited, nil if none
	tabDrop    *tabDrop               // where a dragged tab would go, nil if nowhere
	aim        *tabAim                // the dragged tab, nil while none is
	filesDrag  *filesDrag             // the dragged files, nil while none are
	rows       map[state.ID]rowScroll // by group
	full       bool                   // only the terminals show
	tour       tour
	drag       drag
	pop        overlay    // the open menu or dialog, nil if none
	secret     *secretAsk // the question of askSecret on the screen
	sudo       sudoQueue
	grip       BarGrip   // of the bars over everything and of the prompt window
	float      *floating // the popup of an own command, nil if none
	mark       marking
	selections int        // counts selections, so that a late answer leaves a newer one alone
	link       *linkPress // a Ctrl+click the server has not answered yet
	hover      linkHover  // the link under the pointer while Ctrl is held
	paths      pathWatch  // the files and folders that the panes name
	pointer    pointer    // where the mouse is
	hot        hot        // what is drawn as under the pointer
	tip        tui.Tooltip
	frame      string   // the last screen without the tooltip
	unwanted   string   // the notice the user has closed
	problems   []string // of the settings files, until closed

	// promptSizes is what the user dragged the windows of agents to.
	promptSizes map[promptSizeKey]*promptSize

	clip     string    // text for the clipboard of the user's terminal
	hint     copyHint  // says that it was copied
	undos    undoState // changes of files that can be taken back
	copySaid string    // instead of that, "" for the usual words
	later    []tea.Cmd // waits to start
	// textTicking says that the wait to scroll a selection in a window or an area runs.
	textTicking bool
	after       func(time.Duration, func(time.Time) tea.Msg) tea.Cmd
	open        func(url string) error
	copy        func(text string) // to the clipboard of this machine
	image       imagePaste
	texts       textPaste
	scripts     *scriptWait // nil unless one is on its way

	sources   snippetSources
	transfers transferState
	clones    []*cloneJob // running or failed
	previews  previewState
	repairing *doctorWindow // while it repairs, also when it does not show
	hereNow   hereState
	files     filesWindow
	favorite  favoritesState
	// limitsWatching says that the next read of the open section of the limits is due.
	limitsWatching bool
	sessions       sessionsState
	installs       map[installKey]bool // the installations of agents that are followed

	// snippetList is the list of snippets that was opened last, watched the one that follows the folder.
	snippetList, watched *snippetWindow

	syncing  bool       // the surfaces may be older than the state
	leaving  *departure // once unsaved work is kept, nil if the user stays
	handing  handing
	signaled bool // the terminal may be gone, so nothing is asked
	bell     bool
	done     bool
	err      error // why it ended, nil after detaching

	colors colorState
	images imageState
	icons  *tui.Icons
	// pictures are those of files that areas show.
	pictures pictureState
	host     hostCursor
	ime      inputSource
	dirty    bool
	view     tea.View
}

func newModel(one machineState, c *client.Client, room api.Size, side *Sidebar, areas AreaMaker) *Model {
	m := &Model{
		areas:   areaState{make: areas},
		side:    sideState{Sidebar: side, tabs: map[state.ID]state.ID{}, changed: map[state.ID]int{}},
		machine: one, router: NewRouter(time.Now), now: time.Now, method: ansi.WcWidth, room: room,
		icons: look.NewIcons(os.Environ()), pictures: pictureState{icons: look.NewIcons(os.Environ())}, swallowed: map[rune]bool{}, rows: map[state.ID]rowScroll{}, dirty: true, after: tea.Tick, open: openAddress, copy: clipboard.Write,
		image: imagePaste{read: func() ([]byte, error) { return clipboard.ReadImage(runsInWSL()) }},
		texts: textPaste{read: func() string { return clipboard.Read(runsInWSL()) }}, transfers: newTransferState(),
		previews: newPreviewState(),
	}
	m.client = m.showing(c)
	side.start()
	m.findHome()
	m.colors.profile = tui.ProfileANSI16 // until Run knows better
	m.restyle()
	m.watchAlerts() // what is so now is no news
	m.checkConfig()
	m.restorePrompts()
	m.restoreFiles()
	return m
}

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(m.askPixelMouse(), m.quietLook(), m.colors.terminal.Request(), tea.RequestImageSupport, m.startSnippetSync())
}

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if !m.noteTerminal(msg) && !m.waitsForPaste(msg) {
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
		m.focusLost()
	case tea.MouseMsg:
		m.mouse(msg)
	case timerMsg:
		msg.fire(m)
	default:
		m.other(msg)
	}
}

// other takes the keys of a Windows console, the terminal's answers about its
// size, and any message the frame does not know: of the editor of the prompt or
// of an area.
func (m *Model) other(msg tea.Msg) {
	if _, ok := msg.(tea.KeyboardEnhancementsMsg); ok {
		m.kbd.extended = true
	}
	if k, ok := msg.(consoleKey); ok {
		m.consoleKey(k)
	} else if _, ok := msg.(tui.TooltipTick); ok {
		m.updateTip(m.tipMap(m.pointer.x, m.pointer.y), msg)
	} else if !m.cellMessage(msg) && !m.imageMessage(msg) && !m.pictureMessage(msg) && !m.promptMessage(msg) && !m.sourceMessage(msg) {
		m.broadcast(msg)
		m.tellFiles(func(*filesTab) bool { return true }, msg)
	}
}

func (m *Model) finish() tea.Cmd {
	m.dropSecret()
	m.dropSudo()
	m.settleLeft()
	m.tryLeave()
	if m.done {
		m.letGo("")
		m.releaseHost()
		return tea.Quit
	}
	if m.away() && m.cutOff() {
		m.dropModal() // it could not be closed
	}
	m.askLarge()
	m.followLimits()
	m.tellDrafts()
	m.askTransfers()
	m.askClones()
	m.showAddress()
	m.followSetup()
	m.followSources()
	m.followSnippetList()
	m.followFavorites()
	m.followSessions()
	m.followKeyboard()
	m.switchPixels()
	m.noteTitle()
	m.observeCursor()
	m.reconcileInputSource()
	if m.dirty && m.pictures.shown() {
		m.View() // which asks to scale the images of the frame
	}
	cmds := m.later
	m.later = nil
	cmds = append(cmds, m.recolorPrompts()...)
	if m.clip != "" {
		text, local := m.clip, m.copy
		m.noteCopied(text)
		written := make(chan struct{})
		m.texts.copied, m.texts.writing = text, written
		cmds = append(cmds,
			tea.SetClipboard(text), // OSC 52, which also crosses SSH
			func() tea.Msg { defer close(written); local(text); return nil })
		m.clip = ""
		cmds = append(cmds, m.hintCopied())
	}
	if _, by := m.edge(); by != 0 && !m.mark.ticking {
		m.mark.ticking = true
		cmds = append(cmds, m.after(autoscrollInterval, func(time.Time) tea.Msg { return autoscrollMsg{} }))
	}
	cmds = append(cmds, m.scrollText()...)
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

func (m *Model) sync() {
	m.dirty, m.syncing = true, true
	err := m.syncMachines()
	m.syncing = false
	if err != nil {
		m.endFor(err)
		return
	}
	m.bell = m.client.Rang() || m.bell
	m.refused(m.client.Refused())
	m.takeProgramCopy()
	if _, tab := m.client.Tab(); tab != nil {
		m.started = true
	} else if m.started && len(m.client.Spaces()) == 0 && !m.sessions.ends() {
		m.lastSpaceClosed()
	}
	if m.unwanted != m.client.Notice() {
		m.unwanted = "" // it shows again, even with the same text
	}
	m.commandsEnded(m.client.Client)
	m.stopLost()
	m.takeNotifications()
	m.takeBehind()
	m.takeLeftBehind()
	m.noteAgents()
	m.takeTold()
	m.watchAlerts()
	m.sayRenewed()
	m.relayout()
	m.askHover()
	m.syncedAreas()
}

func (m *Model) resize(width, height int) {
	m.dropTip()
	m.width, m.height = width, height
	m.relayout()
	m.welcome()
	m.greetNews()
	m.sayRenewed()
}

func (m *Model) keyPress(k hostKey) {
	m.dropTip()
	k.Key = repairShift(plainKey(k.Key), m.lastText)
	m.hoverKey(k.Key, true)
	if k.dead || loneModifier(k.Code) {
		m.modifierPress(k)
		return
	}
	m.lastText = k.Text
	name := keyName(k.Key)
	if m.escapeDrag(k.Key) || m.copyKept(k.Key) || m.copyKeptText(k.Key) {
		m.swallowed[k.Code] = true
		return
	}
	if m.keepsMark(name) {
		defer m.dropUnused()
	} else {
		m.clearSelection()
	}
	m.clearTexts()
	switch {
	case m.recordKey(k), m.tourKey(k.Key), m.floatKey(k), m.actionsKey(k, name), m.awayKey(k, name), m.modalKey(k.Key, name):
	case k.IsRepeat && m.imageKey(k): // which reads already
	default:
		repeats := k.IsRepeat && m.swallowed[k.Code]
		m.ordered(func() { m.focusedKey(k, name, repeats) }) // the focus may still be on its way
	}
}

// focusedKey gives a key to the window of a prompt, to what the user has bound, or to the area or program that has the
// keyboard. repeats says that the program did not get its press.
func (m *Model) focusedKey(k hostKey, name string, repeats bool) {
	if w := m.prompt(); w != nil {
		m.promptKeyOf(w, k, name)
		return
	}
	switch {
	case repeats && !m.areaHasKeys():
	case m.directKey(k.Key, name):
	case m.opensPrompt(name) && m.stillHeld(k) && m.swallowed[k.Code]: // it gave the keyboard to the program just now
	case m.opensPrompt(name):
		m.swallowed[k.Code] = true
		m.editOrType(k)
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
	case m.picker != nil:
		m.pickerKey(k)
	case m.rename != nil:
		m.editRename(k)
	case m.mode.kind != noMode:
		m.modeKey(k, name)
	default:
		return false
	}
	m.swallowed[k.Code] = true
	return true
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

// View implements tea.Model.
func (m *Model) View() tea.View {
	if !m.dirty {
		return m.view
	}
	m.dirty = false
	c := newCanvas(m.width, m.height, m.method)
	c.profile = m.colors.profile
	c.paint(look.Current().Ground)
	c.usePrograms(m.colors.programs)
	cursor, at := m.placeCursor(c, m.draw(c))
	icons := m.placeIcons(c)
	pictures := m.pictures.place(c, m.iconStyles())
	m.frame = c.render()
	v := tea.NewView(m.drawTip(m.frame))
	if cursor != nil && m.underTip(cursor.X, cursor.Y) {
		cursor, at = nil, nil
	}
	m.host.put(at, v.Content != m.view.Content)
	v.AltScreen, v.ReportFocus, v.MouseMode = true, true, m.mouseMode()
	v.KeyboardEnhancements = tea.KeyboardEnhancements{
		ReportEventTypes: true, ReportAlternateKeys: true,
		ReportAllKeysAsEscapeCodes: m.kbd.allKeys, ReportAssociatedText: m.kbd.allKeys,
	}
	v.Cursor = cursor
	v.Images = m.tip.Pictures(slices.Concat(m.frameImages(c), icons, pictures))
	v.WindowTitle = m.title.set
	m.view = v
	if look.Shown != nil {
		look.Shown(v.Content)
	}
	return v
}

// draw draws the screen and returns where the cursor is.
func (m *Model) draw(c *canvas) *tea.Cursor {
	l := m.layout()
	var cursor *tea.Cursor
	tiles := m.drawPanes(c, l)
	m.placeImages(c, tiles)
	if !m.away() && m.prompt() == nil { // the editor draws its own
		cursor = m.cursor(tiles)
	}
	at := m.drawAreas(c, l)
	field := m.drawRows(c, l)
	cursor = uncovered(cursor, m.drawPrompts(c)...) // one may lie free over the terminal
	if at != nil && !m.cutOff() {
		cursor = at
	}
	said := [...]Rect{m.drawNotice(c, l.panes), m.drawToast(c, l.panes), m.drawUndo(c, l.panes), m.drawMode(c, l.here()), l.foot}
	cursor = uncovered(cursor, said[:]...)
	if field != nil {
		cursor = field
	}
	m.drawMenuBar(c, l.menu)
	m.drawSide(c, l)
	m.drawStatusLine(c, l.status)
	m.drawFoot(c, l)
	if at := m.drawSearch(c, l); at != nil {
		cursor = at
	}
	if m.picker != nil {
		cursor = m.drawPicker(c)
	}
	if m.float != nil {
		cursor = m.drawFloat(c)
	}
	cursor = uncovered(cursor, m.drawCopied(c, l.panes, said[:]))
	if m.pop != nil {
		cursor = m.pop.draw(m, c)
	}
	m.drawScrollbars(c)
	m.drawHover(c)
	return m.drawFilesDrag(c, m.drawTabZones(c, m.drawTour(c, cursor)))
}
