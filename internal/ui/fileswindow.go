package ui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// The Files window shows folders and files of all machines over the whole workspace. It belongs to this client: no server
// knows of it, and no space changes with it.

// filesWindow keeps its tabs and their folders while it is closed. Open, it has at least one tab, and no pane without one.
type filesWindow struct {
	open  bool
	panes []*filesPane // from the left
	cur   int          // the one with the keyboard

	left   []*areaTab // closed, but with unsaved work, see settleLeft
	ending error      // the user interface ends for it once left is empty

	homes  map[*client.Client]filesHome
	scroll int // the first line of the sidebar that shows
}

// filesTab binds the area of a tab to its machine for good, whichever one shows or is chosen.
type filesTab struct {
	home    home
	client  *client.Client // the connection the area has
	waiting []tea.Msg      // came while the machine was away
	from    *areaTab       // the tab with the folder that a file or diff was opened from, nil if not known
}

// filesPlace is what a tab shows, as it can be stored.
type filesPlace struct {
	Machine string `json:"machine,omitempty"` // "" for this one
	api.FilesAt
	File bool `json:"file,omitempty"` // it is one, else a folder
}

// FolderShower is an area that goes through the folders of a machine without a space, in a tab of the Files window.
type FolderShower interface {
	Area
	// ShowFolder shows the folder Path below Root, the home folder without a Root.
	ShowFolder(at api.FilesAt)
	// Folder is the one that shows, as ShowFolder takes it, without a Root while it is not known.
	Folder() api.FilesAt
}

// inFiles reports that the window shows. The narrow view has none.
func (m *Model) inFiles() bool { return m.files.open && !m.narrow() }

func (m *Model) toggleFiles() {
	switch {
	case m.inFiles():
		m.closeFiles()
	case m.narrow():
		m.hintSay("All files needs a wider terminal")
	default:
		m.openFiles()
	}
}

func (m *Model) openFiles() {
	if len(m.files.panes) == 0 && !m.openFilesTab(filesPlace{Machine: m.machine.now.ID}) {
		return
	}
	m.leaveMode()
	m.commitRename()
	m.clearSelection()
	m.files.open, m.files.homes = true, nil // the home folder may have changed
	m.relayout()
}

// closeFiles goes back to the space. The tabs stay for the next time.
func (m *Model) closeFiles() {
	if m.files.open {
		m.files.open = false
		m.relayout()
	}
}

// openFilesTab adds a tab to the pane with the keyboard, behind the one in front, which it takes the place of, and reports whether it could.
func (m *Model) openFilesTab(at filesPlace) bool {
	added := m.insertFilesTab(at)
	m.relayout()
	return added
}

func (m *Model) insertFilesTab(at filesPlace) bool {
	if at.File {
		return m.insertFilesArea(at.Machine, state.Content{Kind: state.KindFile, Dir: at.Root, Path: at.Path}) != nil
	}
	a := m.insertFilesArea(at.Machine, state.Content{Kind: state.KindFiles})
	if a == nil {
		return false
	}
	a.Area.(FolderShower).ShowFolder(at.FilesAt)
	return true
}

// insertFilesArea adds a tab with a new area for what shows names, nil if there is none for that.
func (m *Model) insertFilesArea(machine string, shows state.Content) *areaTab {
	v, ok := m.viewOf(machine)
	if !ok || m.areas.make == nil {
		return nil
	}
	made := m.areas.make(v.c, &state.Tab{Kind: shows.Kind, Dir: shows.Dir, Path: shows.Path})
	if _, ok := made.(FolderShower); made == nil || shows.Kind == state.KindFiles && !ok {
		return nil
	}
	a := &areaTab{Area: made, Content: shows, files: &filesTab{home: homeOf(v.Machine), client: v.c}}
	if h, ok := a.Area.(Hosted); ok {
		h.Attach(filesHost{areaHost{m, a}})
	}
	m.files.insert(a)
	return a
}

// showFilesFolder has the tab in front, which is one with a folder, go to another one of its machine.
func (m *Model) showFilesFolder(at api.FilesAt) {
	if a := m.files.front(); a != nil {
		a.Area.(FolderShower).ShowFolder(at)
		m.relayout()
	}
}

// places are what the tabs show, and which one is in front. A diff is no place, the tab before it stands for it.
func (p *filesPane) places() (out []filesPlace, at int) {
	for i, a := range p.tabs {
		one := filesPlace{Machine: a.files.home.id, FilesAt: api.FilesAt{Root: a.Dir, Path: a.Path}, File: true}
		switch a.Kind {
		case state.KindDiff:
			continue
		case state.KindFiles:
			one.FilesAt, one.File = a.folder(), false
		}
		if i <= p.at {
			at = len(out)
		}
		out = append(out, one)
	}
	return out, at
}

// selectFilesTab goes to a tab of the pane with the keyboard.
func (m *Model) selectFilesTab(i int) {
	if p := m.files.pane(); p != nil {
		n := len(p.tabs)
		p.at = (i + n) % n
		m.relayout()
	}
}

// anotherFilesTab opens the folder of the tab in front once more.
func (m *Model) anotherFilesTab() {
	if a := m.files.front(); a != nil {
		m.openFilesTab(filesPlace{Machine: a.files.home.id, FilesAt: a.folder()})
	}
}

// filesView is the machine of a tab with the connection its area has, false once the tab or the machine is gone. The
// machine counts as connected only by that connection.
func (m *Model) filesView(a *areaTab) (*machineView, bool) {
	if pane, _ := m.files.find(a); pane < 0 {
		return nil, false
	}
	v, ok := m.viewAt(a.files.home)
	if ok && v.c != a.files.client {
		if v.State == machines.Connected {
			v.State = machines.Connecting // until followFiles
		}
		v.c = a.files.client
	}
	return v, ok
}

// holds reports that an area reaches the frame: one of the machine that shows, or of a tab of the window.
func (m *Model) holds(a *areaTab) bool {
	if a.files == nil {
		return slices.Contains(m.areas.tabs, a)
	}
	_, ok := m.filesView(a)
	return ok
}

// facingView is the machine of what the user looks at: that of the tab in front of the window, else the one that shows.
func (m *Model) facingView() *machineView {
	if m.inFiles() {
		if v, ok := m.filesView(m.files.front()); ok {
			return v
		}
	}
	return &machineView{m.machine.now, m.client.Client}
}

func (m *Model) facing() machines.Machine { return m.facingView().Machine }

// cutOff is away for the machine of what the user looks at.
func (m *Model) cutOff() bool { return m.facing().State != machines.Connected }

// ordered is Ordered of the client that shows, for which the window waits for nothing.
func (m *Model) ordered(fn func()) {
	if m.inFiles() {
		fn()
		return
	}
	m.client.Ordered(fn)
}

// followFiles goes on with the new connections of the machines of the tabs, and ends the tabs of those that are gone.
func (m *Model) followFiles() {
	for _, a := range m.files.all() {
		v, ok := m.viewAt(a.files.home)
		switch {
		case !ok:
			m.settledWork(a)
			m.leaveFilesTab(a)
			m.hintSay("A machine is gone, and its tabs in the Files window with it")
		case v.State == machines.Connected && v.c != a.files.client:
			m.rebindFiles(a, v.c)
		}
	}
	m.followLeftFiles()
	m.tellFilesShown()
	m.noteFiles()
}

// tellFilesShown tells the tabs whether they are on the screen, and asks for the home folders of those that are.
func (m *Model) tellFilesShown() {
	var on []*areaTab
	if m.inFiles() {
		for _, b := range m.layout().files {
			on = append(on, m.files.panes[b.pane].front())
		}
	}
	for _, a := range m.files.all() {
		if !slices.Contains(on, a) {
			m.hideArea(a)
			continue
		}
		v, ok := m.filesView(a)
		if !ok || v.State != machines.Connected {
			continue
		}
		if !a.told {
			a.told = true
			m.deliver(a, AreaShown{})
		}
		if _, asked := m.files.homes[a.files.client]; !asked {
			m.askHome(a)
		}
	}
}

func (m *Model) viewAt(at home) (*machineView, bool) {
	v, ok := m.viewOf(at.id)
	return v, ok && homeOf(v.Machine) == at
}

func (m *Model) rebindFiles(a *areaTab, c *client.Client) {
	before, waiting := a.files.client, a.files.waiting
	a.files.client, a.files.waiting = c, nil
	delete(m.files.homes, before)
	before.GiveUp() // it answers what the area still waits for
	reconnect([]*areaTab{a}, c)
	a.told = false // so that AreaShown comes again
	for _, msg := range waiting {
		m.deliver(a, msg)
	}
	m.storeArea(a) // what the connection before may not have taken
}

// filesMsg hands a tab what a command of it brought.
func (m *Model) filesMsg(msg areaMsg) {
	switch v, ok := m.filesView(msg.of); {
	case !ok:
	case v.State != machines.Connected:
		msg.of.files.waiting = append(msg.of.files.waiting, msg.msg)
	default:
		m.deliver(msg.of, msg.msg)
		m.relayout() // what it has to show may have changed
	}
}

// tellFiles hands the tabs that which names a message.
func (m *Model) tellFiles(which func(*filesTab) bool, msg tea.Msg) {
	for _, a := range m.files.all() {
		if which(a.files) {
			m.filesMsg(areaMsg{a, msg})
		}
	}
}

// filesActions say what the actions on tabs do in the window.
var filesActions = map[string]string{actNewTab: "Another tab with this folder", actCloseTab: "The folder or file stays as it is",
	actNextTab: "Of the Files window", actPrevTab: "Of the Files window"}

// outsideFiles are the actions about spaces that the window leaves open or that lead out of it.
var outsideFiles = map[string]bool{actNewSpace: true, actClone: true, config.CommandAction: true, "workspace_picker": true,
	"previous_workspace": true, "next_workspace": true, "switch_workspace": true, "previous_agent": true, "next_agent": true,
	"focus_agent": true, "switch_tab": true}

// behindFiles are the global actions about the second sidebar, which the window hides.
var behindFiles = map[string]bool{actFullWidth: true, "cycle_area": true, "toggle_second_sidebar": true}

func worksInFiles(action string) bool {
	return outsideFiles[action] || config.IsGlobal(action) && !behindFiles[action]
}

// offers reports that the list of actions has a now, which it describes as it works here.
func (m *Model) offers(a *config.Action) bool {
	if a.Name == actAllFiles {
		return !m.narrow()
	}
	if !m.inFiles() {
		return true
	}
	if desc := filesActions[a.Name]; desc != "" {
		a.Desc = desc
		return true
	}
	return worksInFiles(a.Name)
}

// performInFiles does an action on the tabs of the window, and refuses one on what is hidden behind it. It reports false
// for any other.
func (m *Model) performInFiles(t config.Target) bool {
	switch t.Action {
	case actNewTab:
		m.anotherFilesTab()
	case actCloseTab, actClosePane:
		m.closeFilesTab(m.files.pane().at)
	case actNextTab:
		m.selectFilesTab(m.files.pane().at + 1)
	case actPrevTab:
		m.selectFilesTab(m.files.pane().at - 1)
	case "focus_pane_left":
		m.focusFilesPane(0)
	case "focus_pane_right":
		m.focusFilesPane(1)
	case "cycle_pane_next", "cycle_pane_previous", "last_pane":
		m.otherFilesPane()
	case trashAct: // also while the machine that shows is away
		m.showTrash()
	default:
		if worksInFiles(t.Action) {
			return false
		}
		m.hintRefused("Not done: this is about a space, go back to it first")
	}
	return true
}

// viewInUse is viewWithKeys, "" while the window has the keyboard.
func (m *Model) viewInUse() state.Kind {
	if m.inFiles() {
		return ""
	}
	return m.viewWithKeys()
}
