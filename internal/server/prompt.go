package server

import (
	"errors"
	"strconv"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/promptedit"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	// promptAgent is the id of the agent whose input field is known.
	promptAgent = "claude"
	// promptTime bounds how long a pane takes no other input.
	promptTime = time.Minute
	maxPrompt  = 128 << 10
)

var errNoAgent = errors.New("the pane has no agent whose prompt can be edited")

func init() {
	methods[api.MethodPromptOpen] = handle((*client).promptOpen)
	methods[api.MethodPromptWrite] = handle((*client).promptWrite)
	errorCodes = append(errorCodes, []struct {
		err  error
		code string
	}{{errNoAgent, api.CodeNoAgent}, {errPaneBusy, api.CodePaneBusy}, {errPromptTime, api.CodeTimeout}}...)
}

// promptError says why a prompt was not read or written, and where the text
// is.
type promptError struct {
	err   error
	draft string // file, empty if there is no text to keep
}

func (e *promptError) Error() string { return e.err.Error() }

func (e *promptError) wire() *proto.Error {
	var out *proto.Error
	var no promptedit.Refusal
	if errors.As(e.err, &no) {
		out = &proto.Error{Code: api.CodePromptRefused, Message: string(no)}
	} else {
		out = wireError(e.err)
	}
	if e.draft != "" {
		if out.Message == "" {
			out.Message = "internal error"
		}
		// Never shortened: it is the way back to the text.
		out.Message += ". Your text is kept in " + e.draft
	}
	return out
}

// promptLater runs fn, which takes its time, for a request.
func (c *client) promptLater(fn func() (any, error)) (any, error) {
	if c.waits.Add(1) > maxWaits {
		c.waits.Add(-1)
		return nil, invalid("too many waits on one connection")
	}
	return deferred(func() (any, error) {
		defer c.waits.Add(-1)
		return fn()
	}), nil
}

// withPrompt reads the prompt of a pane and hands it to fn, while nobody else
// can send input to the pane.
func (c *client) withPrompt(id state.ID, fn func(*promptPane, promptedit.Prompt) error) error {
	p, err := c.find(id)
	if err != nil {
		return err
	}
	t, err := p.openPrompt(c.done)
	if err != nil {
		return err
	}
	defer t.close()
	if err := t.ready(); err != nil {
		return err
	}
	now, err := promptedit.Read(t, p.lastPrompt())
	if err != nil {
		return err
	}
	return fn(t, now)
}

// look tells what the field shows and of which run of the agent.
func (t *promptPane) look(now promptedit.Prompt) string {
	return revision([]string{strconv.FormatUint(t.run, 10), now.Look})
}

func (c *client) promptOpen(p api.PromptOpen) (any, error) {
	return c.promptLater(func() (any, error) {
		var out api.PromptOpened
		err := c.withPrompt(p.Pane, func(t *promptPane, now promptedit.Prompt) error {
			out = api.PromptOpened{Text: now.Text, State: t.look(now) + revision(now.Text), Unsure: now.Unsure}
			return nil
		})
		if err != nil {
			return nil, &promptError{err: err}
		}
		return out, nil
	})
}

func (c *client) promptWrite(p api.PromptWrite) (any, error) {
	size := len(revision(""))
	if len(p.State) != 2*size {
		return nil, invalid("state")
	}
	look, opened := p.State[:size], p.State[size:]
	if revision(promptedit.Clean(p.Text)) == opened {
		return api.PromptWritten{Unchanged: true}, nil
	}
	return c.promptLater(func() (any, error) {
		draft, err := c.s.keepPrompt(p.Text)
		if err != nil {
			return nil, &promptError{err: err}
		}
		if err := c.replacePrompt(p.Pane, look, p.Text); err != nil {
			return nil, &promptError{err, draft}
		}
		c.s.dropPrompt(draft)
		return api.PromptWritten{}, nil
	})
}

func (c *client) replacePrompt(id state.ID, look, text string) error {
	text = promptedit.Clean(text)
	if len(text) > maxPrompt {
		return promptedit.Refusal("the text is too long for an input field")
	}
	return c.withPrompt(id, func(t *promptPane, now promptedit.Prompt) error {
		if t.look(now) != look {
			return promptedit.ErrChanged
		}
		if err := promptedit.Write(t, now, text); err != nil {
			return err
		}
		t.p.rememberPrompt(t.claim, text)
		return nil
	})
}

// asks reports whether the agent shows a question. The keys for the input
// field would answer it.
func (p *pane) asks() bool {
	in, ok := p.agentInput()
	return ok && p.s.opts.Agents.Evaluate(promptAgent, in).VisibleBlocker
}

// agentRun returns the agent of the pane and a number that changes when
// another one starts.
func (p *pane) agentRun() (string, uint64) {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	return p.info.Agent, p.agentRuns
}
