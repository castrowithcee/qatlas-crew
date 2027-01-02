// Package files is what a tab with the files of a space shows, a list of the
// folder and a search, and what a tab with one of them shows. It reads nothing
// itself, the server answers for its own machine. All names and contents are
// untrusted.
package files

import (
	"path"
	"strconv"
	"strings"
	"sync/atomic"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// marksEvery is how many refreshes pass before git is asked without a reason.
const marksEvery = 5

// Area shows the files of the folder of its tab.
type Area struct {
	base
	at          *place
	git         api.Git
	optionNames map[tui.ActionID]string // what the buttons of the options say, as drawn last
	searchBox   tui.Rect                // of the field of the text search
	// Switches are those of the settings, nil if the area keeps its own choice, which is then own.
	Switches func() config.FileSwitches
	own      config.FileSwitches
	name     string // of its searches
	// Markdown is that of File, for the entries of the menu.
	Markdown MarkdownChoice
	home     string // of the machine, once the field for a path has asked
	binning  bool   // entries are on their way into the trash
}

// place is what the area shows.
type place struct {
	space   state.ID // or the worktree group
	tab     state.ID // whose folder the server knows
	outside string   // the folder outside the space the user went to, "" to follow the space
	roams   bool     // it belongs to no space, see ShowFolder
	root    string   // the folder the list came from
	browser *tui.FileBrowser
	list    listing
	// below are the folders below the shown one that were read in the tree, by their paths. open are those that are
	// open there, with false for one the browser has to open again.
	below      map[string]*listing
	open       map[string]bool
	stale      bool // something was read again that the browser does not show yet
	unsure     bool // the user may have opened or closed a folder
	grep       *grep
	finder     *finder    // in place of the list, with a server that searches in the background
	finding    bool       // a search for names is under way
	markName   string     // the path of the entry to mark once it is listed
	openMarked bool       // it is a match, to open then
	wanted     *[]string  // the folder ShowDir asked for
	entry      string     // to mark in it
	note       string     // above the list
	selecting  bool       // the boxes show also while nothing is selected
	git        bool       // the browser was given .git
	pick       *picker    // of the folder to move to, in place of the list
	cmp        *comparing // in place of the list
	usage      *usage     // what takes the room in a folder, in place of the list
	drives     *drives    // of Windows, in place of the list
	hist       history    // of the Files window
	path       *pathField // open in place of the path
	peek       bool       // hidden entries show, for the one a typed path named
}

// areas counts those made so far.
var areas atomic.Uint64

// New returns the area of the files.
func New(c *client.Client) *Area {
	a := &Area{base: newBase(c), at: &place{}, name: strconv.FormatUint(areas.Add(1), 10), Markdown: &ownChoice{}}
	a.base.area = a
	return a
}

// Update implements ui.Area.
func (a *Area) Update(msg tea.Msg) (cmd tea.Cmd, done bool) {
	a.follows()
	defer a.keepHidden(a.switching())()
	a.note()
	defer a.note()
	switch msg := msg.(type) {
	case ui.AreaShown:
		a.show(msg)
	case ui.AreaHidden:
		a.at.path = nil
		a.pauseFind()
		a.pauseUsage()
		a.hide()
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
	case ui.CompareStarted:
		a.startCompare(msg)
	case comparedMsg:
		a.compared(msg)
	case contentMsg:
		a.contentRead(msg)
	case ui.FilesArrived:
		a.arrived(msg)
	default:
		a.answered(msg)
	}
	a.askLarge()
	return a.flush(), done
}

// answered takes the choices of the user.
func (a *Area) answered(msg tea.Msg) {
	switch msg := msg.(type) {
	case opMsg:
		a.operate(msg)
	case cloneMsg:
		a.host.CloneRepository()
	case namedMsg:
		a.named(msg)
	case findMsg:
		if err := a.foundChosen(msg); err != nil {
			a.tell(a.at, err.Error())
		}
	case deleteMsg:
		a.delete(msg)
	case compareMsg:
		a.host.Compare(msg.at, msg.file)
	default:
		a.answeredSeveral(msg)
	}
}

func (a *Area) show(msg ui.AreaShown) {
	a.appear()
	p := a.at
	p.space, p.tab = msg.Place, msg.Tab
	a.git, _ = a.client.Git(p.space)
	a.takeWanted(p)
	a.resumeFind(p)
	a.resumeUsage(p)
	if p.cmp != nil {
		a.compared(comparedMsg{p.cmp}) // what came while the area was away is lost
	}
	if p.browser == nil {
		a.open(p, p.dir())
		return
	}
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

// ShowDir implements ui.DirShower.
func (a *Area) ShowDir(dir []string) { a.at.wanted, a.at.entry = &dir, "" }

// MarkEntry implements ui.EntryMarker.
func (a *Area) MarkEntry(path string) {
	if a.at.wanted != nil {
		a.at.entry = path
	} else {
		a.at.markOnce(path)
	}
}

// markOnce marks an entry once its folder is listed. A hidden one shows then.
func (p *place) markOnce(entry string) {
	p.markName, p.openMarked, p.peek = entry, false, strings.HasPrefix(path.Base(entry), ".")
}

// takeWanted starts over in the folder ShowDir asked for.
func (a *Area) takeWanted(p *place) {
	if p.wanted != nil {
		a.closeUsage(p)
		a.closeFind(p)
		a.endCompare(p)
		p.outside, p.root, p.browser, p.grep, p.note, p.pick = "", "", nil, nil, "", nil
		p.open = nil
		p.forget()
		p.list = listing{seq: p.list.seq, want: *p.wanted}
		if p.entry != "" {
			p.markOnce(p.entry)
		}
	}
	p.wanted = nil
}

// tick asks again for what is on the screen.
func (a *Area) tick(msg tickMsg) {
	p := a.at
	if !a.ticks(msg) || p.grep != nil || p.finder != nil || p.searching() || p.cmp != nil || p.usage != nil {
		return
	}
	a.refresh(p)
	if a.beats%marksEvery == 0 {
		a.askMarks(p)
	}
}

// synced asks git again once the server says the repository changed.
func (a *Area) synced() {
	if !a.shown {
		return
	}
	a.settle(a.at)
	if info, _ := a.client.Git(a.at.space); info != a.git {
		a.git = info
		a.askMarks(a.at)
	}
}

// search asks for query. It has the name of the area, so that others can search at the same time.
func (a *Area) search(at api.FilesAt, query string) api.FilesSearch {
	s := api.FilesSearch{FilesAt: at, Query: query}
	if a.client.Can(proto.CapFilesSearches) {
		s.Search = a.name
	}
	return s
}

// cancelSearch ends the search the server runs for this area.
func (a *Area) cancelSearch() { a.client.Send(api.MethodFilesFind, a.search(api.FilesAt{}, "")) }

// endWork ends the search and the count of the area.
func (a *Area) endWork(p *place) {
	if p.finding || p.grep != nil && p.grep.running || p.pick != nil && p.pick.finding {
		a.cancelSearch()
	}
	a.closeFind(p)
	a.closeUsage(p)
}
