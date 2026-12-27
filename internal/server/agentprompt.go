// Giving an agent a prompt follows herdr (src/app/api/agents.rs,
// src/api/wait.rs), Copyright herdr contributors, licensed under the Apache
// License 2.0. See THIRD_PARTY_NOTICES.md.

package server

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/promptedit"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

const (
	// promptDelay lets the agent take in a paste before the Enter.
	promptDelay = 300 * time.Millisecond
	// promptReaction is how long an agent may take to show that it works.
	promptReaction = 5 * time.Second
	focusGained    = "\x1b[I"
)

var errPromptStalled = errors.New("the agent did not begin to work after the prompt was sent")

const errPromptLines = promptedit.Refusal("nothing was sent: the program does not accept pasted text right now, " +
	"and without that a line break or tab would act as a key")

func init() {
	methods[api.MethodAgentPrompt] = handle((*client).agentPrompt)
	errorCodes = append(errorCodes, struct {
		err  error
		code string
	}{errPromptStalled, api.CodePromptStalled})
}

// AgentTimes replace the times for starting and prompting agents where they are
// not zero.
type AgentTimes struct {
	Shell    time.Duration // see shellTime
	Delay    time.Duration // see promptDelay
	Reaction time.Duration // see promptReaction
}

func orDefault(d, standard time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return standard
}

func (c *client) agentPrompt(p api.AgentPrompt) (any, error) {
	text := promptedit.Clean(p.Text)
	switch {
	case text == "":
		return nil, invalid("the prompt is empty")
	case len(text) > maxPrompt:
		return nil, invalid("the prompt is longer than %d bytes", maxPrompt)
	case !p.Wait && (len(p.Until) > 0 || p.TimeoutMS != 0):
		return nil, invalid("until and timeout_ms need wait")
	}
	w, err := newAgentWait(p.Until, p.TimeoutMS)
	if err != nil {
		return nil, err
	}
	a, err := c.findAgent(p.Target)
	if err != nil {
		return nil, err
	}
	w.runs, w.unmoved = a.runs, true
	timeout := after(p.TimeoutMS)
	return c.promptLater(func() (any, error) {
		defer w.finish(a.pane)
		if err := c.submit(a, text, w); err != nil {
			return nil, &promptError{err: err}
		}
		if !p.Wait {
			return c.agentNow(a), nil
		}
		return c.awaitAgent(w, a, timeout, time.After(orDefault(c.s.opts.AgentTimes.Reaction, promptReaction)))
	})
}

// submit gives the agent the prompt and lets w begin right before the Enter.
// Nobody else can send input to the pane from the look at the agent on. What
// has begun is finished, also without the client.
func (c *client) submit(a foundAgent, text string, w *agentWait) error {
	t, err := a.pane.openPrompt(nil)
	if err != nil {
		return err
	}
	defer t.close()
	if err := t.mayPrompt(a); err != nil {
		return err
	}
	paste, enter, err := t.encodeSubmit(text)
	if err != nil {
		return err
	}
	if _, err := c.acting(a.info.Pane); err != nil { // "pane wait" searches from here on
		return err
	}
	if t.agent == "copilot" { // ignores Enter from the last loss of focus on
		if err := t.send([]byte(focusGained)); err != nil {
			return err
		}
	}
	if err := t.send(paste); err != nil {
		return err
	}
	if err := t.pause(orDefault(c.s.opts.AgentTimes.Delay, promptDelay)); err != nil {
		return err
	}
	if err := t.unblocked(); err != nil { // the Enter would answer
		return fmt.Errorf("%w. The prompt is in its input field but was not sent off", err)
	}
	if err := w.begin(a.pane); err != nil {
		return err
	}
	return t.send(enter)
}

// mayPrompt checks that the agent is the one asked for, gets the input and asks
// nothing.
func (t *promptPane) mayPrompt(a foundAgent) error {
	if err := t.present(); errors.Is(err, errNoAgent) {
		return fmt.Errorf("%w: it has ended, or another program is in front of it", errAgentNotReady)
	} else if err != nil {
		return err
	}
	t.p.infoMu.Lock()
	starting := t.p.naming.starting
	t.p.infoMu.Unlock()
	switch {
	case t.run != a.runs:
		return errAgentEnded
	case starting:
		return fmt.Errorf("%w: it is starting", errAgentNotReady)
	}
	return t.unblocked()
}

// unblocked checks that the agent asks nothing, by its status and its screen.
func (t *promptPane) unblocked() error {
	if info, _ := t.p.about(); info.AgentStatus == api.AgentBlocked {
		return errAgentBlocked
	}
	err := t.unasked()
	if errors.Is(err, promptedit.ErrQuestion) {
		return errAgentBlocked
	}
	return err
}

func (t *promptPane) encodeSubmit(text string) (paste, enter []byte, err error) {
	t.p.mu.Lock()
	defer t.p.mu.Unlock()
	if t.p.emu == nil {
		return nil, nil, errPaneEnded
	}
	return submission(t.p.emu, t.agent, text, inputTarget())
}

// submission returns what an agent gets for a prompt.
func submission(emu *vt.Emulator, agentID, text string, target vt.Target) (paste, enter []byte, err error) {
	if !emu.Modes().BracketedPaste && strings.ContainsAny(text, "\n\t") {
		return nil, nil, errPromptLines
	}
	paste, enter, err = emu.EncodeSubmit(text, target)
	if err == nil {
		var end []byte
		end, err = endPaste(emu, agentID, target)
		paste = append(paste, end...)
	}
	return paste, enter, err
}

// endPaste returns what an agent needs behind a paste before an Enter counts.
func endPaste(emu *vt.Emulator, agentID string, target vt.Target) ([]byte, error) {
	if agentID != "codex" || target != vt.TargetConPTY {
		return nil, nil
	}
	// Codex on Windows sees no paste but fast typing, in which an Enter is a
	// line break. A key without a character ends that.
	return emu.EncodeKey(vt.Key{Code: vt.KeyRight}, target)
}
