package files

import (
	"errors"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// restarts is how often a folder that changes while its parts are read is
// started again.
const restarts = 3

// listing is what was read of a folder, the shown one or an open one below it.
type listing struct {
	want     []string // the folder to open while there is no browser
	dir      []string
	load     tui.FileLoad
	seq      uint64 // of the folder on the way, older answers are dropped
	loading  bool
	revision string
	entries  []api.FileEntry
	names    names
	marks    marks
	failed   string // why the folder cannot be read
	reason   string // the same for the user
	denied   bool   // that is for want of rights, which sudo may give
	sudo     bool   // only sudo could read it
	readOnly bool   // it is an archive or lies in one
}

// fetch collects the parts of one folder.
type fetch struct {
	list    *listing
	seq     uint64
	known   string // the revision the list shows, "" for a folder opened anew
	first   string // the revision of the first part
	offset  int
	entries []api.FileEntry
	grow    bool // the parts are shown as they come
	tries   int
	sudo    bool
	asked   bool // the user wants it with sudo
	fresh   bool // sudo was just opened for it
}

func (p *place) dir() []string {
	if p.browser == nil {
		return p.list.want
	}
	return p.browser.Dir()
}

// searching reports that the list shows matches of names.
func (p *place) searching() bool { return p.browser != nil && p.browser.Searching() }

func (p *place) at(path string) api.FilesAt {
	return api.FilesAt{Space: p.tab, Root: p.outside, Path: path}
}

// newBrowser shows the folder root, with nothing in it yet. Without tree it lists one folder at a time.
func (a *Area) newBrowser(root string, tree *tui.FileTree) *tui.FileBrowser {
	b, err := tui.NewFileBrowser(tui.FileBrowserSpec{
		Select: true, // the boxes are hidden while nothing is being selected
		Keys: tui.FileBrowserKeys{
			Range: keyRange, Unselect: keyUnselect,
			Up: keyUp, Down: keyDown, PageUp: keyPageUp, PageDown: keyPageDown, First: keyFirst, Last: keyLast,
			Left: keyLeft, Right: keyRight, Enter: keyEnter, Search: tui.ActionSearch, Back: tui.ActionBack,
			Toggle: keyToggle, Sort: keySort, Reverse: keyReverse, DirsFirst: keyDirsFirst, Hidden: keyHidden,
			Columns: keyColumns, Reload: keyReload,
		},
		RootLabel: baseName(root),
		Sort:      tui.FileSort{By: tui.FileSortName, DirsFirst: true},
		Hidden:    a.startHidden(),
		Columns:   &tui.FileColumns{Size: true, Modified: true, Owner: true},
		Marks:     true, MarksRight: true, MarkNames: true,
		Tree: tree, OptionsPlace: tui.FileOptionsNone,
	}, a.keys, a.text)
	if err != nil {
		panic("the file browser: " + err.Error())
	}
	b.SetFocused(true)
	return b
}

func baseName(root string) string {
	trimmed := strings.TrimRight(root, `/\`)
	if i := strings.LastIndexByte(trimmed, '/'); i >= 0 {
		return trimmed[i+1:]
	}
	if i := strings.LastIndexByte(trimmed, '\\'); i >= 0 && !strings.HasPrefix(root, "/") {
		return trimmed[i+1:]
	}
	if trimmed == "" {
		return root
	}
	return trimmed
}

// parentOf is the folder above an absolute path of the server's machine, "" if
// there is none.
func parentOf(root string) string {
	separators := "/"
	if !strings.HasPrefix(root, "/") {
		separators = `/\`
	}
	trimmed := strings.TrimRight(root, separators)
	i := strings.LastIndexAny(trimmed, separators)
	switch {
	case i < 0:
		return ""
	case i == 0 || trimmed[i-1] == ':':
		return root[:i+1]
	}
	return root[:i]
}

// open shows the folder dir of a place.
func (a *Area) open(p *place, dir []string) {
	if p.browser == nil {
		p.list.want = dir
		if !a.looksUp(p) {
			a.begin(p, dir)
		}
		return
	}
	if res := p.browser.Load(dir); res.Load != nil {
		a.navigate(p, *res.Load)
	}
}

// navigate follows the browser into the folder it asked for.
func (a *Area) navigate(p *place, load tui.FileLoad) {
	p.list.load = load
	a.begin(p, load.Dir)
}

func (a *Area) begin(p *place, dir []string) {
	// A selection is only of the entries on the screen.
	if p.selecting = false; p.browser != nil {
		p.browser.ClearSelection()
	}
	p.list = listing{want: p.list.want, dir: dir, load: p.list.load, seq: p.list.seq}
	p.below, p.path = nil, nil
	p.reopenLater("")
	a.start(p, &p.list)
}

// start reads a folder from its start.
func (a *Area) start(p *place, l *listing) {
	l.seq++
	l.loading, l.names = true, names{}
	a.get(p, &fetch{list: l, seq: l.seq, grow: true})
}

// refresh asks whether the shown folder and the open ones below it changed.
func (a *Area) refresh(p *place) {
	if p.list.loading || p.list.failed != "" && a.looksUp(p) || p.unrooted() {
		return
	}
	if p.unsure && !a.filtered(p) {
		a.apply(p)
	}
	for _, l := range p.shows() {
		if !l.loading {
			a.again(p, l)
		}
	}
}

// again reads a folder once more. Nobody has asked for that, so it neither asks for sudo nor uses up one that is for a
// single action: what only sudo could read stays as it is without an open one.
func (a *Area) again(p *place, l *listing) {
	if !l.sudo || a.sudoOpen() {
		a.get(p, &fetch{list: l, seq: l.seq, known: l.revision, sudo: l.sudo})
	}
}

func (a *Area) get(p *place, f *fetch) {
	req := api.FilesList{FilesAt: p.at(strings.Join(f.list.dir, "/")), Offset: f.offset, Sudo: f.sudo}
	if f.offset == 0 {
		req.Revision = f.known
	}
	ask(a, api.MethodFilesList, req, func(res api.FileList, err error) {
		if !p.awaits(f) {
			return
		}
		if err != nil {
			if !a.sudoClosed(p, f, err) {
				a.listFailed(p, f, err)
			}
			return
		}
		a.listed(p, f, res)
	})
}

// listed takes one part of a folder.
func (a *Area) listed(p *place, f *fetch, res api.FileList) {
	l := f.list
	l.sudo = res.Sudo
	switch {
	case p.browser == nil:
		a.adopt(p, f, res.Root)
	case res.Root != p.root:
		a.follow(p)
		return
	}
	switch {
	case res.Unchanged:
		return
	case f.offset == 0:
		f.first = res.Revision
	case res.Revision != f.first && f.tries < restarts:
		a.restart(p, f)
		return
	}
	l.failed, l.readOnly = "", res.ReadOnly
	f.entries = append(f.entries, res.Entries...)
	if f.grow {
		l.entries = f.entries
		_, _ = p.browser.AddEntries(l.load, l.names.convert(res.Entries, l.marks, p.git))
	}
	if res.Next > 0 {
		f.offset = res.Next
		a.get(p, f)
		return
	}
	a.complete(p, f)
}

// adopt starts a list for another root.
func (a *Area) adopt(p *place, f *fetch, root string) {
	p.git = a.switches().ShowGit
	p.root, p.browser = root, a.newBrowser(root, &tui.FileTree{Icon: iconOf})
	if res := p.browser.Load(f.list.dir); res.Load != nil {
		p.list.load = *res.Load
	}
	f.grow, f.known, p.list.revision = true, "", ""
}

// follow shows the folder a space moved to.
func (a *Area) follow(p *place) {
	a.closeUsage(p)
	p.browser, p.open = nil, nil
	a.open(p, nil)
}

func (a *Area) restart(p *place, f *fetch) {
	l := f.list
	l.seq++ // an answer still under way counts no more
	if f.grow {
		l.entries = nil
		a.replay(p, p.browser.Load(p.browser.Dir()))
	}
	a.get(p, &fetch{list: l, seq: l.seq, grow: f.grow, tries: f.tries + 1, sudo: f.sudo, asked: f.asked, fresh: f.fresh})
}

// complete shows a folder whose parts have all come.
func (a *Area) complete(p *place, f *fetch) {
	l := f.list
	l.loading, l.revision, l.entries = false, f.first, f.entries
	if f.grow {
		p.browser.EndEntries(l.load)
	} else {
		p.stale = true
	}
	p.prune(l)
	a.askMark(p, l)
}

func (a *Area) listFailed(p *place, f *fetch, err error) {
	var e *proto.Error
	gone := errors.As(err, &e) && e.Code == api.CodeNotFound
	switch {
	case f.list != &p.list:
		a.branchFailed(p, f.list, err)
	case gone && p.outside == "" && len(f.list.dir) > 0 && p.browser != nil:
		a.probe(p, f, err)
	default:
		a.showFailed(p, f.list.dir, err)
	}
}

// probe tells a folder that is gone from a space that moved.
func (a *Area) probe(p *place, f *fetch, err error) {
	ask(a, api.MethodFilesList, api.FilesList{FilesAt: p.at("")}, func(res api.FileList, probeErr error) {
		switch {
		case f.seq != p.list.seq:
		case probeErr == nil && res.Root != p.root:
			a.follow(p)
		default:
			a.showFailed(p, f.list.dir, err)
		}
	})
}

func (a *Area) showFailed(p *place, dir []string, err error) {
	p.list.loading, p.list.revision, p.list.denied = false, "", codeOf(err) == api.CodeNoRights
	if p.list.failed == err.Error() {
		return
	}
	p.list.failed, p.list.reason = err.Error(), reason(err)
	p.list.entries, p.below = nil, nil
	p.reopenLater("")
	p.selecting = false
	if p.browser == nil {
		return
	}
	p.browser.ClearSelection()
	if res := p.browser.Load(dir); res.Load != nil {
		p.browser.SetError(*res.Load, errors.New(reason(err)))
	}
}

// reason is what the server said, without its code.
func reason(err error) string {
	var e *proto.Error
	if errors.As(err, &e) && e.Message != "" {
		return e.Message
	}
	return err.Error()
}

// leave shows another folder outside the space, "" for that of the space.
func (a *Area) leave(p *place, root string) { a.goTo(p, root, nil) }

// goTo is leave for the folder dir below root.
func (a *Area) goTo(p *place, root string, dir []string) {
	a.closeUsage(p)
	a.closeFind(p)
	p.outside, p.root, p.browser, p.list, p.grep, p.note = root, "", nil, listing{seq: p.list.seq}, nil, ""
	p.selecting, p.pick, p.open, p.drives, p.path, p.peek = false, nil, nil, nil, nil, false
	p.forget()
	a.open(p, dir)
}

// entryPath is the path of a name in the shown folder.
func entryPath(dir []string, name string) string {
	return strings.Join(append(slices.Clone(dir), name), "/")
}
