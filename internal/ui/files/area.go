// Package files is the area that shows the files of a space: a list of the
// folder, one file at a time and a search. It reads nothing itself, the server
// answers for its own machine. All names and contents are untrusted.
package files

import (
	"encoding/json"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/highlight/code"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// refreshEvery is how often the shown folder or file is asked for again.
	refreshEvery = 2 * time.Second
	// marksEvery is how many refreshes pass before git is asked without a reason.
	marksEvery = 5
)

// Area shows the files of the folder of a space.
type Area struct {
	client *client.Client
	styles tui.Styles
	keys   *tui.Keymap
	text   tui.Translator
	syntax *code.Highlighter
	after  func(time.Duration, func(time.Time) tea.Msg) tea.Cmd

	places map[state.ID]*place
	at     *place // of the space on the screen, nil before the first AreaShown
	shown  bool
	beat   int // which chain of refreshes counts
	beats  int
	git    api.Git
	sudo   sudoState
	// SudoKeep is how long sudo stays open, one of the values of api.SudoStart.Keep, nil for five minutes.
	SudoKeep func() string
	now      func() time.Time
	busy     map[string]func(json.RawMessage, error) // requests under way
	cmds     []tea.Cmd                               // wait to start

	host    ui.Host
	buffers map[string]*buffer // files being edited, by root and path

	width, height int
	targets       []tui.Target  // of the last drawing
	drawn         []look.Action // the buttons of the last drawing
	bars          []ui.Bar      // those of the last drawing that the area draws
	grip          ui.BarGrip
	searchRow     int    // of the field of the text search
	pick          picked // the text selected with the mouse
}

// place is what the area keeps for one space.
type place struct {
	space   state.ID
	outside string // the folder outside the space the user went to, "" to follow the space
	root    string // the folder the list came from
	browser *tui.FileBrowser
	list    listing
	// below are the folders below the shown one that were read in the tree, by their paths. open are those that are
	// open there, with false for one the browser has to open again.
	below      map[string]*listing
	open       map[string]bool
	stale      bool // something was read again that the browser does not show yet
	unsure     bool // the user may have opened or closed a folder
	file       *document
	grep       *grep
	finding    bool      // a search for names is under way
	markName   string    // the path of the entry to mark once it is listed
	openMarked bool      // it is a match, to open then
	wanted     *[]string // the folder ShowDir asked for
	note       string    // above the list
	edit       *buffer   // in place of the file
	selecting  bool      // the boxes show also while nothing is selected
	pick       *picker   // of the folder to move to, in place of the list
	opening    bool      // the editor is on the way
}

type tickMsg struct{ beat int }

// New returns the area of the files.
func New(c *client.Client) *Area {
	keys := keymap()
	return &Area{
		client: c, styles: look.Styles(), keys: keys, text: texts(keys), syntax: code.New(), after: tea.Tick, now: time.Now,
		places: map[state.ID]*place{}, busy: map[string]func(json.RawMessage, error){}, buffers: map[string]*buffer{},
	}
}

// Reconnect implements ui.Reconnector.
func (a *Area) Reconnect(c *client.Client) {
	a.client = c
	a.sudo = sudoState{epoch: a.sudo.epoch + 1}
}

// Title implements ui.Area.
func (a *Area) Title() string { return "Files" }

// Available implements ui.Area.
func (a *Area) Available(space *state.Space) bool { return space != nil }

// Update implements ui.Area.
func (a *Area) Update(msg tea.Msg) (cmd tea.Cmd, done bool) {
	switch msg := msg.(type) {
	case ui.AreaShown:
		a.show(msg.Space)
	case ui.AreaHidden:
		a.shown = false
		a.beat++
		a.storeDrafts()
	case ui.AreaSynced:
		a.synced()
	case tickMsg:
		a.tick(msg)
	case tea.KeyPressMsg:
		done = a.key(msg)
	case tea.PasteMsg:
		a.paste(msg.Content)
	case ui.Gesture:
		a.gesture(msg)
	case ui.ActionMsg:
		a.do(msg.ID)
	case ui.FilesArrived:
		a.arrived(msg)
	default:
		a.answered(msg)
	}
	if recolor := a.recolor(a.at); recolor != nil {
		a.cmds = append(a.cmds, recolor)
	}
	return a.flush(), done
}

// answered takes the answers of its own commands and the choices of the user.
func (a *Area) answered(msg tea.Msg) {
	switch msg := msg.(type) {
	case highlightedMsg:
		a.highlighted(msg)
	case draftMsg:
		a.draftDue(msg)
	case sudoAnswerMsg:
		a.answerSudo(msg)
	case sudoCancelMsg:
		a.cancelSudo(msg.u)
	case editHereMsg:
		a.load(msg.place, msg.doc)
	case restoreMsg:
		a.restore(msg)
	case closeMsg:
		if msg.save {
			a.save(msg.b, true)
		} else {
			a.discard(msg.b)
		}
	case conflictMsg:
		a.answer(msg)
	case opMsg:
		a.operate(msg)
	case namedMsg:
		a.named(msg)
	case deleteMsg:
		a.delete(msg)
	default:
		a.answeredSeveral(msg)
	}
}

// flush hands over the commands that wait.
func (a *Area) flush() tea.Cmd {
	if len(a.cmds) == 0 {
		return nil
	}
	cmd := tea.Batch(a.cmds...)
	a.cmds = nil
	return cmd
}

// colored gives the result of an editor to the one that asked for it.
func (a *Area) colored(msg tea.Msg) {
	for _, b := range a.buffers {
		if b.editor.Handle(msg) {
			return
		}
	}
}

func (a *Area) show(space state.ID) {
	a.storeDrafts()
	p := a.places[space]
	if p == nil {
		p = &place{space: space}
		a.places[space] = p
	}
	a.at, a.shown = p, true
	a.readSudo()
	a.git, _ = a.client.Git(space)
	a.beat++
	a.schedule()
	a.takeWanted(p)
	switch {
	case p.edit != nil:
		a.watch(p.edit)
	case p.file != nil:
		a.read(p)
	case p.browser == nil:
		a.open(p, p.dir())
	default:
		// Nothing more was asked for while the area was hidden.
		for _, l := range p.shows() {
			if l.loading {
				a.restart(p, &fetch{list: l, grow: true})
			}
		}
		a.settle(p)
		a.refresh(p)
		a.askMarks(p)
	}
}

// ShowDir implements ui.DirShower.
func (a *Area) ShowDir(space state.ID, dir []string) {
	p := a.places[space]
	if p == nil {
		p = &place{space: space}
		a.places[space] = p
	}
	p.wanted = &dir
}

// takeWanted starts over in the folder ShowDir asked for. A file being edited stays, so that nothing of it is lost.
func (a *Area) takeWanted(p *place) {
	if p.wanted != nil && p.edit == nil {
		p.outside, p.root, p.browser, p.grep, p.file, p.note, p.pick = "", "", nil, nil, nil, "", nil
		p.open = nil
		p.forget()
		p.list = listing{seq: p.list.seq, want: *p.wanted}
	}
	p.wanted = nil
}

func (a *Area) schedule() {
	beat := a.beat
	if cmd := a.after(refreshEvery, func(time.Time) tea.Msg { return tickMsg{beat} }); cmd != nil {
		a.cmds = append(a.cmds, cmd)
	}
}

// tick asks again for what is on the screen.
func (a *Area) tick(msg tickMsg) {
	p := a.at
	if !a.shown || msg.beat != a.beat || p == nil {
		return
	}
	a.beats++
	a.schedule()
	switch {
	case p.edit != nil:
		a.watch(p.edit)
	case p.file != nil:
		a.read(p)
	case p.grep != nil || p.searching():
	default:
		a.refresh(p)
		if a.beats%marksEvery == 0 {
			a.askMarks(p)
		}
	}
}

// synced asks git again once the server says the repository changed.
func (a *Area) synced() {
	if !a.shown || a.at == nil {
		return
	}
	a.settle(a.at)
	if info, _ := a.client.Git(a.at.space); info != a.git {
		a.git = info
		if a.at.file == nil {
			a.askMarks(a.at)
		}
	}
}

// call sends a request. While the same one is under way, only the newest done
// waits for its answer. Nothing is sent while the area is not on the screen.
func (a *Area) call(method string, params any, done func(json.RawMessage, error)) {
	if !a.shown {
		return
	}
	b, err := json.Marshal(params)
	if err != nil {
		done(nil, err)
		return
	}
	id := method + string(b)
	_, under := a.busy[id]
	a.busy[id] = done
	if under {
		return
	}
	a.client.Call(method, params, func(res json.RawMessage, err error) {
		latest := a.busy[id]
		delete(a.busy, id)
		latest(res, err)
	})
}

// ask is call with an answer of type T.
func ask[T any](a *Area, method string, params any, done func(T, error)) {
	a.call(method, params, func(res json.RawMessage, err error) {
		var out T
		if err == nil {
			err = json.Unmarshal(res, &out)
		}
		done(out, err)
	})
}

// direct is ask for what has to be answered also while the area is off the
// screen, so nothing waits for an answer that never comes.
func direct[T any](a *Area, method string, params any, done func(T, error)) {
	a.client.Call(method, params, func(res json.RawMessage, err error) {
		var out T
		if err == nil {
			err = json.Unmarshal(res, &out)
		}
		done(out, err)
	})
}

// cancelSearch ends the search the server runs for this client.
func (a *Area) cancelSearch() { a.client.Send(api.MethodFilesFind, api.FilesSearch{}) }
