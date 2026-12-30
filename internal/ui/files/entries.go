package files

import (
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// names are the names of a folder as the browser shows them. The value says
// whether the entry can be opened.
type names map[string]bool

// marks are those git gives the entries of a folder.
type marks struct {
	byName   map[string]string
	ignored  bool
	revision string
}

var gitMarks = map[string]tui.FileMark{
	api.MarkIgnored:  {Style: tui.StyleHint},
	api.MarkStaged:   {Sign: "S", Style: tui.StyleOK},
	api.MarkNew:      {Sign: "?", Style: tui.StyleOK},
	api.MarkModified: {Sign: "M", Style: tui.StyleWarn},
	api.MarkConflict: {Sign: "!", Style: tui.StyleFail},
}

// fileMark is how the browser shows a mark of git, for a folder that of something in it.
func fileMark(mark string, folder bool) tui.FileMark {
	out := gitMarks[mark]
	if folder && out.Sign != "" {
		out.Sign = "•"
	}
	return out
}

// plainName is a name the browser can hold: it refuses a whole folder for one
// it cannot.
func plainName(name string) string {
	switch name {
	case "", ".", "..":
		return "?" + name
	}
	return strings.NewReplacer("/", "⧵", `\`, "⧵", "\x00", "?").Replace(name)
}

// convert makes entries of the browser, .git only with git. A name that had to be changed, or that
// the server cannot take back, is shown and cannot be opened.
func (n names) convert(in []api.FileEntry, m marks, git bool) []tui.FileEntry {
	out := make([]tui.FileEntry, 0, len(in))
	for _, e := range visible(in, git) {
		shown := plainName(e.Name)
		usable := shown == e.Name && !e.Broken
		for i := 2; ; i++ {
			if _, taken := n[shown]; !taken {
				break
			}
			shown, usable = plainName(e.Name)+" ("+strconv.Itoa(i)+")", false
		}
		n[shown] = usable
		f := tui.FileEntry{
			Name: shown, Size: e.Size, Owner: e.Owner, Hidden: e.Hidden, LinkTarget: e.Target, OpenLink: e.OpenDir && usable,
			Mark: fileMark(m.byName[e.Name], e.Kind == api.FileKindDir || e.OpenDir),
		}
		if m.ignored {
			f.Mark = gitMarks[api.MarkIgnored]
		}
		if e.Modified != 0 {
			f.Modified = time.UnixMilli(e.Modified)
		}
		switch {
		case !usable:
			f.Kind, f.Unreadable = tui.FileRegular, true
		case e.Kind == api.FileKindDir:
			f.Kind = tui.FileDir
		case expandable(e) && e.Kind == api.FileKindFile:
			f.Kind, f.Size = tui.FileDir, archiveSize
		case expandable(e):
			f.Kind, f.OpenLink, f.Size = tui.FileLink, true, archiveSize
		case e.Kind == api.FileKindLink:
			f.Kind = tui.FileLink
		}
		out = append(out, f)
	}
	return out
}

// askMarks asks git about the shown folder and the open ones below it.
func (a *Area) askMarks(p *place) {
	for _, l := range p.shows() {
		a.askMark(p, l)
	}
}

func (a *Area) askMark(p *place, l *listing) {
	if p.browser == nil || l.loading || l.failed != "" || p.inArchive(l.dir) {
		return
	}
	f := &fetch{list: l, seq: l.seq}
	req := api.FilesMarks{FilesAt: p.at(keyOf(l.dir)), Revision: l.marks.revision}
	ask(a, api.MethodFilesMarks, req, func(res api.FileMarks, err error) {
		if err != nil || res.Unchanged || !p.awaits(f) || res.Root != p.root {
			return
		}
		l.marks = marks{byName: res.Marks, ignored: res.Ignored, revision: res.Revision}
		p.stale = true
	})
}
