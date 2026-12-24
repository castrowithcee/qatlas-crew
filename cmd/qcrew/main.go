// Command qcrew is Qatlas Crew.
package main

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/agent"
	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/cli"
	"github.com/castrowithcee/qatlas-crew/internal/release"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

const usage = `qcrew - agentic work in the terminal

Usage:
  qcrew                      open the default session in this terminal
  qcrew session COMMAND      list, attach, restart, stop or delete sessions that run in the background
  qcrew --remote TARGET      open a session on another machine through ssh
  qcrew machine COMMAND      list, add, check, rename, enable, disable or remove saved machines
  qcrew update               install the newest release, the programs in running sessions go on
  qcrew version              print the version
  qcrew agent explain AGENT  show which detection rule matches a screen from stdin
  qcrew space COMMAND        list, create, focus, rename, move or close spaces
  qcrew tab COMMAND          list, create, focus, rename, move or close tabs
  qcrew pane COMMAND         work with panes, send them keys and wait for output
  qcrew worktree COMMAND     list, create, open or remove the worktrees of a repository
  qcrew integration COMMAND  list, install or remove the integrations of Claude Code and Codex
  qcrew events               print the events of a session as JSON lines
  qcrew api                  print the methods of the server with their JSON Schemas
  qcrew help [COMMAND]       print this help or that of a command
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		args = []string{"session", "attach"}
	}
	switch cmd := args[0]; cmd {
	case "version", "--version":
		fmt.Fprintf(stdout, "qcrew %s (libghostty-vt %s)\n", buildinfo.Version, vt.Version())
	case "agent":
		own, cache := agentRulesDirs()
		return agent.RunCLI(args[1:], os.Stdin, stdout, stderr, own, cache)
	case "session":
		return cli.RunSession(args[1:], stdout, stderr)
	case session.ServerCommand:
		return cli.RunServer(args[1:], stderr)
	case session.HolderCommand:
		return cli.RunHolder(args[1:], stderr)
	case "space", "tab", "pane", "worktree", "integration", "events", "api":
		return cli.RunControl(args, os.Stdin, stdout, stderr)
	case cli.WatchdogCommand:
		return cli.RunWatchdog()
	case "update":
		return cli.RunUpdate(args[1:], stdout, stderr)
	case release.TransitionCommand:
		return release.RunTransitionStep(stderr)
	case "help", "--help", "-h":
		return help(args, stdout, stderr)
	default:
		return elsewhere(args, stdout, stderr)
	}
	return 0
}

// elsewhere runs the commands about other machines, and refuses any other.
func elsewhere(args []string, stdout, stderr io.Writer) int {
	switch cmd := args[0]; {
	case cmd == "machine":
		return cli.RunMachine(args[1:], os.Stdin, stdout, stderr)
	case cmd == remote.BridgeCommand:
		return cli.RunBridge(args[1:], os.Stdin, stdout, stderr)
	case strings.HasPrefix(cmd, "--") && slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "--machine") }):
		return cli.RunControl(args, os.Stdin, stdout, stderr)
	case strings.HasPrefix(cmd, "--remote") || strings.HasPrefix(cmd, "--session"):
		return cli.RunRemote(args, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "qcrew: unknown command %q\n\n%s", cmd, usage)
		return 2
	}
}

func help(args []string, stdout, stderr io.Writer) int {
	switch {
	case len(args) > 1 && args[1] == "machine":
		return cli.RunMachine([]string{"help"}, os.Stdin, stdout, stderr)
	case len(args) > 1 && slices.Contains(cli.ControlCommands, args[1]):
		return cli.RunControl(args, os.Stdin, stdout, stderr)
	case len(args) > 1 && args[1] == "update":
		return cli.RunUpdate([]string{"--help"}, stdout, stderr)
	}
	fmt.Fprint(stdout, usage)
	return 0
}

// agentRulesDirs are where own and downloaded detection rules live, "" without
// a home.
func agentRulesDirs() (own, downloaded string) {
	layout, err := store.Home()
	if err != nil {
		return "", ""
	}
	return layout.AgentRules(), layout.AgentRulesCache()
}
