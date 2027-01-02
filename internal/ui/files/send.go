package files

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/texts"
)

// sentText is a text that was sent to be saved.
type sentText struct {
	text     string
	snapshot uint64
}

// sendText writes a text, in parts if it or what it replaces is large.
func (f *File) sendText(b *buffer, t texts.Text, done func(api.FileWritten, error)) {
	if !b.large && len(t.Text) <= wholeText {
		direct(f, api.MethodFilesWrite, api.FilesWrite{FilesAt: t.FilesAt, Text: t.Text, Revision: t.Revision,
			Encoding: t.Encoding, EOL: t.EOL, Sudo: t.Sudo}, done)
		return
	}
	var out api.FileWritten
	m := &move{what: "Saving", waited: true}
	f.inParts(m, func(ctx context.Context, x *texts.Texts) (err error) {
		out, err = x.Save(ctx, t, m.progress)
		return err
	}, func(err error) {
		if err != nil {
			done(api.FileWritten{}, err)
			return
		}
		done(out, nil)
	})
}

// notSaved says why a text was not saved.
func (f *File) notSaved(b *buffer, err error) {
	switch {
	case errors.Is(err, context.Canceled):
		b.say("Not saved: you stopped it. The file is as it was.", true)
	case errors.Is(err, texts.ErrTooLarge):
		b.say("Not saved: a file has room for "+archiveBytes(texts.MaxText)+" of text.", true)
	case errors.Is(err, texts.ErrOutdated):
		b.say("Not saved: this size takes a newer qcrew on the server.", true)
		if f.shown {
			f.host.Outdated("Saving a text of this size")
		}
	default:
		b.say("Could not save: "+reason(err)+".", true)
	}
}

// stopWatching ends what is loaded to see what the file holds.
func (f *File) stopWatching(b *buffer) {
	for _, m := range f.moves {
		if m.of == b {
			m.stop()
		}
	}
}

// arrived takes that the file holds what was sent when the connection ended.
func (f *File) arrived(b *buffer, content texts.File, sent sentText) {
	f.saved(b, content.Revision, sent)
	b.stamp = content.Stamp
	if b.dirty() {
		b.say("What you saved last has arrived. Your changes since then are not saved.", true)
		return
	}
	b.draft.kept = true // it may have been sent again since
	f.syncDraft(b)
}

// readAfter shows the file again after it was edited. What was saved last need not come back if it is large.
func (f *File) readAfter(b *buffer) {
	f.doc.stopped = false
	if !b.large || b.base == f.doc.revision {
		f.read()
		return
	}
	f.readAgain(&api.FileContent{Revision: b.base, Status: api.FileText, Text: b.file, Encoding: b.encoding, EOL: b.eol,
		Size: int64(len(b.file)), Owner: b.owner, Sudo: b.sudo})
}
