package server

import (
	"errors"
	"runtime"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/agent"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// Which agents continue and the pause between their starts follow herdr
// (src/persist/restore.rs and src/app/agent_resume.rs, Apache-2.0, see
// THIRD_PARTY_NOTICES.md).

// errClosed ends the start of a pane that was closed while it waited its turn.
var errClosed = errors.New("the pane was closed")

// restart is what holds for all panes that are restored together.
type restart struct {
	programs, agents bool
	gap              time.Duration   // between the starts of two agents
	resumed          map[string]bool // the conversations a pane continues
}

// restartSettings reads the settings. While one cannot be read nothing starts
// by it: it may be off.
func (s *Server) restartSettings() *restart {
	f := config.File{Config: config.Default()}
	if s.opts.ConfigFile != "" {
		f = config.ReadFile(s.opts.ConfigFile)
	}
	return &restart{
		programs: f.Config.RestartPrograms && !f.Unknown(restartSetting),
		agents:   f.Config.Resume.ResumeAgents && !f.Unknown("resume_agents"),
		gap:      time.Duration(f.Config.Resume.ResumeAgentsDelay) * time.Millisecond,
		resumed:  map[string]bool{},
	}
}

// agent is what continues the conversation of a saved pane. Only the first pane
// with a conversation does.
func (r *restart) agent(was state.SavedPane) typing {
	command := agent.ResumeCommand(was.Session, runtime.GOOS)
	if !r.agents || command == nil {
		return typing{}
	}
	key := was.Session.Source + "\x00" + strings.Join(command, "\x00")
	if len(was.Session.Resume) > 0 { // such as --continue, which depends on the folder
		key += "\x00" + was.Dir
	}
	if r.resumed[key] {
		return typing{agent: true}
	}
	r.resumed[key] = true
	return typing{command: command, enter: !was.Env, agent: true}
}

// waitTurn waits until no other agent has started within the pause, and returns
// what ends the turn once this one has.
func (p *pane) waitTurn() (done func(), err error) {
	if t := p.launch.was.typing; !t.agent || len(t.command) == 0 {
		return func() {}, nil
	}
	gate, gap := p.s.resumeGate, p.s.resumeGap
	select {
	case gate <- struct{}{}:
	case <-p.quit:
		return nil, errClosed
	}
	return func() { time.AfterFunc(gap, func() { <-gate }) }, nil
}

// savedSession is the session the state keeps of the pane, also shortly after
// its agent has ended, as saved does for programs.
func (p *pane) savedSession(stopping, signalled bool) *state.AgentSession {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	if s := p.tracker.Session(); s != nil {
		return s
	}
	ended, at := p.tracker.EndedSession()
	if !signalled && (stopping || time.Since(at) >= settle) {
		p.tracker.ForgetEnded()
		return nil
	}
	return ended
}
