package api

import "github.com/castrowithcee/qatlas-crew/internal/state"

// MethodLeftoverList lists what detached from terminals and what terminals that
// are gone left behind. It reads the system at the time of the request.
const MethodLeftoverList = "leftover.list" // -, Leftovers

// MethodLeftoverEnd ends processes that MethodLeftoverList lists, in the stages
// of closing a terminal. It searches anew and takes no other processes.
const MethodLeftoverEnd = "leftover.end" // LeftoverEnd, LeftoverEnded

// LeftoverEnd names the processes to end: IDs, or All.
type LeftoverEnd struct {
	// IDs are those of the list. One that the search does not find refuses the
	// whole request.
	IDs []string `json:"ids,omitempty"`
	// All takes every process but known services.
	All bool `json:"all,omitempty"`
	// Panes limits All to what came from these.
	Panes []state.ID `json:"panes,omitempty"`
}

// LeftoverEnded says what became of the processes.
type LeftoverEnded struct {
	Ended []Leftover `json:"ended"`
	Left  []Leftover `json:"left,omitempty"`
}

// Leftovers are the processes that terminals left behind.
type Leftovers struct {
	Processes []Leftover `json:"processes"`
}

// Leftover is a process that came from a terminal. Its name and arguments are
// untrusted, and the arguments may hold secrets.
type Leftover struct {
	ID        string   `json:"id,omitempty"` // an older server has none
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
	fieldDocs["api.LeftoverEnd.ids"] = "the ids of the processes, as the list has them"
	fieldDocs["api.LeftoverEnd.all"] = "every process but known services, instead of ids"
	fieldDocs["api.LeftoverEnd.panes"] = "with all: only what came from these panes"
	fieldDocs["api.LeftoverEnded.ended"] = "the processes that are gone"
	fieldDocs["api.LeftoverEnded.left"] = "the processes that are still running"
	fieldDocs["api.Leftover.id"] = "names this process for leftover.end, another one with the same pid has another id"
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
