package files

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
)

// writable is what the imitated server does with changes. Like disk, it is
// only changed between answers.
type writable struct {
	drafts   map[string]api.DraftWrite
	noDrafts bool
	editing  api.FileEditing
	written  []api.FilesWrite
	stuck    map[string]string // why an entry cannot be moved or removed
	old      bool              // the server does not know the methods for several entries
	moves    []api.FilesMove
	removes  []api.FilesRemoveMany
	trashes  []api.FilesTrash
	noTrash  map[string]string // why no trash takes an entry
	bin      map[string]binned
}

// binned is an entry in the trash with the text of a file.
type binned struct {
	entry api.FileEntry
	text  api.FileContent
}

func (d *disk) trash(raw json.RawMessage) (any, string) {
	d.apply()
	p := decode[api.FilesTrash](raw)
	d.trashes = append(d.trashes, p)
	root := d.rootOf(p.FilesAt)
	out := api.FilesTrashed{Root: root}
	for _, path := range p.Paths {
		e := api.EntryTrashed{Path: path, Status: api.FileTrashed}
		if e.Reason = d.stuck[path]; e.Reason != "" {
			e.Status = api.FileFailed
		} else if e.Reason = d.noTrash[path]; e.Reason != "" {
			e.Status = api.FileNoTrash
		} else {
			if d.bin == nil {
				d.bin = map[string]binned{}
			}
			d.entry(root, path, func(x *api.FileEntry) *api.FileEntry {
				d.bin[path] = binned{*x, d.files[key(root, path)]}
				return nil
			})
			delete(d.files, key(root, path))
		}
		out.Entries = append(out.Entries, e)
	}
	return out, ""
}

// unbin puts an entry of the trash back.
func (d *disk) unbin(root, path string) {
	b := d.bin[path]
	delete(d.bin, path)
	d.entry(root, path, func(*api.FileEntry) *api.FileEntry { return &b.entry })
	if b.entry.Kind == api.FileKindFile {
		d.files[key(root, path)] = b.text
	}
}

func (d *disk) serve(s *clienttest.Server) {
	s.Answer(api.MethodFilesList, d.list)
	s.Answer(api.MethodFilesRead, d.read)
	s.Answer(api.MethodFilesMarks, d.gitMarks)
	if d.large != nil {
		s.Answer(api.MethodGitRepos, func(json.RawMessage) (any, string) {
			return api.GitRepos{Root: d.root, Repos: []string{""}}, ""
		})
		s.Answer(api.MethodOverviewLarge, func(json.RawMessage) (any, string) { return *d.large, "" })
	}
	s.Answer(api.MethodFilesFind, d.search)
	s.Answer(api.MethodFilesGrep, d.search)
	s.Answer(api.MethodFilesEdit, func(json.RawMessage) (any, string) { d.apply(); return d.editing, "" })
	s.Answer(api.MethodFilesWrite, d.write)
	s.Answer(api.MethodFilesCreate, d.create)
	s.Answer(api.MethodFilesRename, d.rename)
	s.Answer(api.MethodFilesRemove, d.removeEntry)
	s.Answer(api.MethodFilesMove, d.moveMany)
	s.Answer(api.MethodFilesRemoveMany, d.removeMany)
	s.Answer(api.MethodFilesTrash, d.trash)
	s.Answer(api.MethodPathOf, func(raw json.RawMessage) (any, string) {
		d.apply()
		p := decode[api.PathAt](raw)
		return api.FullPath{Path: d.rootOf(p.FilesAt) + "/" + p.Path}, ""
	})
	s.Answer(api.MethodFilesCount, d.count)
	s.Answer(api.MethodDraftWrite, d.draftWrite)
	s.Answer(api.MethodDraftRead, d.draftRead)
	s.Answer(api.MethodDraftDrop, d.draftDrop)
	d.serveParts(s)
}

func revisionOf(c api.FileContent) string {
	return fmt.Sprintf("%d %s", c.Size, c.Text[:min(len(c.Text), 100)])
}

func (d *disk) write(raw json.RawMessage) (any, string) {
	d.apply()
	p := decode[api.FilesWrite](raw)
	root := d.rootOf(p.FilesAt)
	d.written = append(d.written, p)
	c, ok := d.files[key(root, p.Path)]
	switch {
	case !ok:
		return api.FileWritten{Root: root, Status: api.FileChanged}, ""
	case revisionOf(c) != p.Revision:
		return api.FileWritten{Root: root, Status: api.FileChanged, Revision: revisionOf(c)}, ""
	}
	c.Text, c.Size = p.Text, int64(len(p.Text))
	d.files[key(root, p.Path)] = c
	delete(d.drafts, key(root, p.Path))
	return api.FileWritten{Root: root, Status: api.FileSaved, Revision: revisionOf(c)}, ""
}

// entry changes the entry of a path in its folder, nil removing it.
func (d *disk) entry(root, path string, change func(*api.FileEntry) *api.FileEntry) {
	dir, name := "", path
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		dir, name = path[:i], path[i+1:]
	}
	list := d.folders[key(root, dir)]
	i := slices.IndexFunc(list, func(e api.FileEntry) bool { return e.Name == name })
	if i < 0 {
		if e := change(&api.FileEntry{Name: name}); e != nil {
			d.folders[key(root, dir)] = append(slices.Clone(list), *e)
		}
		return
	}
	list = slices.Clone(list)
	if e := change(&list[i]); e == nil {
		list = slices.Delete(list, i, i+1)
	}
	d.folders[key(root, dir)] = list
}

func (d *disk) create(raw json.RawMessage) (any, string) {
	d.apply()
	p := decode[api.FilesCreate](raw)
	root := d.rootOf(p.FilesAt)
	if _, ok := d.files[key(root, p.Path)]; ok {
		return nil, api.CodeInvalid
	}
	kind := api.FileKindFile
	if p.Folder {
		kind = api.FileKindDir
	} else {
		d.files[key(root, p.Path)] = api.FileContent{Status: api.FileText}
	}
	d.entry(root, p.Path, func(e *api.FileEntry) *api.FileEntry { e.Kind = kind; return e })
	return api.FileCreated{Root: root, Revision: revisionOf(api.FileContent{})}, ""
}

func (d *disk) rename(raw json.RawMessage) (any, string) {
	d.apply()
	p := decode[api.FilesRename](raw)
	root := d.rootOf(p.FilesAt)
	d.entry(root, p.Path, func(e *api.FileEntry) *api.FileEntry { e.Name = p.Name; return e })
	to := p.Name
	if i := strings.LastIndexByte(p.Path, '/'); i >= 0 {
		to = p.Path[:i+1] + p.Name
	}
	if c, ok := d.files[key(root, p.Path)]; ok {
		delete(d.files, key(root, p.Path))
		d.files[key(root, to)] = c
	}
	return api.FileRenamed{Root: root, Path: to}, ""
}

func (d *disk) count(raw json.RawMessage) (any, string) {
	p := decode[api.FilesAt](raw)
	root := d.rootOf(p)
	return api.FileCount{Root: root, Files: len(d.folders[key(root, p.Path)])}, ""
}

func (d *disk) removeEntry(raw json.RawMessage) (any, string) {
	d.apply()
	p := decode[api.FilesRemove](raw)
	root := d.rootOf(p.FilesAt)
	if len(d.folders[key(root, p.Path)]) > 0 && !p.All {
		return api.FileRemoved{Root: root, Status: api.FileNotEmpty}, ""
	}
	d.entry(root, p.Path, func(*api.FileEntry) *api.FileEntry { return nil })
	delete(d.files, key(root, p.Path))
	return api.FileRemoved{Root: root, Status: api.FileGone}, ""
}

func (d *disk) draftWrite(raw json.RawMessage) (any, string) {
	d.apply()
	p := decode[api.DraftWrite](raw)
	if d.noDrafts {
		return api.DraftStored{}, ""
	}
	if d.drafts == nil {
		d.drafts = map[string]api.DraftWrite{}
	}
	d.drafts[key(d.rootOf(p.FilesAt), p.Path)] = p
	return api.DraftStored{Available: true}, ""
}

func (d *disk) draftRead(raw json.RawMessage) (any, string) {
	d.apply()
	p := decode[api.FilesAt](raw)
	if d.noDrafts {
		return api.Draft{}, ""
	}
	w, ok := d.drafts[key(d.rootOf(p), p.Path)]
	if large(len(w.Text)) {
		return nil, api.CodeInvalid
	}
	return api.Draft{Available: true, Found: ok, Text: w.Text, Revision: w.Revision, Encoding: w.Encoding, EOL: w.EOL}, ""
}

func (d *disk) draftDrop(raw json.RawMessage) (any, string) {
	d.apply()
	p := decode[api.FilesAt](raw)
	delete(d.drafts, key(d.rootOf(p), p.Path))
	return api.DraftStored{Available: !d.noDrafts}, ""
}

// pause lets the pause after typing pass.
func (f *fixture) pause() {
	f.t.Helper()
	for range 12 {
		due := f.pauses
		f.pauses = nil
		for _, m := range due {
			f.send(m)
		}
	}
	f.settle()
}

// disks gives the server's side of a test, safe against its answers.
func (f *fixture) onDisk(fn func(d *disk)) {
	f.t.Helper()
	f.settle()
	f.disk.set(func() { fn(f.disk) })
	f.client.Send(api.MethodFilesEdit, api.FilesEdit{}) // lets the server apply it
	f.settle()
}

// editing opens a file of the folder of the space in the editor.
func editing(t *testing.T, width, height int, d *disk, name string, lacks ...string) *fixture {
	t.Helper()
	f := opened(t, width, height, d, lacks...)
	f.open(name)
	f.click("Edit")
	if f.editor() == nil && !f.shows("Draft found") {
		t.Fatalf("no editor\n%s", strings.Join(f.screen(), "\n"))
	}
	return f
}

func ctrl(r rune) tea.Key { return tea.Key{Code: r, Mod: tea.ModCtrl} }

var (
	save = ctrl('s')
	end  = tea.Key{Code: tea.KeyEnd}
	down = tea.Key{Code: tea.KeyDown}
	undo = ctrl('z')
)

// text is what the editor holds.
func (f *fixture) text() string {
	f.t.Helper()
	s, _ := f.editor().editor.Snapshot()
	return s
}

// at returns the screen cell where label starts.
func (f *fixture) at(label string) (x, y int) {
	f.t.Helper()
	for y, line := range f.screen() {
		if at := strings.Index(line, label); at >= 0 {
			return utf8.RuneCountInString(line[:at]), y
		}
	}
	f.t.Fatalf("no %q\n%s", label, strings.Join(f.screen(), "\n"))
	return 0, 0
}
