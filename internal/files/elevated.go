package files

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"sync"

	"github.com/castrowithcee/qatlas-kit/fsys"
	kit "github.com/castrowithcee/qatlas-kit/fsys/sftp"
	"github.com/pkg/sftp"
)

// ErrEnded says that the service of an Elevated is gone.
var ErrEnded = errors.New("the service for files has ended")

// Elevated works on files through an SFTP service that has more rights than this process. It keeps the rules of Tree.
type Elevated struct {
	client *sftp.Client
	// files is the way of the kit through the same service, which confines nothing. See Access.
	files *kit.FS
	turn  sync.Mutex // see ElevatedAccess
	// shared is what others may write in and the person has confirmed, for as long as the service runs.
	shared *sharing
}

// NewElevated talks to the service behind stream. Closing the stream stays with the caller and ends all calls.
func NewElevated(stream io.ReadWriteCloser) (*Elevated, error) {
	own, forKit := share(stream)
	client, err := sftp.NewClientPipe(own, own)
	if err != nil {
		return nil, err
	}
	files, err := kit.New(kit.Options{Stream: forKit, Root: true, TempPrefix: tempPrefix})
	if err != nil {
		return nil, err
	}
	return &Elevated{client: client, files: files, shared: newSharing()}, nil
}

// Wait returns when the service has ended.
func (e *Elevated) Wait() { _ = e.client.Wait() }

// Read is Tree.Read below the folder root.
func (e *Elevated) Read(root, rel string) (Content, error) {
	return e.read(root, rel, whole)
}

func (e *Elevated) read(root, rel string, most bounds) (Content, error) {
	_, v, err := elevatedTree{e.client, root}.look(rel, most)
	if err != nil {
		return Content{}, serviceError(err)
	}
	if v.torn {
		return Content{}, ErrChanged
	}
	return v.content(most), nil
}

// Save is Tree.Save below the folder root. It fails with ErrRights for a file with an access list or attributes,
// which the service cannot keep, and for one this process cannot look at to know. A SharedError has saved nothing.
func (e *Elevated) Save(root, rel string, edit Edit) (Saved, error) {
	return e.save(root, rel, edit, whole)
}

func (e *Elevated) save(root, rel string, edit Edit, most bounds) (Saved, error) {
	if err := e.Guard(context.Background(), Way{Path: path.Join(root, rel), Follow: true}); err != nil {
		return Saved{}, err
	}
	saved, err := save(elevatedTree{e.client, root}, rel, edit, most)
	return saved, serviceError(err)
}

func serviceError(err error) error {
	switch {
	case errors.Is(err, sftp.ErrSSHFxConnectionLost), errors.Is(err, sftp.ErrSSHFxNoConnection),
		errors.Is(err, io.ErrClosedPipe), errors.Is(err, os.ErrClosed), errors.Is(err, fsys.ErrDisconnected):
		return ErrEnded
	case errors.Is(err, fsys.ErrNotExist) && !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%w: %w", fs.ErrNotExist, err)
	}
	return err
}

// elevatedTree is a folder and everything below it, seen through the service.
type elevatedTree struct {
	client *sftp.Client
	root   string
}

func (t elevatedTree) at(name string) string { return path.Join(t.root, name) }

// Lstat and Readlink implement links.
func (t elevatedTree) Lstat(name string) (fs.FileInfo, error) { return t.client.Lstat(t.at(name)) }

func (t elevatedTree) Readlink(name string) (string, error) { return t.client.ReadLink(t.at(name)) }

func (t elevatedTree) look(rel string, most bounds) (string, version, error) {
	name, err := resolve(t, rel)
	if err != nil {
		return "", version{}, err
	}
	// Before it is opened, because opening a pipe blocks the service.
	info, err := t.Lstat(name)
	if err != nil {
		return "", version{}, err
	}
	if !info.Mode().IsRegular() {
		return "", version{}, ErrKind
	}
	f, err := t.client.Open(t.at(name))
	if err != nil {
		return "", version{}, err
	}
	defer func() { _ = f.Close() }()
	if info, err = f.Stat(); err != nil || !info.Mode().IsRegular() {
		return "", version{}, errors.Join(ErrKind, err)
	}
	v, err := versionOf(f, info, most)
	return name, v, err
}

// writable has the same rules as that of Tree: more rights do not lift the protection of a read-only file.
func (t elevatedTree) writable(name string, info fs.FileInfo) error {
	if info.Mode().Perm()&0o222 == 0 {
		return ErrReadOnly
	}
	return replaceable(t.at(name))
}

func (t elevatedTree) replace(rel, name string, data []byte, old fs.FileInfo, revision string, most bounds) (err error) {
	// The service creates files that others may open. In a closed folder nobody can before the rights are set.
	folder := path.Join(path.Dir(t.at(name)), ".qcrew-save-"+rand.Text()+".tmp")
	tmp := path.Join(folder, "new")
	if err := t.client.Mkdir(folder); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = t.client.Remove(tmp)
		}
		_ = t.client.RemoveDirectory(folder)
	}()
	if err := t.client.Chmod(folder, 0o700); err != nil {
		return err
	}
	if err := t.fill(tmp, data, old); err != nil {
		return err
	}
	if err := fault("check"); err != nil {
		return err
	}
	again, now, err := t.look(rel, most)
	if errors.Is(err, fs.ErrNotExist) || err == nil && (again != name || now.revision != revision) {
		return errChanged
	}
	if err != nil {
		return err
	}
	return t.client.PosixRename(tmp, t.at(name))
}

// fill makes the file tmp with data and the owner, group and permissions of old.
func (t elevatedTree) fill(tmp string, data []byte, old fs.FileInfo) error {
	want, ok := old.Sys().(*sftp.FileStat)
	if !ok {
		return ErrRights
	}
	f, err := t.client.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if err := f.Chown(int(want.UID), int(want.GID)); err != nil { // before the mode: it clears setuid
		return errors.Join(ErrRights, err)
	}
	if _, err := f.Write(data); err != nil {
		return err
	}
	if err := f.Chmod(old.Mode()); err != nil {
		return errors.Join(ErrRights, err)
	}
	if err := syncFile(f); err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if has, ok := info.Sys().(*sftp.FileStat); !ok || has.UID != want.UID || has.GID != want.GID || has.Mode != want.Mode {
		return ErrRights
	}
	return f.Close()
}

// syncFile writes f to the disk. A service that cannot is good enough.
func syncFile(f *sftp.File) error {
	var refusal *sftp.StatusError
	if err := f.Sync(); err != nil && !(errors.As(err, &refusal) && refusal.FxCode() == sftp.ErrSSHFxOpUnsupported) {
		return err
	}
	return nil
}
