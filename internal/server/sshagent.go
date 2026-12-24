package server

import (
	"net"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// The stable path for the SSH agent and what it may point to follow herdr
// (Apache-2.0, see THIRD_PARTY_NOTICES.md). The variables of the display follow
// the update-environment of tmux.

const (
	sshAuthSock  = "SSH_AUTH_SOCK"
	agentTimeout = time.Second
	// maxLinks bounds the walk along a chain of links.
	maxLinks = 16
	// maxClientValue bounds a variable that a client tells.
	maxClientValue = 4096
)

// sshAgent is what the attached clients know about the surroundings of the
// person: the link to their SSH agent and the variables of their display.
type sshAgent struct {
	log func(error) // gets why the link could not be set

	mu      sync.Mutex
	link    string        // the stable path, empty for none
	agents  []clientAgent // of the attached clients, the one that came to the foreground last at the end
	display []string      // for new panes, empty until a client has told
}

type clientAgent struct {
	client state.ClientID
	path   string
	behind bool // the client is in the background
}

// openSSHAgent starts with the agent of the environment of the server, which
// git and the programs it runs itself find at the link from now on.
func (s *Server) openSSHAgent() {
	a := &s.ssh
	a.link = s.opts.AgentLink
	a.log = func(err error) { s.log.Warn("cannot set the link to the SSH agent", "err", cause(err)) }
	if a.link == "" {
		return
	}
	if inherited := os.Getenv(sshAuthSock); a.usable(inherited) {
		a.point(inherited)
	}
	if err := os.Setenv(sshAuthSock, a.link); err != nil {
		a.log(err)
	}
}

// attach takes over what a client tells that connects or comes to the foreground.
func (a *sshAgent) attach(id state.ClientID, env api.ClientEnv) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.display = []string{displayEntry("DISPLAY", env.Display), displayEntry("WAYLAND_DISPLAY", env.WaylandDisplay)}
	if a.link == "" {
		return
	}
	a.drop(id)
	a.agents = append(a.agents, clientAgent{client: id, path: env.SSHAuthSock})
	if a.usable(env.SSHAuthSock) {
		a.point(env.SSHAuthSock)
		return
	}
	a.repair()
}

// behind notes that a client went into the background. The link stays where it
// is, but leads to that agent no more once it was elsewhere.
func (a *sshAgent) behind(id state.ClientID) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.agents {
		if a.agents[i].client == id {
			a.agents[i].behind = true
		}
	}
}

// leave forgets a client. Its agent may have gone with it.
func (a *sshAgent) leave(id state.ClientID) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.drop(id) {
		a.repair()
	}
}

func (a *sshAgent) drop(id state.ClientID) bool {
	n := len(a.agents)
	a.agents = slices.DeleteFunc(a.agents, func(c clientAgent) bool { return c.client == id })
	return len(a.agents) < n
}

// repair keeps the agent the link has while it answers, else takes that of the
// client in the foreground that came there last and has one.
func (a *sshAgent) repair() {
	if a.link == "" {
		return
	}
	if current, err := os.Readlink(a.link); err == nil && a.usable(current) {
		return
	}
	for _, c := range slices.Backward(a.agents) {
		if !c.behind && a.usable(c.path) {
			a.point(c.path)
			return
		}
	}
}

// usable reports whether path is a socket of this user that answers and does
// not lead back to the link.
func (a *sshAgent) usable(path string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	for next, i := filepath.Clean(path), 0; ; i++ {
		if next == a.link || i == maxLinks {
			return false
		}
		target, err := os.Readlink(next)
		if err != nil {
			break
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(next), target)
		}
		next = target
	}
	if !ownSocket(path, os.Geteuid()) {
		return false
	}
	c, err := net.DialTimeout("unix", path, agentTimeout)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

// point lets the link lead to target, in one step for whoever uses it.
func (a *sshAgent) point(target string) {
	if current, err := os.Readlink(a.link); err == nil && current == target {
		return
	}
	next := a.link + ".new"
	_ = os.Remove(next) // left by a server that was killed
	err := os.Symlink(target, next)
	if err == nil {
		err = os.Rename(next, a.link)
	}
	if err != nil {
		a.log(err)
	}
}

// remove deletes the link once no program uses it any more, and keeps the
// clients that are disconnected afterwards from setting it again.
func (a *sshAgent) remove() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.link != "" {
		_ = os.Remove(a.link)
		a.link = ""
	}
}

// entries are what new panes get, in the form of pty.Options.Env. The link is
// set also before any client brought an agent, so that a program started now
// reaches the one that comes later.
func (a *sshAgent) entries() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := slices.Clone(a.display)
	if a.link != "" {
		out = append(out, sshAuthSock+"="+a.link)
	}
	return out
}

// displayEntry sets the variable, or removes it if the client lacks it.
func displayEntry(name, value string) string {
	if value == "" {
		return name
	}
	return name + "=" + value
}
