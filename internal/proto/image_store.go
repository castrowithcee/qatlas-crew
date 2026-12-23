package proto

// Picture is a complete image. Pixels belong to the store and must not be
// changed.
type Picture struct {
	Width, Height uint32
	Format        PixelFormat
	Pixels        []byte
}

// ImageStore is the images and placements of the panes as a client knows them.
// The zero value is empty. It is not safe for concurrent use. An error of Add
// or Place is a protocol error: the caller closes the connection.
type ImageStore struct{ panes map[string]*paneImages }

type paneImages struct {
	placements *Placements
	images     map[uint64]*heldImage
}

type heldImage struct {
	Picture
	total int
}

func (s *ImageStore) pane(id string) *paneImages {
	p := s.panes[id]
	if p == nil {
		if s.panes == nil {
			s.panes = map[string]*paneImages{}
		}
		p = &paneImages{images: map[uint64]*heldImage{}}
		s.panes[id] = p
	}
	return p
}

// Add appends a chunk to its image. A chunk at offset 0 starts the image anew,
// any other must continue it.
func (s *ImageStore) Add(c *ImageChunk) error {
	if err := c.validate(); err != nil {
		return err
	}
	var img *heldImage
	if p := s.panes[c.Pane]; p != nil {
		img = p.images[c.Key]
	}
	if c.Offset == 0 {
		var err error
		if img, err = s.pane(c.Pane).start(c); err != nil {
			return err
		}
	}
	if img == nil || int(c.Offset) != len(img.Pixels) || int(c.Total) != img.total ||
		c.Width != img.Width || c.Height != img.Height || c.Format != img.Format {
		return badImage("chunk does not continue the image")
	}
	img.grow(c.Data)
	return nil
}

// start reserves room in the limits of the pane, not yet in memory.
func (p *paneImages) start(c *ImageChunk) (*heldImage, error) {
	total, count := int(c.Total), 1
	for key, img := range p.images {
		if key != c.Key {
			total += img.total
			count++
		}
	}
	if total > MaxImageBytes || count > MaxPlacements+MaxKeptImages {
		return nil, badImage("pane holds too many images")
	}
	img := &heldImage{Picture{Width: c.Width, Height: c.Height, Format: c.Format}, int(c.Total)}
	p.images[c.Key] = img
	return img, nil
}

// grow appends data. Memory follows the bytes that arrived, never beyond total.
func (h *heldImage) grow(data []byte) {
	if need := len(h.Pixels) + len(data); need > cap(h.Pixels) {
		b := make([]byte, len(h.Pixels), min(max(2*cap(h.Pixels), need), h.total))
		copy(b, h.Pixels)
		h.Pixels = b
	}
	h.Pixels = append(h.Pixels, data...)
}

// Place replaces the placements of a pane and forgets the images, also
// unfinished ones, that p neither places nor keeps. The store holds on to p.
func (s *ImageStore) Place(p *Placements) error {
	if err := p.validate(); err != nil {
		return err
	}
	held := s.pane(p.Pane)
	wanted := make(map[uint64]bool, len(p.List)+len(p.Keep))
	for _, pl := range p.List {
		wanted[pl.Key] = true
	}
	for _, key := range p.Keep {
		wanted[key] = true
	}
	for key := range held.images {
		if !wanted[key] {
			delete(held.images, key)
		}
	}
	held.placements = p
	return nil
}

// Placements returns the last list of a pane, nil if it has none.
func (s *ImageStore) Placements(pane string) *Placements {
	if p := s.panes[pane]; p != nil {
		return p.placements
	}
	return nil
}

// Picture returns an image of a pane. It reports false while pixels are
// missing: a placement of that key cannot be shown yet.
func (s *ImageStore) Picture(pane string, key uint64) (Picture, bool) {
	if p := s.panes[pane]; p != nil {
		if img := p.images[key]; img != nil && len(img.Pixels) == img.total {
			return img.Picture, true
		}
	}
	return Picture{}, false
}

// Drop forgets everything of a pane, to be called when it closes.
func (s *ImageStore) Drop(pane string) { delete(s.panes, pane) }
