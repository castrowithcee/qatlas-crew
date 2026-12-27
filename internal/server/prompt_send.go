package server

import (
	"errors"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/promptedit"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

func (c *client) promptSend(p api.PromptSend) (any, error) {
	size := len(revision(""))
	if p.State != "" && len(p.State) != 2*size {
		return nil, invalid("state")
	}
	text := promptedit.Clean(p.Text)
	if strings.TrimSpace(text) == "" {
		return nil, invalid("the prompt is empty")
	}
	return c.promptLater(func() (any, error) {
		draft, err := c.s.keepPrompt(p.Text)
		if err != nil {
			return nil, &promptError{err: err}
		}
		if len(text) > maxPrompt {
			return nil, &promptError{err: promptedit.Refusal("the text is too long for an input field"), draft: draft}
		}
		placed := false
		err = c.claimed(p.Pane, func(t *promptPane) error {
			// Before anything is touched: the keys would answer the question.
			if err := t.unblocked(); errors.Is(err, errAgentBlocked) {
				return promptedit.ErrQuestion
			} else if err != nil {
				return err
			}
			var enter []byte
			var err error
			if p.State == "" {
				enter, err = t.pasteToSend(text)
			} else {
				enter, err = t.writeToSend(p.State[:size], p.State[size:], text)
			}
			if err != nil {
				return err
			}
			placed = true
			if err := t.pause(orDefault(c.s.opts.AgentTimes.Delay, promptDelay)); err != nil {
				return err
			}
			if err := t.unblocked(); err != nil { // the Enter would answer
				return err
			}
			return t.send(enter)
		})
		if err != nil {
			return nil, &promptError{err: err, draft: draft, unsent: placed}
		}
		c.s.dropPrompt(draft)
		return nil, nil
	})
}

// pasteToSend pastes text at the cursor and returns the Enter that sends the field off.
func (t *promptPane) pasteToSend(text string) (enter []byte, err error) {
	paste, enter, err := t.encodeSubmit(text)
	if err != nil {
		return nil, err
	}
	if t.agent == "copilot" { // ignores Enter from the last loss of focus on
		if err := t.send([]byte(focusGained)); err != nil {
			return nil, err
		}
	}
	return enter, t.send(paste)
}

// writeToSend replaces the field with text, unless it holds that as opened, and returns the Enter.
func (t *promptPane) writeToSend(look, opened, text string) (enter []byte, err error) {
	err = t.unchanged(look, opened, func(now promptedit.Prompt) error {
		var end []byte
		if end, enter, err = t.encodeEnter(); err != nil {
			return err
		}
		if revision(text) == opened {
			return nil // written again, unsure line breaks would be lost
		}
		if err := promptedit.Write(t, now, text); err != nil {
			return err
		}
		if len(end) == 0 {
			return nil
		}
		return t.send(end)
	})
	return enter, err
}

func (t *promptPane) encodeEnter() (end, enter []byte, err error) {
	t.p.mu.Lock()
	defer t.p.mu.Unlock()
	if t.p.emu == nil {
		return nil, nil, errPaneEnded
	}
	if end, err = endPaste(t.p.emu, t.agent, inputTarget()); err != nil {
		return nil, nil, err
	}
	enter, err = t.p.emu.EncodeKey(vt.Key{Code: vt.KeyEnter}, inputTarget())
	return end, enter, err
}
