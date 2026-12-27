package server

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
)

// maxArgs bounds the bytes of the arguments reported for one program.
const maxArgs = 8 << 10

func init() {
	methods[api.MethodPaneNeighbor] = handle((*client).paneNeighbor)
	methods[api.MethodPaneEdges] = handle((*client).paneEdges)
	methods[api.MethodPaneProcesses] = handle((*client).paneProcesses)
}

func (c *client) paneNeighbor(p api.PaneDirection) (any, error) {
	d, err := direction(p.Direction)
	if err != nil {
		return nil, err
	}
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	viewer, _ := c.viewer() // "" without one
	id, _, err := c.s.session.Neighbor(viewer, p.Pane, d)
	return api.Neighbor{Pane: id}, err
}

func (c *client) paneEdges(p api.Target) (any, error) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	left, right, up, down, err := c.s.session.Edges(p.ID)
	return api.Edges{Left: left, Right: right, Up: up, Down: down}, err
}

func (c *client) paneProcesses(p api.Target) (any, error) {
	pn, err := c.find(p.ID)
	if err != nil {
		return nil, err
	}
	pn.inMu.Lock()
	term := pn.term
	pn.inMu.Unlock()
	res := api.Processes{Foreground: []api.Process{}, Background: []api.Process{}}
	if term == nil {
		return res, nil
	}
	// Not every system tells, and the program may just have ended: the lists
	// stay empty then.
	job, _ := term.ForegroundJob()
	others, _ := term.Others()
	for _, one := range job {
		res.Foreground = append(res.Foreground, wireProgram(one))
	}
	for _, one := range others {
		if !slices.ContainsFunc(job, func(j pty.Process) bool { return j.ID.PID == one.ID.PID && slices.Equal(j.Args, one.Args) }) {
			res.Background = append(res.Background, wireProgram(one))
		}
	}
	return res, nil
}

func wireProgram(p pty.Process) api.Process {
	out := api.Process{PID: p.ID.PID, Name: cleanText(p.Name, maxName), Args: []string{}, Own: p.Own}
	room := maxArgs
	for _, a := range p.Args {
		if room <= 0 {
			break
		}
		a = cleanText(a, room)
		room -= len(a) + 1
		out.Args = append(out.Args, a)
	}
	return out
}
