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

var errUploads = errors.New("too many images are still on their way")

// upload is an image on its way to the server.
type upload struct {
	pane state.ID
	data []byte
	sent int // bytes
	open int // parts without an answer
	over bool
	done func(error)
}

// TakesImages reports whether the server takes images that are pasted.
func (c *Client) TakesImages() bool { return c.conn.Agreed().Has(proto.CapPasteImage) }

// PasteImage has the server keep an image as a file and paste its path into a
// pane. It is sent in parts between everything else. A later Sync calls done.
func (c *Client) PasteImage(pane state.ID, data []byte, done func(error)) {
	if len(c.uploads) == maxUploads {
		done(errUploads)
		return
	}
	c.uploads = append(c.uploads, &upload{pane: pane, data: data, done: done})
	if len(c.uploads) == 1 {
		c.sendParts()
	}
}

func (c *Client) sendParts() {
	if len(c.uploads) == 0 {
		return
	}
	u := c.uploads[0]
	for u.open < uploadWindow && u.sent < len(u.data) {
		part := api.PanePasteImage{Pane: u.pane, Size: len(u.data), Offset: u.sent,
			Data: u.data[u.sent:min(u.sent+uploadPart, len(u.data))]}
		u.sent += len(part.Data)
		u.open++
		c.Call(api.MethodPanePasteImage, part, func(_ json.RawMessage, err error) { c.partSent(u, err) })
	}
}

func (c *Client) partSent(u *upload, err error) {
	u.open--
	if u.over {
		return
	}
	if err != nil || u.open == 0 && u.sent == len(u.data) {
		u.over = true
		c.uploads = c.uploads[1:]
		u.done(err)
	}
	c.sendParts()
}
