package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/files/textpatch"
)

// patchOf is the draft text for a server that has the text known.
func patchOf(at api.FilesAt, known, text, revision string) api.DraftPatch {
	edits, added := textpatch.Diff(known, text)
	return api.DraftPatch{FilesAt: at, Base: textpatch.Sum(known), Sum: textpatch.Sum(text), Edits: edits, Data: []byte(added),
		Revision: revision, Encoding: "utf-8", EOL: api.EOLLF}
}

func TestLargeDraftByItsChanges(t *testing.T) {
	state, dir := t.TempDir(), t.TempDir()
	at := api.FilesAt{Root: dir, Path: "a.txt"}
	file := strings.Repeat("line ä\n", 400_000)
	put(t, filepath.Join(dir, "a.txt"), file)
	s := startSaved(t, newFake(), state, time.Hour)
	c := s.connect()
	revision := c.openText(at, 1).Revision
	first := file[:9] + "new" + file[9:]
	second := first + "more"
	keep := func(known, text string) (out api.DraftPatched) {
		p := patchOf(at, known, text, revision)
		if len(p.Data) > 20 {
			t.Errorf("%d bytes for a small change", len(p.Data))
		}
		c.must(api.MethodDraftPatch, p, &out)
		return out
	}
	// From the file, from the draft before, and not from one that is not there any more.
	one, two, lost := keep(file, first), keep(first, second), keep(first, first+"lost")
	if !one.Available || one.Unknown || !two.Available || two.Unknown || !lost.Unknown {
		t.Errorf("%+v %+v %+v", one, two, lost)
	}
	wrong := patchOf(at, second, second+"x", revision)
	wrong.Sum = textpatch.Sum("another")
	c.wantCode(api.CodeInvalid, api.MethodDraftPatch, wrong)
	s.stop()
	savesDraftAfterRestart(t, state, at, revision, second)
}

// savesDraftAfterRestart reads the draft want from the next server, which had it from the one before, and saves it.
func savesDraftAfterRestart(t *testing.T, state string, at api.FilesAt, revision, want string) {
	t.Helper()
	c := startSaved(t, newFake(), state, time.Hour).connect()
	var kept, look api.DraftOpened
	c.must(api.MethodDraftOpen, api.DraftOpen{FilesAt: at, Look: true}, &look)
	c.must(api.MethodDraftOpen, api.DraftOpen{FilesAt: at, First: 100_001}, &kept)
	text, _ := c.readParts(kept.TextParts, api.MaxTextPart, nil)
	if !kept.Found || kept.Revision != revision || kept.Time == 0 || text != want || !look.Found || look.Transfer != 0 {
		t.Errorf("%+v %+v", kept.Draft, look.Draft)
	}
	c.wantCode(api.CodeTooLarge, api.MethodDraftRead, at) // a client that is too old keeps its hands off

	p := api.FilesTextSave{FilesAt: at, Revision: revision, Encoding: "utf-8", EOL: api.EOLLF}
	c.must(api.MethodTextCommit, c.sendParts(p, text, api.MaxTextPart, 0), nil)
	var gone api.DraftOpened
	c.must(api.MethodDraftOpen, api.DraftOpen{FilesAt: at}, &gone)
	if gone.Found || !gone.Available || fileText(t, filepath.Join(at.Root, at.Path)) != want {
		t.Errorf("%+v", gone)
	}
}

func TestDraftsOfBothKindsAreTheSame(t *testing.T) {
	state, dir := t.TempDir(), t.TempDir()
	at := api.FilesAt{Root: dir, Path: "gone.txt"}
	s := startSaved(t, newFake(), state, time.Hour)
	c := s.connect()
	// As an earlier version has written it.
	file, abs := s.draftFile(dir, at.Path)
	put(t, file, fmt.Sprintf(`{"format":1,"data":{"path":%s,"text":"old","revision":"r","encoding":"utf-8","time":"2026-01-02T03:04:05Z"}}`, encode(abs)))
	var opened api.DraftOpened
	c.must(api.MethodDraftOpen, api.DraftOpen{FilesAt: at, First: 99}, &opened)
	if string(opened.Data) != "old" || opened.Transfer != 0 || opened.Revision != "r" {
		t.Errorf("%+v", opened)
	}
	c.must(api.MethodDraftPatch, patchOf(at, "old", "older", "r"), nil)
	var read api.Draft
	c.must(api.MethodDraftRead, at, &read)
	if read.Text != "older" {
		t.Errorf("%+v", read)
	}

	// One of an unknown format stays as it is.
	const newer = `{"format":99,"data":{}}`
	put(t, file, newer)
	all := patchOf(at, "", "x", "r")
	all.Base = ""
	c.wantCode(api.CodeInvalid, api.MethodDraftPatch, all)
	c.wantCode(api.CodeInvalid, api.MethodDraftOpen, api.DraftOpen{FilesAt: at})
	if fileText(t, file) != newer {
		t.Errorf("%q", fileText(t, file))
	}
}

// More than a part holds is sent before the edits.
func TestDraftWithALargeChange(t *testing.T) {
	dir := t.TempDir()
	at := api.FilesAt{Root: dir, Path: "a.txt"}
	s := startSaved(t, newFake(), t.TempDir(), time.Hour)
	c := s.connect()
	text := strings.Repeat("ä", files.MaxRead)
	patch := api.DraftPatch{FilesAt: at, Sum: textpatch.Sum(text), Edits: []api.TextEdit{{Add: len(text)}}, Revision: "r", Encoding: "utf-8"}
	send := func(left int) uint64 {
		return c.sendParts(api.FilesTextSave{FilesAt: at, Draft: true}, text, 500_001, left).Transfer
	}
	elsewhere, early := patch, patch
	elsewhere.Path, elsewhere.Transfer = "b.txt", send(0)
	early.Transfer = send(1)
	c.wantCode(api.CodeInvalid, api.MethodDraftPatch, elsewhere)
	c.wantCode(api.CodeInvalid, api.MethodDraftPatch, early)
	c.wantCode(api.CodeInvalid, api.MethodTextCommit, api.FilesText{Transfer: send(0)}) // it is no text of a file
	patch.Transfer = send(0)
	c.must(api.MethodDraftPatch, patch, nil)
	var kept api.DraftOpened
	c.must(api.MethodDraftOpen, api.DraftOpen{FilesAt: at}, &kept)
	if got, _ := c.readParts(kept.TextParts, api.MaxTextPart, nil); got != text || s.texts() != 0 {
		t.Errorf("%d bytes, %d texts left", len(got), s.texts())
	}
	if _, err := os.Stat(filepath.Join(dir, "a.txt")); err == nil {
		t.Error("the draft made a file")
	}
}

func TestLargeDraftsHaveALimitTogether(t *testing.T) {
	s := startSaved(t, newFake(), t.TempDir(), time.Hour)
	c := s.connect()
	dir := t.TempDir()
	at := func(name string) api.FilesAt { return api.FilesAt{Root: dir, Path: name} }
	c.must(api.MethodDraftWrite, api.DraftWrite{FilesAt: at("small"), Text: "x"}, nil)
	file, _ := s.draftFile(dir, "small")
	huge, err := os.Create(filepath.Join(filepath.Dir(file), "other.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := huge.Truncate(maxDraftBytes - files.MaxRead); err != nil { // takes no room on the disk
		t.Fatal(err)
	}
	_ = huge.Close()
	text := strings.Repeat("x", files.MaxRead+1)
	patch := api.DraftPatch{FilesAt: at("large"), Sum: textpatch.Sum(text), Edits: []api.TextEdit{{Add: len(text)}}}
	patch.Transfer = c.sendParts(api.FilesTextSave{FilesAt: at("large"), Draft: true}, text, api.MaxTextPart, 0).Transfer
	c.wantCode(api.CodeInvalid, api.MethodDraftPatch, patch)
	c.must(api.MethodDraftWrite, api.DraftWrite{FilesAt: at("small"), Text: "y"}, nil)
	c.must(api.MethodDraftWrite, api.DraftWrite{FilesAt: at("another"), Text: "y"}, nil)
}

// A large text lies beside its draft file, and nothing of it is left once it is not needed.
func TestLargeDraftsLeaveNothingBehind(t *testing.T) {
	dir := t.TempDir()
	at := api.FilesAt{Root: dir, Path: "a.txt"}
	s := startSaved(t, newFake(), t.TempDir(), time.Hour)
	c := s.connect()
	large := strings.Repeat("x", 2*files.MaxRead)
	put(t, filepath.Join(dir, "a.txt"), large)
	file, _ := s.draftFile(dir, at.Path)
	kept := func(want int) {
		t.Helper()
		if entries, _ := os.ReadDir(filepath.Dir(file)); len(entries) != want {
			t.Errorf("%d files, want %d: %v", len(entries), want, entries)
		}
	}
	text := large + "a"
	c.must(api.MethodDraftPatch, patchOf(at, large, text, "r"), nil)
	kept(2)
	c.must(api.MethodDraftPatch, patchOf(at, text, text+"b", "r"), nil)
	kept(2)
	c.must(api.MethodDraftPatch, patchOf(at, text+"b", "small", "r"), nil)
	kept(1)
	c.must(api.MethodDraftPatch, patchOf(at, large, text, "r"), nil)
	c.must(api.MethodDraftWrite, api.DraftWrite{FilesAt: at, Text: "small", Revision: "r"}, nil)
	kept(1)
	c.must(api.MethodDraftPatch, patchOf(at, large, text, "r"), nil)
	entries, _ := filepath.Glob(filepath.Join(filepath.Dir(file), "*.text"))
	if len(entries) != 1 {
		t.Fatal(entries)
	}
	put(t, entries[0], "damaged")
	c.wantCode(api.CodeInvalid, api.MethodDraftOpen, api.DraftOpen{FilesAt: at})
	c.must(api.MethodDraftPatch, patchOf(at, large, text, "r"), nil) // from the file, over the damaged one
	c.must(api.MethodDraftDrop, at, nil)
	kept(0)
}
