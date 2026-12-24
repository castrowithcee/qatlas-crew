package holder

import (
	"errors"

	"github.com/castrowithcee/qatlas-crew/internal/pty"
)

// message is the payload of every control frame. Op decides which other
// fields count.
type message struct {
	Op string `json:"op"`
	ID uint64 `json:"id,omitempty"` // of a request and its reply

	// hello and welcome
	Version    int    `json:"version,omitempty"`
	MinVersion int    `json:"min_version,omitempty"`
	Program    string `json:"program,omitempty"` // program version of the sender

	Key    string      `json:"key,omitempty"`    // start, attach
	Launch *wireLaunch `json:"launch,omitempty"` // start
	Pos    uint64      `json:"pos,omitempty"`    // ack, checkpoint, live
	Size   *wireSize   `json:"size,omitempty"`   // resize, checkpoint, size
	Bytes  int         `json:"bytes,omitempty"`  // accepted

	Process pty.ProcessID `json:"process,omitzero"` // place

	Error     *wireError    `json:"error,omitempty"`     // reply, welcome
	Exit      *wireExit     `json:"exit,omitempty"`      // exit, reply to kill
	Dir       string        `json:"dir,omitempty"`       // reply to dir
	Place     pty.Place     `json:"place,omitempty"`     // reply to place
	Processes []wireProcess `json:"processes,omitempty"` // reply to foreground, job
	Programs  []wireProgram `json:"programs,omitempty"`  // reply to list
	Replay    *wireReplay   `json:"replay,omitempty"`    // reply to attach
}

type wireLaunch struct {
	Command []string `json:"command,omitempty"`
	Dir     string   `json:"dir,omitempty"`
	Env     []string `json:"env,omitempty"`
	Size    wireSize `json:"size"`
	Version string   `json:"version,omitempty"`
}

// wireSize mirrors pty.Size. The cell size is missing from earlier versions.
type wireSize struct {
	Cols       uint16 `json:"cols"`
	Rows       uint16 `json:"rows"`
	CellWidth  uint16 `json:"cell_width,omitempty"`
	CellHeight uint16 `json:"cell_height,omitempty"`
}

type wireExit struct {
	Code   int    `json:"code"`
	Signal int    `json:"signal,omitempty"`
	Error  string `json:"error,omitempty"` // why the result is unknown
}

// wireProcess mirrors pty.Process. The ID is missing from earlier versions.
type wireProcess struct {
	Name string        `json:"name"`
	Args []string      `json:"args"`
	Own  bool          `json:"own,omitempty"`
	ID   pty.ProcessID `json:"id,omitzero"`
}

type wireProgram struct {
	Key  string    `json:"key"`
	Exit *wireExit `json:"exit,omitempty"` // missing while it runs
}

type wireReplay struct {
	Pos      uint64   `json:"pos"`
	Size     wireSize `json:"size"`
	State    bool     `json:"state,omitempty"` // a state frame follows
	Lost     uint64   `json:"lost,omitempty"`
	Withheld bool     `json:"withheld,omitempty"`
}

func (m *message) size() pty.Size {
	if m.Size == nil {
		return pty.Size{}
	}
	return pty.Size(*m.Size)
}

func (l *wireLaunch) options() pty.Options {
	size := pty.Size(l.Size)
	if size == (pty.Size{}) {
		size = pty.Size{Cols: pty.DefaultCols, Rows: pty.DefaultRows}
	}
	return pty.Options{Command: l.Command, Dir: l.Dir, Env: l.Env, Size: size, Version: l.Version}
}

func (e *wireExit) result() (pty.Result, error) {
	var err error
	if e.Error != "" {
		err = errors.New(e.Error)
	}
	return pty.Result{ExitCode: e.Code, Signal: e.Signal}, err
}

func wireProcesses(ps []pty.Process) []wireProcess {
	var out []wireProcess
	for _, p := range ps {
		out = append(out, wireProcess(p))
	}
	return out
}

func processes(ps []wireProcess) []pty.Process {
	var out []pty.Process
	for _, p := range ps {
		out = append(out, pty.Process(p))
	}
	return out
}
