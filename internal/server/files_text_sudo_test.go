//go:build unix

package server

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/files/textpatch"
)

// largeSudoHost is newSudoHost with a large file that only root can read.
func largeSudoHost(t *testing.T) (*sudoHost, string) {
	t.Helper()
	h := newSudoHost(t, 0)
	text := strings.Repeat(secretText, 2*files.MaxRead/len(secretText))
	h.mode(t, h.path(), 0o600)
	put(t, h.path(), text)
	h.mode(t, h.path(), 0o060)
	return h, text
}

func (h *sudoHost) open(sudo bool) api.FilesTextOpen {
	return api.FilesTextOpen{FilesAt: h.file, First: 100, Sudo: sudo}
}

func TestSudoReadsAndSavesTextsInParts(t *testing.T) {
	h, text := largeSudoHost(t)
	c, _ := h.attach(80, 24)
	c.wantCode(api.CodeNoRights, api.MethodTextOpen, h.open(false))
	c.wantCode(api.CodeSudoClosed, api.MethodTextOpen, h.open(true))
	c.openSudo(api.SudoConnection)
	var opened, same api.FileTextOpened
	c.must(api.MethodTextOpen, h.open(true), &opened)
	if got, changed := c.readParts(opened.TextParts, api.MaxTextPart, nil); got != text || changed || !opened.Sudo || opened.Owner == "" {
		t.Errorf("%d bytes, %+v", len(got), opened.FileContent)
	}
	known := h.open(true)
	known.Revision, known.Stamp = opened.Revision, opened.Stamp
	c.must(api.MethodTextOpen, known, &same)
	if !same.Unchanged || !same.Sudo {
		t.Errorf("%+v", same.FileContent)
	}

	other, _ := h.attach(80, 24)
	p := api.FilesTextSave{FilesAt: h.file, Revision: opened.Revision, Encoding: "utf-8", EOL: api.EOLLF, Size: len(text)}
	other.wantCode(api.CodeNoRights, api.MethodTextSave, p)
	p.Sudo = true
	other.wantCode(api.CodeSudoClosed, api.MethodTextSave, p)
	other.wantCode(api.CodeSudoClosed, api.MethodTextOpen, h.open(true))
	draft := api.DraftPatch{FilesAt: h.file, Sum: textpatch.Sum("x"), Edits: []api.TextEdit{{Add: 1}}, Data: []byte("x")}
	c.wantCode(api.CodeInvalid, api.MethodDraftPatch, draft)

	var saved api.FileTextSaved
	c.must(api.MethodTextCommit, c.sendParts(p, "x"+text[1:], api.MaxTextPart, 0), &saved)
	if saved.Status != api.FileSaved || h.content(t) != "x"+text[1:] {
		t.Errorf("%+v", saved)
	}
}

// A text that only sudo could read goes with it, unless sudo was opened for this one text.
func TestSudoTextsEndWithSudo(t *testing.T) {
	h, text := largeSudoHost(t)
	c, _ := h.attach(80, 24)
	c.openSudo(api.SudoConnection)
	var opened api.FileTextOpened
	c.must(api.MethodTextOpen, h.open(true), &opened)
	c.must(api.MethodSudoStop, nil, nil)
	c.wantCode(api.CodeInvalid, api.MethodTextRead, api.FilesTextRead{FilesText: api.FilesText{Transfer: opened.Transfer}, Size: 9})

	c.openSudo(api.SudoOnce)
	c.must(api.MethodTextOpen, h.open(true), &opened)
	c.waitClosed()
	if got, _ := c.readParts(opened.TextParts, api.MaxTextPart, nil); got != text {
		t.Errorf("%d bytes", len(got))
	}
	c.openSudo(api.SudoOnce)
	p := api.FilesTextSave{FilesAt: h.file, Revision: opened.Revision, Encoding: "utf-8", EOL: api.EOLLF, Sudo: true}
	c.must(api.MethodTextCommit, c.sendParts(p, "x"+text[1:], api.MaxTextPart, 0), nil)
	c.waitClosed()
	if h.content(t) != "x"+text[1:] || h.texts() != 0 {
		t.Errorf("not saved, %d texts left", h.texts())
	}
}

// The question for folders where others may write comes before the file is touched, and the text need not be sent again.
func TestSudoAsksBeforeATextIsSaved(t *testing.T) {
	h, text := largeSudoHost(t)
	h.shared(t, "etc")
	c, _ := h.attach(80, 24)
	c.openSudo(api.SudoConnection)
	var opened api.FileTextOpened
	c.must(api.MethodTextOpen, h.open(true), &opened)
	c.must(api.MethodTextClose, api.FilesText{Transfer: opened.Transfer}, nil)
	p := api.FilesTextSave{FilesAt: h.file, Revision: opened.Revision, Encoding: "utf-8", EOL: api.EOLLF, Sudo: true}
	sent := c.sendParts(p, "x"+text[1:], api.MaxTextPart, 0)
	question := c.wantShared(api.MethodTextCommit, sent, "etc")
	if h.content(t) != text {
		t.Error("the file was touched before the answer")
	}
	c.confirm(question)
	c.must(api.MethodTextCommit, sent, nil)
	if h.content(t) != "x"+text[1:] || h.texts() != 0 {
		t.Errorf("not saved, %d texts left", h.texts())
	}
}
