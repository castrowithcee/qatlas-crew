package texts

import (
	"context"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files/textpatch"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// HasDraft reports whether the server has a draft of a file, also if the file is gone.
func (t *Texts) HasDraft(ctx context.Context, at api.FilesAt) (bool, error) {
	if !t.c.Can(proto.CapFilesText) {
		var out api.Draft
		err := t.ask(ctx, api.MethodDraftRead, at, &out, nil)
		return out.Found, err
	}
	var out api.DraftOpened
	err := t.ask(ctx, api.MethodDraftOpen, api.DraftOpen{FilesAt: at, Look: true}, &out, nil)
	return out.Found, err
}

// ReadDraft reads the unsaved text of a file, if the server has one.
func (t *Texts) ReadDraft(ctx context.Context, at api.FilesAt, progress Progress) (api.Draft, error) {
	if !t.c.Can(proto.CapFilesText) {
		var out api.Draft
		err := t.ask(ctx, api.MethodDraftRead, at, &out, nil)
		return out, err
	}
	w, err := t.enter(ctx)
	if err != nil {
		return api.Draft{}, err
	}
	defer w.leave()
	var opened api.DraftOpened
	err = w.ask(ctx, api.MethodDraftOpen, api.DraftOpen{FilesAt: at, First: firstPart}, &opened, w.late)
	if err != nil {
		return api.Draft{}, err
	}
	opened.Text, _, err = w.rest(ctx, opened.TextParts, progress, true)
	return opened.Draft, err
}

// WriteDraft keeps the unsaved text of a file. known is the text that the server has: that of the draft it kept last,
// or of the file as it was read. Only what differs from it travels, and all of it if the server has another one.
// Drafts of one file must not be written at the same time.
func (t *Texts) WriteDraft(ctx context.Context, d Text, known string, progress Progress) (stored api.DraftStored, err error) {
	if !t.c.Can(proto.CapFilesText) {
		if !fitsWhole(d.Text) {
			return stored, ErrOutdated
		}
		err = t.ask(ctx, api.MethodDraftWrite, api.DraftWrite{FilesAt: d.FilesAt, Text: d.Text, Revision: d.Revision,
			Encoding: d.Encoding, EOL: d.EOL}, &stored, nil)
		return stored, err
	}
	w, err := t.enter(ctx)
	if err != nil {
		return stored, err
	}
	defer w.leave()
	sum := textpatch.Sum(d.Text)
	for _, base := range []string{known, ""} {
		out, err := w.patch(ctx, d, base, sum, progress)
		if err != nil || !out.Unknown {
			return out.DraftStored, err
		}
	}
	return stored, errAnswer // the empty text is always known
}

func (w *way) patch(ctx context.Context, d Text, base, sum string, progress Progress) (out api.DraftPatched, err error) {
	edits, added := textpatch.Diff(base, d.Text)
	p := api.DraftPatch{FilesAt: d.FilesAt, Sum: sum, Edits: edits, Revision: d.Revision, Encoding: d.Encoding, EOL: d.EOL}
	if base != "" {
		p.Base = textpatch.Sum(base)
	}
	if p.Edits == nil {
		p.Edits = []api.TextEdit{}
	}
	if len(added) <= firstPart {
		p.Data = []byte(added)
	} else {
		sent, err := w.send(ctx, api.FilesTextSave{FilesAt: d.FilesAt, Draft: true}, added, progress)
		if err != nil {
			return out, err
		}
		p.Transfer = sent.Transfer
	}
	err = w.ask(context.WithoutCancel(ctx), api.MethodDraftPatch, p, &out, nil)
	return out, err
}
