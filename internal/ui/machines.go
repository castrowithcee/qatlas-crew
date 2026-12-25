package ui

import (
	"encoding/json"
	"os"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// machineState is which machine shows, of all the user interface is connected
// to. An id of a space, tab or pane means something only on its machine, so
// everything the model remembers about one is dropped with the machine.
type machineState struct {
	all     *machines.Manager             // nil for a user interface of one client
	areas   func(c *client.Client) []Area // makes those of a machine
	now     machines.Machine              // the one that shows, as the model knows it
	heading *destination                  // where to go there, nil for nowhere
	closed  map[string]string             // the notices the user has closed, by machine
	setup   setupState
}

// destination is a place on a machine: a pane, or else a space or worktree
// group. Empty, it is where the user was last. then runs once there.
type destination struct {
	pane, space state.ID
	then        func(*Model)
}

// viewed is the client of the machine that shows. What it is to run later is
// dropped once another client has taken its place: it was meant for what the
// user no longer sees, and the same ids may stand for something else by then.
type viewed struct {
	*client.Client
	m    *Model
	turn int // counts the clients that showed
}

// showing is c to show from now on, nil for one that never connected.
func (m *Model) showing(c *client.Client) viewed { return viewed{orNone(c), m, m.client.turn + 1} }

func orNone(c *client.Client) *client.Client {
	if c == nil {
		return client.None()
	}
	return c
}

func (s viewed) still() bool { return s.turn == s.m.client.turn }

func (s viewed) answers(done func(json.RawMessage, error)) func(json.RawMessage, error) {
	return func(res json.RawMessage, err error) {
		if s.still() {
			done(res, err)
		}
	}
}

// Call is that of the client while it shows.
func (s viewed) Call(method string, params any, done func(json.RawMessage, error)) {
	s.Client.Call(method, params, s.answers(done))
}

// Ask is that of the client while it shows.
func (s viewed) Ask(method string, params any, done func(json.RawMessage, error)) {
	s.Client.Ask(method, params, s.answers(done))
}

// ListDirs is that of the client while it shows.
func (s viewed) ListDirs(path string, done func(api.Dirs, error)) {
	s.Client.ListDirs(path, func(dirs api.Dirs, err error) {
		if s.still() {
			done(dirs, err)
		}
	})
}

// Ordered is that of the client while it shows.
func (s viewed) Ordered(fn func()) {
	s.Client.Ordered(func() {
		if s.still() {
			fn()
		}
	})
}

// NewModel returns a user interface for c alone, which has the given room for
// panes, the sidebar as side says, and offers the areas on the right of the tab
// row.
func NewModel(c *client.Client, room api.Size, side *Sidebar, areas ...Area) *Model {
	one := machineState{now: machines.Machine{State: machines.Connected, Client: c}}
	return newModel(one, c, room, side, areas)
}

// NewMachines is NewModel for all machines the user is connected to. It starts
// on the selected one. areas makes the areas for a client, for they show what is
// on its machine.
func NewMachines(all *machines.Manager, room api.Size, side *Sidebar, areas func(*client.Client) []Area) *Model {
	one := machineState{all: all, areas: areas, now: all.Selected(), closed: map[string]string{}}
	c := orNone(one.now.Client)
	if one.now.Client != nil {
		one.closed[one.now.ID] = "" // its settings are checked at the start
	}
	side.Host = remote.Host(one.now.Target)
	return newModel(one, c, room, side, areas(c))
}

// findHome learns the home and the name of the server's machine. Without
// side.Host the client runs there as its user: they talk over a local socket, so
// this home is the server's.
func (m *Model) findHome() {
	m.home, m.hostname = "", m.side.Host
	if m.side.Host == "" {
		m.home, _ = os.UserHomeDir()
		m.hostname, _ = os.Hostname()
	}
}

// machines lists the machines, this one first, with the state of their
// connections. The client of one that is not connected tells what it knew last,
// and is nil if there never was one.
func (m *Model) machines() []machines.Machine {
	if m.machine.all == nil {
		return []machines.Machine{m.machine.now}
	}
	return m.machine.all.Machines()
}

// showMachine goes to a machine and there to a place, which it reaches once the
// machine is connected. Unsaved work is treated as when detaching.
func (m *Model) showMachine(id string, to destination) {
	if id == m.machine.now.ID {
		m.machine.heading = &to
		m.goOn()
	} else if m.machine.all != nil {
		m.depart(departure{verb: "Switch", run: func(m *Model) { m.switchTo(id, to) }})
	}
}

// reconnectMachine tries a machine that is not connected at once.
func (m *Model) reconnectMachine(id string) {
	if m.machine.all != nil && m.machine.all.Reconnect(id) == nil {
		_ = m.followMachine() // an end is noticed with the next Sync as well
		m.relayout()
	}
}

// away reports that the machine that shows is not connected. The screen stays as
// it was, and only what does not need the machine works.
func (m *Model) away() bool { return m.machine.now.State != machines.Connected }

// wake gets a value when there is something to take in.
func (m *Model) wake() <-chan struct{} {
	if m.machine.all != nil {
		return m.machine.all.Wake()
	}
	return m.client.Wake()
}

// syncMachines takes in what has arrived, and which machine shows. An error ends
// the user interface.
func (m *Model) syncMachines() error {
	if m.machine.all == nil {
		err := m.client.Sync()
		m.noteHandover(m.client.Client)
		if err != nil && m.handing.from != nil {
			return ErrHandover
		}
		return err
	}
	m.machine.all.Sync()
	m.noteHandover(m.machine.all.Machines()[0].Client)
	return m.followMachine()
}

// followMachine takes in how the selected machine stands now.
func (m *Model) followMachine() error {
	before, sel := m.machine.now, m.machine.all.Selected()
	alone := sel.ID == machines.Own && len(m.machines()) == 1 && !m.handing.pending(sel.Client)
	switch {
	case alone && sel.State != machines.Connected && sel.State != machines.Connecting:
		return sel.Err
	case sel.ID != before.ID || sel.Target != before.Target || sel.SSHConfig != before.SSHConfig ||
		sel.Session != before.Session: // it was removed or changed
		m.machine.heading = nil
		m.turnTo(sel, m.lost()...)
	case sel.Client != before.Client && before.Client == nil:
		m.turnTo(sel)
	case sel.Client != before.Client:
		m.comeBack(sel)
	case before.State == machines.Connected && sel.State != before.State:
		m.machine.now = sel
		m.forget()
	default:
		m.machine.now = sel
	}
	return nil
}

func (m *Model) switchTo(id string, to destination) {
	for _, one := range m.machines() {
		if one.ID == id && one.Client != nil { // it decides by that whose size counts
			one.Client.Send(api.MethodClientFocus, api.ClientFocus{Focused: !m.alerts.unfocused})
		}
	}
	m.forget() // while the machine still listens
	if m.machine.all.Select(id) != nil {
		return // it was removed meanwhile
	}
	m.machine.heading = &to
	m.turnTo(m.machine.all.Selected())
}

// lost says what the user loses with a machine that was removed.
func (m *Model) lost() []string {
	m.client.GiveUp()
	if m.unsaved("") <= WorkStored {
		return nil
	}
	return []string{"Unsaved changes there are lost."}
}

// turnTo shows another machine, or one that is connected for the first time.
// lines are what there is to say about the one that showed.
func (m *Model) turnTo(sel machines.Machine, lines ...string) {
	before, pop := m.machine.now, m.pop
	for i := range m.areas.list {
		if _, told := m.areas.told[i+1]; told {
			m.deliver(i+1, AreaHidden{})
		}
	}
	if kept := m.putPromptAway(); kept != "" {
		lines = append(lines, kept)
	}
	m.forget()
	if before.Client != nil {
		m.machine.closed[before.ID] = m.unwanted
	}
	m.machine.now, m.client = sel, m.showing(sel.Client)
	m.side.Host = remote.Host(sel.Target)
	m.findHome()

	m.areas = areaState{list: m.machine.areas(m.client.Client), set: m.areas.set + 1, beside: m.areas.beside, width: m.areas.width, split: m.areas.split}
	m.attach()
	m.side.tabs = map[state.ID]state.ID{}
	m.side.firstSpace, m.side.firstAgent, m.side.seenSpace, m.side.seenAgent = 0, 0, sideSeen{}, sideSeen{}
	m.tabFirst, m.tabSeen, m.started, m.problems = 0, sideSeen{}, false, nil

	unwanted, known := m.machine.closed[sel.ID]
	if m.unwanted = unwanted; !known && !m.away() {
		m.checkConfig()
		m.machine.closed[sel.ID] = ""
	}
	m.introduce()
	m.relayout()
	m.goOn()
	for p := pop; p != nil; p = beneath(p) {
		if page, ok := p.(*settingsPage); ok && page.section == machinesSection { // it is about all machines
			m.show(page)
		}
	}
	switch {
	case len(lines) > 0:
		m.informOver(m.pop, "No longer on "+machineName(before), lines...)
	case sel.ID == before.ID:
		m.pop = pop // about something else, as there was nothing here
	}
}

// putPromptAway stores the changed text of the prompt window in a file and says
// where, empty without such text.
func (m *Model) putPromptAway() string {
	w := m.prompt
	m.prompt = nil
	if w == nil || !w.modified() || m.side.Prompts == nil {
		return ""
	}
	m.prompt = w
	m.keepPrompt()
	m.prompt = nil
	if err := m.side.Prompts.Lost; err != nil {
		return "Your prompt text could not be kept: " + err.Error()
	}
	return "Your prompt text is kept in " + m.side.Prompts.Kept
}

// comeBack goes on with a new connection to the machine that shows. The ids are
// still those the user interface knows.
func (m *Model) comeBack(sel machines.Machine) {
	pop, focused := m.pop, m.client.Focused()
	m.client.GiveUp()
	m.pop = pop // a late refusal opens nothing
	m.machine.now, m.client = sel, m.showing(sel.Client)
	m.dropModal()
	m.images.pictures, m.started = nil, false // its session may be empty at first
	for _, a := range m.areas.list {
		if r, ok := a.(Reconnector); ok {
			r.Reconnect(m.client.Client)
		}
	}
	m.store()
	waiting := m.areas.waiting
	m.areas.waiting, m.areas.told = nil, nil // so that AreaShown comes again
	for _, msg := range waiting {
		m.broadcast(msg)
	}
	m.introduce()
	m.relayout()
	if m.machine.heading == nil {
		m.machine.heading = &destination{pane: focused}
	}
	m.goOn()
}

// introduce tells a client that starts to show what only the terminal knows. Its
// size comes from the Manager.
func (m *Model) introduce() {
	m.colors.report.sent = api.ClientTheme{}
	m.reportColors()
	m.client.Send(api.MethodClientFocus, api.ClientFocus{Focused: !m.alerts.unfocused})
}

// goOn takes the user where they wanted to go, once the machine is there.
func (m *Model) goOn() {
	to := m.machine.heading
	if to == nil || m.away() {
		return
	}
	m.machine.heading = nil
	m.client.Ordered(func() {
		if _, tab := m.paneByID(to.pane); tab != nil {
			m.focusPane(to.pane)
		} else if to.pane == "" && to.space != "" {
			m.openEntry(to.space) // which looks for it
		}
		if to.then != nil {
			to.then(m)
		}
	})
}

// forget drops what the user is in the middle of, for all of it is about the
// machine that shows, and ends there what it knows of. A changed prompt stays.
func (m *Model) forget() {
	for _, g := range m.router.Leave() {
		m.gesture(g)
	}
	for _, l := range m.kbd.held {
		m.swallowed[l.key.Code] = true // neither its repeats nor its release go elsewhere
	}
	m.letGo("")
	m.kbd.held = nil
	m.clearSelection()
	m.leaveMode()
	if m.float != nil {
		m.closeFloat()
	}
	m.endPrefix()
	m.dropModal()
	m.pop, m.link, m.hover = nil, nil, linkHover{x: m.hover.x, y: m.hover.y}
	m.drag, m.tabDrop, m.side.dragged, m.side.slot = drag{ticking: m.drag.ticking}, nil, "", nil
	m.grip, m.peek, m.image.reading = BarGrip{}, false, false
	m.host.pane, m.host.settle, m.images.pictures = "", cursorSettle{}, nil
	m.relayout()
}

// dropModal closes what has the keyboard for the machine that shows, apart from
// menus and dialogs.
func (m *Model) dropModal() {
	open := m.picker != nil || m.rename != nil || m.float != nil || m.mode.kind != noMode || m.prompt != nil && !m.prompt.modified()
	if !open {
		return
	}
	m.picker, m.rename, m.float, m.mode = nil, nil, nil, keyMode{}
	if m.prompt != nil && !m.prompt.modified() {
		m.prompt = nil
	}
	m.relayout()
}

// offline are the actions that need no connection.
var offline = map[string]bool{actDetach: true, "settings": true, "help": true, "toggle_sidebar": true,
	"fullscreen": true, "update": true, "open_notification_target": true}

// awayKey takes every key while the machine is away: the prefix and what needs
// no connection work, and nothing is kept for later.
func (m *Model) awayKey(k hostKey, name string) bool {
	if !m.away() || m.pop != nil {
		return false
	}
	m.swallowed[k.Code] = true
	t, direct := m.keymap().Direct(name)
	switch {
	case k.IsRepeat:
	case m.prefix:
		m.afterPrefix(k, name)
	case m.keymap().IsPrefix(name):
		m.startPrefix()
	case direct:
		m.perform(t)
	}
	return true
}

// placeAway leaves out the surfaces that need the machine while it is away.
func (m *Model) placeAway(add func(Surface, target)) func(Surface, target) {
	if !m.away() {
		return add
	}
	return func(s Surface, t target) {
		other := t.machine != m.machine.now.ID // whose rows switch to it
		switch t.kind {
		case onSpace, onGroups, onAgent:
			if other {
				add(s, t)
			}
		case onHost, onHostFold, onFull, onUnfull, onNotice, onToast, onMenu, onSwitch, onEdge, onSplit, onSideToggle, onSort,
			onSpacesTab, onAgentsTab, onListHead, onSpaces, onSpaceBar, onAgents, onAgentBar:
			add(s, t)
		}
	}
}

func machineName(one machines.Machine) string {
	if one.ID == machines.Own {
		return "this machine"
	}
	return clean(one.Name, false)
}

// awayText says why the machine that shows does nothing, empty while it is
// connected.
func (m *Model) awayText() string {
	one := m.machine.now
	name := machineName(one)
	var out string
	switch one.State {
	case machines.Connected:
		return ""
	case machines.Connecting:
		out = "Connecting to " + name + "."
	case machines.LoginNeeded:
		out = "A login is needed for " + name + "."
	case machines.Outdated:
		out = "qcrew on " + name + " does not fit this one."
	default:
		out = "No connection to " + name + ", trying again."
	}
	if m.started {
		out += " This is its last picture."
	}
	why, _, _ := strings.Cut(one.Reason, "\n")
	return strings.TrimSpace(out + "\n" + clean(why, false))
}

// takeBehind takes what machines sent on their way to the background. None of it
// reaches the clipboard or the screen of the user.
func (m *Model) takeBehind() {
	for _, one := range m.machines() {
		c := one.Client
		if c == nil || c == m.client.Client {
			continue
		}
		c.Copied()
		c.Rang()
		c.Refused()
		c.Cleared()
		for _, n := range c.Notifications() {
			c.AnswerNotification(n.ID, api.NotifyNoClient)
		}
		m.commandsEnded(c)
	}
}

// lastSpaceClosed leaves a session without spaces: for this machine, which ends
// the user interface of its own session, else the program.
func (m *Model) lastSpaceClosed() {
	if m.machine.now.ID == machines.Own {
		m.quit(ErrNoSpace)
		return
	}
	m.switchTo(machines.Own, destination{})
}

// sendRoom tells the machines how much room the panes have.
func (m *Model) sendRoom() {
	if m.machine.all != nil {
		m.machine.all.Resize(m.room)
	} else {
		m.client.SendLatest("size", api.MethodClientResize, m.room)
	}
}
