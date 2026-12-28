package server

import (
	"context"
	"sync"

	"github.com/castrowithcee/qatlas-crew/internal/agent/integration"
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/sentinel"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// nodeDownload is the one download of Node.js of a server. The zero value is ready.
type nodeDownload struct {
	mu      sync.Mutex
	state   api.SentinelDownload
	done    chan struct{} // of the download that runs or ran last
	renewed bool          // the server has tried to renew on its own
}

func (d *nodeDownload) read() api.SentinelDownload {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.state
}

func (c *client) sentinelNodeDownload(p api.SentinelNodeConsent) (any, error) {
	if v := sentinel.NodeRelease.Version; p.Version != v {
		return nil, invalid("this server downloads Node.js %s, only a yes to that version starts it", v)
	}
	return c.onAgentFiles(func(e integration.Env) (any, error) {
		l, err := c.s.sentinelLayout(e)
		if err != nil {
			return nil, refusal{err}
		}
		return c.s.startNodeDownload(l), nil
	})
}

// sentinelNodeRead waits a little for a download that goes on, so that whoever follows it needs no timer.
func (c *client) sentinelNodeRead(none) (any, error) {
	return deferred(func() (any, error) {
		d := &c.s.node
		d.mu.Lock()
		done, running := d.done, d.state.Running
		d.mu.Unlock()
		if running {
			ctx, cancel := context.WithTimeout(context.Background(), jobPace)
			defer cancel()
			select {
			case <-done:
			case <-ctx.Done():
			}
		}
		return d.read(), nil
	}), nil
}

// startNodeDownload runs the download in the background, or joins the one that runs. The stop of the server waits
// for it to clean up.
func (s *Server) startNodeDownload(l store.Layout) api.SentinelDownload {
	d := &s.node
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.state.Running {
		return d.state
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping {
		return api.SentinelDownload{Problem: "the server is stopping"}
	}
	s.paneWork.Add(1)
	d.state, d.done = api.SentinelDownload{Running: true, Total: -1}, make(chan struct{})
	go s.runNodeDownload(l, d.done)
	return d.state
}

func (s *Server) runNodeDownload(l store.Layout, done chan struct{}) {
	d := &s.node
	ctx, cancel := context.WithCancel(context.Background())
	problem := "the download failed"
	defer s.paneWork.Done()
	defer func() {
		cancel()
		d.mu.Lock()
		d.state.Running, d.state.Problem = false, problem
		d.mu.Unlock()
		close(done)
	}()
	defer s.guard("node download")
	go func() {
		select {
		case <-s.quit:
			cancel()
		case <-ctx.Done():
		}
	}()
	_, err := sentinel.DownloadNode(ctx, l, func(now, total int64) {
		d.mu.Lock()
		defer d.mu.Unlock()
		d.state.Done, d.state.Total = now, total
	})
	problem = errorText(err)
}

// renewNode replaces in the background, at most once by itself, a downloaded Node.js of an earlier version. A
// failure stays in the state, and the earlier one stays in use.
func (s *Server) renewNode(l store.Layout) {
	s.node.mu.Lock()
	tried := s.node.renewed
	s.node.mu.Unlock()
	if tried || !sentinel.RenewalDue(context.Background(), l) {
		return
	}
	s.node.mu.Lock()
	s.node.renewed = true
	s.node.mu.Unlock()
	s.startNodeDownload(l)
}

func (s *Server) renewNodeAtStart() {
	defer s.paneWork.Done()
	defer s.guard("node renewal")
	l, err := s.sentinelLayout(s.agentEnv())
	if err != nil {
		return
	}
	if on, err := sentinel.Enabled(l); err == nil && on {
		s.renewNode(l)
	}
}
