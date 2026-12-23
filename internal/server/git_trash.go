package server

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// discardedFolder of the state folder holds what was discarded, for discardedAge.
const (
	discardedFolder = "discarded"
	discardedAge    = 30 * 24 * time.Hour
)

var errNoKeep = errors.New("the server keeps no state, so no copy of the file could be kept")

// dropOldDiscarded removes the copies in dir that are older than discardedAge. Each lies in a folder of its own,
// which keeps the time of the discard.
func dropOldDiscarded(dir string, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		info, err := e.Info()
		if err == nil && e.IsDir() && now.Sub(info.ModTime()) > discardedAge {
			_ = os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
}

// keepDiscarded moves the file or link name into the state folder.
func (s *Server) keepDiscarded(_ context.Context, name string) error {
	if s.opts.StateDir == "" {
		return errNoKeep
	}
	dir := filepath.Join(s.opts.StateDir, discardedFolder)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(dir, time.Now().UTC().Format("20060102-150405-*"))
	if err != nil {
		return err
	}
	to := filepath.Join(dir, filepath.Base(name))
	if os.Rename(name, to) == nil {
		return nil
	}
	// The state folder may lie on another file system.
	if err := copyEntry(name, to); err != nil {
		return err
	}
	return os.Remove(name)
}

func copyEntry(from, to string) error {
	info, err := os.Lstat(from)
	if err != nil {
		return err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		target, err := os.Readlink(from)
		if err != nil {
			return err
		}
		return os.Symlink(target, to)
	}
	if !info.Mode().IsRegular() {
		return errors.New("only a file or a link can be discarded")
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm()&0o700|0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}
