// Command qcrew is Qatlas Crew.
package main

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/cli"
	"github.com/castrowithcee/qatlas-crew/internal/release"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/sentinel"
	"github.com/castrowithcee/qatlas-crew/internal/session"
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
  qcrew status               print the versions of this program and of the server of the session
  qcrew doctor               check the setup and repair what is safe, after asking
  qcrew config COMMAND       check, reload or reset the settings file, or print the defaults
  qcrew --default-config     print a settings file with all defaults
  qcrew agent COMMAND        list, start, name, prompt and wait for agents, show their detection rules
  qcrew space COMMAND        list, create, focus, rename, move or close spaces
  qcrew stack COMMAND        list, split, focus, resize or fill the stacks of tabs of a space
  qcrew tab COMMAND          list, create, open, focus, rename, move or close tabs
  qcrew pane COMMAND         work with panes, send them keys and wait for output
  qcrew terminal COMMAND     attach to, watch or control the terminal of a pane, set the window title
  qcrew leftover list        list the processes that terminals left behind
  qcrew layout COMMAND       save the stacks and tabs of a space and build them again
  qcrew worktree COMMAND     list, create, open or remove the worktrees of a repository
  qcrew notification show    show a notification to the person at the session
  qcrew integration COMMAND  list, install or remove the integrations of Claude Code and Codex
  qcrew sentinel COMMAND     show and switch the guard rail against dangerous commands of agents
  qcrew completion SHELL     print the completion script for bash, zsh, fish, powershell or elvish
  qcrew events               print the events of a session as JSON lines
  qcrew api                  print the methods of the server with their JSON Schemas
  qcrew skill                print the instructions for agents that control qcrew
  qcrew help [COMMAND]       print this help or that of a command
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		args = []string{"session", "attach"}
	}
	if slices.Contains(cli.ControlCommands, args[0]) {
		return cli.RunControl(args, os.Stdin, stdout, stderr)
	}
	switch cmd := args[0]; cmd {
	case "version", "--version":
		fmt.Fprintf(stdout, "qcrew %s (libghostty-vt %s)\n", buildinfo.Version, vt.Version())
	case "session":
		return cli.RunSession(args[1:], stdout, stderr)
	case session.ServerCommand:
		return cli.RunServer(args[1:], stderr)
	case session.HolderCommand:
		return cli.RunHolder(args[1:], stderr)
	case "--default-config":
		return cli.RunControl([]string{"config", "defaults"}, os.Stdin, stdout, stderr)
	case sentinel.HookCommand:
		return sentinel.RunHook(args[1:], os.Stdin, stdout, stderr)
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
	case cmd == remote.LoginCommand:
		return remote.RunLogin(args[1:], stderr)
	case cmd == remote.BridgeCommand:
		return cli.RunBridge(args[1:], os.Stdin, stdout, stderr)
	case strings.HasPrefix(cmd, "--") && slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "--machine") }):
		return cli.RunControl(args, os.Stdin, stdout, stderr)
	case strings.HasPrefix(cmd, "--remote") || strings.HasPrefix(cmd, "--session") || strings.HasPrefix(cmd, "--ssh-config"):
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
