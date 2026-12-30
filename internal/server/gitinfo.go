// Reading the repository of a space only while somebody can see it follows
// herdr (src/app/git_refresh.rs), Copyright herdr contributors, licensed under
// the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package server

import (
	"context"
	"maps"
	"path/filepath"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	// gitEvery is the pause between two looks, short enough that a change shows within three seconds.
	gitEvery = 2500 * time.Millisecond
	// gitGap is the least time between two looks, however often one is asked for.
	gitGap      = 500 * time.Millisecond
	gitTimeout  = 5 * time.Second
	gitParallel = 4
)

// gitStand is how a directory stands: repo in a repository, folder with
// repositories in it, and the zero value without git.
type gitStand struct {
	repo   api.Git
	folder api.GitFolder
}

// paneStand is the stand of the tab a client is at.
type paneStand struct {
	pane  state.ID // state.Tab.Key
	dir   string
	stand gitStand
}

func (p paneStand) wire() *api.PaneGit {
	out := &api.PaneGit{Pane: p.pane, Dir: p.dir}
	if p.stand.repo != (api.Git{}) {
		out.Git = &p.stand.repo
	}
	if p.stand.folder != (api.GitFolder{}) {
		out.Folder = &p.stand.folder
	}
	return out
}

// watchGit keeps what is known about the repositories of the spaces and of the
// focused panes current until the stop. Without an attached client it sleeps
// until one attaches.
func (s *Server) watchGit() {
	defer s.paneWork.Done()
	defer s.guard("git")
	ctx, cancel := context.WithCancel(context.Background())
	var folders sync.WaitGroup
	defer folders.Wait()
	defer cancel()
	go func() {
		<-s.quit
		cancel()
	}()
	folders.Add(1)
	go func() {
		defer folders.Done()
		s.watchFolders(ctx)
	}()
	timer := time.NewTimer(gitEvery)
	defer timer.Stop()
	known := map[string]*git.Counter{}
	defer closeCounters(known)
	var looked time.Time
	for {
		select {
		case <-s.quit:
			return
		case <-s.gitWake:
			if wait := gitGap - time.Since(looked); wait > 0 {
				timer.Reset(wait)
				continue
			}
		case <-timer.C:
		}
		looked = time.Now()
		if s.lookAtGit(ctx, known) {
			timer.Reset(gitEvery)
		}
	}
}

// lookAtGit reads once what somebody looks at. It reports false without an
// attached client.
func (s *Server) lookAtGit(ctx context.Context, known map[string]*git.Counter) bool {
	spaces, panes, watched := s.gitTargets()
	if !watched {
		s.folders.want(nil)
		closeCounters(known)
		return false
	}
	read, plain := s.readGit(ctx, spaces, panes, known)
	s.folders.want(plain)
	s.noteGit(spaces, read)
	s.notePaneGit(panes, read)
	s.followNames(spaces)
	return true
}

func (s *Server) watched() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.attachedClients()
}

// attachedClients is called with s.mu held.
func (s *Server) attachedClients() bool {
	for c := range s.clients {
		if c.attached {
			return true
		}
	}
	return false
}

// gitTargets returns the directory of each local space and of the tab in view of
// each client in the foreground. watched is false without an attached one.
func (s *Server) gitTargets() (spaces map[state.ID]string, panes map[*client]paneStand, watched bool) {
	first := map[state.ID]folder{}
	type tab struct {
		key state.ID
		folder
	}
	focused := map[*client]tab{}
	s.mu.Lock()
	watched = s.attachedClients()
	for _, sp := range s.session.Spaces {
		if home := s.folderOf(sp.HomeTab()); watched && home.known() && sp.Host == "" {
			first[sp.ID] = home
		}
	}
	for c := range s.clients {
		v, err := s.session.View(c.id)
		if !c.inFront() || err != nil {
			continue
		}
		if sp, t, err := s.session.FindTab(v.Tab); err == nil && sp.Host == "" && s.folderOf(t).known() {
			focused[c] = tab{t.Key(), s.folderOf(t)}
		}
	}
	s.mu.Unlock()
	spaces, panes = map[state.ID]string{}, map[*client]paneStand{}
	for id, home := range first {
		spaces[id] = home.read()
	}
	for c, t := range focused {
		panes[c] = paneStand{pane: t.key, dir: t.read()}
	}
	return spaces, panes, watched
}

// readGit asks once for each repository. A directory that could not be read,
// or whose folder is not summed up yet, is left out. plain are the directories
// outside of every repository. known holds the counters from one call to the
// next.
func (s *Server) readGit(ctx context.Context, spaces map[state.ID]string, panes map[*client]paneStand,
	known map[string]*git.Counter,
) (read map[string]gitStand, plain map[string]bool) {
	roots := map[string]string{} // by directory
	for _, dir := range spaces {
		roots[dir] = ""
	}
	for _, p := range panes {
		roots[p.dir] = ""
	}
	read, plain = map[string]gitStand{}, map[string]bool{}
	before := maps.Clone(known)
	clear(known)
	for dir := range roots {
		root := repoRoot(dir)
		switch {
		case root != "":
			roots[dir] = root
			if known[root] = before[root]; known[root] == nil {
				known[root] = git.NewCounter(githost.Local, githost.Path(root))
			}
		case !validDir(dir):
			read[dir] = gitStand{}
		default:
			plain[dir] = true
			if sum, ok := s.folders.get(dir); ok {
				read[dir] = gitStand{folder: sum}
			}
		}
	}
	for root := range known {
		delete(before, root)
	}
	closeCounters(before)
	repos := s.readRepos(ctx, known)
	for dir, root := range roots {
		if info, ok := repos[root]; ok {
			read[dir] = gitStand{repo: info}
		}
	}
	return read, plain
}

func closeCounters(known map[string]*git.Counter) {
	for root, counter := range known {
		counter.Close()
		delete(known, root)
	}
}

// readRepos reads the repositories side by side, as far as there are slots.
func (s *Server) readRepos(ctx context.Context, known map[string]*git.Counter) map[string]api.Git {
	var mu sync.Mutex
	var work sync.WaitGroup
	out := map[string]api.Git{}
	for root, counter := range known {
		s.gitSlots <- struct{}{}
		work.Add(1)
		go func() {
			defer work.Done()
			defer func() { <-s.gitSlots }()
			defer s.guard("git")
			if info, ok := gitInfo(ctx, counter); ok {
				mu.Lock()
				defer mu.Unlock()
				out[root] = info
			}
		}()
	}
	work.Wait()
	return out
}

func gitInfo(ctx context.Context, counter *git.Counter) (api.Git, bool) {
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	r, err := counter.Read(ctx)
	if err != nil {
		return api.Git{}, false
	}
	return api.Git{
		Branch: cleanText(r.Branch, maxName), Detached: r.Detached, Upstream: r.Upstream, Ahead: r.Ahead,
		Behind: r.Behind, Files: r.Files, Added: r.Added, Removed: r.Removed,
	}, true
}

// repoRoot returns the root of the working tree dir is in, empty for none. No
// git runs for a directory outside of every repository.
func repoRoot(dir string) string {
	if !validDir(dir) {
		return ""
	}
	for dir = filepath.Clean(dir); !githost.IsRoot(dir); dir = filepath.Dir(dir) {
		if dir == filepath.Dir(dir) {
			return ""
		}
	}
	return dir
}

// noteGit keeps what was read for the spaces and tells the clients about
// changes.
func (s *Server) noteGit(dirs map[state.ID]string, read map[string]gitStand) {
	_ = s.update(launch{}, func() error {
		s.dropClosedGit()
		for id, dir := range dirs {
			now, ok := read[dir]
			if !ok || (gitStand{s.git[id], s.gitFolders[id]}) == now || s.session.NoteSpace(id) != nil {
				continue
			}
			delete(s.git, id)
			delete(s.gitFolders, id)
			if now.repo != (api.Git{}) {
				s.git[id] = now.repo
			}
			if now.folder != (api.GitFolder{}) {
				s.gitFolders[id] = now.folder
			}
		}
		return nil
	})
}

// dropClosedGit is called with s.mu held.
func (s *Server) dropClosedGit() {
	for id := range s.git {
		if _, err := s.session.FindSpace(id); err != nil {
			delete(s.git, id)
		}
	}
	for id := range s.gitFolders {
		if _, err := s.session.FindSpace(id); err != nil {
			delete(s.gitFolders, id)
		}
	}
}

// notePaneGit keeps what was read for the focused panes and wakes the clients
// it is news for.
func (s *Server) notePaneGit(panes map[*client]paneStand, read map[string]gitStand) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for c, p := range panes {
		now, ok := read[p.dir]
		if !ok || !c.inFront() {
			continue
		}
		if p.stand = now; p != c.paneGit {
			c.paneGit, c.paneGitDue = p, true
			poke(c.wake)
		}
	}
}
