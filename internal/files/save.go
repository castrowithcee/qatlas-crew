package files

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"sync"

	"github.com/castrowithcee/qatlas-kit/fileretry"
)

var (
	// ErrReadOnly refuses to replace a file, or to write in a folder, that may not be written.
	ErrReadOnly = errors.New("the file or folder is read-only")
	// ErrDenied is an ErrReadOnly that another user might not get.
	ErrDenied = fmt.Errorf("%w", ErrReadOnly)
	// ErrRights refuses to replace a file whose owner, group or access list the new one cannot get.
	ErrRights = errors.New("cannot keep the owner and rights of the file")
	// ErrHardLinked refuses to replace a file with several names: the others would keep the old content.
	ErrHardLinked = errors.New("the file has more than one name (hard link)")

	errChanged = errors.New("changed meanwhile")
)

// writes lets one change at a time happen, so two clients never pass each other.
// shortcut: one lock for all files and only within this process, one per file if saving ever queues up.
var writes sync.Mutex

// fault makes a step of saving fail in tests.
var fault = func(step string) error { return nil }

// Edit is the text to save.
type Edit struct {
	Text     string // UTF-8, without a byte order mark
	Encoding string // as Content.Encoding
	EOL      string // as Content.EOL
	// Revision is that of the content the text replaces.
	Revision string
}

// Saved is what Save did.
type Saved struct {
	// Changed says that the file is not the one of Edit.Revision, or is gone: nothing was written.
	Changed bool
	// Revision is that of the file now, empty if it is gone.
	Revision string
}

// target is where save writes.
type target interface {
	look(rel string, most bounds) (string, version, error)
	writable(name string, info fs.FileInfo) error
	replace(rel, name string, data []byte, old fs.FileInfo, revision string, most bounds) error
}

// Save replaces the content of the file rel, if it still has the revision of e. The new content goes to a file
// of its own in the same folder that then takes the name, so the old or the new file is there, never a part of
// one. A link stays a link, and what it leads to below the root is written.
func (t *Tree) Save(rel string, e Edit) (Saved, error) { return save(t, rel, e, whole) }

func save(t target, rel string, e Edit, most bounds) (Saved, error) {
	data, err := encode(e.Text, e.Encoding, e.EOL, most)
	if err != nil {
		return Saved{}, err
	}
	writes.Lock()
	defer writes.Unlock()
	name, now, err := t.look(rel, most)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Saved{Changed: true}, nil
	case err != nil:
		return Saved{}, err
	case now.revision != e.Revision:
		return Saved{Changed: true, Revision: now.revision}, nil
	case now.data != nil && bytes.Equal(now.data, data):
		return Saved{Revision: now.revision}, nil
	}
	if err := t.writable(name, now.info); err != nil {
		return Saved{}, err
	}
	now.data = nil // it may be large, and the file is read once more
	if err := t.replace(rel, name, data, now.info, e.Revision, most); errors.Is(err, errChanged) {
		_, now, err = t.look(rel, most)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return Saved{}, err
		}
		return Saved{Changed: true, Revision: now.revision}, nil
	} else if err != nil {
		return Saved{}, err
	}
	return Saved{Revision: hashOf(data)}, nil
}

func hashOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:16])
}

// version is a file as it is now.
type version struct {
	info     fs.FileInfo
	data     []byte // nil for a file too large to read
	revision string // as Content.Revision
	torn     bool   // it was written to while it was read, so the revision is that of no content
}

// look follows the links of rel and reads the file it leads to.
func (t *Tree) look(rel string, most bounds) (string, version, error) {
	name, err := t.resolve(rel)
	if err != nil {
		return "", version{}, err
	}
	f, info, err := t.open(name, false)
	if err != nil {
		return "", version{}, err
	}
	defer func() { _ = f.Close() }()
	v, err := versionOf(f, info, most)
	return name, v, err
}

// statFile is a file that can say how it is now.
type statFile interface {
	io.Reader
	Stat() (fs.FileInfo, error)
}

// versionOf reads the file f, which info describes.
func versionOf(f statFile, info fs.FileInfo, most bounds) (version, error) {
	v := version{info: info, revision: sizeAndTime(info)}
	if info.Size() > int64(most.file) {
		return v, nil
	}
	data := bytes.NewBuffer(make([]byte, 0, info.Size()+bytes.MinRead))
	if _, err := data.ReadFrom(io.LimitReader(f, int64(most.file)+1)); err != nil {
		return version{}, err
	}
	if most.steady {
		if err := fault("read text"); err != nil {
			return version{}, err
		}
		now, err := f.Stat()
		if err != nil {
			return version{}, err
		}
		// The system gives no size for files that it makes up, such as those of /proc.
		sized := info.Size() > 0 || now.Size() > 0
		if sized && (sizeAndTime(now) != v.revision || int64(data.Len()) != now.Size()) {
			v.info, v.revision, v.torn = now, sizeAndTime(now), true
			return v, nil
		}
	}
	if data.Len() <= most.file { // else it grew meanwhile
		v.data, v.revision = data.Bytes(), hashOf(data.Bytes())
	}
	return v, nil
}

// maxLinks bounds the links that are followed.
const maxLinks = 40

// links looks at entries below a root without following a link.
type links interface {
	Lstat(name string) (fs.FileInfo, error)
	Readlink(name string) (string, error)
}

func (t *Tree) resolve(rel string) (string, error) { return resolve(t.root, rel) }

// resolve returns the name of what rel leads to, without any link on the way, and refuses to leave the root.
func resolve(root links, rel string) (string, error) {
	if _, err := Check(rel); err != nil {
		return "", err
	}
	var done []string
	todo, links := strings.Split(rel, "/"), 0
	for len(todo) > 0 {
		part := todo[0]
		todo = todo[1:]
		switch part {
		case "", ".":
			continue
		case "..":
			if len(done) == 0 {
				return "", ErrOutside
			}
			done = done[:len(done)-1]
			continue
		}
		name := path.Join(append(done, part)...)
		info, err := root.Lstat(name)
		if err != nil {
			return "", err
		}
		if info.Mode()&(fs.ModeSymlink|fs.ModeIrregular) == 0 {
			done = append(done, part)
			continue
		}
		target, err := root.Readlink(name)
		if err != nil || isAbs(target) || links == maxLinks {
			return "", ErrOutside
		}
		links++
		todo = append(strings.Split(slashed(target), "/"), todo...)
	}
	return path.Join(done...), nil
}

// writable refuses what replacing would take away: a protection or a second name.
func (t *Tree) writable(name string, info fs.FileInfo) error {
	if info.Mode().Perm()&0o222 == 0 {
		return ErrReadOnly
	}
	// Opening to write asks the system, which knows more than the mode, and changes nothing.
	f, err := t.root.OpenFile(name, os.O_WRONLY|openFlags, 0)
	if errors.Is(err, fs.ErrPermission) {
		return ErrDenied
	}
	if err != nil {
		f, err = t.root.Open(name) // a running program, for example, cannot be opened to write
		if err != nil {
			return err
		}
	}
	defer func() { _ = f.Close() }()
	n, err := linkCount(f)
	if err == nil && n > 1 {
		return ErrHardLinked
	}
	return err
}

// replace writes data beside name and renames it over name, if rel still is the file of revision.
func (t *Tree) replace(rel, name string, data []byte, old fs.FileInfo, revision string, most bounds) (err error) {
	tmp := path.Join(path.Dir(name), ".qcrew-save-"+rand.Text()+".tmp")
	if err := fault("create"); err != nil {
		return err
	}
	f, err := t.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrPermission) {
		return ErrDenied
	}
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = f.Close()
			_ = fileretry.Do(func() error { return t.root.Remove(tmp) }, retry)
		}
	}()
	from, err := t.root.Open(name)
	if err != nil {
		return err
	}
	err = fill(f, data, from, old)
	_ = from.Close()
	if err != nil {
		return err
	}
	// The check is repeated before every attempt, so next to nothing fits between it and the rename.
	err = fileretry.Do(func() error {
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
		if err := fault("rename"); err != nil {
			return err
		}
		return t.root.Rename(tmp, name)
	}, retry)
	if err == nil {
		t.syncDir(path.Dir(name))
	}
	return err
}

var retry = fileretry.Options{Transient: fileretry.Transient}

// fill puts data and the rights of from, which old describes, into the new file f and closes it.
func fill(f *os.File, data []byte, from *os.File, old fs.FileInfo) error {
	steps := []struct {
		name string
		do   func() error
	}{
		{"chown", func() error { return keepOwner(f, old) }}, // before the mode: it clears setuid
		// Before the content, which a tighter access list protects.
		{"attributes", func() error { return keepAttributes(f, from) }},
		{"write", func() error { _, err := f.Write(data); return err }},
		{"chmod", func() error { return keepMode(f, old) }},
		{"sync", f.Sync},
		{"close", f.Close},
	}
	for _, s := range steps {
		if err := fault(s.name); err != nil {
			return err
		}
		if err := s.do(); err != nil {
			return err
		}
	}
	return nil
}

// syncDir makes the new name last. Not every system can, and the file is in place already.
func (t *Tree) syncDir(dir string) {
	if f, err := t.root.Open(dir); err == nil {
		_ = f.Sync()
		_ = f.Close()
	}
}

// File returns the name of the regular file rel leads to, without any link on the way.
func (t *Tree) File(rel string) (string, error) {
	name, err := t.resolve(rel)
	if err != nil {
		return "", err
	}
	info, err := t.root.Stat(name)
	if err == nil && !info.Mode().IsRegular() {
		err = ErrKind
	}
	return name, err
}
