package server

import (
	"context"
	"path/filepath"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
)

// folderEvery is how long the sums of a folder with repositories stay before
// they are read again. They cost a run of git for each repository in it.
const folderEvery = 20 * time.Second

// folderWatch holds the folders outside of every repository that are looked at
// and what was found in them.
type folderWatch struct {
	wake chan struct{} // capacity 1: there is a new folder

	mu     sync.Mutex
	wanted map[string]bool
	found  map[string]folderSum // only of wanted folders
}

type folderSum struct {
	sum  api.GitFolder
	read time.Time
}

func newFolderWatch() *folderWatch {
	return &folderWatch{wake: make(chan struct{}, 1), wanted: map[string]bool{}, found: map[string]folderSum{}}
}

// want replaces the folders that are looked at.
func (w *folderWatch) want(dirs map[string]bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for dir := range dirs {
		if !w.wanted[dir] {
			poke(w.wake)
		}
	}
	w.wanted = dirs
	for dir := range w.found {
		if !dirs[dir] {
			delete(w.found, dir)
		}
	}
}

func (w *folderWatch) get(dir string) (api.GitFolder, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	f, ok := w.found[dir]
	return f.sum, ok
}

func (w *folderWatch) put(dir string, sum api.GitFolder) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.wanted[dir] {
		w.found[dir] = folderSum{sum, time.Now()}
	}
}

// next returns the folder to read now, one never read first. Without one, it
// returns how long to wait.
func (w *folderWatch) next() (string, time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()
	var oldest string
	var at time.Time
	for dir := range w.wanted {
		f, ok := w.found[dir]
		if !ok {
			return dir, 0
		}
		if oldest == "" || f.read.Before(at) {
			oldest, at = dir, f.read
		}
	}
	if oldest == "" {
		return "", folderEvery
	}
	if wait := folderEvery - time.Since(at); wait > 0 {
		return "", wait
	}
	return oldest, 0
}

// watchFolders reads the folders with repositories, one repository after the
// other, so that the others never wait for more than one of its slots.
// shortcut: one folder after the other too, so a huge one delays the rest.
func (s *Server) watchFolders(ctx context.Context) {
	defer s.guard("git folders")
	for {
		dir, wait := s.folders.next()
		if dir == "" {
			select {
			case <-ctx.Done():
				return
			case <-s.folders.wake:
			case <-time.After(wait):
			}
			continue
		}
		sum, ok := s.readFolder(ctx, dir)
		if ctx.Err() != nil {
			return
		}
		if ok {
			s.folders.put(dir, sum)
			poke(s.gitWake)
			continue
		}
		select { // the last client has left
		case <-ctx.Done():
			return
		case <-s.folders.wake:
		case <-time.After(gitEvery):
		}
	}
}

// readFolder sums up the repositories in dir. ok is false if the last client
// left meanwhile.
func (s *Server) readFolder(ctx context.Context, dir string) (sum api.GitFolder, ok bool) {
	roots, err := githost.Repos(ctx, dir)
	if err != nil {
		return sum, false
	}
	for _, root := range roots {
		rel, err := filepath.Rel(dir, root)
		if err != nil {
			continue
		}
		if _, ok := githost.Repo(dir, filepath.ToSlash(rel)); !ok {
			continue // as git.repos, which leaves out a .git that is a link
		}
		if !s.watched() {
			return sum, false
		}
		s.gitSlots <- struct{}{}
		repo, err := briefly(ctx, root)
		<-s.gitSlots
		add(&sum, repo, err)
	}
	return sum, true
}

func briefly(ctx context.Context, root string) (git.Summary, error) {
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	return git.Brief(ctx, githost.Local, githost.Path(root))
}

func add(sum *api.GitFolder, repo git.Summary, err error) {
	sum.Repos++
	if err != nil {
		sum.Unread++
		return
	}
	sum.Files += repo.Files
	sum.Dirty += min(repo.Files, 1)
	sum.Unpushed += min(repo.Ahead, 1)
	sum.Unpulled += min(repo.Behind, 1)
	if !repo.Upstream {
		sum.NoUpstream++
	}
}
