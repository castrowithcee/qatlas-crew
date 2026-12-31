package clienttest

import (
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

const copyID = "copy-"

// copying imitates a job of files.copy, which ends when it is read while nothing is held back. A folder has to be
// free to be copied.
type copying struct {
	ask     api.FilesCopy
	undo    string
	stopped bool
	done    map[string]string // the new path of each that is there, by its old one
}

func (f *Files) serveCopies(s *Server) {
	s.Answer(api.MethodFilesCopy, serving(f, f.copyWithin))
	s.Answer(api.MethodFilesJobRead, serving(f, func(p api.FileJobRef) any {
		if c := f.copies[p.Job]; c != nil {
			return f.readCopy(c)
		}
		return f.readJob(p)
	}))
	s.Answer(api.MethodFilesJobEnd, serving(f, func(p api.FileJobRef) any {
		if c := f.copies[p.Job]; c != nil {
			c.stopped = true
			return struct{}{}
		}
		return f.endJob(p)
	}))
	again := serving(f, func(p api.FileJobRef) any {
		f.copies[p.Job].stopped = false
		return struct{}{}
	})
	s.Answer(api.MethodFilesJobAgain, again)
	s.Answer(api.MethodFilesUndo, serving(f, f.undoCopy))
}

func (f *Files) copyWithin(p api.FilesCopy) any {
	var out api.FilesCopying
	for _, one := range p.Paths {
		name := path.Base(one)
		to := f.at(p.FilesAt, name)
		if kind := f.kind(to); kind != "" && p.Taken == "" && to != path.Join(f.root(p.From), one) {
			out.Taken = append(out.Taken, api.CopyTaken{Name: name, Kind: kind})
		}
	}
	if len(out.Taken) > 0 {
		return out
	}
	if f.copies == nil {
		f.copies = map[string]*copying{}
	}
	id := copyID + strconv.Itoa(len(f.copies)+1)
	f.copies[id] = &copying{ask: p, undo: "undo-" + id, done: map[string]string{}}
	return api.FilesCopying{Job: id}
}

func (f *Files) readCopy(c *copying) any {
	n := len(c.ask.Paths)
	if f.hold != nil && !c.stopped {
		return api.FileJob{TotalFiles: n, TotalBytes: int64(n)}
	}
	out := api.FileJob{Done: true, Root: f.root(c.ask.FilesAt), TotalFiles: n, TotalBytes: int64(n)}
	if c.stopped {
		out.Failed, out.Reason = true, "Cancelled."
	}
	for _, one := range c.ask.Paths {
		e := f.copyOne(c, one, &out)
		if out.Entries = append(out.Entries, e); e.Name != "" {
			out.Files, out.Bytes, out.Undo = out.Files+1, out.Bytes+1, c.undo
		}
	}
	return out
}

func (f *Files) copyOne(c *copying, one string, job *api.FileJob) api.EntryCopied {
	from, to := path.Join(f.root(c.ask.From), one), f.at(c.ask.FilesAt, path.Base(one))
	done := api.EntryCopied{Status: api.FileCopied}
	if c.ask.Move {
		done.Status = api.FileMoved
	}
	if there := c.done[one]; there != "" {
		done.Name = path.Base(there)
		return done
	}
	for _, p := range []string{from, to} {
		if reason := f.refuse[p]; reason != "" {
			job.Left, job.LeftCount = append(job.Left, api.FileLeft{Name: one, Reason: reason}), job.LeftCount+1
			return api.EntryCopied{Status: api.FileFailed}
		}
	}
	switch taken := f.kind(to) != ""; {
	case c.stopped:
		return api.EntryCopied{Status: api.FileFailed}
	case taken && c.ask.Taken == api.CopySkip:
		return api.EntryCopied{Status: api.FileSkipped}
	case taken && c.ask.Taken != api.CopyReplace:
		to += " (2)"
	}
	f.shift(from, to, c.ask.Move)
	c.done[one], done.Name = to, path.Base(to)
	return done
}

// shift copies or moves an entry with all it holds.
func (f *Files) shift(from, to string, move bool) {
	for p, content := range f.all {
		if below, ok := strings.CutPrefix(p+"/", from+"/"); ok {
			if move {
				delete(f.all, p)
			}
			f.all[strings.TrimSuffix(to+"/"+below, "/")] = content
		}
	}
}

func (f *Files) undoCopy(p api.FilesUndo) any {
	out := api.FilesUndone{Root: f.Root}
	for _, c := range f.copies {
		if c.undo != p.Undo {
			continue
		}
		for _, one := range c.ask.Paths {
			to := c.done[one]
			if to == "" {
				continue
			}
			e := api.EntryUndone{Path: strings.TrimPrefix(to, f.Root+"/"), Status: api.FileUndone}
			if c.ask.Move {
				f.shift(to, path.Join(f.root(c.ask.From), one), true)
				e.To = one
			} else {
				f.drop(to)
			}
			out.Entries = append(out.Entries, e)
		}
		c.done = map[string]string{}
	}
	return out
}

func (f *Files) drop(at string) {
	for p := range f.all {
		if strings.HasPrefix(p+"/", at+"/") {
			delete(f.all, p)
		}
	}
}

// Contents reports whether a request that carries the content of a file is among requests.
func Contents(requests []Request) bool {
	return slices.ContainsFunc(requests, func(r Request) bool {
		return r.Method == api.MethodTransferRead || r.Method == api.MethodTransferPut || r.Method == api.MethodTransferPart
	})
}
