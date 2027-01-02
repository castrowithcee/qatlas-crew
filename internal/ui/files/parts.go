package files

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/texts"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// Texts that do not fit one answer travel in parts, in goroutines of their own.

const (
	// wholeText is the longest text that is sent as a whole. It fits a message however much JSON escapes of it.
	wholeText = 250 << 10

	doStop   = "files.stop"
	doUpdate = "files.update"
	barLoad  = "r"

	// restAfter is how many times as long as the last loading the file is left alone, as it may change all the time.
	restAfter = 5
)

// move is a text on its way.
type move struct {
	what        string // "" for one that the user does not see
	of          any    // the document or buffer it is for
	waited      bool   // the user waits for it, so it shows before anything has come
	stop        context.CancelFunc
	done, total atomic.Int64
}

func (m *move) progress(done, total int) {
	m.done.Store(int64(done))
	m.total.Store(int64(total))
}

func (m *move) line() string {
	if total := m.total.Load(); total > 0 {
		return m.what + " " + archiveBytes(m.done.Load()) + " of " + archiveBytes(total) + "…"
	}
	return m.what + "…"
}

// inParts runs work outside of the event loop and then done in it, with context.Canceled if the user stopped it.
func (f *File) inParts(m *move, work func(context.Context, *texts.Texts) error, done func(error)) {
	ctx, stop := context.WithCancel(f.life)
	m.stop = stop
	f.moves = append(f.moves, m)
	t := texts.Of(f.client)
	f.client.Do(func() error { return work(ctx, t) }, func(err error) {
		stop()
		f.moves = slices.DeleteFunc(f.moves, func(o *move) bool { return o == m })
		done(err)
	})
}

// moving is what of the texts on their way the user sees, nil for nothing.
func (f *File) moving() *move {
	for _, m := range f.moves {
		if m.what != "" && (m.waited || m.total.Load() > 0) {
			return m
		}
	}
	return nil
}

func (f *File) stopMoving() bool {
	m := f.moving()
	if m == nil {
		return false
	}
	m.stop()
	return true
}

// stopButtons end what is on its way.
func (f *File) stopButtons() []look.Action {
	m := f.moving()
	if m == nil {
		return nil
	}
	return []look.Action{{ID: doStop, Label: "Stop", Desc: "End " + strings.ToLower(m.what[:1]) + m.what[1:]}}
}

// loadButtons are for a file that did not load.
func (d *document) loadButtons() []look.Action {
	switch {
	case d.stopped:
		return []look.Action{{Key: barLoad, Label: "Try again", Desc: "Load the file"}}
	case d.outdated:
		return []look.Action{{ID: doUpdate, Label: "Update", Desc: "The server of the file"}}
	}
	return nil
}

// reading is how a file is read.
type reading struct {
	of              any
	what            string
	revision, stamp string // of what is known
	// have is what the file held at revision, if the caller wants it again.
	have   *api.FileContent
	sudo   bool
	large  bool      // it did not fit one answer the last time
	waited bool      // see move
	show   *document // gets a view with the text
}

type sender func(a caller, method string, params any, done func(api.FileContent, error))

// fetchFile reads a file as a whole if it is small enough, and in parts if it is not.
func (f *File) fetchFile(send sender, r reading, done func(texts.File, error)) {
	if r.large {
		f.fetchParts(r, done)
		return
	}
	send(f, api.MethodFilesRead, api.FilesRead{FilesAt: f.at(), Revision: r.revision, Sudo: r.sudo},
		func(res api.FileContent, err error) {
			if err == nil && res.Status == api.FileTooLarge && !res.ReadOnly && res.Size <= texts.MaxText && f.inPartsThere() {
				f.fetchParts(r, done)
				return
			}
			done(texts.File{FileContent: res}, err)
		})
}

// inPartsThere reports that the server of the file takes texts in parts.
func (f *File) inPartsThere() bool { return f.client.Can(proto.CapFilesText) }

func (f *File) fetchParts(r reading, done func(texts.File, error)) {
	var got texts.File
	filled := false
	m := &move{what: r.what, of: r.of, waited: r.waited}
	ask := api.FilesTextOpen{FilesAt: f.at(), Revision: r.revision, Stamp: r.stamp, Sudo: r.sudo}
	life, stop := context.WithCancel(f.life)
	view := f.newView(life)
	began := time.Now()
	f.inParts(m, func(ctx context.Context, t *texts.Texts) (err error) {
		if got, err = t.Read(ctx, ask, m.progress); err != nil {
			return err
		}
		if got.Unchanged && r.have != nil {
			got.FileContent = *r.have
		}
		if r.show != nil && got.Status == api.FileText && !got.Unchanged {
			view.SetText(got.Text, nil)
			filled = true
		}
		return ctx.Err()
	}, func(err error) {
		if err != nil {
			stop()
			done(texts.File{}, err)
			return
		}
		if filled {
			r.show.next, r.show.stopNext = view, stop
		} else {
			stop()
		}
		if !got.Unchanged {
			f.rest = time.Now().Add(restAfter * time.Since(began))
		}
		done(got, nil)
	})
}

// large reports a size that files.read and files.write do not take.
func large[T int | int64](size T) bool { return int64(size) > texts.MaxWhole }

// keepsOld takes what came of reading d again in parts. It reports whether what shows stays, with a note why it is not
// the newest.
func (f *File) keepsOld(d *document, err error) bool {
	stopped := errors.Is(err, context.Canceled)
	switch {
	case f.life.Err() != nil:
	case stopped && d.view == nil:
		d.stopped, d.edit, d.message = true, false, "Not loaded: you stopped it."
	case stopped:
		d.stopped, d.old = true, "The file changed and was not loaded again: you stopped it."
	case err == nil || d.view == nil || !d.large || isGone(err) || codeOf(err) == api.CodeNoRights || codeOf(err) == api.CodeSudoClosed:
		d.old = ""
		return false
	case !errors.Is(err, client.ErrClosed): // the next connection loads it
		d.old = "Could not read the file again: " + reason(err) + "."
	}
	return true
}

// tooLarge says why a file does not show, and whether a newer server could show it.
func (f *File) tooLarge(res api.FileContent) (why string, outdated bool) {
	why = "Too large to show: " + archiveBytes(res.Size) + ". "
	switch {
	case res.ReadOnly:
		return why + "From an archive a text opens up to " + archiveBytes(texts.MaxWhole) + ".", false
	case res.Size <= texts.MaxText && !f.inPartsThere():
		return why + "This takes a newer qcrew on the server.", true
	}
	return why + "A text opens up to " + archiveBytes(texts.MaxText) + ".", false
}

func (f *File) doLoading(id string) {
	if id == doUpdate {
		f.host.Outdated("Opening this file")
		return
	}
	f.stopMoving()
}

// loadAgain starts what the user has stopped, or what failed.
func (f *File) loadAgain() {
	d := f.doc
	if !d.stopped {
		return
	}
	d.stopped, d.old = false, ""
	if d.view == nil {
		d.message = ""
	}
	f.read()
}

// searchable says in the note that the search of the view takes too long in a large text, which the editor has one for.
func (f *File) searchable() bool {
	if d := f.shownDoc(); d.large {
		d.note = `Search is off: the text is too large. "Edit" can search it.`
		return false
	}
	return true
}
