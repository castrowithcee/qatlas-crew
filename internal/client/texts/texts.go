// Package texts reads and saves the text files of a machine, and keeps drafts of them, over the connection that also
// has the keys and screens: in small parts, one after the other. With a server that is too old for that it takes the
// methods for whole texts, with their limit.
//
// Its methods wait, so they belong into another goroutine than the one that syncs the client.
package texts

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

var (
	// ErrOutdated means that the server is too old for a text of this size.
	ErrOutdated = errors.New("the server there needs a newer version of qcrew for texts of this size")
	// ErrTooLarge means that no server takes a text of this size.
	ErrTooLarge = files.ErrTooLarge
	// ErrChanging means that the file is written to all the time.
	ErrChanging = errors.New("the file keeps changing while it is read")

	errAnswer = errors.New("the server gave an answer that makes no sense")
)

const (
	// MaxText is the largest file that Read and Save take.
	MaxText = files.MaxText
	// MaxLen is the longest text of such a file, as UTF-16 grows.
	MaxLen = files.MaxTextUTF8
	// MaxWhole is the largest file that files.read and files.write take.
	MaxWhole = files.MaxRead

	// maxRunning is below what a server lets one connection have on their way.
	maxRunning = 3
	// maxTries is how often a file is read that changes meanwhile.
	maxTries = 4
	// retryAfter is the pause before the second try. It grows with each one.
	retryAfter = 100 * time.Millisecond
)

// Progress is told how many bytes of a text have gone, from the goroutine of the call. Reading can begin anew.
type Progress func(done, total int)

// Texts are the texts of the machine of one client. There has to be only one for each client. Its methods may be
// called from several goroutines.
type Texts struct {
	c       *client.Client
	line    chan struct{} // held by the one request under way
	running chan struct{} // holds one for each text on its way
}

// Of returns the texts of the machine of c, always the same ones. Call it where c is synced.
func Of(c *client.Client) *Texts {
	t, ok := c.Texts.(*Texts)
	if !ok {
		t = New(c)
		c.Texts = t
	}
	return t
}

// New returns the texts of the machine of c.
func New(c *client.Client) *Texts {
	return &Texts{c: c, line: make(chan struct{}, 1), running: make(chan struct{}, maxRunning)}
}

// File is a file as it was read.
type File struct {
	api.FileContent
	// Stamp is for the next Read, together with Revision.
	Stamp string
	// Limit is the largest file that is read as text. It is below MaxText with a server that is too old.
	Limit int64
}

// Read reads a file. FilesTextOpen.First does not count. The text is of one single state of the file: if the file
// changes meanwhile it is read again, and after some times as it was when it was opened.
func (t *Texts) Read(ctx context.Context, p api.FilesTextOpen, progress Progress) (File, error) {
	if !t.c.Can(proto.CapFilesText) {
		out := File{Limit: files.MaxRead}
		err := t.ask(ctx, api.MethodFilesRead, api.FilesRead{FilesAt: p.FilesAt, Revision: p.Revision, Sudo: p.Sudo}, &out.FileContent, nil)
		return out, err
	}
	w, err := t.enter(ctx)
	if err != nil {
		return File{}, err
	}
	defer w.leave()
	for try := 1; ; try++ {
		out, changed, err := w.readOnce(ctx, p, progress, try == maxTries)
		if err != nil || !changed {
			return out, err
		}
		if try == maxTries {
			return File{}, ErrChanging
		}
		select {
		case <-time.After(time.Duration(try) * retryAfter):
		case <-ctx.Done():
			return File{}, ctx.Err()
		}
	}
}

// readOnce reads the file as it is now. changed says that it is no longer that, which does not matter at the last try.
func (w *way) readOnce(ctx context.Context, p api.FilesTextOpen, progress Progress, last bool) (out File, changed bool, err error) {
	p.First = firstPart
	var opened api.FileTextOpened
	err = w.ask(ctx, api.MethodTextOpen, p, &opened, w.late)
	if err != nil || opened.Changed {
		return out, opened.Changed, err
	}
	text, changed, err := w.rest(ctx, opened.TextParts, progress, last)
	opened.Text = text
	return File{FileContent: opened.FileContent, Stamp: opened.Stamp, Limit: files.MaxText}, changed, err
}

// rest reads what follows the first part of a text.
func (w *way) rest(ctx context.Context, first api.TextParts, progress Progress, last bool) (text string, changed bool, err error) {
	open := first.Transfer != 0
	defer func() {
		if open {
			w.giveUp(first.Transfer)
		}
	}()
	if first.Bytes < 0 || first.Bytes > files.MaxTextUTF8 || len(first.Data) > first.Bytes || open != (len(first.Data) < first.Bytes) {
		return "", false, errAnswer
	}
	var all strings.Builder
	all.Grow(first.Bytes)
	all.Write(first.Data)
	if first.Bytes > 0 {
		progress.tell(all.Len(), first.Bytes)
	}
	for pace := newPace(); all.Len() < first.Bytes; progress.tell(all.Len(), first.Bytes) {
		var part api.FileTextPart
		size := min(pace.size, first.Bytes-all.Len())
		began := time.Now()
		err := w.ask(ctx, api.MethodTextRead,
			api.FilesTextRead{FilesText: api.FilesText{Transfer: first.Transfer}, Offset: all.Len(), Size: size}, &part, nil)
		switch {
		case err != nil:
			return "", false, err
		case part.Changed && !last:
			return "", true, nil
		case len(part.Data) != size:
			return "", false, errAnswer
		}
		pace.took(time.Since(began))
		all.Write(part.Data)
	}
	open = false // the last part has ended it
	return all.String(), false, nil
}

func (p Progress) tell(done, total int) {
	if p != nil {
		p(done, total)
	}
}

// Text is what Save and WriteDraft take.
type Text struct {
	api.FilesAt
	Text                    string
	Revision, Encoding, EOL string
	Sudo                    bool // only for Save
}

// Save saves a text if the file still has its Revision. The end of ctx leaves the file as it was, until all has arrived
// and the server is asked to save: then Save waits for what becomes of it.
func (t *Texts) Save(ctx context.Context, s Text, progress Progress) (out api.FileWritten, err error) {
	if len(s.Text) > files.MaxTextUTF8 || strings.HasPrefix(s.Encoding, "utf-8") && len(s.Text) > files.MaxText {
		return out, ErrTooLarge
	}
	if !t.c.Can(proto.CapFilesText) {
		if !fitsWhole(s.Text) {
			return out, ErrOutdated
		}
		if err := ctx.Err(); err != nil {
			return out, err
		}
		err = t.ask(context.WithoutCancel(ctx), api.MethodFilesWrite, api.FilesWrite{FilesAt: s.FilesAt, Text: s.Text,
			Revision: s.Revision, Encoding: s.Encoding, EOL: s.EOL, Sudo: s.Sudo}, &out, nil)
		return out, err
	}
	w, err := t.enter(ctx)
	if err != nil {
		return out, err
	}
	defer w.leave()
	saved, err := w.send(ctx, api.FilesTextSave{FilesAt: s.FilesAt, Revision: s.Revision, Encoding: s.Encoding, EOL: s.EOL,
		Sudo: s.Sudo}, s.Text, progress)
	if err == nil && saved.Status == api.FileOpen {
		id := saved.Transfer
		if err = w.ask(context.WithoutCancel(ctx), api.MethodTextCommit, api.FilesText{Transfer: id}, &saved, nil); err != nil {
			w.giveUp(id)
		}
	}
	return api.FileWritten{Root: saved.Root, Status: saved.Status, Revision: saved.Revision}, err
}

// fitsWhole reports whether the methods for whole texts take a text.
func fitsWhole(text string) bool {
	const most = 3 << 19 // as JSON
	wire, _ := json.Marshal(text)
	return len(text) <= files.MaxRead && len(wire) <= most
}

// send brings a text to the server. With the status open it is there as a whole, and p is not yet done.
func (w *way) send(ctx context.Context, p api.FilesTextSave, text string, progress Progress) (out api.FileTextSaved, err error) {
	p.Size = len(text)
	if len(text) <= firstPart && !p.Draft {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		p.Data = []byte(text)
		err = w.ask(context.WithoutCancel(ctx), api.MethodTextSave, p, &out, nil)
		if err == nil && out.Status == api.FileOpen {
			err = errAnswer
		}
		return out, err
	}
	if err = w.ask(ctx, api.MethodTextSave, p, &out, w.late); err != nil || out.Status != api.FileOpen {
		return out, err
	}
	pace := newPace()
	for sent := 0; sent < len(text); progress.tell(sent, len(text)) {
		part := text[sent:min(sent+pace.size, len(text))]
		began := time.Now()
		err := w.ask(ctx, api.MethodTextWrite,
			api.FilesTextWrite{FilesText: api.FilesText{Transfer: out.Transfer}, Offset: sent, Data: []byte(part)}, nil, nil)
		if err != nil {
			w.giveUp(out.Transfer)
			return out, err
		}
		pace.took(time.Since(began))
		sent += len(part)
	}
	if err := ctx.Err(); err != nil {
		w.giveUp(out.Transfer)
		return out, err
	}
	return out, nil
}
