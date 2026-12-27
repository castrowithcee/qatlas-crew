package client

import (
	"encoding/base64"
	"encoding/json"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// SudoHeld is how sudo stands on a connection as far as those know who use it, which keep it up to date together.
type SudoHeld struct {
	Open  bool      // for further requests, never for a grant that is used up
	Until time.Time // zero without a limit
	Asked bool      // the server was asked how sudo stands
}

// StartSudo asks sudo on the machine of the server for the rights of root, for as long as keep says, one of
// api.SudoStart.Keep. A later Sync calls done, as for the other methods here.
func (c *Client) StartSudo(keep string, done func(api.SudoState, error)) {
	c.Call(api.MethodSudoStart, api.SudoStart{Keep: keep}, sudoState(done))
}

// AnswerSudo agrees to what sudo asks, with the password if it wants one, else nil. The password is overwritten.
func (c *Client) AnswerSudo(password []byte, done func(api.SudoState, error)) {
	defer clear(password)
	if c.out == nil {
		done(api.SudoState{}, ErrClosed)
		return
	}
	const before, after = `{"password":"`, `"}`
	size := base64.StdEncoding.EncodedLen(len(password))
	params := append(make([]byte, 0, len(before)+size+len(after)), before...)
	params = append(base64.StdEncoding.AppendEncode(params, password), after...)
	c.request(&proto.Message{Method: api.MethodSudoAnswer, Params: params, Secret: true}, sudoState(done))
}

// ReadSudo reads how sudo stands on this connection.
func (c *Client) ReadSudo(done func(api.SudoState, error)) {
	c.Call(api.MethodSudoState, nil, sudoState(done))
}

// StopSudo ends sudo on this connection at once, or gives up its question.
func (c *Client) StopSudo(done func(error)) {
	c.Call(api.MethodSudoStop, nil, func(_ json.RawMessage, err error) { done(err) })
}

func sudoState(done func(api.SudoState, error)) func(json.RawMessage, error) {
	return func(res json.RawMessage, err error) {
		var out api.SudoState
		if err == nil {
			err = json.Unmarshal(res, &out)
		}
		done(out, err)
	}
}
