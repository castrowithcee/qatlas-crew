package proto

import (
	"bytes"
	"errors"
	"testing"
)

// half returns the first or second half of a 2x2 RGBA image.
func half(key uint64, offset uint32) *ImageChunk {
	c := exampleChunk()
	c.Key, c.Offset, c.Data = key, offset, bytes.Repeat([]byte{byte(offset + 1)}, 8)
	return c
}

func place(keys ...uint64) *Placements {
	p := &Placements{Pane: "p-1", Revision: 1}
	for _, k := range keys {
		p.List = append(p.List, ImagePlacement{Key: k})
	}
	return p
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func shown(s *ImageStore, key uint64) bool {
	_, ok := s.Picture("p-1", key)
	return ok
}

func TestImageStoreAssembles(t *testing.T) {
	var s ImageStore
	if s.Placements("p-1") != nil || shown(&s, 7) {
		t.Fatal("empty store is not empty")
	}
	must(t, s.Place(place(7)))
	must(t, s.Add(half(7, 0)))
	if shown(&s, 7) || len(s.Placements("p-1").List) != 1 {
		t.Fatal("half an image is shown")
	}
	must(t, s.Add(half(7, 0))) // abandoned and started again
	must(t, s.Add(half(7, 8)))
	got, ok := s.Picture("p-1", 7)
	if !ok || got.Width != 2 || got.Format != PixelRGBA || len(got.Pixels) != 16 || cap(got.Pixels) != 16 ||
		got.Pixels[0] != 1 || got.Pixels[8] != 9 {
		t.Fatalf("picture %+v %v", got, ok)
	}
}

func TestImageStoreForgets(t *testing.T) {
	var s ImageStore
	must(t, errors.Join(s.Place(place(7)), s.Add(half(7, 0)), s.Add(half(7, 8))))
	kept := place()
	kept.Keep = []uint64{7}
	must(t, s.Place(kept))
	if !shown(&s, 7) {
		t.Fatal("kept image forgotten")
	}
	must(t, s.Place(place(8)))
	if shown(&s, 7) {
		t.Fatal("dropped image still held")
	}
	must(t, s.Add(half(8, 0)))
	must(t, s.Place(place()))
	if err := s.Add(half(8, 8)); !errors.Is(err, ErrBadImage) {
		t.Errorf("chunk of a dropped image: %v", err)
	}
	must(t, s.Add(half(8, 0)))
	s.Drop("p-1")
	if s.Placements("p-1") != nil || len(s.panes) != 0 {
		t.Error("pane not dropped")
	}
}

func TestImageStoreRefusesBrokenSequences(t *testing.T) {
	for name, f := range map[string]func(*ImageChunk){
		"gap":          func(c *ImageChunk) { c.Offset, c.Data = 12, c.Data[:4] },
		"repeat":       func(c *ImageChunk) { c.Offset = 4 },
		"other format": func(c *ImageChunk) { c.Format, c.Total, c.Data = PixelRGB, 12, c.Data[:4] },
		"other size":   func(c *ImageChunk) { c.Width, c.Height = 4, 1 },
		"unknown key":  func(c *ImageChunk) { c.Key = 9 },
		"unknown pane": func(c *ImageChunk) { c.Pane = "q" },
		"invalid":      func(c *ImageChunk) { c.Total = 0 },
	} {
		var s ImageStore
		if err := s.Add(half(7, 0)); err != nil {
			t.Fatal(err)
		}
		c := half(7, 8)
		f(c)
		if err := s.Add(c); !errors.Is(err, ErrBadImage) {
			t.Errorf("%s: %v", name, err)
		}
	}
	var s ImageStore
	if err := s.Place(&Placements{Pane: "p"}); !errors.Is(err, ErrBadImage) {
		t.Errorf("invalid list: %v", err)
	}
}

func TestImageStoreLimitsPerPane(t *testing.T) {
	var s ImageStore
	// 4096x4096 RGBA is exactly MaxImageBytes.
	big := func(pane string, key uint64) *ImageChunk {
		return &ImageChunk{Pane: pane, Key: key, Width: 4096, Height: 4096, Format: PixelRGBA,
			Total: MaxImageBytes, Data: []byte{0}}
	}
	if err := s.Add(big("p", 1)); err != nil {
		t.Fatal(err)
	}
	if got := cap(s.panes["p"].images[1].Pixels); got > 64 {
		t.Errorf("reserved %d bytes for one that arrived", got)
	}
	one := &ImageChunk{Pane: "p", Key: 2, Width: 1, Height: 1, Format: PixelRGB, Total: 3, Data: []byte{0}}
	if err := s.Add(one); !errors.Is(err, ErrBadImage) {
		t.Errorf("over the bytes of the pane: %v", err)
	}
	if err := errors.Join(s.Add(big("p", 1)), s.Add(big("q", 2))); err != nil {
		t.Errorf("restart or another pane: %v", err)
	}
	s.Drop("p")
	for key := range uint64(MaxPlacements + MaxKeptImages) {
		one.Key = key
		if err := s.Add(one); err != nil {
			t.Fatal(key, err)
		}
	}
	one.Key = MaxPlacements + MaxKeptImages
	if err := s.Add(one); !errors.Is(err, ErrBadImage) {
		t.Errorf("over the number of images: %v", err)
	}
}
