package vt

import (
	"bytes"
	"errors"
	"image"
	imgcolor "image/color"
	"image/png"
	"sync"

	"go.mitchellh.com/libghostty"
)

// Image limits, as herdr has them.
const (
	// MaxImageBytes is the image storage of each screen of one emulator.
	MaxImageBytes = 64 << 20
	// MaxImageCommandBytes is the largest single image command of a program.
	// Longer images come in chunks.
	MaxImageCommandBytes = 16 << 20
	// MaxPlacements is the most placements Images returns.
	MaxPlacements = 4096
	// MaxOffscreenImages and MaxOffscreenBytes bound the images Offscreen keeps.
	MaxOffscreenImages = 16
	MaxOffscreenBytes  = 64 << 20

	// maxImageSide is the largest width or height libghostty accepts.
	maxImageSide = 10_000
	// placeholder is the character of a cell that shows part of an image.
	placeholder = "\U0010EEEE"
)

var errImage = errors.New("vt: unusable image")

// installPNG sets the PNG decoder, which libghostty has once per process.
var installPNG = sync.OnceValue(func() error { return libghostty.SysSetDecodePng(decodePNG) })

// EnableImages offers programs the Kitty graphics protocol, with image data in
// the stream, in files or in shared memory, see sources.go. Call it right after
// New or Restore. Without it programs get no answer to a graphics query.
func (e *Emulator) EnableImages() error {
	if err := installPNG(); err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	command, storage := uint(MaxImageCommandBytes), uint64(MaxImageBytes)
	it, err := libghostty.NewRenderStateImageIterator()
	if err != nil {
		return err
	}
	if err := errors.Join(
		e.term.SetAPCMaxBytesKitty(&command),
		e.term.SetKittyImageStorageLimit(&storage),
		e.term.SetKittyImageMediumFile(false),
		e.term.SetKittyImageMediumTempFile(nil),
		e.term.SetKittyImageMediumSharedMem(false),
	); err != nil {
		it.Close()
		return err
	}
	e.images.Close()
	e.images, e.sources = it, &sourceScan{}
	return nil
}

// decodePNG turns a program's PNG into RGBA. The size is checked before any
// pixel is decoded, and a panic of the decoder only fails the image.
func decodePNG(data []byte) (img *libghostty.SysImage, err error) {
	defer func() {
		if recover() != nil {
			img, err = nil, errImage
		}
	}()
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	w, h := cfg.Width, cfg.Height
	if w <= 0 || h <= 0 || w > maxImageSide || h > maxImageSide || uint64(w)*uint64(h)*4 > MaxImageBytes {
		return nil, errImage
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return &libghostty.SysImage{Width: uint32(w), Height: uint32(h), Data: straightRGBA(src)}, nil
}

// straightRGBA returns the pixels with straight alpha, row by row.
func straightRGBA(src image.Image) []byte {
	b := src.Bounds()
	if n, ok := src.(*image.NRGBA); ok && n.Stride == 4*b.Dx() {
		return n.Pix
	}
	out := make([]byte, 0, 4*b.Dx()*b.Dy())
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := imgcolor.NRGBAModel.Convert(src.At(x, y)).(imgcolor.NRGBA)
			out = append(out, c.R, c.G, c.B, c.A)
		}
	}
	return out
}
