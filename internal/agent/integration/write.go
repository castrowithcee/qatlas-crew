package integration

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/castrowithcee/qatlas-kit/configfile"
)

// ErrChanged says that a file was changed while it was being worked on.
var ErrChanged = errors.New("the file was changed meanwhile")

// edit is a file as read and as it shall be.
type edit struct {
	path   string
	exists bool
	old    []byte // nil without a file
	data   []byte
	remove bool
	// prune are folders that go after the file if they are empty then.
	prune []string
	// store writes a settings file of the user, with backups; nil for a
	// file that is ours.
	store *configfile.Store[[]byte]
	rev   configfile.Revision
}

func (f *edit) changed() bool {
	return f.remove || f.data != nil && (!f.exists || !bytes.Equal(f.old, f.data))
}

// readScript reads a file that may not exist. It refuses what must not be
// replaced: no regular file, or one with further hard links.
func readScript(path string) (*edit, error) {
	f := &edit{path: path}
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		if _, err := os.Lstat(path); err == nil {
			return nil, fmt.Errorf("%s: the link leads nowhere", path)
		}
		return f, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: not a regular file", path)
	}
	links, err := linkCount(path, info)
	if err != nil {
		return nil, err
	}
	if links > 1 {
		return nil, fmt.Errorf("%s: the file has several hard links; use a separate file or a symbolic link", path)
	}
	if f.old, err = os.ReadFile(path); err != nil {
		return nil, err
	}
	f.exists = true
	return f, nil
}

func readConfig(path string) (*edit, error) {
	f, err := readScript(path)
	if err != nil {
		return nil, err
	}
	same := func(b []byte) ([]byte, error) { return b, nil }
	if f.store, err = configfile.NewStore(path, configfile.Codec[[]byte]{
		Validate: func([]byte) error { return nil }, Encode: same, Decode: same,
	}); err != nil {
		return nil, err
	}
	data, rev, err := f.store.Snapshot()
	var missing *configfile.NotFoundError
	switch {
	case errors.As(err, &missing):
		rev = configfile.RevisionAbsent
	case err != nil:
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	f.exists, f.rev = rev != configfile.RevisionAbsent, rev
	f.old = nil
	if f.exists {
		f.old = append([]byte{}, data...)
	}
	return f, nil
}

// check reports whether the file can still be changed as planned.
func (f *edit) check() error {
	now, err := readScript(f.path)
	if err != nil {
		return err
	}
	if now.exists != f.exists || !bytes.Equal(now.old, f.old) {
		return fmt.Errorf("%s: %w", f.path, ErrChanged)
	}
	if f.exists {
		// Replacing by rename must not get around a write protection.
		file, err := os.OpenFile(f.path, os.O_RDWR, 0)
		if err != nil {
			return err
		}
		return file.Close()
	}
	return nil
}

// apply writes the changed files in their order, after all of them passed the
// check.
func apply(edits []*edit) error {
	for _, f := range edits {
		if !f.changed() {
			continue
		}
		if err := f.check(); err != nil {
			return err
		}
	}
	for _, f := range edits {
		if !f.changed() {
			continue
		}
		if err := f.write(); errors.Is(err, configfile.ErrConflict) {
			return fmt.Errorf("%s: %w", f.path, ErrChanged)
		} else if err != nil {
			return fmt.Errorf("%s: %w", f.path, err)
		}
	}
	return nil
}

func (f *edit) write() error {
	switch {
	case f.store == nil && f.remove:
		if err := os.Remove(f.path); err != nil {
			return err
		}
		for _, dir := range f.prune {
			_ = os.Remove(dir) // fails while something else is in it
		}
		return nil
	case f.store == nil:
		return writeScript(f.path, f.data)
	case f.remove:
		return f.store.Transact(f.rev, func(func([]byte) (configfile.Revision, error)) error {
			return os.Remove(f.path)
		})
	default:
		_, err := f.store.SaveIfUnchanged(f.data, f.rev)
		return err
	}
}

// writeScript replaces the script at path at once. A symbolic link stays.
func writeScript(path string, data []byte) error {
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".qcrew-*.tmp")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // gone after the rename
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(0o755)
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
