// Command qcrew is Qatlas Crew.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/castrowithcee/qatlas-crew/internal/agent"
	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

const usage = `qcrew - agentic work in the terminal

Usage:
  qcrew version              print the version
  qcrew agent explain AGENT  show which detection rule matches a screen from stdin
  qcrew help                 print this help
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	cmd := "help"
	if len(args) > 0 {
		cmd = args[0]
	}
	switch cmd {
	case "version", "--version":
		fmt.Fprintf(stdout, "qcrew %s (libghostty-vt %s)\n", buildinfo.Version, vt.Version())
	case "agent":
		return agent.RunCLI(args[1:], os.Stdin, stdout, stderr, agentRulesDir())
	case "help", "--help", "-h":
		fmt.Fprint(stdout, usage)
	default:
		fmt.Fprintf(stderr, "qcrew: unknown command %q\n\n%s", cmd, usage)
		return 2
	}
	return 0
}

// agentRulesDir is where own detection rules live, "" without a home.
func agentRulesDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".qatlas", "crew", "agent-detection")
}
