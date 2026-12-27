package server

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/filelock"
	"github.com/castrowithcee/qatlas-kit/fileretry"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

const (
	// scriptsFolder of the cache holds the scripts of other machines. All sessions share it.
	scriptsFolder = "scripts"
	// scriptAge is how long a script stays after it was last put into a pane: its call may still wait there.
	scriptAge = 7 * 24 * time.Hour
	// newScript begins the name of a script that is being written.
	newScript = ".new-"
)

var (
	errScriptTaken = errors.New("there is something else in place of the script")
	keptScript     = regexp.MustCompile(`^[0-9a-f]{16}-`)
)

func init() {
	methods[api.MethodScriptFolder] = handle((*client).scriptFolder)
	methods[api.MethodScriptKeep] = handle((*client).scriptKeep)
}

func (c *client) isAttached() bool {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	return c.attached
}

func (c *client) scriptFolder(none) (any, error) {
	if !c.isAttached() {
		return nil, errNotAttached
	}
	dir, err := c.s.scriptsDir()
	return api.ScriptFolder{Path: dir}, err
}

// scriptKeep holds the parts in memory, so nothing is left if the rest never comes.
func (c *client) scriptKeep(p api.ScriptKeep) (any, error) {
	u := c.script
	c.script = nil // a refused part ends the transfer
	if !c.isAttached() {
		return nil, errNotAttached
	}
	if p.Offset == 0 {
		if p.Size < 0 || p.Size > api.MaxScript {
			return nil, invalid("a script has at most 1 MiB")
		}
		u = &api.ScriptKeep{Name: p.Name, Size: p.Size}
	}
	if u == nil || u.Name != p.Name || u.Size != p.Size || p.Offset != len(u.Data) ||
		len(p.Data) == 0 && p.Size > 0 || len(p.Data) > u.Size-len(u.Data) {
		return nil, invalid("the part does not continue a script")
	}
	u.Data = append(u.Data, p.Data...)
	if len(u.Data) < u.Size {
		c.script = u
		return api.ScriptKept{}, nil
	}
	return deferred(func() (any, error) {
		path, err := c.s.keepScript(u.Name, u.Data)
		return api.ScriptKept{Path: path}, err
	}), nil
}

func (s *Server) scriptsDir() (string, error) {
	if s.opts.CacheDir == "" {
		return "", invalid("the server there keeps no files")
	}
	return filepath.Abs(filepath.Join(s.opts.CacheDir, scriptsFolder))
}

// keepScript puts a script into the folder and returns its file. One that is there already with this content stays,
// for it may be running.
func (s *Server) keepScript(name string, content []byte) (string, error) {
	dir, err := s.scriptsDir()
	if err != nil {
		return "", err
	}
	file := api.ScriptFile(name, content)
	path := filepath.Join(dir, file)
	switch err := s.putScript(dir, file, content); {
	case errors.Is(err, errScriptTaken):
		return "", invalid("%s holds something else, move it away", path)
	case err != nil:
		s.log.Warn("a script could not be kept", "err", cause(err))
		return "", invalid("the script could not be written into %s", dir)
	}
	return path, nil
}

func (s *Server) putScript(dir, file string, content []byte) error {
	root, err := openPrivate(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	lock, err := root.OpenFile(".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }() // releases the lock
	if err := filelock.Lock(lock); err != nil {
		return err
	}
	same, err := holdsScript(root, file, content)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		err = writeScript(root, file, content)
	case err == nil && !same:
		err = errScriptTaken
	}
	if err != nil {
		return err
	}
	now := time.Now()
	if s.opts.Now != nil {
		now = s.opts.Now()
	}
	if err := errors.Join(root.Chmod(file, 0o600), root.Chtimes(file, now, now)); err != nil {
		return err
	}
	dropOldScripts(root, now)
	return nil
}

// openPrivate opens the folder dir, which only the user may read, and makes it if it is missing. A link in its place is
// refused.
func openPrivate(dir string) (*os.Root, error) {
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return nil, err
	}
	parent, err := os.OpenRoot(filepath.Dir(dir))
	if err != nil {
		return nil, err
	}
	defer func() { _ = parent.Close() }()
	name := filepath.Base(dir)
	if err := parent.Mkdir(name, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	info, err := parent.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is no folder", dir)
	}
	if runtime.GOOS != "windows" {
		if err := parent.Chmod(name, 0o700); err != nil {
			return nil, err
		}
	}
	return parent.OpenRoot(name)
}

// holdsScript reports whether the file is there with this content, and an fs.ErrNotExist if there is nothing.
func holdsScript(root *os.Root, file string, content []byte) (bool, error) {
	info, err := root.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(content)) {
		return false, err
	}
	there, err := root.ReadFile(file)
	return bytes.Equal(there, content), err
}

// writeScript gives the file its name only once it is complete.
func writeScript(root *os.Root, file string, content []byte) error {
	name := newScript + rand.Text()
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(content)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err == nil {
		err = fileretry.Do(func() error { return root.Rename(name, file) }, fileretry.Options{Transient: fileretry.Transient})
	}
	if err != nil {
		_ = root.Remove(name)
	}
	return err
}

// dropOldScripts removes the scripts that were not put into a pane for a while, but no file that was changed or that
// comes from somebody else.
func dropOldScripts(root *os.Root, now time.Time) {
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return
	}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() || now.Sub(info.ModTime()) <= scriptAge {
			continue
		}
		name := e.Name()
		if keptScript.MatchString(name) && info.Size() <= api.MaxScript {
			content, err := root.ReadFile(name)
			if err != nil || api.ScriptFile(name[strings.Index(name, "-")+1:], content) != name {
				continue
			}
		} else if !strings.HasPrefix(name, newScript) {
			continue
		}
		_ = root.Remove(name)
	}
}
