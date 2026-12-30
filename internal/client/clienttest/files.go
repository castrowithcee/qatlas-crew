package clienttest

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// Files imitates the files of a machine as far as they are listed and copied, for all servers that Serve them. A path
// is absolute, and the content of a folder is Folder.
type Files struct {
	Root string // of a space
	// Jobs makes the machine pack and unpack, nil for one that is too old for it. Set it before Serve.
	Jobs *Jobs

	mu     sync.Mutex
	all    map[string]string
	refuse map[string]string
	hold   chan struct{}
	copies map[string]*copying
}

// Folder stands for the content of a folder.
const Folder = "\x00folder"

// NewFiles returns the files of a machine. The folders above each are made too.
func NewFiles(root string, all map[string]string) *Files {
	f := &Files{Root: root, all: map[string]string{root: Folder}, refuse: map[string]string{}}
	for p, content := range all {
		f.all[p] = content
		for dir := path.Dir(p); dir != "/"; dir = path.Dir(dir) {
			f.all[dir] = Folder
		}
	}
	return f
}

// Add makes a file, or a folder.
func (f *Files) Add(p, content string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.all[p] = content
}

// Has returns the content at a path, "" for none.
func (f *Files) Has(p string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.all[p]
}

// Refuse gives the reason why nothing can be made at a path, "" to allow it again.
func (f *Files) Refuse(p, reason string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refuse[p] = reason
}

// Hold keeps back what is to be made here until the function it returns is called.
func (f *Files) Hold() (release func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hold = make(chan struct{})
	return sync.OnceFunc(func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		close(f.hold)
		f.hold = nil
	})
}

// Serve lets s answer about these files.
func (f *Files) Serve(s *Server) {
	f.serveJobs(s)
	f.serveCopies(s)
	s.Answer(api.MethodFilesList, serving(f, f.list))
	s.Answer(api.MethodPathOf, serving(f, func(p api.PathAt) any { return api.FullPath{Path: f.at(p.FilesAt, "")} }))
	s.Answer(api.MethodTransferList, serving(f, f.tree))
	s.Answer(api.MethodTransferRead, serving(f, f.read))
	s.Answer(api.MethodTransferCheck, serving(f, f.check))
	s.Answer(api.MethodTransferFinish, serving(f, f.finish))
	s.Answer(api.MethodFilesMove, serving(f, f.move))
	s.Answer(api.MethodFilesSum, serving(f, f.sum))
	s.Answer(api.MethodFilesReadable, serving(f, f.readable))
	s.Answer(api.MethodTransferPut, func(raw json.RawMessage) (any, string) {
		f.mu.Lock()
		hold := f.hold
		f.mu.Unlock()
		if hold != nil {
			<-hold
		}
		return serving(f, f.put)(raw)
	})
}

func serving[P any](f *Files, answer func(P) any) Answer {
	return func(raw json.RawMessage) (any, string) {
		var p P
		if json.Unmarshal(raw, &p) != nil {
			return nil, api.CodeInvalid
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		return answer(p), ""
	}
}

func (f *Files) root(at api.FilesAt) string {
	if at.Root != "" {
		return at.Root
	}
	return f.Root
}

func (f *Files) at(at api.FilesAt, name string) string { return path.Join(f.root(at), at.Path, name) }

func (f *Files) kind(p string) string {
	switch content, ok := f.all[p]; {
	case !ok:
		return ""
	case content == Folder:
		return api.FileKindDir
	}
	return api.FileKindFile
}

func (f *Files) list(p api.FilesList) any {
	out := api.FileList{Root: f.root(p.FilesAt), Entries: []api.FileEntry{}}
	dir := f.at(p.FilesAt, "")
	for _, one := range slices.Sorted(maps.Keys(f.all)) {
		if path.Dir(one) == dir && one != dir {
			e := api.FileEntry{Name: path.Base(one), Kind: f.kind(one)}
			if e.Kind == api.FileKindFile {
				e.Size = int64(len(f.all[one]))
			}
			out.Entries = append(out.Entries, e)
			out.Revision += one + "\n"
		}
	}
	out.Total = len(out.Entries)
	if out.Unchanged = p.Revision != "" && p.Revision == out.Revision; out.Unchanged {
		out.Entries = nil
	}
	return out
}

func (f *Files) tree(p api.TransferList) any {
	out := api.TransferListed{Root: f.root(p.FilesAt), Entries: []api.TransferEntry{}}
	for i, from := range p.Paths {
		from = path.Join(out.Root, from)
		for _, one := range slices.Sorted(maps.Keys(f.all)) {
			below, ok := strings.CutPrefix(one+"/", from+"/")
			if !ok {
				continue
			}
			e := api.TransferEntry{Index: i, Path: strings.TrimSuffix(below, "/"), Kind: f.kind(one), Revision: "r"}
			if e.Kind == api.FileKindFile {
				e.Size = int64(len(f.all[one]))
			}
			out.Entries = append(out.Entries, e)
		}
	}
	return out
}

func (f *Files) read(p api.TransferRead) any {
	out := api.TransferContents{}
	for _, w := range p.Parts {
		all := f.all[path.Join(f.root(p.FilesAt), w.Path)]
		all = all[min(int(w.Offset), len(all)):]
		out.Parts = append(out.Parts, api.TransferData{Status: api.TransferDone, Data: []byte(all[:min(w.Size, len(all))])})
	}
	return out
}

func (f *Files) sum(p api.FilesSum) any {
	out := api.FileSums{}
	for _, name := range p.Paths {
		out.Sums = append(out.Sums, api.FileSum{Sum: fmt.Sprintf("%x", sha256.Sum256([]byte(f.all[f.at(p.FilesAt, name)])))})
	}
	return out
}

func (f *Files) readable(p api.FilesSum) any {
	return api.FileSums{Sums: make([]api.FileSum, len(p.Paths))}
}

func (f *Files) check(p api.TransferCheck) any {
	out := api.TransferNames{Root: f.root(p.FilesAt)}
	for _, name := range p.Names {
		out.Names = append(out.Names, api.TransferName{Kind: f.kind(f.at(p.FilesAt, name)), Free: name + " 2"})
	}
	return out
}

func (f *Files) put(p api.TransferPut) any {
	out := api.TransferOutcomes{}
	for _, e := range p.Entries {
		one, o := f.at(p.FilesAt, e.Path), api.TransferOutcome{Status: api.TransferDone}
		switch before := f.kind(one); {
		case f.refuse[one] != "":
			o = api.TransferOutcome{Status: api.TransferFailed, Reason: f.refuse[one]}
		case e.Kind == api.FileKindDir && before == api.FileKindDir:
		case before != "" && !e.Replace && !e.Again:
			o = api.TransferOutcome{Status: api.TransferExists, Reason: "the name is taken"}
		case e.Kind == api.FileKindDir:
			f.all[one], o.Made = Folder, true
		case e.Source != nil:
			f.all[one] = f.all[path.Join(f.root(p.FilesAt), e.Source.Path)]
		default:
			f.all[one] = string(e.Data)
		}
		out.Entries = append(out.Entries, o)
	}
	return out
}

// move finds every folder on another file system.
func (f *Files) move(p api.FilesMove) any {
	out := api.FilesMoved{Root: f.root(p.FilesAt)}
	for _, one := range p.Paths {
		out.Entries = append(out.Entries, api.EntryMoved{Path: one, Status: api.FileApart, Reason: "another file system"})
	}
	return out
}

func (f *Files) finish(p api.TransferFinish) any {
	out := api.TransferOutcomes{}
	for _, e := range p.Entries {
		one, o := path.Join(f.root(p.FilesAt), e.Path), api.TransferOutcome{Status: api.TransferDone}
		if reason := f.refuse[one]; reason != "" {
			o = api.TransferOutcome{Status: api.TransferFailed, Reason: reason}
		} else {
			delete(f.all, one)
		}
		out.Entries = append(out.Entries, o)
	}
	return out
}
