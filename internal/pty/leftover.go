package pty

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// Leftover is a process that came from a terminal of a session. It is what the
// system told at the time of the search. Args is untrusted text that may hold
// secrets: show it, never store or log it.
type Leftover struct {
	ID     ProcessID
	Parent int
	Name   string   // "" if the arguments cannot be read
	Args   []string // nil if they cannot be read
	Pane   string   // the terminal it came from
	// Closed is true if that terminal is not among the open ones.
	Closed  bool
	Group   int // pid of the topmost process of its group in the result
	Started time.Time
	CPU     time.Duration // processor time used since it started
	Memory  uint64        // resident bytes
	// Service names a known program that is meant to stay: "tmux", "screen",
	// "ssh-agent", "gpg-agent" or "qcrew" (an inner server), else "".
	Service string
}

// Leftovers finds the processes of the terminals of a session. open maps the
// pane id of every open terminal to what Others of it told. It returns the
// processes that detached from open terminals and all processes of terminals
// that are not open, without those of Crew itself. It only reads. A process
// that ends or cannot be read during the search is left out.
//
// Linux and macOS find processes by the QCREW_SESSION and QCREW_PANE_ID they
// were started with, and ignore the values of open. Missing are processes that
// cleared their environment, those of other users and those the system
// protects, such as ssh-agent on Linux.
//
// Windows does not look at environments: only the values of open are examined,
// and detached are those whose parent has ended, with what descends from them.
// Processes of closed terminals end with their job object, and processes
// started through WMI are not in it.
func Leftovers(session string, open map[string][]ProcessID) ([]Leftover, error) {
	found, err := findLeftovers(session, open)
	if err != nil {
		return nil, err
	}
	group(found)
	slices.SortFunc(found, func(a, b Leftover) int {
		return cmp.Or(strings.Compare(a.Pane, b.Pane), cmp.Compare(a.Group, b.Group),
			cmp.Compare(a.ID.Start, b.ID.Start), cmp.Compare(a.ID.PID, b.ID.PID))
	})
	return found, nil
}

// EndLeftovers ends processes that Leftovers has just found, in the stages of
// Terminal.Kill: asked to end first, then killed. Before each signal it checks
// that the pid still names the process that was found. It returns those that are
// still running.
func EndLeftovers(found []Leftover) (left []Leftover) {
	left = slices.Clone(found)
	gone := func(p Leftover) bool { return !running(p.ID) }
	for stage := range endStages {
		left = slices.DeleteFunc(left, gone)
		asked := false
		for _, p := range left {
			asked = signalLeftover(p.ID, stage) || asked
		}
		if !asked {
			continue
		}
		for end := time.Now().Add(KillStageTimeout); time.Now().Before(end) && len(left) > 0; {
			time.Sleep(killPoll)
			left = slices.DeleteFunc(left, gone)
		}
	}
	return slices.DeleteFunc(left, gone)
}

// group sets Group to the topmost ancestor among the processes of the same pane.
func group(found []Leftover) {
	byPID := make(map[int]Leftover, len(found))
	for _, p := range found {
		byPID[p.ID.PID] = p
	}
	for i := range found {
		top := found[i]
		for range found { // bounds a cycle of reused pids
			up, ok := byPID[top.Parent]
			if !ok || up.Pane != top.Pane || up.ID.Start > top.ID.Start {
				break
			}
			top = up
		}
		found[i].Group = top.ID.PID
	}
}

// crewRole returns the session a process serves as server or holder, else "".
func crewRole(args []string) string {
	if len(args) > 2 && (args[1] == "server" || args[1] == "holder") {
		return args[2]
	}
	return ""
}

// crewOwn reports whether a process is one of Crew: its server or holder of
// this session, or a command of the program. A server of another session counts
// as a service instead.
func crewOwn(args []string, exe, session string) bool {
	if len(args) == 0 || windowsName(args[0]) != windowsName(exe) {
		return false
	}
	if role := crewRole(args); role != "" {
		return role == session && args[0] == exe
	}
	return true
}

// describe sets Args, Name and Service.
func (p *Leftover) describe(args []string) {
	if len(args) == 0 {
		return
	}
	p.Args = args
	p.Name = strings.TrimPrefix(windowsName(args[0]), "-")
	switch name := strings.ToLower(p.Name); {
	case name == "tmux" || strings.HasPrefix(name, "tmux:"):
		p.Service = "tmux"
	case name == "screen", name == "ssh-agent", name == "gpg-agent":
		p.Service = name
	case name == "qcrew" && crewRole(args) != "":
		p.Service = name
	}
}
