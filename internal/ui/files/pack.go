package files

import (
	"path"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/archive"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// The actions of archives, by the ID of their button.
const (
	doPack   = "pack"
	doUnpack = "unpack"
	doZip    = "zip"
)

// packMsg is a chosen archive action for the entries of batch.
type packMsg struct {
	batch batch
	what  string
}

// packNamedMsg is the answer of the dialog that packs.
type packNamedMsg struct {
	batch  batch
	name   string
	format string
}

var packFormats = []string{api.ArchiveZip, api.ArchiveTarGz}

// packChoices are the entries of the menu about archives for the marked entry.
func (a *Area) packChoices(t target) (out []ui.Choice) {
	if t.name == "" || t.place.inArchive(t.dir) {
		return nil
	}
	b := batch{place: t.place, root: t.root, dir: t.dir, entries: []batched{{t.name, t.kind}}}
	add := func(label, what string) { out = append(out, ui.Choice{Label: label, Msg: packMsg{b, what}}) }
	if a.host.Elsewhere() != "" {
		add("Download as ZIP", doZip)
	}
	add("Pack", doPack)
	if _, ok := archive.Stem(t.name); ok && t.kind == api.FileKindFile {
		add("Unpack", doUnpack)
	}
	return out
}

func (a *Area) packAction(msg packMsg) {
	b := msg.batch
	if !b.place.browsing() || a.refused(b.place, b.place.holdsArchived(b)) || !a.usable(b) {
		return
	}
	switch msg.what {
	case doPack:
		a.askPack(b)
	case doUnpack:
		at := b.at()[0]
		a.host.UnpackFiles(at)
	case doZip:
		if a.oneFolder(b) {
			a.host.DownloadZip(b.at(), b.archiveStem(), selectionMsg{b.place, barDone})
		}
	}
}

// oneFolder reports whether the entries share a folder, which an archive needs, and else says so.
func (a *Area) oneFolder(b batch) bool {
	paths := b.paths()
	for _, p := range paths[1:] {
		if path.Dir(p) != path.Dir(paths[0]) {
			a.tell(b.place, "Select entries of one folder to pack them.")
			return false
		}
	}
	return true
}

// archiveStem is the name an archive of b gets, without the ending: that of the only entry, else of their folder.
func (b batch) archiveStem() string {
	first := b.paths()[0]
	name := path.Base(first)
	if len(b.entries) == 1 {
		if ext := path.Ext(name); b.entries[0].kind == api.FileKindFile && ext != name {
			name = strings.TrimSuffix(name, ext)
		}
		return name
	}
	if name = path.Base(path.Dir(first)); name == "." {
		name = path.Base(strings.ReplaceAll(b.root, `\`, "/"))
	}
	if name == "/" || name == "." || strings.HasSuffix(name, ":") {
		return "archive"
	}
	return name
}

func (a *Area) askPack(b batch) {
	if !a.oneFolder(b) {
		return
	}
	title := "Pack " + strconv.Itoa(len(b.entries)) + " entries"
	if len(b.entries) == 1 {
		title = `Pack "` + path.Base(b.entries[0].name) + `"`
	}
	a.host.Ask(ui.Question{
		Title: title, Text: b.archiveStem(), OptionLabel: "Format", Options: []string{".zip", ".tar.gz"},
		Choices: []ui.Choice{{Label: "Pack"}, {Label: "Cancel"}},
		Picked:  func(name string, i int) tea.Msg { return packNamedMsg{b, name, packFormats[i]} },
	})
}

func (a *Area) packNamed(msg packNamedMsg) {
	b := msg.batch
	switch name := msg.name; {
	case name == "":
	case name == "." || name == ".." || strings.ContainsAny(name, `/\`):
		a.tell(b.place, "That is not a name.")
	default:
		a.host.PackFiles(b.at(), name, msg.format, selectionMsg{b.place, barDone})
	}
}

// showMade marks a new archive or folder, if it is in the list.
func (a *Area) showMade(msg ui.FilesArrived) {
	p := a.at
	if msg.Made == "" || !a.shown || !p.browsing() || p.root != msg.Root {
		return
	}
	if dir := keyOf(p.browser.Dir()); dir != "" && !below(msg.Made, dir) {
		return
	}
	a.expose(p, msg.Made)
}
