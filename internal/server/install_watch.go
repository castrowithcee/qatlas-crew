package server

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/agent/integration"
	"github.com/castrowithcee/qatlas-crew/internal/api"
)

const installPoll = 200 * time.Millisecond

// watchInstall waits for the exit code of the command, or the end of its tab, then looks for the program again.
func (s *Server) watchInstall(run *installRun, p *pane, token string) {
	defer s.paneWork.Done()
	defer close(run.done)
	defer s.guard("agent installation")
	defer func() { _ = os.RemoveAll(filepath.Dir(token)) }()
	var closed <-chan struct{}
	if p != nil {
		closed = p.quit
	}
	tick := time.NewTicker(installPoll)
	defer tick.Stop()
	for {
		code, ended := exitFile(token + ".code")
		if !ended {
			select {
			case <-s.quit:
				return
			case <-closed:
				if code, ended = exitFile(token + ".code"); !ended {
					s.endInstall(run, nil, "the tab was closed before the command ended")
					return
				}
			case <-tick.C:
				continue
			}
		}
		s.endInstall(run, &code, "")
		return
	}
}

// exitFile reads the exit code, false until the whole line is there.
func exitFile(path string) (int, bool) {
	data, err := os.ReadFile(path)
	line, whole := strings.CutSuffix(string(data), "\n")
	if err != nil || !whole {
		return 0, false
	}
	code, err := strconv.Atoi(strings.TrimSpace(line))
	return code, err == nil
}

func (s *Server) endInstall(run *installRun, code *int, problem string) {
	e := s.agentEnv()
	statuses := integration.Statuses(e)
	s.installs.mu.Lock()
	defer s.installs.mu.Unlock()
	st := &run.state
	st.Running, st.ExitCode = false, code
	st.Found = s.agentFound(e, statuses, st.ID)
	switch {
	case st.Found:
		problem = ""
	case problem != "":
	case *code != 0:
		problem = "the command failed with exit code " + strconv.Itoa(*code)
	default:
		problem = "the program was not found after the command"
	}
	st.Problem = problem
	for _, i := range statuses {
		if i.ID == st.ID && i.State == integration.Available {
			st.Integration = true
		}
	}
}

// agentInstallRead waits a little for an installation that runs, so that whoever follows it needs no timer.
func (c *client) agentInstallRead(p api.AgentInstallRef) (any, error) {
	id, _ := c.s.opts.Agents.Program(p.ID, "")
	run, done, ok := c.s.installs.get(id)
	if !ok {
		return nil, invalid("this server has not installed this agent")
	}
	if !run.Running {
		return run, nil
	}
	return deferred(func() (any, error) {
		ctx, cancel := context.WithTimeout(context.Background(), jobPace)
		defer cancel()
		select {
		case <-done:
		case <-ctx.Done():
		}
		run, _, _ = c.s.installs.get(id)
		return run, nil
	}), nil
}
