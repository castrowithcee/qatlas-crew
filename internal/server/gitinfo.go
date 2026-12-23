// The interval and reading the repository of a space only while somebody can
// see it follow herdr (src/app/git_refresh.rs), Copyright herdr contributors,
// licensed under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package server

import (
	"context"
	"maps"
	"path/filepath"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/git"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	gitEvery    = 1500 * time.Millisecond
	gitTimeout  = 5 * time.Second
	gitParallel = 4
)

// watchGit keeps what is known about the repositories of the spaces current
// until the stop. Without an attached client it sleeps until one attaches.
func (s *Server) watchGit() {
	defer s.paneWork.Done()
	defer s.guard("git")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-s.quit
		cancel()
	}()
	timer := time.NewTimer(gitEvery)
	defer timer.Stop()
	known := map[string]*git.Tracker{}
	for {
		select {
		case <-s.quit:
			return
		case <-s.gitWake:
		case <-timer.C:
		}
		if dirs, watched := s.gitDirs(); watched {
			s.noteGit(dirs, s.readGit(ctx, dirs, known))
			timer.Reset(gitEvery)
		}
	}
}

// gitDirs returns the directory of each local space. watched is false while
// no client is attached.
func (s *Server) gitDirs() (dirs map[state.ID]string, watched bool) {
	first := map[state.ID]*pane{}
	s.mu.Lock()
	for c := range s.clients {
		watched = watched || c.attached
	}
	for _, sp := range s.session.Spaces {
		if p := s.panes[sp.HomeTab().PaneIDs()[0]]; watched && p != nil && sp.Host == "" {
			first[sp.ID] = p
		}
	}
	s.mu.Unlock()
	dirs = map[state.ID]string{}
	for id, p := range first {
		dirs[id] = p.directory()
	}
	return dirs, watched
}

// readGit asks once for each directory. A directory without a repository gets
// the zero value, one that could not be read is left out. known holds what is
// kept of the directories from one call to the next.
func (s *Server) readGit(ctx context.Context, dirs map[state.ID]string, known map[string]*git.Tracker) map[string]api.Git {
	var mu sync.Mutex
	var work sync.WaitGroup
	out := map[string]api.Git{}
	before := maps.Clone(known)
	clear(known)
	slots := make(chan struct{}, gitParallel)
	for _, dir := range dirs {
		if known[dir] != nil {
			continue
		}
		root, tracker := repoRoot(dir), before[dir]
		if tracker == nil || tracker.Root() != root {
			tracker = git.NewTracker(root)
		}
		known[dir] = tracker
		slots <- struct{}{}
		work.Add(1)
		go func() {
			defer work.Done()
			defer func() { <-slots }()
			defer s.guard("git")
			if info, ok := gitInfo(ctx, tracker); ok {
				mu.Lock()
				defer mu.Unlock()
				out[dir] = info
			}
		}()
	}
	work.Wait()
	return out
}

func gitInfo(ctx context.Context, tracker *git.Tracker) (api.Git, bool) {
	if tracker.Root() == "" {
		return api.Git{}, true
	}
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	t, err := tracker.Read(ctx)
	if err != nil {
		return api.Git{}, false
	}
	return api.Git{
		Branch: cleanText(t.Branch, maxName), Detached: t.Detached, Ahead: t.Ahead, Behind: t.Behind,
	}, true
}

// repoRoot returns the root of the working tree dir is in, empty for none. No
// git runs for a directory outside of every repository.
func repoRoot(dir string) string {
	if !validDir(dir) {
		return ""
	}
	for dir = filepath.Clean(dir); !git.IsRoot(dir); dir = filepath.Dir(dir) {
		if dir == filepath.Dir(dir) {
			return ""
		}
	}
	return dir
}

// noteGit keeps what was read and tells the clients about changes.
func (s *Server) noteGit(dirs map[state.ID]string, read map[string]api.Git) {
	_ = s.update(launch{}, func() error {
		for id := range s.git {
			if _, err := s.session.FindSpace(id); err != nil {
				delete(s.git, id)
			}
		}
		for id, dir := range dirs {
			info, ok := read[dir]
			if !ok || s.git[id] == info || s.session.NoteSpace(id) != nil {
				continue
			}
			if info == (api.Git{}) {
				delete(s.git, id)
			} else {
				s.git[id] = info
			}
		}
		return nil
	})
}
