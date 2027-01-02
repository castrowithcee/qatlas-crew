package server

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/files/textpatch"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

const (
	draftFormat = 1
	// largeDraftFormat is that of a draft whose text lies in a file beside it.
	largeDraftFormat = 2
	// maxDrafts bounds the drafts of a session.
	maxDrafts = 64
	// maxDraftBytes bounds all drafts of a session together before another large one is kept.
	maxDraftBytes = 256 << 20
)

// draftInfo reads a draft file, which is that of the file abs, without the text of a large one. The caller holds
// draftMu, as for the other functions here.
func draftInfo(file, abs string) (d draft, found bool, err error) {
	var fe *store.FormatError
	switch err := store.ReadState(file, draftFormat, &d, largeDraftFormat); {
	case errors.Is(err, fs.ErrNotExist):
		return d, false, nil
	case errors.As(err, &fe):
		return d, false, invalid("the draft is of an unknown format %d", fe.Got)
	case err != nil || d.Path != abs:
		return d, false, invalid("cannot read the draft")
	}
	return d, true, nil
}

// readDraft is draftInfo with the text.
func readDraft(file, abs string) (d draft, found bool, err error) {
	d, found, err = draftInfo(file, abs)
	if !found || d.TextFile == "" {
		return d, found, err
	}
	text, err := os.ReadFile(filepath.Join(filepath.Dir(file), filepath.Base(d.TextFile)))
	if d.Text = string(text); err != nil || textpatch.Sum(d.Text) != d.Sum {
		return d, false, invalid("cannot read the draft")
	}
	return d, true, nil
}

// keepDraft writes a draft file, if there is room for it. The draft before stays until it is there.
// shortcut: each time a large text is written as a whole, keep its edits if the disk becomes the limit.
func (s *Server) keepDraft(file string, d draft) error {
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return invalid("cannot keep the draft")
	}
	large := !fitsDraft(d.Text)
	if !draftRoom(file, len(d.Text), large) {
		return invalid("too many drafts, save or discard one first")
	}
	err := store.ReadState(file, draftFormat, new(draft), largeDraftFormat)
	if fe := (*store.FormatError)(nil); !errors.As(err, &fe) {
		if err = nil; large {
			err = d.moveText(file)
		}
		if err == nil && large {
			err = store.WriteState(file, largeDraftFormat, d, draftFormat)
		} else if err == nil {
			err = store.WriteState(file, draftFormat, d, largeDraftFormat)
		}
		if err != nil && d.TextFile != "" {
			_ = os.Remove(filepath.Join(dir, d.TextFile))
		}
	}
	if err != nil {
		s.log.Warn("a draft could not be written", "err", cause(err))
		return invalid("cannot keep the draft")
	}
	clearTexts(file, d.TextFile)
	return nil
}

// draftRoom reports whether there is room for a draft of size bytes beside those of other files.
func draftRoom(file string, size int, large bool) bool {
	entries, _ := os.ReadDir(filepath.Dir(file))
	own, others, sum := strings.TrimSuffix(filepath.Base(file), ".json"), 0, int64(size)
	for _, e := range entries {
		if info, err := e.Info(); err == nil && !strings.HasPrefix(e.Name(), own) {
			sum += info.Size()
			if strings.HasSuffix(e.Name(), ".json") {
				others++
			}
		}
	}
	return others < maxDrafts && (!large || sum <= maxDraftBytes)
}

// moveText puts the text into a new file beside the draft file.
func (d *draft) moveText(file string) error {
	f, err := os.CreateTemp(filepath.Dir(file), strings.TrimSuffix(filepath.Base(file), ".json")+"-*.text")
	if err != nil {
		return err
	}
	d.TextFile, d.Sum = filepath.Base(f.Name()), textpatch.Sum(d.Text)
	_, err = f.WriteString(d.Text)
	d.Text = ""
	return errors.Join(err, f.Sync(), f.Close())
}

// clearTexts removes the texts of a draft file but for the one that it names.
func clearTexts(file, but string) {
	entries, _ := os.ReadDir(filepath.Dir(file))
	for _, e := range entries {
		own := strings.HasPrefix(e.Name(), strings.TrimSuffix(filepath.Base(file), ".json")+"-")
		if own && strings.HasSuffix(e.Name(), ".text") && e.Name() != but {
			_ = os.Remove(filepath.Join(filepath.Dir(file), e.Name()))
		}
	}
}
