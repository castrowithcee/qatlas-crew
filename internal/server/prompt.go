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
	// promptTime bounds how long a pane takes no other input.
	promptTime = time.Minute
	maxPrompt  = 128 << 10
)

var errNoAgent = errors.New("the pane has no agent whose prompt can be edited")

const errPasteLines = promptedit.Refusal("the program does not accept pasted text right now, " +
	"and without that a line break would send it. Copy the text instead")

func init() {
	methods[api.MethodPromptOpen] = handle((*client).promptOpen)
	methods[api.MethodPromptWrite] = handle((*client).promptWrite)
	methods[api.MethodPromptInsert] = handle((*client).promptInsert)
	methods[api.MethodPromptSend] = handle((*client).promptSend)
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
	// unsent says that the text is in the input field, but Enter was not pressed.
	unsent bool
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
	if e.unsent {
		if out.Message == "" {
			out.Message = "internal error"
		}
		out.Code = api.CodePromptUnsent
		out.Message += ". The text is in the input field of the agent but was not sent off"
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

// claimed hands the pane of an agent to fn, while nobody else can send input
// to it.
func (c *client) claimed(id state.ID, fn func(*promptPane) error) error {
	p, err := c.find(id)
	if err != nil {
		return err
	}
	t, err := p.openPrompt(c.done)
	if err != nil {
		return err
	}
	defer t.close()
	if err := t.present(); err != nil {
		return err
	}
	return fn(t)
}

func (t *promptPane) readable() bool { return !t.reported && promptedit.Supports(t.agent) }

// read reads the prompt and hands it to fn. One that still looks like last is last.
func (t *promptPane) read(last string, fn func(promptedit.Prompt) error) error {
	if !t.readable() {
		return errNoAgent
	}
	if err := t.unasked(); err != nil {
		return err
	}
	now, err := promptedit.Read(t, promptedit.Kind(t.agent), last)
	if err != nil {
		return err
	}
	return fn(now)
}

// look tells what the field shows and of which run of the agent.
func (t *promptPane) look(now promptedit.Prompt) string {
	return revision([]string{strconv.FormatUint(t.run, 10), now.Look})
}

func (c *client) promptOpen(p api.PromptOpen) (any, error) {
	return c.promptLater(func() (any, error) {
		var out api.PromptOpened
		err := c.claimed(p.Pane, func(t *promptPane) error {
			if !t.readable() {
				out.Insert = true
				return nil
			}
			return t.read(t.p.lastPrompt(), func(now promptedit.Prompt) error {
				out = api.PromptOpened{Text: now.Text, State: t.look(now) + revision(now.Text), Unsure: now.Unsure}
				t.rememberOpened(now)
				return nil
			})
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
		if err := c.replacePrompt(p.Pane, look, opened, p.Text); err != nil {
			return nil, &promptError{err: err, draft: draft}
		}
		c.s.dropPrompt(draft)
		return api.PromptWritten{}, nil
	})
}

// replacePrompt writes text if the field still shows what was opened. The same prompt looks different once the pane has
// another width, so there it counts whether the text can be the same.
func (c *client) replacePrompt(id state.ID, look, opened, text string) error {
	text = promptedit.Clean(text)
	if len(text) > maxPrompt {
		return promptedit.Refusal("the text is too long for an input field")
	}
	return c.claimed(id, func(t *promptPane) error {
		return t.unchanged(look, opened, func(now promptedit.Prompt) error {
			if err := promptedit.Write(t, now, text); err != nil {
				return err
			}
			t.p.rememberPrompt(t.claim, text)
			t.p.pastes.forget() // no block is left
			return nil
		})
	})
}

// unchanged reads the prompt and hands it to fn if the field still shows what was opened.
func (t *promptPane) unchanged(look, opened string, fn func(promptedit.Prompt) error) error {
	old, known := t.openedAs(opened)
	last := old.Text
	if !known {
		last = t.p.lastPrompt()
	}
	return t.read(last, func(now promptedit.Prompt) error {
		if t.look(now) != look && !(known && now.Same(old)) {
			return promptedit.ErrChanged
		}
		return fn(now)
	})
}

// promptInsert keeps no file: it removes nothing, and the client holds the
// text until it has the answer.
func (c *client) promptInsert(p api.PromptInsert) (any, error) {
	text := promptedit.Clean(p.Text)
	return c.promptLater(func() (any, error) {
		if len(text) > maxPrompt {
			return nil, &promptError{err: promptedit.Refusal("the text is too long for an input field")}
		}
		err := c.claimed(p.Pane, func(t *promptPane) error {
			if err := t.unasked(); err != nil {
				return err
			}
			return t.insert(text)
		})
		if err != nil {
			return nil, &promptError{err: err}
		}
		return nil, nil
	})
}

// asks reports whether the agent shows a question. The keys for the input
// field would answer it.
func (p *pane) asks(agent string) bool {
	in, ok := p.agentInput()
	return ok && p.s.opts.Agents.Evaluate(agent, in).VisibleBlocker
}

// agentRun returns the agent of the pane and a number that changes when
// another one starts.
func (p *pane) agentRun() (string, uint64) {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	return p.info.Agent, p.agentRuns
}

// agentReported reports that the agent of the pane is known only from what a
// program says about itself, not from the program in front.
func (p *pane) agentReported() bool {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	return p.info.Agent != "" && p.tracker.Detected() == ""
}
