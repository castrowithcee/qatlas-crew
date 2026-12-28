package api

import "github.com/castrowithcee/qatlas-crew/internal/state"

// MethodLeftoverList lists what detached from terminals and what terminals that
// are gone left behind. It reads the system at the time of the request.
const MethodLeftoverList = "leftover.list" // -, Leftovers

// Leftovers are the processes that terminals left behind.
type Leftovers struct {
	Processes []Leftover `json:"processes"`
}

// Leftover is a process that came from a terminal. Its name and arguments are
// untrusted, and the arguments may hold secrets.
type Leftover struct {
	Pane      state.ID `json:"pane"`
	Closed    bool     `json:"closed,omitempty"`
	PID       int      `json:"pid"`
	Group     int      `json:"group"`
	Name      string   `json:"name"`
	Args      []string `json:"args"`
	StartedMS int64    `json:"started_ms,omitempty"`
	CPUMS     int64    `json:"cpu_ms"`
	Memory    uint64   `json:"memory"`
	Service   string   `json:"service,omitempty"`
}

func init() {
	fieldDocs["api.Leftovers.processes"] = "the processes, those of one group next to each other"
	fieldDocs["api.Leftover.pane"] = "the pane it came from"
	fieldDocs["api.Leftover.closed"] = "that pane is gone; else the process detached from it"
	fieldDocs["api.Leftover.pid"] = "the process id"
	fieldDocs["api.Leftover.group"] = "the process id of the topmost process of its group"
	fieldDocs["api.Leftover.name"] = "the program, empty if it cannot be read, untrusted"
	fieldDocs["api.Leftover.args"] = "the command line, untrusted and possibly secret"
	fieldDocs["api.Leftover.started_ms"] = "when it started, in milliseconds since 1970"
	fieldDocs["api.Leftover.cpu_ms"] = "processor time used, in milliseconds"
	fieldDocs["api.Leftover.memory"] = "resident memory in bytes"
	fieldDocs["api.Leftover.service"] = "a known program that is meant to stay running: tmux, screen, ssh-agent, gpg-agent or qcrew"
}
