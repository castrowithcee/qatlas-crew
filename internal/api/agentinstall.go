package api

import (
	"maps"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// The installation of agents works on the machine of the server. Only the
// command that agent.install.list showed for an agent can be run, after a yes
// to it. agent.install.read follows the run; its tab stays open afterwards.
const (
	MethodAgentInstallList = "agent.install.list" // -, AgentInstalls
	MethodAgentInstallRun  = "agent.install.run"  // AgentInstallConsent, AgentInstallRun
	MethodAgentInstallRead = "agent.install.read" // AgentInstallRef, AgentInstallRun
)

// AgentInstalls are the known agents and how each is installed.
type AgentInstalls struct {
	Machine string         `json:"machine"`
	Agents  []AgentInstall `json:"agents"`
	// Node is what sentinel.node.download fetches, set if an agent needs it.
	Node *SentinelRelease `json:"node,omitempty"`
}

// AgentInstall is one agent and the way to install it.
type AgentInstall struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Found      bool   `json:"found"`
	Guide      string `json:"guide,omitempty"`
	Source     string `json:"source,omitempty"`
	Command    string `json:"command,omitempty"` // empty if nothing can run
	Shell      string `json:"shell,omitempty"`
	Runtime    string `json:"runtime,omitempty"`
	MinVersion string `json:"min_version,omitempty"`
	Root       bool   `json:"root,omitempty"`
	Blocked    string `json:"blocked,omitempty"` // what stands in the way
	// NeedsNode says that downloading Node.js would unblock the installation.
	NeedsNode bool `json:"needs_node,omitempty"`
	// Run is the installation that runs, or the last one of this server.
	Run *AgentInstallRun `json:"run,omitempty"`
}

// AgentInstallConsent is the yes to one command.
type AgentInstallConsent struct {
	ID      string   `json:"id"`
	Command string   `json:"command"`
	Space   state.ID `json:"space,omitempty"` // of the new tab, empty for the space used last
	Focus   bool     `json:"focus,omitempty"` // as in SpaceCreate
}

// AgentInstallRef names an agent.
type AgentInstallRef struct {
	ID string `json:"id"`
}

// AgentInstallRun is how an installation stands. Once it no longer runs, Found
// says whether it succeeded.
type AgentInstallRun struct {
	ID      string   `json:"id"`
	Space   state.ID `json:"space,omitempty"`
	Tab     state.ID `json:"tab,omitempty"`
	Pane    state.ID `json:"pane,omitempty"`
	Running bool     `json:"running,omitempty"`
	Found   bool     `json:"found,omitempty"`
	// ExitCode of the command, left out while it runs or if it never ended.
	ExitCode *int   `json:"exit_code,omitempty"`
	Problem  string `json:"problem,omitempty"` // why it failed
	// Integration says that the integration of the agent can now be installed.
	Integration bool `json:"integration,omitempty"`
}

func init() { maps.Copy(fieldDocs, agentInstallDocs) }

var agentInstallDocs = map[string]string{
	"api.AgentInstalls.machine":       "name of the server's machine",
	"api.AgentInstalls.agents":        "all known agents",
	"api.AgentInstalls.node":          "Node.js that Crew can download",
	"api.AgentInstall.id":             "agent, such as claude",
	"api.AgentInstall.name":           "name of the agent",
	"api.AgentInstall.found":          "the agent is on the machine",
	"api.AgentInstall.guide":          "address of the installation guide of the vendor",
	"api.AgentInstall.source":         "page the command comes from",
	"api.AgentInstall.command":        "exactly what would run, untrusted",
	"api.AgentInstall.shell":          "sh or powershell",
	"api.AgentInstall.runtime":        "what has to be there first: node or winget",
	"api.AgentInstall.min_version":    "least version of the runtime",
	"api.AgentInstall.root":           "needs root or administrator rights",
	"api.AgentInstall.blocked":        "what stands in the way of an installation, untrusted",
	"api.AgentInstall.needs_node":     "downloading Node.js would unblock it",
	"api.AgentInstall.run":            "installation that runs or ran last",
	"api.AgentInstallConsent.id":      "agent to install",
	"api.AgentInstallConsent.command": "command the user agreed to, as agent.install.list gave it",
	"api.AgentInstallConsent.space":   "space of the new tab",
	"api.AgentInstallConsent.focus":   "show the new tab",
	"api.AgentInstallRef.id":          "agent",
	"api.AgentInstallRun.id":          "agent",
	"api.AgentInstallRun.space":       "space of the tab",
	"api.AgentInstallRun.tab":         "tab the command runs in",
	"api.AgentInstallRun.pane":        "its terminal",
	"api.AgentInstallRun.running":     "the command goes on",
	"api.AgentInstallRun.found":       "the program was found after the command",
	"api.AgentInstallRun.exit_code":   "exit code of the command",
	"api.AgentInstallRun.problem":     "why it failed, untrusted",
	"api.AgentInstallRun.integration": "the integration of the agent can be installed",
}
