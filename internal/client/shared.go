package client

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// asking passes on the answer to the request m. If the server refuses it for folders where others may write, the person
// is asked first, and the same request goes again. It has changed nothing before that.
func (c *Client) asking(m *proto.Message, done func(json.RawMessage, error)) func(json.RawMessage, error) {
	method, params := m.Method, m.Params
	return func(res json.RawMessage, err error) {
		q, shared := sharedOf(err)
		if !shared || c.Sudo.Confirm == nil {
			done(res, err)
			return
		}
		c.Sudo.Confirm(q, func(yes bool) {
			if !yes {
				done(nil, &proto.Error{Code: api.CodeSudoShared, Message: sharedIn(q)})
				return
			}
			c.Call(api.MethodSudoConfirm, api.SudoConfirm{Question: q.Question}, func(_ json.RawMessage, err error) {
				switch {
				case err != nil:
					done(nil, err)
				case c.out == nil:
					done(nil, ErrClosed)
				default:
					again := &proto.Message{Method: method, Params: params}
					c.request(again, c.asking(again, done))
				}
			})
		})
	}
}

func sharedOf(err error) (q api.SudoShared, ok bool) {
	var e *proto.Error
	if !errors.As(err, &e) || e.Code != api.CodeSudoShared || json.Unmarshal(e.Data, &q) != nil {
		return q, false
	}
	return q, q.Question != "" && len(q.Folders) > 0
}

func sharedIn(q api.SudoShared) string {
	if more := q.Total - 1; more > 0 {
		return fmt.Sprintf("others may write in %s and %d more", q.Folders[0].Path, more)
	}
	return "others may write in " + q.Folders[0].Path
}
