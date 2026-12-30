package files

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/line"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The field to type a path. All it asks goes to the machine of the tab, and an answer counts only while the field
// still holds what it was asked for.

const (
	suggestTarget = "suggest:"
	// maxSuggested is how many names show below the field, maxSuggestRead how many of a folder are read for them.
	maxSuggested   = 6
	maxSuggestRead = 5000
)

// pathField is the field while it is open.
type pathField struct {
	line    line.Line
	folder  string // whose entries are suggested
	entries []api.FileEntry
	seq     uint64 // of what was typed, for the answers about going there
	bad     string // why the last Enter went nowhere
}

func (a *Area) typePath(p *place) {
	text := ""
	if all, ok := a.shownPath(); ok && !(a.windows() && all.top == api.DirDrives) {
		// The top alone ends with a separator already.
		text = strings.TrimRight(a.upTo(all, len(all.names)), a.separators()) + a.separator()
	}
	p.path = &pathField{line: line.New(text)}
	a.askHome(p, p.path, func() {})
	a.suggest(p, p.path)
}

// askHome learns the home folder, which ~ stands for, and then goes on with what waits for it.
func (a *Area) askHome(p *place, f *pathField, then func()) {
	if a.home != "" {
		then()
		return
	}
	direct(a, api.MethodDirList, api.DirList{}, func(res api.Dirs, err error) {
		if err == nil {
			a.home = res.Path
		}
		if p.path == f {
			a.suggest(p, f)
			then()
		}
	})
}

// pathKey takes all keys while the field is open.
func (a *Area) pathKey(p *place, msg tea.KeyPressMsg) {
	f := p.path
	switch msg.String() {
	case "esc":
		p.path = nil
	case "enter":
		a.enterPath(p, f)
	case "tab":
		a.completePath(p, f)
	default:
		was := f.line.String()
		f.line.Key(tea.Key(msg), a.host)
		if f.line.String() != was {
			a.typed(p, f)
		}
	}
}

// typed takes that the text of the field is another one.
func (a *Area) typed(p *place, f *pathField) {
	f.seq++
	f.bad = ""
	a.suggest(p, f)
}

func (a *Area) setPath(p *place, f *pathField, text string) {
	f.line = line.New(text)
	a.typed(p, f)
}

// begun parts the text into the folder, as typed, and the name begun in it.
func (a *Area) begun(f *pathField) (folder, name string) {
	text := f.line.String()
	at := strings.LastIndexAny(text, a.separators())
	return text[:at+1], text[at+1:]
}

// suggest reads the folder the text is in, once for each.
func (a *Area) suggest(p *place, f *pathField) {
	typed, _ := a.begun(f)
	folder := ""
	if all, ok := a.parsePath(typed, a.home); ok {
		folder = a.upTo(all, len(all.names))
	} else if typed == "" && a.windows() {
		folder = api.DirDrives
	}
	if folder == f.folder {
		return
	}
	f.folder, f.entries = folder, nil
	take := func(entries []api.FileEntry, err error) {
		if p.path == f && f.folder == folder && err == nil {
			f.entries = entries
		}
	}
	switch {
	case folder == "":
	case folder == api.DirDrives && a.windows():
		direct(a, api.MethodDirList, api.DirList{Path: folder}, func(res api.Dirs, err error) {
			var drives []api.FileEntry
			for _, d := range res.Dirs {
				drives = append(drives, api.FileEntry{Name: d.Name, Kind: api.FileKindDir})
			}
			take(drives, err)
		})
	default:
		a.readAll(folder, nil, maxSuggestRead, take)
	}
}

// readAll reads the entries of a folder in all its parts, up to most of them.
func (a *Area) readAll(folder string, got []api.FileEntry, most int, done func([]api.FileEntry, error)) {
	req := api.FilesList{FilesAt: api.FilesAt{Root: folder}, Offset: len(got)}
	direct(a, api.MethodFilesList, req, func(res api.FileList, err error) {
		got = append(got, res.Entries...)
		if err == nil && res.Next > 0 && len(got) < most {
			a.readAll(folder, got, most, done)
			return
		}
		done(got, err)
	})
}

func isFolderEntry(e api.FileEntry) bool { return e.Kind == api.FileKindDir || e.OpenDir }

func (a *Area) sameName(x, y string) bool { return x == y || a.windows() && strings.EqualFold(x, y) }

// suggestions are the entries that begin like the typed name. Hidden ones only show once a dot is typed.
func (a *Area) suggestions(f *pathField) (out []api.FileEntry) {
	_, name := a.begun(f)
	for _, e := range f.entries {
		n := len(name)
		if len(e.Name) >= n && a.sameName(e.Name[:n], name) && (name != "" || !e.Hidden) &&
			utf8.ValidString(e.Name) && !strings.ContainsFunc(e.Name, unicode.IsControl) {
			out = append(out, e)
		}
	}
	return out
}

// completePath goes as far as all suggestions begin alike, else takes the first one.
func (a *Area) completePath(p *place, f *pathField) {
	found := a.suggestions(f)
	if len(found) == 0 {
		return
	}
	folder, name := a.begun(f)
	common := found[0].Name
	for _, e := range found[1:] {
		for !strings.HasPrefix(e.Name, common) {
			_, size := utf8.DecodeLastRuneInString(common)
			common = common[:len(common)-size]
		}
	}
	if len(found) > 1 && len(common) > len(name) {
		a.setPath(p, f, folder+common)
		return
	}
	a.take(p, f, found[0])
}

// take puts a suggestion into the field, a folder with a separator to go on in it.
func (a *Area) take(p *place, f *pathField, e api.FileEntry) {
	folder, _ := a.begun(f)
	text := folder + e.Name
	if isFolderEntry(e) && !strings.HasSuffix(e.Name, a.separator()) {
		text += a.separator()
	}
	a.setPath(p, f, text)
}

// suggestClick takes the suggestion that was clicked, and goes there if it is a file.
func (a *Area) suggestClick(p *place, item string) bool {
	rest, ok := strings.CutPrefix(item, suggestTarget)
	if !ok || p.path == nil {
		return false
	}
	n, err := strconv.Atoi(rest)
	if found := a.suggestions(p.path); err == nil && n < len(found) {
		a.take(p, p.path, found[n])
		if !isFolderEntry(found[n]) {
			a.enterPath(p, p.path)
		}
	}
	return true
}

// enterPath goes to the typed folder, or to that of the typed file.
func (a *Area) enterPath(p *place, f *pathField) {
	text := strings.TrimSpace(f.line.String())
	f.seq++
	seq := f.seq
	run := func() {
		if f.seq != seq {
			return
		}
		all, ok := a.parsePath(text, a.home)
		switch {
		case !ok:
			f.bad = "Type an absolute path, or one that starts with ~."
		case all.top == api.DirDrives && a.windows():
			a.goTo(p, all.top, nil)
		default:
			a.seek(p, f, all, len(all.names), nil)
		}
	}
	if strings.HasPrefix(text, "~") {
		a.askHome(p, f, run)
		return
	}
	run()
}

// seek lists the folder of the first n names of all. Where that fails it goes up, to tell the first part that is
// missing. below is why the one below could not be listed.
func (a *Area) seek(p *place, f *pathField, all absPath, n int, below error) {
	seq, folder := f.seq, a.upTo(all, n)
	a.readAll(folder, nil, int(^uint(0)>>1), func(entries []api.FileEntry, err error) {
		switch {
		case p.path != f || f.seq != seq:
		case codeOf(err) == api.CodeNoRights && n == len(all.names):
			a.goTo(p, folder, nil) // which says so and offers sudo
		case codeOf(err) == api.CodeNoRights:
			f.bad = "No rights to read " + folder
		case err != nil && n > 0:
			a.seek(p, f, all, n-1, err)
		case err != nil:
			f.bad = "Could not read " + folder + ": " + reason(err)
		case n == len(all.names):
			a.goTo(p, folder, nil)
		default:
			a.found(p, f, all, n, entries, below)
		}
	})
}

// found takes the entries of the deepest folder of the typed path that there is, which holds its first n names.
func (a *Area) found(p *place, f *pathField, all absPath, n int, entries []api.FileEntry, below error) {
	i := slices.IndexFunc(entries, func(e api.FileEntry) bool { return a.sameName(e.Name, all.names[n]) })
	next := a.upTo(all, n+1)
	switch {
	case i < 0:
		f.bad = "There is no " + next
	case isFolderEntry(entries[i]):
		f.bad = "Could not read " + next + ": " + reason(below)
	case n+1 < len(all.names):
		f.bad = next + " is a file, not a folder"
	default:
		e := entries[i]
		a.goTo(p, a.upTo(all, n), nil)
		p.markName, p.peek = e.Name, e.Hidden // a hidden file shows, to be marked
	}
}

// pathHelp shows below the field why it went nowhere, what it suggests and its keys.
func (a *Area) pathHelp(g *page, f *pathField) {
	if f.bad != "" {
		g.text(a.styles, tui.StyleWarn, f.bad)
	}
	found := a.suggestions(f)
	for i, e := range found[:min(len(found), maxSuggested)] {
		name, style := e.Name, look.Current().Quiet
		if isFolderEntry(e) {
			style = look.Current().Accent
		}
		if isFolderEntry(e) && !strings.HasSuffix(name, a.separator()) {
			name += a.separator()
		}
		g.add([]string{style.Styled(a.styles.Truncate("  "+tui.Escape(name), g.width))},
			[]tui.Target{{Rect: tui.Rect{Width: g.width, Height: 1}, Zone: tui.ZoneRows, Item: suggestTarget + strconv.Itoa(i)}})
	}
	g.text(a.styles, tui.StyleHint, "Tab completes, Enter goes there, Esc cancels.")
}
