package files

import (
	"errors"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
)

// The items of the rows of the browser, which names an entry by the quoted names of its path.
const (
	upRow      = "up"
	noteRow    = "!"     // before the row of an open folder that says what is with it, such as that it is empty
	foldTarget = "\x00f" // before the row of a folder, its arrow
)

func keyOf(dir []string) string { return strings.Join(dir, "/") }

// partsOf is the way back from keyOf.
func partsOf(key string) []string {
	if key == "" {
		return nil
	}
	return strings.Split(key, "/")
}

// parentKey is the folder that holds the entry of a path below the root.
func parentKey(key string) string {
	if dir := path.Dir(key); dir != "." {
		return dir
	}
	return ""
}

func below(key, folder string) bool { return folder == "" || strings.HasPrefix(key, folder+"/") }

// rowOf is the item of the row of an entry, path being its place below the root.
func (p *place) rowOf(path string) string {
	parts := partsOf(path)[len(p.browser.Dir()):]
	for i, name := range parts {
		parts[i] = strconv.Quote(name)
	}
	return strings.Join(parts, "/")
}

// markedPath is the path of the marked entry below the root, "" for none.
func (p *place) markedPath() string {
	if e, ok := p.browser.Selected(); ok {
		return entryPath(p.browser.SelectedDir(), e.Name)
	}
	return ""
}

func (p *place) markRow(item string) {
	p.browser.Click(tui.MouseResult{Handled: true, Item: item})
}

// notedFolder is the path of the open folder whose note is marked instead of an entry, "" for none. The browser tells
// it only by the way from there to the folder.
func (p *place) notedFolder() string {
	if _, ok := p.browser.Selected(); ok {
		return ""
	}
	if _, gone := p.browser.Vanished(); gone {
		return ""
	}
	p.browser.Act(keyLeft)
	folder := p.markedPath()
	if folder != "" {
		p.markRow(noteRow + p.rowOf(folder))
	}
	return folder
}

// listing is what was read of the folder dir if it shows, nil else.
func (p *place) listing(dir []string) *listing {
	if p.browser == nil || slices.Equal(dir, p.browser.Dir()) {
		return &p.list
	}
	return p.below[keyOf(dir)]
}

// find is the entry the browser shows as name, if the server can take that name back.
func (l *listing) find(name string) (api.FileEntry, bool) {
	if l == nil || !l.names[name] {
		return api.FileEntry{}, false
	}
	i := slices.IndexFunc(l.entries, func(e api.FileEntry) bool { return e.Name == name })
	if i < 0 {
		return api.FileEntry{}, false
	}
	return l.entries[i], true
}

func (l *listing) has(name string) bool {
	_, listed := l.find(name)
	return listed
}

// shows are the folders whose entries are on the screen, those above first.
func (p *place) shows() []*listing {
	out := []*listing{&p.list}
	for _, key := range slices.Sorted(maps.Keys(p.below)) {
		if p.open[key] {
			out = append(out, p.below[key])
		}
	}
	return out
}

func (p *place) awaits(f *fetch) bool {
	return f.seq == f.list.seq && (f.list == &p.list || p.below[keyOf(f.list.dir)] == f.list)
}

// unfolded reads a folder that the browser has opened in the tree.
func (a *Area) unfolded(p *place, load tui.FileLoad) {
	key := keyOf(load.Dir)
	p.setOpen(key, true)
	if l := p.below[key]; l != nil && !l.loading && l.failed == "" {
		l.load = load
		p.give(l)
		a.again(p, l)
		return
	}
	if p.below == nil {
		p.below = map[string]*listing{}
	}
	l := &listing{dir: load.Dir, load: load}
	p.below[key] = l
	a.start(p, l)
}

func (p *place) setOpen(key string, open bool) {
	if p.open == nil {
		p.open = map[string]bool{}
	}
	p.open[key] = open
}

// reopenLater notes that the browser no longer has the open folders below the folder key, so reopen opens them again.
func (p *place) reopenLater(key string) {
	for one := range p.open {
		if below(one, key) {
			p.open[one] = false
		}
	}
}

// apply shows all entries again as they were read last, with the mark on the same entry.
func (a *Area) apply(p *place) {
	if p.browser == nil || p.list.loading && len(p.list.entries) == 0 {
		return
	}
	a.replay(p, p.browser.Load(p.browser.Dir()))
}

// replay answers the browser, which reads the shown folder again and with it the open ones, from what is known. That is
// also the only way to learn which folders are open.
func (a *Area) replay(p *place, res tui.FileResult) {
	if res.Load == nil {
		return
	}
	p.stale, p.unsure = false, false
	var more []tui.FileLoad
	if res.More != nil {
		more = res.More.Loads
	}
	p.noteOpen(more)
	p.list.load = *res.Load
	p.give(&p.list)
	for _, load := range more { // those above come first
		last := len(load.Dir) - 1
		if above := p.listing(load.Dir[:last]); above == nil || !above.loading && !above.has(load.Dir[last]) {
			p.close(keyOf(load.Dir))
			continue
		}
		if l := p.below[keyOf(load.Dir)]; l != nil {
			l.load = load
			p.give(l)
		} else {
			a.unfolded(p, load)
		}
	}
	p.dropUnseen()
}

// noteOpen takes over which folders are open. Those open in a closed one open again with it.
func (p *place) noteOpen(loads []tui.FileLoad) {
	open := map[string]bool{keyOf(p.browser.Dir()): true}
	for _, load := range loads {
		open[keyOf(load.Dir)] = true
	}
	for key, was := range p.open {
		switch {
		case open[key] || !was:
		case open[parentKey(key)]:
			delete(p.open, key) // the user closed it
		default:
			p.open[key] = false
		}
	}
	for _, load := range loads {
		p.setOpen(keyOf(load.Dir), true)
	}
	maps.DeleteFunc(p.below, func(key string, _ *listing) bool { _, known := p.open[key]; return !known })
}

// give answers the browser with what is known of a folder.
func (p *place) give(l *listing) {
	l.names = names{}
	entries := l.names.convert(l.entries, l.marks, p.git)
	switch {
	case l.failed != "":
		p.browser.SetError(l.load, errors.New(l.reason))
	case !l.loading:
		_, _ = p.browser.SetEntries(l.load, entries)
	case len(entries) > 0:
		_, _ = p.browser.AddEntries(l.load, entries)
	}
}

// settle shows what came since the last time, all of it at once.
func (a *Area) settle(p *place) {
	if p.browser == nil {
		return
	}
	if p.stale {
		a.apply(p)
	}
	a.reopen(p)
	a.land(p)
}

// taken reports that the browser shows something else than its rows, or a filter is typed, which a click would end.
func (p *place) taken() bool {
	return p.searching() || p.choosing() || p.browser.Input() == tui.InputText
}

// reopen opens the folders again that were open, as soon as they are listed, and leaves the mark where it is.
func (a *Area) reopen(p *place) {
	if _, gone := p.browser.Vanished(); gone || p.taken() {
		return
	}
	var marked string
	for _, key := range slices.Sorted(maps.Keys(p.open)) {
		dir, name := partsOf(parentKey(key)), path.Base(key)
		l := p.listing(dir)
		if p.open[key] || l == nil || l.loading || l != &p.list && !p.open[keyOf(dir)] {
			continue
		}
		if !l.has(name) {
			continue
		}
		if marked == "" {
			marked = p.markedRow()
		}
		if res, _ := p.browser.Click(tui.MouseResult{Handled: true, Item: foldTarget + p.rowOf(key)}); res.Load != nil {
			a.unfolded(p, *res.Load)
		}
	}
	if marked != "" {
		p.markRow(marked)
	}
}

// markedRow is the item of the marked row.
func (p *place) markedRow() string {
	if folder := p.notedFolder(); folder != "" {
		return noteRow + p.rowOf(folder)
	}
	if marked := p.markedPath(); marked != "" {
		return p.rowOf(marked)
	}
	return upRow
}

// expose marks the entry of a path as soon as it is listed, and opens the folders above it.
func (a *Area) expose(p *place, path string) {
	p.markName, p.openMarked = path, false
	if p.browser == nil {
		return
	}
	if p.unsure {
		a.apply(p)
	}
	for key := parentKey(path); key != ""; key = parentKey(key) {
		if !p.open[key] {
			p.setOpen(key, false)
		}
	}
}

// forget drops an entry that waits to be marked, since the user goes on without it.
func (p *place) forget() { p.markName, p.openMarked = "", false }

// land marks the entry that waits for it, and opens it if it was a match.
func (a *Area) land(p *place) {
	if p.markName == "" || p.taken() {
		return
	}
	dir, name := partsOf(parentKey(p.markName)), path.Base(p.markName)
	l := p.listing(dir)
	if l == nil || l.loading || l != &p.list && !p.open[keyOf(dir)] {
		return
	}
	if _, listed := l.names[name]; !listed {
		return
	}
	marked, open := p.markName, p.openMarked
	p.forget()
	p.markRow(p.rowOf(marked))
	if open && p.markedPath() == marked {
		a.openSelected(p)
	}
}

// up shows the folder above, also that of the space, with the one it comes from open and marked.
func (a *Area) up(p *place) {
	if p.browser == nil { // it could not be read
		a.leave(p, a.above(p))
		return
	}
	if dir := p.browser.Dir(); len(dir) > 0 {
		p.setOpen(keyOf(dir), false)
		a.open(p, dir[:len(dir)-1])
		p.markName = keyOf(dir)
		return
	}
	parent := a.above(p)
	if parent == "" {
		// The browser takes the next folder it reads for the one above, unless this key reads it.
		res, _ := p.browser.Act(keyReload)
		a.replay(p, res)
		return
	}
	from := baseName(p.root)
	open := map[string]bool{from: false}
	for key := range p.open {
		open[from+"/"+key] = false
	}
	a.leave(p, parent)
	p.open, p.markName = open, from
}

// prune forgets the open folders below that of l which it no longer lists.
func (p *place) prune(l *listing) {
	key := keyOf(l.dir)
	folders := map[string]bool{}
	for _, e := range l.entries {
		if e.Kind == api.FileKindDir || e.OpenDir || expandable(e) {
			folders[e.Name] = true
		}
	}
	for one := range p.open {
		if one != "" && below(one, key) && !folders[partsOf(one)[len(l.dir)]] {
			p.close(one)
		}
	}
}

func (p *place) close(key string) {
	delete(p.open, key)
	delete(p.below, key)
}

// reopen opens the folders that moved, and those in them, under their new paths. All move at once, so that two may
// swap their names, and the closest move counts.
func (p *place) reopen(moved []transfer.Moved) {
	now := map[string]string{}
	for key := range p.open {
		var from, to string
		for _, m := range moved {
			if (key == m.From || below(key, m.From)) && len(m.From) > len(from) {
				from, to = m.From, m.To
			}
		}
		if from != "" {
			now[key] = to + strings.TrimPrefix(key, from)
		}
	}
	for key := range now {
		p.close(key)
	}
	for _, key := range now {
		p.open[key] = false
	}
}

func (a *Area) branchFailed(p *place, l *listing, err error) {
	l.loading, l.revision, l.denied = false, "", codeOf(err) == api.CodeNoRights
	if l.failed == err.Error() {
		return
	}
	l.failed, l.reason, l.entries, l.marks = err.Error(), reason(err), nil, marks{}
	p.reopenLater(keyOf(l.dir))
	p.stale = true
}

// mayFold notes that a folder may have opened or closed. What is selected in a closed one is selected no more.
func (a *Area) mayFold(p *place) {
	if p.unsure = len(p.open) > 0; p.unsure && p.count() > 0 {
		a.apply(p)
	}
}

// filtered reports that a filter shows. The browser finds with it what was read of closed folders too, until it reads the
// shown one again.
func (a *Area) filtered(p *place) bool {
	return p == a.at && slices.ContainsFunc(a.targets, func(t tui.Target) bool { return t.Action == tui.ActionSearch && t.Item == "" })
}

// folding reports whether a key can open or close a folder, also by ending a filter.
func (a *Area) folding(p *place, msg tea.KeyPressMsg) bool {
	return p.browser.Input() == tui.InputText || slices.ContainsFunc([]tui.ActionID{keyEnter, keyLeft, keyRight, tui.ActionBack},
		func(id tui.ActionID) bool { return a.keys.Is(msg, id, tui.InputNavigation) })
}

// dropUnseen ends a selection of which something lies in a closed folder, so nothing happens to what nobody sees.
func (p *place) dropUnseen() {
	if p.count() == 0 {
		return
	}
	shown := map[string]bool{}
	for _, l := range p.shows() {
		shown[keyOf(l.dir)] = l.failed == ""
	}
	if slices.ContainsFunc(p.browser.Selection(), func(path []string) bool { return !shown[keyOf(path[:len(path)-1])] }) {
		p.unselect()
	}
}

// match is the path of the marked match. The browser names it only as a selected entry, and while it searches nothing
// is selected.
func (p *place) match() (path []string) {
	if !p.searching() {
		return nil
	}
	p.browser.Act(keyToggle)
	if s := p.browser.Selection(); len(s) == 1 {
		path = s[0]
	}
	p.browser.ClearSelection()
	return path
}

// jump opens a match in the tree of the folder dir, which was searched, where the browser would leave that folder.
func (a *Area) jump(p *place, dir, match []string, res tui.FileResult) {
	if !slices.Equal(res.Load.Dir, dir) {
		p.reopenLater("")
		res = p.browser.Load(dir)
	}
	a.replay(p, res)
	a.expose(p, keyOf(match))
	p.openMarked = true
	a.refresh(p)
	a.settle(p)
}
