package client

import (
	"encoding/json"
	"errors"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	// uploadPart and uploadWindow bound what is on its way at a time, for input
	// has to wait behind that.
	// shortcut: about 1.3 MB/s at a round trip of 100 ms, measure the way to the
	// server when that is too slow.
	uploadPart   = 64 << 10
	uploadWindow = 2
	maxUploads   = 4
)

var errUploads = errors.New("too many files are still on their way")

// upload is an image or a script on its way to the server.
type upload struct {
	method string
	part   func(offset int, data []byte) any // the arguments of method
	data   []byte
	sent   int // bytes
	open   int // parts without an answer
	over   bool
	done   func(json.RawMessage, error) // gets the answer to the last part
}

// TakesImages reports whether the server takes images that are pasted.
func (c *Client) TakesImages() bool { return c.Can(proto.CapPasteImage) }

// PasteImage has the server keep an image as a file and paste its path into a
// pane. It is sent in parts between everything else. A later Sync calls done.
func (c *Client) PasteImage(pane state.ID, data []byte, done func(error)) {
	c.upload(&upload{method: api.MethodPanePasteImage, data: data,
		part: func(offset int, part []byte) any {
			return api.PanePasteImage{Pane: pane, Size: len(data), Offset: offset, Data: part}
		},
		done: func(_ json.RawMessage, err error) { done(err) }})
}

// TakesScripts reports whether the server keeps scripts of another machine.
func (c *Client) TakesScripts() bool { return c.Can(proto.CapScripts) }

// KeepScript has the server keep a script as a file, in the way of PasteImage.
// done gets the path of the file there, which is untrusted.
func (c *Client) KeepScript(name string, data []byte, done func(path string, err error)) {
	c.upload(&upload{method: api.MethodScriptKeep, data: data,
		part: func(offset int, part []byte) any {
			return api.ScriptKeep{Name: name, Size: len(data), Offset: offset, Data: part}
		},
		done: func(res json.RawMessage, err error) {
			var kept api.ScriptKept
			if err == nil {
				err = json.Unmarshal(res, &kept)
			}
			done(kept.Path, err)
		}})
}

func (c *Client) upload(u *upload) {
	if len(c.uploads) == maxUploads {
		u.done(nil, errUploads)
		return
	}
	c.uploads = append(c.uploads, u)
	if len(c.uploads) == 1 {
		c.sendParts()
	}
}

func (c *Client) sendParts() {
	if len(c.uploads) == 0 {
		return
	}
	u := c.uploads[0]
	// An empty file has one part too.
	for u.open < uploadWindow && (u.sent < len(u.data) || u.sent+u.open == 0) && !u.over {
		method, part := u.method, u.data[u.sent:min(u.sent+uploadPart, len(u.data))]
		params := u.part(u.sent, part)
		u.sent += len(part)
		u.open++
		c.Call(method, params, func(res json.RawMessage, err error) { c.partSent(u, res, err) })
	}
}

func (c *Client) partSent(u *upload, res json.RawMessage, err error) {
	u.open--
	if u.over {
		return
	}
	if err != nil || u.open == 0 && u.sent == len(u.data) {
		u.over = true
		c.uploads = c.uploads[1:]
		u.done(res, err)
	}
	c.sendParts()
}
