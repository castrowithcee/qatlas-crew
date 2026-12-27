package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/line"
)

// Host is what an area may use of the frame around it. The frame hands it to an
// area that is Hosted. A choice comes back to Update as the message it names.
type Host interface {
	// WithIcons gives styles the icons as the terminal and the settings allow them, see IconArea.
	WithIcons(styles tui.Styles) tui.Styles
	// OpenMenu opens a menu at x, y of the area. Labels are fixed ASCII text.
	OpenMenu(x, y int, choices []Choice)
	// Ask opens a question.
	Ask(q Question)
	// AskSecret opens a question whose answer is never shown, see SecretQuestion.
	AskSecret(q SecretQuestion)
	// Copy puts text on the clipboard.
	Copy(text string)
	// Paste reads the clipboard, whose text comes as a tea.PasteMsg if the area still has the keyboard then.
	Paste()
	// CopyPath copies a path, unless it has control characters.
	CopyPath(path string)
	// PathChoices are the menu entries about a path on the server's machine: to copy it and to insert it
	// into the focused pane. at.Space is the space it belongs to.
	PathChoices(at api.FilesAt) []Choice
	// Run does what choosing c in a menu does.
	Run(c Choice)
	// CopyPaths copies the absolute paths of the entries of one root, one per line, as CopyPath does with one. It
	// remembers the entries as CopyFiles does.
	CopyPaths(at []api.FilesAt)
	// CopyFiles remembers the entries of one root for PasteFiles, on any machine, and copies their paths.
	CopyFiles(at []api.FilesAt)
	// FilesCopied reports that there is something for PasteFiles, and AreCopied that text, which a terminal has
	// pasted, stands for it.
	FilesCopied() bool
	AreCopied(text string) bool
	// PasteFiles copies the remembered entries into the folder marked of in, or into in itself if that is "".
	PasteFiles(in api.FilesAt, marked string)
	// MoveFiles moves entries of one root into the folder into on another file system of the machine, which takes a while.
	// The areas get FilesArrived afterwards.
	MoveFiles(at []api.FilesAt, into api.FilesAt)
	// DropFiles is PasteFiles for files of the machine qcrew runs on that text names, as when they are dropped on the
	// terminal. It asks first, and does nothing with any other text.
	DropFiles(in api.FilesAt, marked, text string)
	// CanSend reports that this is the machine of the user and that there are others.
	CanSend() bool
	// SendFiles asks for a folder of another machine and copies the entries of one root there. The area then gets
	// sent.
	SendFiles(at []api.FilesAt, sent tea.Msg)
	// Elsewhere names the machine qcrew runs on if the area shows the files of another one, else it is "". Only then
	// UploadFiles and DownloadFiles do something.
	Elsewhere() string
	// FoldersApart reports that UploadFiles asks either for files or for a folder.
	FoldersApart() bool
	// UploadFiles lets the user choose files of the machine qcrew runs on, or with folder one folder, and copies them
	// into the folder marked of in, or into in itself if that is "".
	UploadFiles(in api.FilesAt, marked string, folder bool)
	// DownloadFiles asks for a folder of that machine and copies the entries of one root there. The area then gets sent.
	DownloadFiles(at []api.FilesAt, sent tea.Msg)
	// Preview shows a file in the browser of the user, or with safe without its scripts and the Internet. One preview
	// runs at a time. Previewing reports that one does, or starts, and StopPreview ends it.
	Preview(at api.FilesAt, safe bool)
	Previewing() bool
	StopPreview()
	// ToTerminal gives the keyboard back to the panes, closing an area that hides them.
	ToTerminal()
	// OpenRepo opens the area that shows repositories with one of them, named as git.repos does.
	OpenRepo(space state.ID, repo string)
	// OpenFiles opens the area that shows files with a folder of the space, named by its parts.
	OpenFiles(space state.ID, dir []string)
	// OpenSpace makes a space for a folder of the server and shows it.
	OpenSpace(dir string)
	// FocusPane goes to a pane and gives it the keyboard.
	FocusPane(pane state.ID)
}

// IconArea is an area that draws icons with the styles of Host.WithIcons.
type IconArea interface {
	// Icons are those it draws, each with its style where the row has no fill of its own.
	Icons() map[tui.IconName]uv.Style
}

// DirShower is an area that can show a folder it is asked for.
type DirShower interface {
	Area
	ShowDir(space state.ID, dir []string)
}

// RepoShower is an area that can show a repository it is asked for.
type RepoShower interface {
	Area
	ShowRepo(space state.ID, repo string)
}

// FolderSummer is an area that sums up the repositories of a folder.
type FolderSummer interface {
	Area
	SumsRepos()
}

// Choice is an entry of a menu or a button of a question. Without Msg it only closes.
// A Choice without Label is a line between two groups of a menu.
type Choice struct {
	Label string
	Msg   tea.Msg
	Key   string // shown at its right in a menu
	As    string // the label of its action in the table of icons, if not Label
}

// Question is a dialog. Enter is its first choice, escape none of them.
type Question struct {
	Title   string
	Lines   []string // may hold untrusted names
	Choices []Choice
	// Named makes the question ask for text, starting with Text. The first
	// choice then sends what Named returns for the trimmed input.
	Text  string
	Named func(string) tea.Msg
}

// Hosted is an area that uses the frame.
type Hosted interface{ Attach(Host) }

// LongPresser is an area that wants a long press at some places.
type LongPresser interface{ LongPressAt(x, y int) bool }

// Work is what an area has not saved, the worst last.
type Work int

// The values of Work.
const (
	WorkNone    Work = iota
	WorkStored       // unsaved, and kept as a draft
	WorkPending      // unsaved, the draft is not there yet
	WorkAtRisk       // unsaved, and no draft can be kept
)

// Keeper is an area with work that must not be lost.
type Keeper interface {
	// Unsaved is the work of a space, "" for all of them.
	Unsaved(space state.ID) Work
	// Store sends what is not kept yet.
	Store() tea.Cmd
}

// Reconnector is an area that goes on with a new connection to its machine. All
// its requests have been answered before, those under way with an error.
type Reconnector interface{ Reconnect(c *client.Client) }

type areaHost struct {
	m   *Model
	i   int // 1 based
	set int // an area of another machine reaches the frame no more
}

func (h areaHost) gone() bool { return h.set != h.m.areas.set }

func (h areaHost) WithIcons(styles tui.Styles) tui.Styles { return styles.WithIcons(h.m.icons) }

func (h areaHost) OpenMenu(x, y int, choices []Choice) {
	if h.gone() {
		return
	}
	l := h.m.layout()
	at := l.area
	for _, p := range l.parts {
		if p.area == h.i {
			at = p.at
		}
	}
	entries := make([]entry, len(choices))
	for i, c := range choices {
		msg := c.Msg
		entries[i] = entry{label: c.Label, run: h.sending(msg), key: c.Key, as: c.As}
	}
	h.m.openMenu(at.X+x, at.Y+y, nil, entries)
}

func (h areaHost) sending(msg tea.Msg) func(*Model) {
	return func(m *Model) {
		if f, ok := msg.(frameChoice); ok {
			f(m)
		} else if msg != nil {
			m.deliver(h.i, msg)
		}
	}
}

func (h areaHost) Ask(q Question) {
	if h.gone() {
		return
	}
	d := &dialog{title: q.Title, picks: []func(*Model){}}
	for _, line := range q.Lines {
		d.lines = append(d.lines, clean(line, false))
	}
	for _, c := range q.Choices {
		d.buttons = append(d.buttons, c.Label)
		var pick func(*Model) // nil only closes
		if c.Msg != nil {
			pick = h.sending(c.Msg)
		}
		d.picks = append(d.picks, pick)
	}
	if q.Named != nil {
		input := &renaming{Line: line.New(clean(q.Text, false))}
		d.input = input
		d.picks[0] = func(m *Model) { h.sending(q.Named(strings.TrimSpace(input.String())))(m) }
	}
	h.m.show(d)
}

func (h areaHost) Copy(text string) {
	if !h.gone() {
		h.m.clip = text
	}
}

func (h areaHost) Paste() {
	if !h.gone() {
		h.m.pasteKey()
	}
}

func (h areaHost) CopyPath(path string) {
	if !h.gone() {
		h.m.copyPath(path)
	}
}

func (h areaHost) PathChoices(at api.FilesAt) []Choice {
	var out []Choice
	for _, e := range h.m.pathEntries(api.PathAt{FilesAt: at}) {
		out = append(out, Choice{Label: e.label, Msg: frameChoice(e.run), Key: e.key, As: e.as})
	}
	return out
}

func (h areaHost) Run(c Choice) {
	if !h.gone() {
		h.sending(c.Msg)(h.m)
	}
}

func (h areaHost) ToTerminal() {
	if !h.gone() && h.m.areaHasKeys() && h.i == h.m.keyed() {
		h.m.toTerminal()
	}
}

func (h areaHost) OpenRepo(space state.ID, repo string) {
	if h.gone() {
		return
	}
	sp := h.m.areaSpace()
	for i, a := range h.m.areas.list {
		if r, ok := a.(RepoShower); ok && sp != nil && sp.ID == space && a.Available(sp) {
			r.ShowRepo(space, repo)
			h.m.openArea(i + 1)
			return
		}
	}
}

func (h areaHost) OpenFiles(space state.ID, dir []string) {
	if h.gone() {
		return
	}
	sp := h.m.areaSpace()
	for i, a := range h.m.areas.list {
		if d, ok := a.(DirShower); ok && sp != nil && sp.ID == space && a.Available(sp) {
			d.ShowDir(space, dir)
			h.m.openArea(i + 1)
			return
		}
	}
}

func (h areaHost) OpenSpace(dir string) {
	if h.gone() {
		return
	}
	h.ToTerminal()
	h.m.client.Act(api.MethodSpaceCreate,
		api.SpaceCreate{Name: client.SpaceName(dir), AutoName: true, Focus: true, Launch: api.Launch{Dir: dir}})
}

func (h areaHost) FocusPane(pane state.ID) {
	if h.gone() {
		return
	}
	h.ToTerminal()
	h.m.client.Act(api.MethodPaneFocus, api.Target{ID: pane})
}

// attach hands every area that wants it its way to the frame.
func (m *Model) attach() {
	for i, a := range m.areas.list {
		if h, ok := a.(Hosted); ok {
			h.Attach(areaHost{m, i + 1, m.areas.set})
		}
	}
}

// unsaved is the worst work of a space, "" for all of them.
func (m *Model) unsaved(space state.ID) (worst Work) {
	for _, a := range m.areas.list {
		if k, ok := a.(Keeper); ok {
			worst = max(worst, k.Unsaved(space))
		}
	}
	return worst
}

// store asks every area to keep its work.
func (m *Model) store() {
	for _, a := range m.areas.list {
		if k, ok := a.(Keeper); ok {
			if cmd := k.Store(); cmd != nil {
				m.later = append(m.later, ofSet(m.areas.set, cmd))
			}
		}
	}
}

// departure is what the user does once unsaved work is kept.
type departure struct {
	verb string
	run  func(*Model)
	ends bool // the user interface, and with it what is being copied
	sure bool // unsaved work may be lost
	// quiet stays without a question if unsaved work cannot be kept.
	quiet bool
}

// detach ends the client once unsaved work is kept, and asks if it cannot be.
func (m *Model) detach() {
	if u := m.side.Updates; u != nil {
		u.Chosen = ""
	}
	m.depart(departure{verb: "Detach", ends: true, run: func(m *Model) { m.quit(nil) }})
}

func (m *Model) depart(d departure) {
	again := m.leaving != nil && m.leaving.verb == d.verb
	m.leaving = &d
	if again { // asked again while a draft does not come through
		m.askLose()
		return
	}
	m.store()
}

// tryLeave departs when nothing is left to wait for. It is not called while the
// answers of a server are taken in.
func (m *Model) tryLeave() {
	d := m.leaving
	if d == nil {
		return
	}
	if m.away() {
		m.client.GiveUp()
	}
	switch work := m.unsaved(""); {
	case work == WorkPending && !d.sure:
	case (work == WorkAtRisk || m.stopsCopying(d)) && !m.signaled && !d.sure:
		m.askLose()
	default:
		m.leaving = nil
		d.run(m)
	}
}

// stopsCopying reports that files are being copied, which d ends.
func (m *Model) stopsCopying(d *departure) bool { return d.ends && len(m.transfers.running()) > 0 }

func (m *Model) askLose() {
	d := m.leaving
	m.leaving = nil
	if d.quiet {
		return
	}
	var lines []string
	if m.unsaved("") > WorkStored {
		lines = append(lines, "Unsaved changes cannot be kept as a draft and will be lost.")
	}
	if m.stopsCopying(d) {
		lines = append(lines, transfersStop)
	}
	m.show(&dialog{
		title: d.verb + "?", lines: lines,
		buttons: []string{"Cancel", d.verb}, picks: []func(*Model){nil, func(m *Model) { d.sure, m.leaving = true, d }},
	})
}

// unsavedWith is the unsaved work that closing a space may touch: with worktree groups that of all spaces.
func (m *Model) unsavedWith(space state.ID) Work {
	if sp := m.spaceByID(space); sp != nil && len(sp.Groups) > 0 {
		space = ""
	}
	return m.unsaved(space)
}

// keepNote are the lines a closing question adds about unsaved work and what is being copied.
func (m *Model) keepNote(space state.ID) (out []string) {
	if m.stopsWith(space) {
		out = append(out, transfersStop)
	}
	work := m.unsavedWith(space)
	if work == WorkNone {
		return out
	}
	m.store()
	if work == WorkAtRisk {
		return append(out, "Unsaved changes will be lost.")
	}
	return append(out, "Unsaved changes in Files are kept as a draft.")
}
