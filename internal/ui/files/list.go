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

// listing is the state of the list of a place.
type listing struct {
	want     []string // the folder to open while there is no browser
	load     tui.FileLoad
	seq      uint64 // of the folder on the way, older answers are dropped
	loading  bool
	revision string
	entries  []api.FileEntry
	names    names
	failed   string // why the folder cannot be read
}

// fetch collects the parts of one folder.
type fetch struct {
	seq     uint64
	dir     []string
	known   string // the revision the list shows, "" for a folder opened anew
	first   string // the revision of the first part
	offset  int
	entries []api.FileEntry
	names   names
	grow    bool // the parts are shown as they come
	tries   int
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
	return api.FilesAt{Space: p.space, Root: p.outside, Path: path}
}

// newBrowser shows the folder root, with nothing in it yet.
func (a *Area) newBrowser(root string) *tui.FileBrowser {
	b, err := tui.NewFileBrowser(tui.FileBrowserSpec{
		Select: true, // the boxes are hidden while nothing is being selected
		Keys: tui.FileBrowserKeys{
			Range: keyRange, Unselect: keyUnselect,
			Up: keyUp, Down: keyDown, PageUp: keyPageUp, PageDown: keyPageDown, First: keyFirst, Last: keyLast,
			Left: keyLeft, Right: keyRight, Enter: keyEnter, Search: tui.ActionSearch, Back: tui.ActionBack,
			Toggle: keyToggle, Sort: keySort, Reverse: keyReverse, DirsFirst: keyDirsFirst, Hidden: keyHidden,
			Columns: keyColumns,
		},
		RootLabel: baseName(root),
		Sort:      tui.FileSort{By: tui.FileSortName, DirsFirst: true},
		Hidden:    tui.FileHiddenOff,
		Columns:   &tui.FileColumns{Size: true, Modified: true, Owner: true},
		Marks:     true,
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
		a.begin(p, dir)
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
	p.list = listing{want: p.list.want, load: p.list.load, seq: p.list.seq + 1, loading: true}
	p.marks = marks{}
	a.get(p, &fetch{seq: p.list.seq, dir: dir, grow: true, names: names{}})
}

// refresh asks whether the shown folder changed.
func (a *Area) refresh(p *place) {
	if p.list.loading {
		return
	}
	f := &fetch{seq: p.list.seq, dir: p.dir(), known: p.list.revision, names: names{}}
	a.get(p, f)
}

func (a *Area) get(p *place, f *fetch) {
	req := api.FilesList{FilesAt: p.at(strings.Join(f.dir, "/")), Offset: f.offset}
	if f.offset == 0 {
		req.Revision = f.known
	}
	ask(a, api.MethodFilesList, req, func(res api.FileList, err error) {
		if f.seq != p.list.seq {
			return
		}
		if err != nil {
			a.listFailed(p, f, err)
			return
		}
		a.listed(p, f, res)
	})
}

// listed takes one part of a folder.
func (a *Area) listed(p *place, f *fetch, res api.FileList) {
	switch {
	case p.browser == nil:
		a.adopt(p, f, res.Root)
	case res.Root != p.root:
		// The space moved to another folder.
		p.browser = nil
		a.open(p, nil)
		return
	}
	p.list.failed = ""
	switch {
	case res.Unchanged:
		p.list.loading = false
		return
	case f.offset == 0:
		f.first = res.Revision
	case res.Revision != f.first && f.tries < restarts:
		a.restart(p, f)
		return
	}
	f.entries = append(f.entries, res.Entries...)
	if f.grow {
		_, _ = p.browser.AddEntries(p.list.load, f.names.convert(res.Entries, p.marks))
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
	p.root, p.browser = root, a.newBrowser(root)
	if res := p.browser.Load(f.dir); res.Load != nil {
		p.list.load = *res.Load
	}
	f.grow, f.known, p.list.revision = true, "", ""
}

func (a *Area) restart(p *place, f *fetch) {
	next := &fetch{seq: f.seq, dir: f.dir, grow: f.grow, names: names{}, tries: f.tries + 1}
	if f.grow {
		if res := p.browser.Load(f.dir); res.Load != nil {
			p.list.load = *res.Load
		}
	}
	a.get(p, next)
}

// complete shows a folder whose parts have all come.
func (a *Area) complete(p *place, f *fetch) {
	p.list.loading, p.list.revision, p.list.entries, p.list.names = false, f.first, f.entries, f.names
	if f.grow {
		p.browser.EndEntries(p.list.load)
	} else {
		a.apply(p)
	}
	if p.markName != "" {
		p.mark(p.markName)
		p.markName = ""
	}
	if p.openMarked {
		p.openMarked = false
		a.openSelected(p)
	}
	a.askMarks(p)
}

// apply shows the entries again, with the mark on the same entry.
func (a *Area) apply(p *place) {
	if p.browser == nil || p.list.loading {
		return
	}
	if res := p.browser.Load(p.browser.Dir()); res.Load != nil {
		p.list.names = names{}
		_, _ = p.browser.SetEntries(*res.Load, p.list.names.convert(p.list.entries, p.marks))
	}
}

func (a *Area) listFailed(p *place, f *fetch, err error) {
	var e *proto.Error
	gone := errors.As(err, &e) && e.Code == api.CodeNotFound
	if gone && p.outside == "" && len(f.dir) > 0 && p.browser != nil {
		a.probe(p, f, err)
		return
	}
	a.showFailed(p, f.dir, err)
}

// probe tells a folder that is gone from a space that moved.
func (a *Area) probe(p *place, f *fetch, err error) {
	ask(a, api.MethodFilesList, api.FilesList{FilesAt: p.at("")}, func(res api.FileList, probeErr error) {
		switch {
		case f.seq != p.list.seq:
		case probeErr == nil && res.Root != p.root:
			p.browser = nil
			a.open(p, nil)
		default:
			a.showFailed(p, f.dir, err)
		}
	})
}

func (a *Area) showFailed(p *place, dir []string, err error) {
	p.list.loading, p.list.revision = false, ""
	if p.list.failed == err.Error() {
		return
	}
	p.list.failed = err.Error()
	p.list.entries = nil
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
func (a *Area) leave(p *place, root string) {
	p.outside, p.root, p.browser, p.list, p.grep, p.file, p.note = root, "", nil, listing{seq: p.list.seq}, nil, nil, ""
	p.selecting, p.pick = false, nil
	a.open(p, nil)
}

// entryPath is the path of a name in the shown folder.
func entryPath(dir []string, name string) string {
	return strings.Join(append(slices.Clone(dir), name), "/")
}
