//go:build unix

package server

import (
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
	envRoot = "QCREW_TEST_ROOT"
	// slowName is a file below envRoot that makes each change take a while.
	slowName = ".slow"
)

func init() { systemPrograms["sftp"] = playSFTP }

// playSFTP stands in for the service with the rights of root. It has only those of the test, so below the folder
// envRoot it lends itself those of the owner for each operation.
func playSFTP() error {
	h := &rootFiles{below: os.Getenv(envRoot), made: map[uint64]owner{}}
	server := sftp.NewRequestServer(struct {
		io.Reader
		io.WriteCloser
	}{os.Stdin, os.Stdout}, sftp.Handlers{FileGet: h, FilePut: h, FileCmd: h, FileList: h})
	if err := server.Serve(); err != io.EOF {
		return err
	}
	return nil
}

type owner struct{ uid, gid uint32 }

// others owns every file but those the service makes.
var others = owner{33, 44}

type rootFiles struct {
	below string
	mu    sync.Mutex
	made  map[uint64]owner // by inode
}

// with runs fn while the folders above name, and with file also name itself, are open to the test.
func (h *rootFiles) with(name string, file bool, fn func() error) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if rel, err := filepath.Rel(h.below, name); err != nil || strings.HasPrefix(rel, "..") {
		return fs.ErrPermission
	}
	var paths []string
	for dir := filepath.Dir(name); len(dir) >= len(h.below); dir = filepath.Dir(dir) {
		paths = append([]string{dir}, paths...)
	}
	if file {
		paths = append(paths, name)
	}
	for _, p := range paths {
		info, err := os.Lstat(p)
		if err != nil || info.Mode()&fs.ModeSymlink != 0 {
			continue
		}
		mode := info.Mode() & (fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky)
		lent := mode | 0o600
		if info.IsDir() {
			lent |= 0o100
		}
		if err := os.Chmod(p, lent); err != nil {
			return err
		}
		defer func() { _ = os.Chmod(p, mode) }()
	}
	return fn()
}

func inode(info fs.FileInfo) uint64 { return uint64(info.Sys().(*syscall.Stat_t).Ino) }

func (h *rootFiles) own(name string, o owner) error {
	info, err := os.Lstat(name)
	if err == nil {
		h.made[inode(info)] = o
	}
	return err
}

func (h *rootFiles) ownerOf(info fs.FileInfo) owner {
	if o, made := h.made[inode(info)]; made {
		return o
	}
	return others
}

// give is chown: the largest number keeps the present owner or group, and a file loses its setuid and setgid bits.
func (h *rootFiles) give(name string, to owner) error {
	info, err := os.Lstat(name)
	if err != nil {
		return err
	}
	const keep = 1<<32 - 1
	was := h.ownerOf(info)
	if to.uid == keep {
		to.uid = was.uid
	}
	if to.gid == keep {
		to.gid = was.gid
	}
	h.made[inode(info)] = to
	if info.IsDir() {
		return nil
	}
	return os.Chmod(name, info.Mode()&^(fs.ModeSetuid|fs.ModeSetgid))
}

func (h *rootFiles) Fileread(r *sftp.Request) (f io.ReaderAt, err error) {
	err = h.with(r.Filepath, true, func() (err error) { f, err = os.Open(r.Filepath); return err })
	return f, err
}

func (h *rootFiles) Filewrite(r *sftp.Request) (f io.WriterAt, err error) {
	err = h.with(r.Filepath, false, func() (err error) {
		if !r.Pflags().Excl || !r.Pflags().Creat {
			return fs.ErrInvalid // nothing but new files is written
		}
		if f, err = os.OpenFile(r.Filepath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644); err != nil {
			return err
		}
		return h.own(r.Filepath, owner{})
	})
	return f, err
}

func (h *rootFiles) Filecmd(r *sftp.Request) error {
	return h.with(r.Filepath, false, func() error {
		switch r.Method {
		case "Mkdir":
			if err := os.Mkdir(r.Filepath, 0o755); err != nil {
				return err
			}
			return h.own(r.Filepath, owner{})
		case "Remove", "Rmdir":
			return os.Remove(r.Filepath)
		case "Setstat":
			if _, err := os.Lstat(filepath.Join(h.below, slowName)); err == nil {
				time.Sleep(20 * time.Millisecond)
			}
			if r.AttrFlags().UidGid {
				return h.give(r.Filepath, owner{r.Attributes().UID, r.Attributes().GID})
			}
			if r.AttrFlags().Permissions {
				return os.Chmod(r.Filepath, r.Attributes().FileMode())
			}
			return nil
		}
		return sftp.ErrSSHFxOpUnsupported
	})
}

func (h *rootFiles) PosixRename(r *sftp.Request) error {
	return h.with(r.Filepath, false, func() error { return os.Rename(r.Filepath, r.Target) })
}

// rootInfo is an entry with the owner the service claims.
type rootInfo struct {
	fs.FileInfo
	owner
}

func (i rootInfo) Uid() uint32 { return i.uid }
func (i rootInfo) Gid() uint32 { return i.gid }

type infos []fs.FileInfo

func (l infos) ListAt(out []fs.FileInfo, at int64) (int, error) {
	n := copy(out, l[min(at, int64(len(l))):])
	if n < len(out) {
		return n, io.EOF
	}
	return n, nil
}

func (h *rootFiles) look(name string, stat func(string) (fs.FileInfo, error)) (l sftp.ListerAt, err error) {
	err = h.with(name, false, func() error {
		info, err := stat(name)
		if err != nil {
			return err
		}
		l = infos{rootInfo{info, h.ownerOf(info)}}
		return nil
	})
	return l, err
}

func (h *rootFiles) Filelist(r *sftp.Request) (l sftp.ListerAt, err error) {
	if r.Method != "List" {
		return h.look(r.Filepath, os.Stat)
	}
	err = h.with(r.Filepath, true, func() error {
		entries, err := os.ReadDir(r.Filepath)
		var all infos
		for _, e := range entries {
			info, err := e.Info()
			if err != nil {
				return err
			}
			all = append(all, rootInfo{info, h.ownerOf(info)})
		}
		l = all
		return err
	})
	return l, err
}
func (h *rootFiles) Lstat(r *sftp.Request) (sftp.ListerAt, error) {
	return h.look(r.Filepath, os.Lstat)
}

func (h *rootFiles) Readlink(name string) (to string, err error) {
	err = h.with(name, false, func() (err error) { to, err = os.Readlink(name); return err })
	return to, err
}
