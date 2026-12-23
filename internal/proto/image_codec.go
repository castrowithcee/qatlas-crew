package proto

import "encoding/binary"

const placementLen = 8 + 14*4 + 1

// appendChunkHead writes what precedes the pixels of a valid chunk.
func appendChunkHead(b []byte, c *ImageChunk) []byte {
	b = append(append(b, byte(len(c.Pane))), c.Pane...)
	b = binary.BigEndian.AppendUint64(b, c.Key)
	b = binary.BigEndian.AppendUint32(b, c.Width)
	b = binary.BigEndian.AppendUint32(b, c.Height)
	b = append(b, byte(c.Format))
	b = binary.BigEndian.AppendUint32(b, c.Total)
	return binary.BigEndian.AppendUint32(b, c.Offset)
}

// EncodeImageChunk validates c and returns its binary form.
func EncodeImageChunk(c *ImageChunk) ([]byte, error) {
	if err := c.validate(); err != nil {
		return nil, err
	}
	return append(appendChunkHead(nil, c), c.Data...), nil
}

// DecodeImageChunk parses and validates an image payload from the peer. Data
// of the result points into b.
func DecodeImageChunk(b []byte) (*ImageChunk, error) {
	r := &reader{b: b}
	c := &ImageChunk{Pane: string(r.take(int(r.u8()))), Key: r.u64(), Width: r.u32(), Height: r.u32(),
		Format: PixelFormat(r.u8()), Total: r.u32(), Offset: r.u32()}
	if r.bad {
		return nil, badImage("truncated")
	}
	c.Data = r.b
	if err := c.validate(); err != nil {
		return nil, err
	}
	return c, nil
}

// EncodePlacements validates p and returns its binary form.
func EncodePlacements(p *Placements) ([]byte, error) {
	if err := p.validate(); err != nil {
		return nil, err
	}
	b := append([]byte{byte(len(p.Pane))}, p.Pane...)
	b = binary.BigEndian.AppendUint64(b, p.Revision)
	b = binary.BigEndian.AppendUint16(b, uint16(len(p.List)))
	for i := range p.List {
		b = appendPlacement(b, &p.List[i])
	}
	b = append(b, byte(len(p.Keep)))
	for _, k := range p.Keep {
		b = binary.BigEndian.AppendUint64(b, k)
	}
	return b, nil
}

func appendPlacement(b []byte, p *ImagePlacement) []byte {
	b = binary.BigEndian.AppendUint64(b, p.Key)
	for _, v := range [...]uint32{p.ID, uint32(p.Col), uint32(p.Row), p.OffsetX, p.OffsetY, p.Cols, p.Rows,
		p.Width, p.Height, p.SourceX, p.SourceY, p.SourceWidth, p.SourceHeight, uint32(p.Z)} {
		b = binary.BigEndian.AppendUint32(b, v)
	}
	if p.Behind {
		return append(b, 1)
	}
	return append(b, 0)
}

func (r *reader) placement() (ImagePlacement, error) {
	p := ImagePlacement{Key: r.u64(), ID: r.u32(), Col: int32(r.u32()), Row: int32(r.u32()),
		OffsetX: r.u32(), OffsetY: r.u32(), Cols: r.u32(), Rows: r.u32(), Width: r.u32(), Height: r.u32(),
		SourceX: r.u32(), SourceY: r.u32(), SourceWidth: r.u32(), SourceHeight: r.u32(), Z: int32(r.u32())}
	layer := r.u8()
	if layer > 1 {
		return p, badImage("layer %d", layer)
	}
	p.Behind = layer == 1
	return p, nil
}

// DecodePlacements parses and validates a placements payload from the peer.
func DecodePlacements(b []byte) (*Placements, error) {
	r := &reader{b: b}
	p := &Placements{Pane: string(r.take(int(r.u8()))), Revision: r.u64()}
	// Both counts are checked against the bytes left before anything is made.
	n := int(r.u16())
	if n > MaxPlacements || n*placementLen > len(r.b) {
		return nil, badImage("%d placements", n)
	}
	if n > 0 {
		p.List = make([]ImagePlacement, n)
	}
	for i := range p.List {
		var err error
		if p.List[i], err = r.placement(); err != nil {
			return nil, err
		}
	}
	kept := int(r.u8())
	if kept > MaxKeptImages || kept*8 > len(r.b) {
		return nil, badImage("%d kept images", kept)
	}
	for range kept {
		p.Keep = append(p.Keep, r.u64())
	}
	if r.bad || len(r.b) != 0 {
		return nil, badImage("truncated or trailing bytes")
	}
	if err := p.validate(); err != nil {
		return nil, err
	}
	return p, nil
}
