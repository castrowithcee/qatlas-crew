// An unnamed space is named after the repository or folder of its first pane,
// as herdr does (src/workspace.rs, src/workspace/git/discovery.rs), Copyright
// herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package server

import (
	"cmp"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// nameSettle outlasts a script that changes folders for a moment.
const nameSettle = 2 * time.Second

// pendingName is a name a space has not taken yet.
type pendingName struct {
	name  string
	since time.Time
}

// folderTitle is the automatic name for a space in dir, empty for none.
func folderTitle(dir string) string {
	if dir == "" {
		return ""
	}
	name := ""
	if root := repoRoot(dir); root != "" {
		name = filepath.Base(root)
	} else if home, err := os.UserHomeDir(); err == nil && filepath.Clean(dir) == filepath.Clean(home) {
		name = "~"
	} else {
		name = filepath.Base(dir)
	}
	if name = cleanText(name, maxName); strings.TrimSpace(name) == "" {
		return ""
	}
	return name
}

// startName is folderTitle for a program that starts in dir, empty for that of
// the server.
func startName(dir string) string {
	wd, _ := os.Getwd()
	return folderTitle(cmp.Or(dir, wd))
}

// homePanes returns the pane that names each local space with an automatic
// name. It is called with s.mu held.
func (s *Server) homePanes() map[state.ID]*pane {
	out := map[state.ID]*pane{}
	for _, sp := range s.session.Spaces {
		if p := s.panes[sp.HomeTab().PaneIDs()[0]]; p != nil && sp.AutoName && sp.Host == "" {
			out[sp.ID] = p
		}
	}
	return out
}

// homeDirs is what is known about the folders of those panes, without asking
// the system.
func (s *Server) homeDirs() map[state.ID]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[state.ID]string{}
	for id, p := range s.homePanes() {
		out[id] = p.lastDir()
	}
	return out
}

// followNames renames spaces after the folders in dirs, once a new name has
// lasted long enough.
func (s *Server) followNames(dirs map[state.ID]string) {
	names := map[state.ID]string{}
	for id, dir := range dirs {
		names[id] = folderTitle(dir)
	}
	settle := cmp.Or(s.opts.NameSettle, nameSettle)
	_ = s.update(launch{}, func() error {
		if s.names == nil {
			s.names = map[state.ID]pendingName{}
		}
		for id := range s.names {
			if _, err := s.session.FindSpace(id); err != nil {
				delete(s.names, id)
			}
		}
		for id, name := range names {
			sp, err := s.session.FindSpace(id)
			if err != nil || !sp.AutoName || name == "" || name == sp.Name {
				delete(s.names, id)
				continue
			}
			if was := s.names[id]; was.name != name {
				s.names[id] = pendingName{name, time.Now()}
			} else if time.Since(was.since) >= settle {
				delete(s.names, id)
				_ = s.session.FollowName(id, name)
			}
		}
		return nil
	})
}

// nameNow gives a space its automatic name without waiting.
func (s *Server) nameNow(id state.ID) {
	s.mu.Lock()
	p := s.homePanes()[id]
	s.mu.Unlock()
	if p == nil {
		return
	}
	name := folderTitle(p.directory())
	_ = s.update(launch{}, func() error {
		delete(s.names, id)
		return s.session.FollowName(id, name)
	})
}
