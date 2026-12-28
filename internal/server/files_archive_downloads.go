package server

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// The archives of downloads lie in CacheDir/downloads/SERVER/JOB. A server holds the lock of SERVER.lock as long as it
// lives, so that another one of the same cache removes only what a crashed server left.
const (
	downloadsFolder = "downloads"
	lockEnding      = ".lock"
)

// addDownload gives j a folder. The caller holds s.archives.mu.
func (s *Server) addDownload(j *archiveJob) error {
	a := &s.archives
	select {
	case <-j.owner.done:
		return invalid("the connection has ended")
	default:
	}
	if s.opts.CacheDir == "" {
		return invalid("this server has no folder for downloads")
	}
	if a.folder == "" {
		folder, unlock, err := lockedFolder(filepath.Join(s.opts.CacheDir, downloadsFolder))
		if err != nil {
			s.log.Warn("cannot make the folder for downloads")
			return invalid("cannot make the folder for downloads")
		}
		a.folder, a.unlock = folder, unlock
	}
	j.dir = filepath.Join(a.folder, j.id)
	if err := os.MkdirAll(j.dir, 0o700); err != nil {
		return invalid("cannot make the folder for downloads")
	}
	if a.downloads == nil {
		a.downloads = map[string]*archiveJob{}
	}
	a.downloads[j.id] = j
	return nil
}

// lockedFolder makes a new folder in base and holds its lock.
func lockedFolder(base string) (folder string, unlock func(), err error) {
	if err := os.MkdirAll(base, 0o700); err != nil {
		return "", nil, err
	}
	for range 3 {
		folder = filepath.Join(base, rand.Text())
		release, ok, err := store.TryLock(folder + lockEnding)
		if err != nil {
			return "", nil, err
		}
		if !ok {
			continue // another server is looking at it
		}
		// That one may have removed the file before the lock was taken.
		if _, err = os.Stat(folder + lockEnding); err == nil {
			err = os.Mkdir(folder, 0o700)
		}
		if err == nil {
			return folder, release, nil
		}
		release()
	}
	return "", nil, os.ErrExist
}

// sweepDownloads removes the folders of servers that are gone.
func (s *Server) sweepDownloads() {
	if s.opts.CacheDir == "" {
		return
	}
	base := filepath.Join(s.opts.CacheDir, downloadsFolder)
	found, _ := os.ReadDir(base)
	for _, e := range found {
		name, ok := strings.CutSuffix(e.Name(), lockEnding)
		if !ok || name == "" {
			continue
		}
		lock := filepath.Join(base, e.Name())
		release, ok, err := store.TryLock(lock)
		if err != nil || !ok {
			continue
		}
		err = os.RemoveAll(filepath.Join(base, name))
		release() // Windows removes no file that is open
		if err == nil {
			_ = os.Remove(lock)
		}
	}
}

// dropDownloads removes the archives a client asked for.
func (s *Server) dropDownloads(c *client) {
	a := &s.archives
	var gone []*archiveJob
	a.mu.Lock()
	for id, j := range a.downloads {
		if j.owner == c {
			gone = append(gone, j)
			delete(a.downloads, id)
		}
	}
	a.mu.Unlock()
	for _, j := range gone {
		j.drop()
	}
}

// closeDownloads removes the folder of this server. Its jobs have ended.
func (s *Server) closeDownloads() {
	a := &s.archives
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.folder == "" {
		return
	}
	err := os.RemoveAll(a.folder)
	a.unlock()
	if err == nil {
		_ = os.Remove(a.folder + lockEnding)
	}
	a.folder, a.downloads = "", nil
}
