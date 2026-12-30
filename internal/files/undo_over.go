package files

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
)

// Covered tells c, a Trash of one entry, that something else has put another file in its place. Undo then takes that
// file away, as long as it is as it stands now. spare reports whether the content of the file is kept elsewhere. It is
// asked after the look at the file, so that no write between the two goes unnoticed, and again before the file goes.
func (t *Tree) Covered(ctx context.Context, c *Change, spare func(context.Context) bool) {
	s := c.steps[0]
	if now, err := t.root.Lstat(s.was); err == nil && !now.IsDir() && spare(ctx) {
		s.over, s.spare = now, spare
	}
}

// uncover moves the file that covers the old place of s aside and returns its name there, "" if nothing covers it.
func (t *Tree) uncover(ctx context.Context, s *step) (string, error) {
	if s.over == nil {
		return "", nil
	}
	now, err := t.root.Lstat(s.was)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", nil
	case err != nil:
		return "", undoError(err, false)
	case !unwritten(s.over, now) || !s.spare(ctx):
		return "", ErrSince
	}
	aside := path.Join(path.Dir(s.was), ".qcrew-replaced-"+rand.Text())
	if err := t.root.Rename(s.was, aside); err != nil {
		return "", undoError(err, false)
	}
	// Another program may have written it right before the rename.
	if now, err = t.root.Lstat(aside); err != nil || !unwritten(s.over, now) {
		return "", t.cover(s, aside, ErrSince)
	}
	return aside, nil
}

// cover ends what uncover began: without err the file aside goes, else it gets its place back.
func (t *Tree) cover(s *step, aside string, err error) error {
	if aside == "" {
		return err
	}
	if err == nil {
		_ = t.root.Remove(aside) // what stays here is kept elsewhere, see Covered
		return nil
	}
	if back := t.move(aside, s.was, s.over); back != nil {
		return fmt.Errorf("%s; %w as %s", WhyKept(err), ErrAside, path.Base(aside))
	}
	return err
}

func unwritten(was, now fs.FileInfo) bool {
	return os.SameFile(was, now) && was.Mode() == now.Mode() && was.Size() == now.Size() && was.ModTime().Equal(now.ModTime())
}
