// Which images outside the view a client keeps follows herdr
// (src/kitty_graphics/surface.rs), Copyright herdr contributors, licensed
// under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package server

import (
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

func (s *Server) terminalImages() bool {
	if s.settings == nil {
		return config.Default().TerminalImages
	}
	return s.settings.Config().TerminalImages
}

// imageView is the images of the screen the grid holds, without pixels. They
// stay in the emulator until a chunk of them is sent. list and images are
// never changed, only replaced: frames share them.
type imageView struct {
	mark     uint64 // vt.Screen.Images of the last reading
	revision uint64 // grows with every change
	alt      bool   // the alternate screen is in view
	images   []vt.Image
	list     []proto.ImagePlacement
}

// readImages follows a change of the screen. The caller holds p.mu.
func (p *pane) readImages(mark uint64) {
	p.images.alt = p.emu.Modes().Alternate
	if mark == p.images.mark {
		return
	}
	got, err := p.emu.Images(nil)
	if err != nil {
		p.s.log.Warn("reading the images failed", "pane", p.id, "err", cause(err))
		return
	}
	p.images.mark = mark
	p.images.update(got)
}

// update leaves out what a client would refuse.
func (v *imageView) update(got vt.Images) {
	var images []vt.Image
	var list []proto.ImagePlacement
	total, sendable := 0, map[uint64]bool{}
	for _, img := range got.Images {
		if img.Bytes == 0 || img.Width > proto.MaxImageSide || img.Height > proto.MaxImageSide ||
			total+img.Bytes > proto.MaxImageBytes {
			continue
		}
		total += img.Bytes
		sendable[img.Key] = true
		images = append(images, img)
	}
	for i := range got.Placements {
		if pl := &got.Placements[i]; sendable[pl.Image.Key] && len(list) < proto.MaxPlacements {
			list = append(list, wirePlacement(pl))
		}
	}
	sameImage := func(a, b vt.Image) bool { return a.ImageRef == b.ImageRef }
	if !slices.Equal(list, v.list) || !slices.EqualFunc(images, v.images, sameImage) {
		v.images, v.list = images, list
		v.revision++
	}
}

func wirePlacement(p *vt.Placement) proto.ImagePlacement {
	return proto.ImagePlacement{
		Key: p.Image.Key, ID: p.ID, Col: int32(p.Col), Row: int32(p.Row),
		OffsetX: uint32(p.OffsetX), OffsetY: uint32(p.OffsetY), Cols: uint32(p.Cols), Rows: uint32(p.Rows),
		Width: uint32(p.Width), Height: uint32(p.Height), SourceX: uint32(p.SourceX), SourceY: uint32(p.SourceY),
		SourceWidth: uint32(p.SourceWidth), SourceHeight: uint32(p.SourceHeight), Z: p.Z, Behind: p.Behind,
	}
}

// imageBook is what a client holds of the images of a pane.
type imageBook struct {
	revision uint64 // of the imageView, as of the last list
	screen   uint64 // revision of the screen of the last list
	// held are the placed images, then the others, last seen first.
	held    []heldImage
	stalled bool // the emulator has moved on: wait for the next list
}

type heldImage struct {
	vt.Image
	alt    bool // belongs to the alternate screen
	placed bool
	sent   int // bytes of the pixels
}

// placements returns the list a client is missing, nil for nothing. With again
// it is sent also without news. The caller holds p.mu, and the grid is up to
// date unless the program holds its screen.
func (p *pane) placements(b *imageBook, again bool) *proto.Placements {
	v := &p.images
	b.stalled = false
	hides := len(b.held) > 0 && !b.held[len(b.held)-1].placed
	if p.emu == nil || !again && !hides && b.revision == v.revision {
		return nil
	}
	next := p.heldNext(b)
	nothing := len(b.held) == 0 && len(next) == 0
	same := b.revision == v.revision && len(b.held) == len(next)
	b.revision, b.held = v.revision, next
	if nothing || same && !again {
		return nil
	}
	b.screen = p.grid.revision
	out := &proto.Placements{Pane: string(p.id), Revision: b.screen, List: v.list}
	for _, img := range next {
		if !img.placed {
			out.Keep = append(out.Keep, img.Key)
		}
	}
	return out
}

// heldNext returns the images the client is to hold now: those on the screen,
// and of those that left it the ones worth keeping. An image that left before
// all of it was sent is given up.
func (p *pane) heldNext(b *imageBook) []heldImage {
	v := &p.images
	had := make(map[uint64]int, len(b.held))
	for _, img := range b.held {
		had[img.Key] = img.sent
	}
	next := make([]heldImage, 0, len(v.images))
	room := proto.MaxImageBytes
	for _, img := range v.images {
		next = append(next, heldImage{Image: img, alt: v.alt, placed: true, sent: had[img.Key]})
		room -= img.Bytes
		delete(had, img.Key)
	}
	var hidden []heldImage
	var ask []vt.ImageRef // the emulator knows only the images of the screen in use
	for _, img := range b.held {
		if _, left := had[img.Key]; left && img.sent == img.Bytes {
			hidden = append(hidden, img)
			if img.alt == v.alt {
				ask = append(ask, img.ImageRef)
			}
		}
	}
	if len(hidden) == 0 {
		return next
	}
	stored, unsure := p.emu.Offscreen(ask), p.held()
	kept := 0
	for _, img := range hidden {
		if kept == proto.MaxKeptImages {
			break
		}
		if img.Bytes > room || !unsure && img.alt == v.alt && !slices.Contains(stored, img.ImageRef) {
			continue
		}
		img.placed = false
		next = append(next, img)
		room -= img.Bytes
		kept++
	}
	return next
}

// unsent returns the image whose pixels come next, nil if there is none.
func (b *imageBook) unsent() *heldImage {
	if b.stalled {
		return nil
	}
	for i := range b.held {
		if img := &b.held[i]; img.placed && img.sent < img.Bytes {
			return img
		}
	}
	return nil
}

// pixels copies a part of an image. It returns 0 once the image is gone.
func (p *pane) pixels(ref vt.ImageRef, offset int, buf []byte) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.emu == nil {
		return 0
	}
	return p.emu.CopyPixels(ref, offset, buf)
}

// book is what a client has.
type book struct {
	panes   map[state.ID]*shown
	visible []*shown
	turn    int    // the visible pane that sent pixels last
	buf     []byte // for one chunk, only while there are pixels to send
}

func newBook() *book { return &book{panes: map[state.ID]*shown{}} }

type shown struct {
	p        *pane
	revision uint64 // of the screen, 0 if a full one is needed
	images   imageBook
}

// look turns to the panes the client sees now. Of others only what the client
// holds of their images is remembered.
func (b *book) look(n news) {
	b.visible = nil
	seen := map[state.ID]bool{}
	for _, p := range n.panes {
		sh := b.panes[p.id]
		if sh == nil {
			sh = &shown{p: p}
			b.panes[p.id] = sh
		}
		if n.resync[p.id] {
			sh.revision = 0
		}
		seen[p.id] = true
		b.visible = append(b.visible, sh)
	}
	for id, sh := range b.panes {
		if seen[id] {
			continue
		}
		sh.revision = 0
		if len(sh.images.held) == 0 {
			delete(b.panes, id)
		}
	}
}

// closed returns the panes of b that are gone. The caller holds s.mu.
func (s *Server) closed(c *client, b *book) (gone []*shown) {
	for id, sh := range b.panes {
		if s.panes[id] != sh.p && c.popup != sh.p {
			gone = append(gone, sh)
		}
	}
	return gone
}

// forget lets the client drop the images of closed panes. Both sides do so at
// the same point of the stream, so that no chunk meets a pane dropped early.
func (c *client) forget(b *book, gone []*shown) error {
	for _, sh := range gone {
		delete(b.panes, sh.p.id)
		if len(sh.images.held) == 0 {
			continue
		}
		if err := c.conn.SendPlacements(&proto.Placements{Pane: string(sh.p.id), Revision: sh.images.screen}); err != nil {
			return err
		}
	}
	return nil
}

// sendPixels sends one chunk, of another pane each time. It reports false if
// there is nothing to send.
func (c *client) sendPixels() (bool, error) {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	b := c.book
	for range b.visible {
		b.turn = (b.turn + 1) % len(b.visible)
		sh := b.visible[b.turn]
		img := sh.images.unsent()
		if img == nil {
			continue
		}
		if b.buf == nil {
			b.buf = make([]byte, proto.ImageChunkBytes)
		}
		n := sh.p.pixels(img.ImageRef, img.sent, b.buf)
		if n == 0 {
			sh.images.stalled = true
			continue
		}
		err := c.conn.SendImageChunk(&proto.ImageChunk{
			Pane: string(sh.p.id), Key: img.Key, Width: uint32(img.Width), Height: uint32(img.Height),
			Format: proto.PixelFormat(img.Format), // same numbers, pinned by a test
			Total:  uint32(img.Bytes), Offset: uint32(img.sent), Data: b.buf[:n],
		})
		img.sent += n
		return true, err
	}
	b.buf = nil
	return false, nil
}

// await sends pixels until ready has a value. It reports false once the
// connection has ended.
func await[T any](c *client, ready <-chan T) bool {
	for {
		select {
		case <-ready:
			return true
		case <-c.done:
			return false
		default:
		}
		more, err := c.sendPixels()
		if err != nil {
			return false
		}
		if more {
			continue
		}
		select {
		case <-ready:
			return true
		case <-c.done:
			return false
		}
	}
}
