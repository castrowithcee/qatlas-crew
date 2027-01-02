package server

import (
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/agent"
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

// watchAgent follows the agent in the pane until stop is closed. It is the
// only one that looks at programs and screens for that. While nothing is
// printed it does next to nothing.
func (p *pane) watchAgent(term pty.Terminal, stop <-chan struct{}) {
	timer := time.NewTimer(firstLook)
	defer timer.Stop()
	for {
		select {
		case <-stop:
			return
		case <-p.quit:
			return
		case <-timer.C:
		}
		p.lookAtAgent(term, time.Now())
		var wait time.Duration
		p.withAgent(func(t *agent.Tracker) { wait = t.Wait() })
		timer.Reset(wait)
	}
}

// firstLook leaves the program time to start.
const firstLook = 50 * time.Millisecond

func (p *pane) lookAtAgent(term pty.Terminal, now time.Time) {
	seq := p.outputs.Load()
	var needed bool
	p.withAgent(func(t *agent.Tracker) { needed = t.NeedsProgram(now, seq) })
	if needed {
		p.noteProgram(term, p.lookAtFront(term, now, seq))
	}
	var name string
	p.withAgent(func(t *agent.Tracker) {
		name, needed = t.Detected(), t.NeedsScreen(now, seq)
	})
	var in agent.Input
	if needed {
		in, needed = p.agentInput()
	}
	var ex agent.Explain
	if needed {
		ex = p.s.opts.Agents.Evaluate(name, in)
	}
	var ends bool
	p.withAgent(func(t *agent.Tracker) { ends = t.EndsWork(now, ex) })
	if ends {
		p.lookAtFront(term, now, seq)
	}
	p.withAgent(func(t *agent.Tracker) {
		if needed {
			t.Screen(now, seq, ex)
		} else {
			t.Confirm(now)
		}
	})
}

// lookAtFront takes a look at the program in the foreground.
func (p *pane) lookAtFront(term pty.Terminal, now time.Time, seq uint64) look {
	seen := lookAtJob(term, p.s.opts.Agents)
	front := seen.front
	p.setInfo(func(i *api.Pane) { i.Program = cleanText(shownProgram(seen.leader), maxName) })
	var missing pty.ProcessID
	p.withAgent(func(t *agent.Tracker) { missing = t.Missing(front) })
	if missing != (pty.ProcessID{}) {
		front.Process = missing
		front.Place, _ = term.Place(missing) // unknown after an error
	}
	var forget bool
	p.withAgent(func(t *agent.Tracker) { forget = t.Program(now, seq, front) })
	if front.Prompt {
		p.agentLost()
	}
	if forget {
		p.mu.Lock()
		p.signals.Forget()
		p.mu.Unlock()
	}
	return seen
}

// shownProgram is the name of p for clients. xonsh is a script of Python, and they have to know that shell: it reads
// quotes in another way than sh.
func shownProgram(p pty.Process) string {
	if !strings.HasPrefix(strings.ToLower(p.Name), "python") || len(p.Args) < 2 {
		return p.Name
	}
	args := p.Args[1:]
	for len(args) > 1 && strings.HasPrefix(args[0], "-") && args[0] != "-c" {
		args = args[1:]
	}
	script := strings.ToLower(args[0][strings.LastIndexAny(args[0], `/\\`)+1:])
	if strings.TrimSuffix(script, ".exe") == "xonsh" {
		return "xonsh"
	}
	return p.Name
}

// lookAtJob asks for the whole foreground job only if the first program is
// neither an agent nor a waiting shell.
func lookAtJob(term pty.Terminal, c *agent.Catalog) look {
	leader, err := term.Foreground()
	if err != nil {
		return look{}
	}
	seen := look{front: c.Look(leader), leader: leader}
	if seen.front.Agent == "" && !seen.front.Prompt {
		if job, err := term.ForegroundJob(); err == nil {
			seen.front, seen.alone = c.Look(job...), len(job) == 1 && job[0].ID == leader.ID
		}
	}
	return seen
}

// lookAtProgram is lookAtJob for the name of the first program.
func lookAtProgram(term pty.Terminal, c *agent.Catalog) (agent.Front, string) {
	seen := lookAtJob(term, c)
	return seen.front, seen.leader.Name
}

// withAgent runs fn on the tracker and publishes what it changed.
func (p *pane) withAgent(fn func(*agent.Tracker)) {
	p.setInfo(func(i *api.Pane) {
		fn(p.tracker)
		s := p.tracker.Status()
		if s.Agent != i.Agent {
			p.agentRuns++
			p.followName(s.Agent)
		}
		i.Agent, i.AgentStatus, p.finished = s.Agent, "", s.Finished
		if s.Agent != "" {
			i.AgentStatus = string(s.State)
		}
		p.s.telling.noteAgent(p, agentStand{
			run: p.agentRuns, agent: i.Agent, status: i.AgentStatus, resting: p.tracker.Resting(),
		})
	})
}

// agentInput returns what the rules look at: always the end of the output,
// wherever the view is scrolled to. ok is false while the program is drawing.
func (p *pane) agentInput() (in agent.Input, ok bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.emu == nil || p.held() {
		return in, false
	}
	in = agent.Input{OSCTitle: p.signals.Title, OSCProgress: p.signals.Progress}
	if p.emu.ScrollInfo().OffsetFromBottom > 0 {
		text, err := p.emu.NewText(false)
		in.Screen = text
		return in, err == nil
	}
	if !p.refresh() {
		return in, false
	}
	in.Screen = p.grid.text(p.emu.EarlierRows())
	return in, true
}

// text returns the screen from a row on as lines without trailing blanks.
func (g *grid) text(first int) string {
	var b strings.Builder
	end := 0 // of the last line that shows something
	for y := first; y < len(g.lines); y++ {
		if y > first {
			b.WriteByte('\n')
		}
		blanks := 0
		cells := g.lines[y].cells
		for x := 0; x < len(cells); x++ {
			c := &cells[x]
			if c.Text == "" || c.Text == " " {
				blanks++
			} else {
				for ; blanks > 0; blanks-- {
					b.WriteByte(' ')
				}
				b.WriteString(c.Text)
				end = b.Len()
			}
			if c.Attrs&proto.AttrWide != 0 {
				x++ // the second half of a wide character
			}
		}
	}
	return b.String()[:end]
}

var programStates = map[vt.ProgramState]agent.State{
	vt.StatusIdle: agent.Idle, vt.StatusWorking: agent.Working, vt.StatusBlocked: agent.Blocked,
}

// reported takes what the program said about itself.
func (p *pane) reported(reports []vt.ProgramStatus) {
	now := time.Now()
	for _, r := range reports {
		var self *agent.Report
		if r.State != vt.StatusClear {
			self = &agent.Report{Agent: r.App, State: programStates[r.State]}
		}
		p.withAgent(func(t *agent.Tracker) { t.SetSelf(now, self) })
	}
}

// Whether an idle agent is done depends on who asks: it is done for a client
// that has not looked at its pane since the agent came to rest. A client that
// connects later takes over what others have seen, so that it is told only
// about results nobody has looked at.

// look notes that every client has seen the panes in front of it, unless its
// terminal has lost the focus, as in herdr (active_tab_suppresses_notifications
// in src/app/actions.rs, see THIRD_PARTY_NOTICES.md). With tell, all clients
// hear about panes that are no longer done for one of them. The caller holds
// s.mu.
func (s *Server) look(tell bool) {
	for c := range s.clients {
		if c.blurred {
			continue
		}
		for _, id := range s.visible(c) {
			p := s.panes[id]
			if p == nil {
				continue // not created yet
			}
			info, finished := p.about()
			if c.seen[id] == finished {
				continue
			}
			if tell && info.AgentStatus == api.AgentIdle {
				_ = s.session.NotePane(id, state.EvPaneUpdated, 0)
			}
			c.seen[id], p.seen = finished, max(p.seen, finished)
			p.wakeAgentWaits()
		}
	}
}

// inherit lets a client that attaches start with what others have seen. The
// caller holds s.mu.
func (s *Server) inherit(c *client) {
	for id, p := range s.panes {
		c.seen[id] = p.seen
	}
}

// paneFor returns a pane as c sees it. A client that is not attached, such as a
// command, sees an agent as done until any client has looked. The caller holds
// s.mu.
func (s *Server) paneFor(c *client, p *pane) api.Pane {
	info, finished := p.about()
	seen := p.seen
	if c.attached {
		seen = c.seen[p.id]
	}
	if info.AgentStatus == api.AgentIdle && finished > seen {
		info.AgentStatus = api.AgentDone
	}
	info.PassRight, info.Reported = p.passRight, p.scriptReport(info.Agent)
	return info
}

// agentStatus returns the most urgent status among the agents of some tabs, ""
// without any. The caller holds s.mu.
func (s *Server) agentStatus(c *client, tabs ...*state.Tab) (most string) {
	for _, t := range tabs {
		if p := s.panes[t.Pane.ID]; p != nil {
			most = api.MoreUrgent(most, s.paneFor(c, p).AgentStatus)
		}
	}
	return most
}
