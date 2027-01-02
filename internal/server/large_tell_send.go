package server

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/castrowithcee/qatlas-kit/codelimits"
	"github.com/castrowithcee/qatlas-kit/codemetrics"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// maxToldEvents is how many events wait for a client that does not read.
const maxToldEvents = 100

// Why an agent is not told.
var (
	errTellOff    = errors.New("telling agents is switched off")
	errNoRepo     = errors.New("the agent is in no repository, or its folder is not known")
	errTooLate    = errors.New("the work was over before the repository was measured")
	errWorkGone   = errors.New("the agent has ended or works on")
	errOtherRepo  = errors.New("the agent is in another repository, or other folders are left out")
	errNothingNew = errors.New("nothing has grown over its limit")
	errNotAlone   = errors.New("another agent was at work in the repository")
	errUnknownID  = errors.New("the agent cannot be told apart from a later one")
)

// largeBase is how a repository stood when the work began.
type largeBase struct {
	root   string
	skip   []string
	result codemetrics.Result
}

// watchWork follows the work of agents until the server stops.
func (s *Server) watchWork() {
	defer s.paneWork.Done()
	defer s.guard("telling agents")
	ctx, cancel := context.WithCancel(context.Background())
	var running sync.WaitGroup
	defer running.Wait()
	defer cancel()
	for {
		select {
		case <-s.quit:
			return
		case <-s.telling.wake:
		}
		for _, w := range s.telling.fresh() {
			running.Go(func() {
				defer s.guard("telling an agent")
				defer s.telling.end(w)
				err := s.followWork(ctx, w)
				if done := s.opts.TellTimes.Done; done != nil {
					done(w.pane.id, err)
				}
			})
		}
		s.telling.lookAtOthers()
	}
}

func (s *Server) followWork(ctx context.Context, w *largeWork) error {
	base, err := s.measureWork(ctx, w)
	switch {
	case err != nil:
		return err
	case !s.telling.inTime(w):
		return errTooLate
	case !s.telling.await(ctx, w, orDefault(s.opts.TellTimes.Settle, tellSettle)):
		return errWorkGone
	}
	now, limits, err := s.measureAgain(ctx, w, base)
	if err != nil {
		return err
	}
	entries := grown(base.result, now, limits)
	if len(entries) == 0 {
		return errNothingNew
	}
	return s.tellAgent(ctx, w, base.root, entries)
}

// tellLook returns what is in force for the repository root, and errTellOff without having asked git if nobody wants an
// agent to be told.
func (s *Server) tellLook(ctx context.Context, root func() (string, error)) (string, codelimits.Limits, error) {
	cfg, err := s.largeConfig(ctx)
	if err != nil {
		return "", codelimits.Limits{}, err
	}
	on := cfg.For("").On(codelimits.NotifyAgents)
	for _, p := range cfg.Projects {
		on = on || p.Switches[codelimits.NotifyAgents]
	}
	if !on {
		return "", codelimits.Limits{}, errTellOff
	}
	at, err := root()
	if err != nil {
		return "", codelimits.Limits{}, err
	}
	project, err := codelimits.ProjectRoot(ctx, githost.Background, githost.Path(at))
	if err != nil {
		return "", codelimits.Limits{}, err
	}
	limits := cfg.For(project)
	if !limits.On(codelimits.NotifyAgents) {
		return "", limits, errTellOff
	}
	return at, limits, nil
}

// repoOfAgent is the repository in whose folder the agent runs.
func (w *largeWork) repoOfAgent() (string, error) {
	if dir, ok := w.pane.agentDir(); ok {
		if root, ok := repoOf(dir); ok {
			return root, nil
		}
	}
	return "", errNoRepo
}

func (s *Server) tellMeasure(ctx context.Context, root string, limits codelimits.Limits) (codemetrics.Result, error) {
	stamp, err := s.large().Stamp(ctx, root, limits.Skip())
	if err != nil {
		return codemetrics.Result{}, err
	}
	return s.largeMeasure(ctx, root, largeState{limits: limits, stamp: stamp})
}

func (s *Server) measureWork(ctx context.Context, w *largeWork) (largeBase, error) {
	root, limits, err := s.tellLook(ctx, w.repoOfAgent)
	if err != nil {
		return largeBase{}, err
	}
	result, err := s.tellMeasure(ctx, root, limits)
	return largeBase{root: root, skip: limits.Skip(), result: result}, err
}

func (s *Server) measureAgain(ctx context.Context, w *largeWork, base largeBase) (codemetrics.Result, codelimits.Limits, error) {
	root, limits, err := s.tellLook(ctx, w.repoOfAgent)
	switch {
	case err != nil:
		return codemetrics.Result{}, limits, err
	case root != base.root || !slices.Equal(limits.Skip(), base.skip):
		return codemetrics.Result{}, limits, errOtherRepo
	}
	if err := s.mayTell(w, root); err != nil { // before the effort
		return codemetrics.Result{}, limits, err
	}
	result, err := s.tellMeasure(ctx, root, limits)
	return result, limits, err
}

// mayTell checks what is not about the screen of the agent.
func (s *Server) mayTell(w *largeWork, root string) error {
	s.telling.mu.Lock()
	stand := s.telling.agents[w.pane]
	ready := !w.gone && stand.run == w.run && stand.resting
	s.telling.mu.Unlock()
	if !ready {
		return errWorkGone
	}
	if !s.telling.alone(w, root) {
		return errNotAlone
	}
	return s.noDraft(w.pane)
}

// tellAgent sends the agent what of entries it was not told yet.
func (s *Server) tellAgent(ctx context.Context, w *largeWork, root string, entries []codelimits.Entry) error {
	s.telling.sending.Lock()
	defer s.telling.sending.Unlock()
	select {
	case <-s.quit: // see finish
		return errStopping
	default:
	}
	// Measuring took its time.
	if at, _, err := s.tellLook(ctx, w.repoOfAgent); err != nil {
		return err
	} else if at != root {
		return errOtherRepo
	}
	if err := s.mayTell(w, root); err != nil {
		return err
	}
	id := w.pane.agentID()
	if !id.known() {
		return errUnknownID
	}
	entries, err := s.telling.told.news(id, root, entries)
	if err != nil {
		s.log.Warn("what agents were told about long files cannot be read, so none is told", "err", cause(err))
		return err
	}
	if len(entries) == 0 {
		return errNothingNew
	}
	text, named := tellText(entries)
	t, err := w.pane.ownClaim(orDefault(s.opts.TellTimes.Typed, tellTyped))
	if err != nil {
		return err
	}
	defer t.close()
	if err := t.waits(w.run); err != nil {
		return err
	}
	undo, err := s.telling.told.note(id, root, named)
	if err != nil {
		return err
	}
	left, err := t.sendOwn(text, func() error { return s.mayTell(w, root) })
	if err != nil {
		undo()
		if left {
			s.log.Warn("the list of long files was left in the input field of an agent", "pane", w.pane.id, "err", cause(err))
			s.toldAgent(w.pane, id.Agent, named, true)
		}
		return err
	}
	s.log.Info("told an agent about long files", "pane", w.pane.id, "count", len(named))
	s.toldAgent(w.pane, id.Agent, named, false)
	return nil
}

// toldAgent lets the attached clients know.
func (s *Server) toldAgent(p *pane, agent string, named []codelimits.Entry, unsent bool) {
	told := &api.LargeTold{Agent: agent, Unsent: unsent}
	for _, e := range named {
		if e.Function == "" {
			told.Files++
		} else {
			told.Functions++
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e := api.Event{Pane: p.id, Told: told}
	if sp, _, err := s.session.FindPane(p.id); err == nil {
		e.Space = sp.ID
	}
	for c := range s.clients {
		if c.attached && c.terminal == nil && c.conn.Agreed().Has(proto.CapLargeTell) {
			c.told = append(c.told[max(len(c.told)-maxToldEvents+1, 0):], e)
			poke(c.wake)
		}
	}
}

// takeTold is called with s.mu held.
func (c *client) takeTold() (out []*proto.Message) {
	for _, e := range c.told {
		out = append(out, &proto.Message{
			Kind: proto.KindEvent, Seq: max(c.seq, 1), Method: api.EventLargeTold, Params: encode(e),
		})
	}
	c.told = nil
	return out
}

// finish waits until no agent is being told: its input field must not be left half done.
func (t *largeTell) finish() {
	t.sending.Lock()
	defer t.sending.Unlock()
}
