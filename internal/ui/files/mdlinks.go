package files

import (
	"cmp"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-kit/browser"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// The text of a Markdown file is foreign: a link does something only on
// Ctrl+click, a web address goes to the browser, a path only shows the file.

// scheme starts an address. One letter is a drive of Windows.
var scheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]+:`)

// tookLink follows a link the formatted view was asked to open.
func (f *File) tookLink(ctrl bool) {
	d := f.doc
	if d.md == nil {
		return
	}
	link, ok := d.md.TakeLink()
	switch {
	case !ok:
	case !ctrl:
		d.note = "Ctrl+click a link to open it."
	default:
		d.note = ""
		f.followLink(link.Destination)
	}
}

func (f *File) followLink(dest string) {
	if browser.Check(dest) == nil {
		f.host.OpenAddress(dest)
		return
	}
	if strings.ContainsFunc(dest, unicode.IsControl) || scheme.MatchString(dest) || strings.HasPrefix(dest, "//") {
		f.doc.note = "Only web addresses and paths of files open: " + tui.Escape(dest)
		return
	}
	dest, _, _ = strings.Cut(dest, "#")
	if plain, err := url.PathUnescape(dest); err == nil {
		dest = plain
	}
	at, ok := f.linked(dest)
	if !ok {
		f.doc.note = "This link leads to no file."
		return
	}
	f.openLinked(at)
}

// linked is where the path of a link leads on the machine of the file, from the folder of that file.
func (f *File) linked(dest string) (api.FilesAt, bool) {
	root := cmp.Or(f.root, f.doc.content.Root)
	top, ok := f.parsePath(root, "")
	if !ok || dest == "" {
		return api.FilesAt{}, false
	}
	to, absolute := f.parsePath(dest, "")
	if !absolute {
		folder := f.upTo(top, len(top.names)) + f.separator() + path.Dir(f.path)
		to, _ = f.parsePath(folder+f.separator()+dest, "")
	}
	n := len(to.names)
	switch {
	case n == 0 || strings.HasPrefix(to.top, `\\`) && !strings.EqualFold(to.top, top.top): // reading a share may sign in there
		return api.FilesAt{}, false
	case to.top == top.top && n > len(top.names) && slices.Equal(to.names[:len(top.names)], top.names):
		return api.FilesAt{Root: f.root, Path: strings.Join(to.names[len(top.names):], "/")}, true
	}
	return api.FilesAt{Root: f.upTo(to, n-1), Path: to.names[n-1]}, true
}

// openLinked opens a tab for the file once the machine has said that there is one.
func (f *File) openLinked(at api.FilesAt) {
	d := f.doc
	ask(f, api.MethodFilesRead, api.FilesRead{FilesAt: at}, func(_ api.FileContent, err error) {
		switch {
		case f.doc != d:
		case err == nil || codeOf(err) == api.CodeNoRights: // the tab offers sudo
			f.host.OpenFile(at, ui.FileSpot{})
		case isGone(err):
			d.note = "There is no file " + tui.Escape(at.Path) + " to open."
		default:
			d.note = "Could not open " + tui.Escape(at.Path) + ": " + reason(err)
		}
	})
}
