package server

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// pastedFolder of the state folder holds the images that were pasted. They go
// with the programs of the session.
const pastedFolder = "pasted"

var errNoKeep = errors.New("the server keeps no state, so no copy of the file could be kept")

func init() {
	methods[api.MethodPanePasteImage] = handle((*client).panePasteImage)
}

// imageUpload is an image of which only a part has arrived. It is kept in
// memory, so nothing is left if the rest never comes.
type imageUpload struct {
	pane state.ID
	size int
	kind string // the extension of the file
	data []byte
}

// pastedImages guards the folder of the images.
type pastedImages struct {
	mu   sync.Mutex
	over bool // the session has ended
}

func (c *client) panePasteImage(p api.PanePasteImage) (any, error) {
	u := c.upload
	c.upload = nil // a refused part ends the transfer
	if err := c.shows(p.Pane, p.Offset == 0); err != nil {
		return nil, err
	}
	if p.Offset == 0 {
		switch {
		case p.Size < 1 || p.Size > api.MaxPasteImage:
			return nil, invalid("an image has at most 16 MiB")
		case api.ImageType(p.Data) == "":
			return nil, invalid("this is no image that can be pasted")
		}
		u = &imageUpload{pane: p.Pane, size: p.Size, kind: api.ImageType(p.Data)}
	}
	if u == nil || u.pane != p.Pane || u.size != p.Size || p.Offset != len(u.data) ||
		len(p.Data) == 0 || len(p.Data) > u.size-len(u.data) {
		return nil, invalid("the part does not continue an image")
	}
	u.data = append(u.data, p.Data...)
	if len(u.data) < u.size {
		c.upload = u
		return nil, nil
	}
	return deferred(func() (any, error) { return nil, c.pasteUpload(u) }), nil
}

// shows reports with an error that the client is not attached or that the pane
// is gone, with now also that the client does not show it.
func (c *client) shows(id state.ID, now bool) error {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	switch {
	case !c.attached:
		return errNotAttached
	case c.popup != nil && c.popup.id == id:
		return nil
	case c.s.panes[id] == nil:
		return c.s.noPane(id)
	case now && !slices.Contains(c.s.visible(c), id):
		return invalid("the client does not show the pane")
	}
	return nil
}

// pasteUpload keeps a complete image and pastes its path. Without that the file
// goes again, for nobody knows of it.
func (c *client) pasteUpload(u *imageUpload) error {
	path, err := c.s.keepPasted(u.data, u.kind)
	if err != nil {
		c.s.log.Warn("a pasted image could not be kept", "err", cause(err))
		return invalid("the image could not be written there")
	}
	err = c.shows(u.pane, false)
	if err == nil {
		var target *pane
		if target, err = c.acting(u.pane); err == nil {
			err = target.pastePath(path, false)
		}
	}
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}

func (s *Server) pastedDir() string { return filepath.Join(s.opts.StateDir, pastedFolder) }

// keepPasted writes an image into a new file only the user can read.
func (s *Server) keepPasted(data []byte, kind string) (string, error) {
	s.pasted.mu.Lock()
	defer s.pasted.mu.Unlock()
	if s.pasted.over {
		return "", errStopping
	}
	if s.opts.StateDir == "" {
		return "", errNoKeep
	}
	dir, err := filepath.Abs(s.pastedDir())
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "image-*."+kind)
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// dropPasted removes the images of programs that no longer run.
func (s *Server) dropPasted() {
	if s.opts.StateDir == "" {
		return
	}
	if err := os.RemoveAll(s.pastedDir()); err != nil {
		s.log.Warn("pasted images could not be removed", "err", cause(err))
	}
}

// end removes the images with the session, after which none is kept any more.
func (p *pastedImages) end(s *Server) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.over = true
	s.dropPasted()
}
