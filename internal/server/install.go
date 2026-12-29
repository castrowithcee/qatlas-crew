package server

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/agent"
	"github.com/castrowithcee/qatlas-crew/internal/agent/integration"
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/sentinel"
)

const nodeProbeTime = 10 * time.Second

func init() {
	methods[api.MethodAgentInstallList] = handle((*client).agentInstallList)
	methods[api.MethodAgentInstallRun] = handle((*client).agentInstallRun)
	methods[api.MethodAgentInstallRead] = handle((*client).agentInstallRead)
}

// agentInstalls are the installations of a server, the last one of each agent. The zero value is ready.
type agentInstalls struct {
	mu   sync.Mutex
	runs map[string]*installRun
}

type installRun struct {
	state api.AgentInstallRun
	done  chan struct{}
}

func (a *agentInstalls) get(id string) (api.AgentInstallRun, chan struct{}, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	r, ok := a.runs[id]
	if !ok {
		return api.AgentInstallRun{}, nil, false
	}
	return r.state, r.done, true
}

// installMachine is what decides how the ways run here.
func (s *Server) installMachine(e integration.Env) agent.Machine {
	m := agent.Machine{GOOS: e.GOOS, Prefix: s.npmPrefix(e)}
	l, err := s.sentinelLayout(e)
	if err == nil {
		m.Own = probeNode(sentinel.DownloadedNode(l))
		// A Node.js of Crew in the PATH of the server is not that of the system.
		var path []string
		for _, dir := range filepath.SplitList(e.Vars["PATH"]) {
			if !strings.HasPrefix(dir, l.Tools()+string(filepath.Separator)) {
				path = append(path, dir)
			}
		}
		e = integration.Env{GOOS: e.GOOS, Home: e.Home,
			Vars: map[string]string{"PATH": strings.Join(path, string(os.PathListSeparator))}}
	}
	m.System = probeNode(integration.FindProgram(e, "node"))
	m.NPM = integration.FindProgram(e, "npm") != ""
	m.Winget = integration.FindProgram(e, "winget") != ""
	return m
}

// probeNode reads the version of the Node.js at path, empty if it does not run.
func probeNode(path string) agent.NodeAt {
	if path == "" {
		return agent.NodeAt{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), nodeProbeTime)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--version")
	cmd.WaitDelay = 100 * time.Millisecond
	out, err := cmd.Output()
	if err != nil {
		return agent.NodeAt{}
	}
	return agent.NodeAt{Path: path, Version: strings.TrimSpace(string(out))}
}

// agentFound reports whether the agent is on the machine, as its integration looks for it where it has one.
func (s *Server) agentFound(e integration.Env, statuses []integration.Status, id string) bool {
	for _, st := range statuses {
		if st.ID == id && st.Found {
			return true
		}
	}
	_, program := s.opts.Agents.Program(id, e.GOOS)
	return integration.FindProgram(e, program) != ""
}

func (s *Server) agentInstall(e integration.Env, m agent.Machine, id string) api.AgentInstall {
	guide, way := s.opts.Agents.InstallWay(id, e.GOOS)
	plan := way.Plan(m)
	return api.AgentInstall{ID: id, Name: agent.DisplayName(id), Guide: guide, Source: way.Source,
		Command: plan.Command, Shell: plan.Shell, Runtime: way.Runtime, MinVersion: way.MinVersion, Root: way.Root,
		Blocked: plan.Blocked, NeedsNode: plan.NeedsNode}
}

func (c *client) agentInstallList(none) (any, error) {
	return c.onAgentFiles(func(e integration.Env) (any, error) {
		host, _ := os.Hostname()
		out := api.AgentInstalls{Machine: host, Agents: []api.AgentInstall{}}
		m, statuses := c.s.installMachine(c.s.serverEnv()), integration.Statuses(e)
		for _, id := range c.s.opts.Agents.Kinds() {
			a := c.s.agentInstall(e, m, id)
			a.Found = c.s.agentFound(e, statuses, id)
			if run, _, ok := c.s.installs.get(id); ok {
				a.Run = &run
			}
			if a.NeedsNode && !a.Found && out.Node == nil {
				out.Node = c.s.nodeOffer(e)
			}
			out.Agents = append(out.Agents, a)
		}
		return out, nil
	})
}

func (s *Server) nodeOffer(e integration.Env) *api.SentinelRelease {
	l, err := s.sentinelLayout(e)
	if err != nil {
		return nil
	}
	o, ok := sentinel.NodeOffer(l)
	if !ok {
		return nil
	}
	return &api.SentinelRelease{Version: o.Version, URL: o.URL, Size: o.Size, Dir: sentinel.ShortDir(o.Dir, e.Home)}
}

// agentInstallRun starts the command of the list, and only if it is the one the caller agreed to.
func (c *client) agentInstallRun(p api.AgentInstallConsent) (any, error) {
	return c.onAgentFiles(func(e integration.Env) (any, error) {
		id, _ := c.s.opts.Agents.Program(p.ID, e.GOOS)
		if id == "" {
			return nil, invalid("unknown kind of agent")
		}
		a := c.s.agentInstall(e, c.s.installMachine(c.s.serverEnv()), id)
		switch {
		case a.Blocked != "":
			return nil, invalid("%s", a.Blocked)
		case p.Command != a.Command:
			return nil, invalid("the command is not the one that would run, list the installations again")
		}
		if run, _, ok := c.s.installs.get(id); ok && run.Running {
			return run, nil
		}
		return c.startInstall(e, a, p)
	})
}

func (c *client) startInstall(e integration.Env, a api.AgentInstall, p api.AgentInstallConsent) (any, error) {
	dir, err := os.MkdirTemp("", "qcrew-install-")
	if err != nil {
		return nil, refusal{err}
	}
	token := filepath.Join(dir, "run")
	if err := os.WriteFile(token, nil, 0o600); err != nil {
		_ = os.RemoveAll(dir)
		return nil, refusal{err}
	}
	res, err := c.installTab(p, "Install "+a.Name,
		api.Launch{Command: installCommand(a.Shell, a.Command, token), Dir: e.Home})
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	made := res.(api.Created)
	run := &installRun{done: make(chan struct{}), state: api.AgentInstallRun{
		ID: a.ID, Space: made.Space, Tab: made.Tab, Pane: made.Pane, Running: true}}
	s := c.s
	s.installs.mu.Lock()
	if s.installs.runs == nil {
		s.installs.runs = map[string]*installRun{}
	}
	s.installs.runs[a.ID] = run
	s.installs.mu.Unlock()
	state := run.state
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.stopping {
		s.paneWork.Add(1)
		go s.watchInstall(run, s.panes[made.Pane], token)
	}
	return state, nil
}

// installTab is a new tab, in a new space if the session has none yet.
func (c *client) installTab(p api.AgentInstallConsent, name string, l api.Launch) (any, error) {
	if p.Space == "" && c.lastSpace() == "" {
		return c.spaceCreate(api.SpaceCreate{Focus: p.Focus, Launch: l})
	}
	return c.tabCreate(api.TabCreate{Name: name, Space: p.Space, Focus: p.Focus, Launch: l})
}

// installCommand runs command visibly and then leaves a shell, so that the tab stays. The token lets it run once:
// a pane that starts its program again, such as after a restart, only gets the shell. The exit code goes into
// the file beside the token.
func installCommand(shell, command, token string) []string {
	if shell != "powershell" {
		const script = `if rm -- "$2" 2>/dev/null; then
  trap : INT
  printf '$ %s\n' "$1"
  /bin/sh -c "$1"
  code=$?
  printf '%s\n' "$code" >"$2.code"
  printf '\nThe command ended with exit code %s.\n' "$code"
  trap - INT
fi
exec "${SHELL:-/bin/sh}"`
		return []string{"/bin/sh", "-c", script, "qcrew-install", command, token}
	}
	quote := func(s string) string {
		q, _ := quotePath(s, quotePowerShell)
		return q
	}
	// A shell of its own, so that an installer that exits does not close the tab.
	script := "if (Test-Path -LiteralPath " + quote(token) + ") {\n" +
		"Remove-Item -LiteralPath " + quote(token) + "\n" +
		"Write-Host " + quote("PS> "+command) + "\n" +
		"powershell.exe -NoLogo -NoProfile -EncodedCommand " + encodedScript(command) + "\n" +
		"$code = $LASTEXITCODE\n" +
		"[IO.File]::WriteAllText(" + quote(token+".code") + ", \"$code`n\")\n" +
		"Write-Host \"`nThe command ended with exit code $code.\"\n}"
	return []string{"powershell.exe", "-NoLogo", "-NoExit", "-EncodedCommand", encodedScript(script)}
}
