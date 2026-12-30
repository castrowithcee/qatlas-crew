//go:build unix

// Package rootsftp stands in for the SFTP service with the rights of root in tests. It has only those of the test, so
// below its folders it lends itself those of the owner for each operation. Nothing else on the machine can be reached.
package rootsftp

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/pkg/sftp"
)

const (
	// Slow is a file below the folder that makes each change take a while.
	Slow = ".slow"
	// Disk is the name of folders on another file system, as far as the service tells. All of them are one.
	Disk = "disk"
)

// Home is the home folder of root for the service of the folder below.
func Home(below string) string { return below + "-root" }

// Serve serves the folder below, which has to be there, until the stream ends.
func Serve(stream io.ReadWriteCloser, below string) error {
	real, err := filepath.EvalSymlinks(below)
	if err == nil {
		err = os.MkdirAll(Home(real), 0o700)
	}
	if err != nil {
		return err
	}
	h := &files{named: below, below: real, made: map[uint64]owner{}}
	if err := h.recall(); err != nil {
		return err
	}
	server := sftp.NewRequestServer(stream, sftp.Handlers{FileGet: h, FilePut: h, FileCmd: h, FileList: h})
	err = server.Serve()
	_ = h.notes.Close()
	for _, end := range []error{io.EOF, io.ErrUnexpectedEOF, io.ErrClosedPipe} {
		if errors.Is(err, end) {
			return nil
		}
	}
	return err
}

type owner struct{ uid, gid uint32 }

// Others owns every file but those the service makes. Folders belong to the test, as somebody else could put a link
// into them, but for those of the package and those above, which belong to root.
const Others, othersGroup = 33, 44

var others = owner{Others, othersGroup}

// nobody stands for an entry that is gone.
var nobody = owner{1<<32 - 1, 1<<32 - 1}

// Give gives the entry name to a user and a group for the services of the folder below that start later.
func Give(below, name string, uid, gid uint32) error {
	real, err := filepath.EvalSymlinks(below)
	if err != nil {
		return err
	}
	info, err := os.Lstat(name)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(real+"-owners", os.O_RDWR|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(f, inode(info), uid, gid)
	return errors.Join(err, f.Close())
}

type files struct {
	// below is the folder without a link on the way, and named the same as the test knows it.
	named, below string
	mu           sync.Mutex
	made         map[uint64]owner // by inode
	notes        *os.File
}

// recall reads the owners that an earlier service for the folder has given, and opens the file for more.
func (h *files) recall() (err error) {
	if h.notes, err = os.OpenFile(h.below+"-owners", os.O_RDWR|os.O_CREATE|os.O_APPEND, 0o600); err != nil {
		return err
	}
	for {
		var at uint64
		var o owner
		if n, err := fmt.Fscanln(h.notes, &at, &o.uid, &o.gid); n < 3 || err != nil {
			return nil
		}
		h.made[at] = o
	}
}

func (h *files) note(at uint64, o owner) {
	h.made[at] = o
	_, _ = fmt.Fprintln(h.notes, at, o.uid, o.gid)
}

// at is name without a link on the way to the folder.
func (h *files) at(name string) string {
	if within(name, h.named) {
		return h.below + strings.TrimPrefix(name, h.named)
	}
	return name
}

// above reports whether name is a folder or link on the way to the folder.
func (h *files) above(name string) bool {
	return h.top(name) == "" && (name == "/" || within(h.below, name) || within(h.named, name))
}

func within(name, dir string) bool { return name == dir || strings.HasPrefix(name, dir+"/") }

// top is the folder that name lies in, "" for none.
func (h *files) top(name string) string {
	for _, dir := range []string{h.below, Home(h.below)} {
		if within(name, dir) {
			return dir
		}
	}
	return ""
}

// with runs fn while the folders above each of names, and with itself also the first name, are open to the test.
func (h *files) with(itself bool, fn func() error, names ...string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	var paths []string
	for _, name := range names {
		top := h.top(name)
		if top == "" {
			return fs.ErrPermission
		}
		var above []string
		for dir := filepath.Dir(name); len(dir) >= len(top); dir = filepath.Dir(dir) {
			above = append([]string{dir}, above...)
		}
		paths = append(paths, above...)
	}
	if itself {
		paths = append(paths, names[0])
	}
	for _, p := range paths {
		back, err := lend(p)
		if err != nil {
			return err
		}
		defer back(p)
	}
	return fn()
}

const modes = fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky

// lend opens name to the test. back gives it its permissions again.
func lend(name string) (back func(name string), err error) {
	info, err := os.Lstat(name)
	if err != nil || info.Mode()&fs.ModeSymlink != 0 {
		return func(string) {}, nil
	}
	mode := info.Mode() & modes
	lent := mode | 0o600
	if info.IsDir() {
		lent |= 0o100
	}
	if lent == mode {
		return func(string) {}, nil
	}
	return func(name string) { _ = os.Chmod(name, mode) }, os.Chmod(name, lent)
}

func inode(info fs.FileInfo) uint64 { return uint64(info.Sys().(*syscall.Stat_t).Ino) }

func (h *files) own(name string, o owner) error {
	info, err := os.Lstat(name)
	if err == nil {
		h.note(inode(info), o)
	}
	return err
}

func (h *files) ownerOf(name string, info fs.FileInfo) owner {
	if o, made := h.made[inode(info)]; made && o != nobody {
		return o
	}
	if h.above(name) || name == h.below || name == Home(h.below) || filepath.Base(name) == Disk {
		return owner{}
	}
	if info.IsDir() {
		return owner{uint32(os.Getuid()), uint32(os.Getgid())}
	}
	return others
}

// give is chown: the largest number keeps the present owner or group, and a file loses its setuid and setgid bits.
func (h *files) give(name string, to owner) error {
	info, err := os.Lstat(name)
	if err != nil {
		return err
	}
	const keep = 1<<32 - 1
	was := h.ownerOf(name, info)
	if to.uid == keep {
		to.uid = was.uid
	}
	if to.gid == keep {
		to.gid = was.gid
	}
	h.note(inode(info), to)
	if info.IsDir() {
		return nil
	}
	return os.Chmod(name, info.Mode()&^(fs.ModeSetuid|fs.ModeSetgid))
}

// system are the files that say where the trash of root may be.
func (h *files) system(name string) (string, bool) {
	switch name {
	case "/etc/passwd":
		return "me:x:1000:1000::/nowhere:/bin/sh\nroot:x:0:0:root:" + Home(h.below) + ":/bin/sh\n", true
	case "/proc/self/mounts":
		text := "none / tmpfs rw 0 0\n"
		for _, at := range []string{Disk, "*/" + Disk} {
			found, _ := filepath.Glob(filepath.Join(h.below, at))
			for _, disk := range found {
				text += "none " + disk + " tmpfs rw 0 0\n"
			}
		}
		return text, true
	}
	return "", false
}

// Fileread implements sftp.FileReader.
func (h *files) Fileread(r *sftp.Request) (f io.ReaderAt, err error) {
	r.Filepath = h.at(r.Filepath)
	if text, ok := h.system(r.Filepath); ok {
		return strings.NewReader(text), nil
	}
	err = h.with(true, func() (err error) { f, err = os.Open(r.Filepath); return err }, r.Filepath)
	return f, err
}

// Filewrite implements sftp.FileWriter.
func (h *files) Filewrite(r *sftp.Request) (f io.WriterAt, err error) {
	r.Filepath = h.at(r.Filepath)
	h.wait()
	err = h.with(false, func() (err error) {
		if !r.Pflags().Excl || !r.Pflags().Creat {
			return fs.ErrInvalid // nothing but new files is written
		}
		if f, err = os.OpenFile(r.Filepath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644); err != nil {
			return err
		}
		return h.own(r.Filepath, owner{})
	}, r.Filepath)
	return f, err
}

func (h *files) wait() {
	if _, err := os.Lstat(filepath.Join(h.below, Slow)); err == nil {
		time.Sleep(20 * time.Millisecond)
	}
}

// Filecmd implements sftp.FileCmder.
func (h *files) Filecmd(r *sftp.Request) error {
	r.Target = h.at(r.Target)
	if r.Method != "Symlink" { // where it is the text of the link
		r.Filepath = h.at(r.Filepath)
	}
	h.wait()
	switch r.Method {
	case "Rename":
		return h.rename(r.Filepath, r.Target, false)
	case "Symlink":
		return h.with(false, func() error {
			if err := os.Symlink(r.Filepath, r.Target); err != nil {
				return err
			}
			return h.own(r.Target, owner{})
		}, r.Target)
	}
	return h.with(false, func() error {
		switch r.Method {
		case "Mkdir":
			if err := os.Mkdir(r.Filepath, 0o755); err != nil {
				return err
			}
			return h.own(r.Filepath, owner{})
		case "Remove", "Rmdir":
			return h.remove(r.Filepath, r.Method == "Rmdir")
		case "Setstat":
			if r.AttrFlags().UidGid {
				return h.give(r.Filepath, owner{r.Attributes().UID, r.Attributes().GID})
			}
			if r.AttrFlags().Permissions {
				return os.Chmod(r.Filepath, r.Attributes().FileMode())
			}
			if r.AttrFlags().Acmodtime {
				return os.Chtimes(r.Filepath, r.Attributes().AccessTime(), r.Attributes().ModTime())
			}
			return nil
		}
		return sftp.ErrSSHFxOpUnsupported
	}, r.Filepath)
}

func (h *files) remove(name string, folder bool) error {
	info, err := os.Lstat(name)
	if err != nil {
		return err
	}
	if info.IsDir() != folder {
		return syscall.EPERM
	}
	if err := os.Remove(name); err != nil {
		return err
	}
	h.note(inode(info), nobody) // another entry may get the number
	return nil
}

func disk(name string) bool { return strings.Contains(name+"/", "/"+Disk+"/") }

// rename does what OpenSSH does: without over it links a file to its new name, which fails if that is taken.
func (h *files) rename(from, to string, over bool) error {
	return h.with(false, func() error {
		info, err := os.Lstat(from)
		if err != nil {
			return err
		}
		if disk(from) != disk(to) {
			return syscall.EXDEV
		}
		if _, err := os.Lstat(to); err == nil && !over {
			return fs.ErrExist
		}
		if info.IsDir() { // another folder above changes it
			back, err := lend(from)
			if err != nil {
				return err
			}
			if err := os.Rename(from, to); err != nil {
				back(from)
				return err
			}
			back(to)
			return nil
		}
		return os.Rename(from, to)
	}, from, to)
}

// PosixRename implements sftp.PosixRenameFileCmder.
func (h *files) PosixRename(r *sftp.Request) error {
	h.wait()
	return h.rename(h.at(r.Filepath), h.at(r.Target), true)
}

// StatVFS implements sftp.StatVFSFileCmder. It tells nothing but the two file systems apart.
func (h *files) StatVFS(r *sftp.Request) (*sftp.StatVFS, error) {
	out := &sftp.StatVFS{Fsid: 1, Frsize: 4096, Blocks: 1 << 30, Bfree: 1 << 30, Bavail: 1 << 30}
	if disk(r.Filepath) {
		out.Fsid = 2
	}
	return out, nil
}

// info is an entry with the owner the service claims.
type info struct {
	fs.FileInfo
	owner
}

func (i info) Uid() uint32 { return i.uid }
func (i info) Gid() uint32 { return i.gid }

type infos []fs.FileInfo

// ListAt implements sftp.ListerAt.
func (l infos) ListAt(out []fs.FileInfo, at int64) (int, error) {
	n := copy(out, l[min(at, int64(len(l))):])
	if n < len(out) {
		return n, io.EOF
	}
	return n, nil
}

func (h *files) look(name string, stat func(string) (fs.FileInfo, error)) (l sftp.ListerAt, err error) {
	see := func() error {
		is, err := stat(name)
		if err != nil {
			return err
		}
		l = infos{info{is, h.ownerOf(name, is)}}
		return nil
	}
	if _, ok := h.system(name); ok {
		stat = func(string) (fs.FileInfo, error) { return os.Stat("/etc/passwd") } // any regular file
		return l, see()
	}
	if h.above(name) {
		h.mu.Lock()
		defer h.mu.Unlock()
		err = see()
		return l, err
	}
	err = h.with(false, see, name)
	return l, err
}

// Filelist implements sftp.FileLister.
func (h *files) Filelist(r *sftp.Request) (l sftp.ListerAt, err error) {
	r.Filepath = h.at(r.Filepath)
	if r.Method != "List" {
		return h.look(r.Filepath, os.Stat)
	}
	err = h.with(true, func() error {
		entries, err := os.ReadDir(r.Filepath)
		var all infos
		for _, e := range entries {
			is, err := e.Info()
			if err != nil {
				return err
			}
			all = append(all, info{is, h.ownerOf(filepath.Join(r.Filepath, e.Name()), is)})
		}
		l = all
		return err
	}, r.Filepath)
	return l, err
}

// Lstat implements sftp.LstatFileLister.
func (h *files) Lstat(r *sftp.Request) (sftp.ListerAt, error) {
	return h.look(h.at(r.Filepath), os.Lstat)
}

// Readlink implements sftp.ReadlinkFileLister.
func (h *files) Readlink(name string) (to string, err error) {
	if name = h.at(name); h.above(name) {
		return os.Readlink(name)
	}
	err = h.with(false, func() (err error) { to, err = os.Readlink(name); return err }, name)
	return to, err
}
