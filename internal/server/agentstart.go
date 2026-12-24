// Starting an agent in the shell of a pane follows herdr (src/app/agents.rs,
// src/cli/agent.rs), Copyright herdr contributors, licensed under the Apache
// License 2.0. See THIRD_PARTY_NOTICES.md.

package server

import (
	"errors"
	"fmt"
	"runtime"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/agent"
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

const (
	agentStartTime    = 30 * time.Second
	maxAgentStartTime = 5 * time.Minute
	// shellTime is how long a shell may take until it waits for a command, such
	// as with its start files, apart from the start of its program.
	shellTime = 2 * time.Second
	startPoll = 100 * time.Millisecond
)

var (
	errNoShell      = errors.New("the pane has no shell that waits for a command")
	errOtherAgent   = errors.New("another agent has started")
	errAgentBlocked = errors.New("the agent asks something and needs an answer first")
)

func init() {
	methods[api.MethodAgentStart] = handle((*client).agentStart)
	errorCodes = append(errorCodes, []struct {
		err  error
		code string
	}{{errNoShell, api.CodePaneBusy}, {errOtherAgent, api.CodeAgentKind}, {errAgentBlocked, api.CodeAgentBlocked}}...)
}

// agentLaunch is one start of an agent.
type agentLaunch struct {
	s    *Server
	pane *pane
	name string
	kind string
	argv []string
	end  time.Time
}

func (c *client) agentStart(p api.AgentStart) (any, error) {
	kind, program := c.s.opts.Agents.Program(p.Kind, runtime.GOOS)
	limit := time.Duration(p.TimeoutMS) * time.Millisecond
	switch {
	case kind == "":
		return nil, invalid("unknown kind of agent")
	case p.TimeoutMS < 0 || p.TimeoutMS > maxAgentStartTime.Milliseconds():
		return nil, invalid("the timeout is at most %s", maxAgentStartTime)
	case limit == 0:
		limit = agentStartTime
	}
	l := &agentLaunch{
		s: c.s, name: p.Name, kind: kind, argv: append([]string{program}, p.Args...), end: time.Now().Add(limit),
	}
	if err := state.CheckAgentName(p.Name); err != nil {
		return nil, err
	}
	if err := checkLaunch(api.Launch{Command: l.argv}); err != nil {
		return nil, err
	}
	if _, err := shellCommand(l.argv, "sh", runtime.GOOS); err != nil { // before anything happens
		return nil, err
	}
	if l.pane = c.s.pane(p.Pane); l.pane == nil {
		return nil, fmt.Errorf("%w: pane %q", state.ErrNotFound, truncate(string(p.Pane), 64))
	}
	return c.promptLater(func() (any, error) {
		l.pane.noteEnd()
		if err := l.reserve(); err != nil {
			return nil, err
		}
		if err := l.run(); err != nil {
			l.release()
			return nil, err
		}
		return c.agentGet(api.AgentTarget{Target: string(p.Pane)})
	})
}

// reserve takes the name for the agent to come.
func (l *agentLaunch) reserve() error {
	return l.s.update(launch{}, func() error {
		if l.s.panes[l.pane.id] != l.pane {
			return errNotRunning
		}
		l.pane.infoMu.Lock()
		starting := l.pane.naming.starting
		l.pane.infoMu.Unlock()
		if starting {
			return fmt.Errorf("%w: another agent is starting there", errNoShell)
		}
		l.s.dropOldName(l.pane.id)
		if have := l.s.session.AgentPane(l.name); have == l.pane.id {
			return fmt.Errorf("%w: %s runs there already", errNameTaken, l.name)
		}
		_, t, err := l.s.session.FindPane(l.pane.id)
		if err != nil {
			return err
		}
		if t.Pane(l.pane.id).AgentName != "" {
			return errNoShell // its agent is there
		}
		if err := l.s.nameAgent(l.pane.id, l.name); err != nil {
			return err
		}
		l.pane.setNaming(naming{starting: true})
		return nil
	})
}

// release frees the name of a start that failed, unless the agent keeps it.
func (l *agentLaunch) release() {
	l.pane.infoMu.Lock()
	if l.pane.naming.starting {
		l.pane.naming = naming{}
	}
	l.pane.infoMu.Unlock()
	_ = l.s.update(launch{}, func() error {
		if l.s.panes[l.pane.id] == l.pane {
			l.s.dropOldName(l.pane.id)
		}
		return nil
	})
}

func (l *agentLaunch) run() error {
	if err := l.typeCommand(); err != nil {
		return err
	}
	var seen uint64
	for {
		if term, _ := l.pane.terminal(); term != nil && seen == 0 { // it need not print anything to be found
			l.pane.lookAtFront(term, time.Now(), l.pane.outputs.Load())
		}
		done, err := l.look(&seen)
		if done || err != nil {
			return err
		}
		if err := l.pause(); err != nil {
			return err
		}
	}
}

// pause waits for the next look, until the time is up.
func (l *agentLaunch) pause() error {
	if !time.Now().Before(l.end) {
		return errTimeout
	}
	select {
	case <-l.pane.quit:
		return errPaneEnded
	case <-time.After(startPoll):
		return nil
	}
}

// look decides whether the agent is ready, and then binds the name to it. seen
// is the run of the agent once it was found.
func (l *agentLaunch) look(seen *uint64) (ready bool, err error) {
	p := l.pane
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	switch found := p.info.Agent; {
	case found == "" || *seen != 0 && *seen != p.agentRuns:
		if *seen != 0 {
			return false, fmt.Errorf("%w: it did not get ready", errAgentEnded)
		}
		return false, nil
	case found == agent.OtherAgent: // the program is not known yet
		return false, nil
	case found != l.kind:
		return false, fmt.Errorf("%w: %s, not %s", errOtherAgent, found, l.kind)
	}
	*seen = p.agentRuns
	if p.tracker.Detected() != "" && !p.tracker.Running(l.kind) {
		return false, nil // it has just ended and still looks idle
	}
	switch p.info.AgentStatus {
	case api.AgentIdle:
		p.naming = naming{run: p.agentRuns}
		return true, nil
	case api.AgentBlocked: // such as whether to trust the folder
		p.naming = naming{run: p.agentRuns}
		return false, fmt.Errorf("%w. It has started and is named %s", errAgentBlocked, l.name)
	}
	return false, nil
}

// typeCommand waits for the shell and gives it the command. Nobody else can
// type in between.
func (l *agentLaunch) typeCommand() error {
	var since time.Time // the program of the pane has been running
	for {
		shell, err := l.pane.waitingShell()
		if err != nil {
			return err
		}
		if shell != "" {
			if done, err := l.typeInto(); done || err != nil {
				return err
			}
		}
		if _, running := l.pane.terminal(); running && since.IsZero() {
			since = time.Now()
		}
		if !since.IsZero() && time.Since(since) >= orDefault(l.s.opts.AgentTimes.Shell, shellTime) {
			return errNoShell
		}
		if err := l.pause(); err != nil {
			return err
		}
	}
}

func (l *agentLaunch) typeInto() (done bool, err error) {
	t, err := l.pane.openPrompt(nil)
	if err != nil {
		return false, err
	}
	defer t.close()
	shell, err := l.pane.waitingShell()
	if shell == "" || err != nil {
		return false, err
	}
	line, err := shellCommand(l.argv, shell, runtime.GOOS)
	if err != nil {
		return false, err
	}
	var paste, enter []byte
	err = l.pane.withEmulator(func(emu *vt.Emulator) error {
		follow(emu)
		paste, enter, err = emu.EncodeSubmit(line, inputTarget())
		return err
	})
	if err != nil {
		return false, err
	}
	l.pane.markSent()
	l.pane.inMu.Lock()
	defer l.pane.inMu.Unlock()
	if !t.claim.valid() {
		return false, errPromptTime
	}
	return true, l.pane.write(slices.Concat(paste, enter))
}

// terminal returns the terminal of the pane, and whether its start is over.
func (p *pane) terminal() (term pty.Terminal, started bool) {
	p.inMu.Lock()
	defer p.inMu.Unlock()
	return p.term, p.ready
}

// waitingShell returns the name of the shell in the pane that waits for a
// command, "" if none does, or not yet.
func (p *pane) waitingShell() (string, error) {
	term, started := p.terminal()
	switch {
	case term == nil && started:
		return "", errNotRunning
	case term == nil:
		return "", nil
	}
	shell := p.shellInFront(term)
	if info, _ := p.about(); info.Agent != "" { // it has just ended, or is stopped behind the shell
		return "", nil
	}
	return shell, nil
}

// shellInFront returns the name of the shell that waits in the foreground, ""
// for none.
func (p *pane) shellInFront(term pty.Terminal) string {
	job, err := term.ForegroundJob()
	if err != nil || !p.s.opts.Agents.Look(job...).Prompt {
		return ""
	}
	return job[0].Name
}

// noteEnd lets an agent that has just ended go at once, with its name, so that
// a script can start the next one.
func (p *pane) noteEnd() {
	term, _ := p.terminal()
	if term == nil || p.shellInFront(term) == "" {
		return
	}
	for range 2 { // the first look only ends its work
		p.lookAtFront(term, time.Now(), p.outputs.Load())
	}
}
