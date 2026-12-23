package proto

import (
	"bytes"
	"errors"
	"reflect"
	"testing"
)

func exampleChunk() *ImageChunk {
	return &ImageChunk{Pane: "p-1", Key: 7, Width: 2, Height: 2, Format: PixelRGBA, Total: 16, Offset: 8,
		Data: []byte{1, 2, 3, 4, 5, 6, 7, 8}}
}

func examplePlacements() *Placements {
	return &Placements{Pane: "p-1", Revision: 5, Keep: []uint64{3}, List: []ImagePlacement{
		{Key: 7, ID: 1, Col: -1, Row: -2, OffsetX: 3, OffsetY: 4, Cols: 5, Rows: 6, Width: 50, Height: 120,
			SourceX: 1, SourceY: 2, SourceWidth: 8, SourceHeight: 9, Z: -3, Behind: true},
		{Key: 8, Col: 2, Row: 1, Cols: 1, Rows: 1, Width: 10, Height: 20, Z: 1},
	}}
}

func TestImageExamples(t *testing.T) {
	chunk, err := EncodeImageChunk(exampleChunk())
	if err != nil {
		t.Fatal(err)
	}
	list, err := EncodePlacements(examplePlacements())
	if err != nil {
		t.Fatal(err)
	}
	file := example(t, "image_chunk.hex", hexDump(frameBytes(t, FrameImage, chunk)))
	ft, p, err := ReadFrame(bytes.NewReader(unhex(t, file)))
	if got, derr := DecodeImageChunk(p); err != nil || derr != nil || ft != FrameImage ||
		!reflect.DeepEqual(got, exampleChunk()) {
		t.Errorf("chunk: %+v %v %v", got, err, derr)
	}
	file = example(t, "image_placements.hex", hexDump(frameBytes(t, FramePlacements, list)))
	ft, p, err = ReadFrame(bytes.NewReader(unhex(t, file)))
	if got, derr := DecodePlacements(p); err != nil || derr != nil || ft != FramePlacements ||
		!reflect.DeepEqual(got, examplePlacements()) {
		t.Errorf("placements: %+v %v %v", got, err, derr)
	}
}

func TestImageChunkLimits(t *testing.T) {
	mut := map[string]func(*ImageChunk){
		"no pane":      func(c *ImageChunk) { c.Pane = "" },
		"long pane":    func(c *ImageChunk) { c.Pane = repeat("p", maxPaneID+1) },
		"no width":     func(c *ImageChunk) { c.Width, c.Total = 0, 0 },
		"too wide":     func(c *ImageChunk) { c.Width, c.Total = MaxImageSide+1, (MaxImageSide+1)*8 },
		"too high":     func(c *ImageChunk) { c.Height, c.Total = MaxImageSide+1, (MaxImageSide+1)*8 },
		"format":       func(c *ImageChunk) { c.Format = 3 },
		"total":        func(c *ImageChunk) { c.Total = 15 },
		"too large":    func(c *ImageChunk) { c.Width, c.Height, c.Total = 5000, 5000, 100_000_000 },
		"wrapped size": func(c *ImageChunk) { c.Width, c.Height, c.Total = 1<<31, 1<<31, 0 },
		"no data":      func(c *ImageChunk) { c.Data = nil },
		"big chunk": func(c *ImageChunk) {
			c.Width, c.Height, c.Total, c.Offset = 1000, 1000, 4_000_000, 0
			c.Data = make([]byte, ImageChunkBytes+1)
		},
		"past the end": func(c *ImageChunk) { c.Offset = 9 },
		"huge offset":  func(c *ImageChunk) { c.Offset = 1<<32 - 1 },
	}
	for name, f := range mut {
		c := exampleChunk()
		f(c)
		if _, err := EncodeImageChunk(c); !errors.Is(err, ErrBadImage) {
			t.Errorf("%s: encode %v", name, err)
		}
		if c.Pane != "" && len(c.Pane) <= maxPaneID {
			if _, err := DecodeImageChunk(append(appendChunkHead(nil, c), c.Data...)); !errors.Is(err, ErrBadImage) {
				t.Errorf("%s: decode %v", name, err)
			}
		}
	}
	good, _ := EncodeImageChunk(exampleChunk())
	if _, err := DecodeImageChunk(good[:10]); !errors.Is(err, ErrBadImage) {
		t.Error("truncated header accepted")
	}
}

func TestPlacementsLimits(t *testing.T) {
	mut := map[string]func(*Placements){
		"no pane":    func(p *Placements) { p.Pane = "" },
		"revision 0": func(p *Placements) { p.Revision = 0 },
		"too many":   func(p *Placements) { p.List = make([]ImagePlacement, MaxPlacements+1) },
		"kept":       func(p *Placements) { p.Keep = make([]uint64, MaxKeptImages+1) },
	}
	for name, f := range mut {
		p := examplePlacements()
		f(p)
		if _, err := EncodePlacements(p); !errors.Is(err, ErrBadImage) {
			t.Errorf("%s: %v", name, err)
		}
	}
	full := &Placements{Pane: "p", Revision: 1, List: make([]ImagePlacement, MaxPlacements),
		Keep: make([]uint64, MaxKeptImages)}
	b, err := EncodePlacements(full)
	if err != nil || len(b) > MaxFrame {
		t.Fatalf("largest list: %d %v", len(b), err)
	}
	if got, err := DecodePlacements(b); err != nil || !reflect.DeepEqual(got, full) {
		t.Errorf("largest list: %v", err)
	}
}

func TestDecodePlacementsRefuses(t *testing.T) {
	good, _ := EncodePlacements(examplePlacements())
	head := 1 + 3 + 8 // pane and revision
	edit := func(at int, v ...byte) []byte {
		b := bytes.Clone(good)
		copy(b[at:], v)
		return b
	}
	for name, in := range map[string][]byte{
		"empty":      nil,
		"revision 0": edit(4, make([]byte, 8)...),
		"count":      edit(head, 0xFF, 0xFF),
		"announced":  append(bytes.Clone(good[:head]), 0x10, 0),
		"layer":      edit(head+2+placementLen-1, 2),
		"kept":       edit(len(good)-9, MaxKeptImages+1),
		"truncated":  good[:len(good)-1],
		"trailing":   append(bytes.Clone(good), 0),
	} {
		if _, err := DecodePlacements(in); !errors.Is(err, ErrBadImage) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
