// Reading a device independent bitmap follows herdr
// (src/platform/windows/clipboard_image.rs), Copyright herdr contributors,
// licensed under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package clipboard

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"math/bits"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

const (
	maxSide   = 16384
	maxPixels = 16 << 20

	dibRGB, dibFields, dibAlphaFields = 0, 3, 6 // compressions
)

// channel is a color of a pixel with 32 bits.
type channel struct {
	mask  uint32
	shift int
}

func (c channel) valid() bool {
	top := c.mask >> c.shift
	return c.mask != 0 && top&(top+1) == 0
}

func (c channel) of(pixel uint32) uint8 {
	most := uint64(c.mask >> c.shift)
	return uint8((uint64(pixel&c.mask>>c.shift)*255 + most/2) / most)
}

// dib is the bitmap that Windows puts on the clipboard, a BMP file without its
// file header.
type dib struct {
	width, height int
	topDown       bool
	stride        int
	pixels        []byte
	bytes         int        // of a pixel
	channels      [4]channel // red, green, blue and alpha, which may have no mask
}

func dibToPNG(data []byte) ([]byte, error) {
	d, err := parseDIB(data)
	if err != nil {
		return nil, err
	}
	img := d.image()
	for _, level := range []png.CompressionLevel{png.BestSpeed, png.DefaultCompression} {
		var out bytes.Buffer
		if err := (&png.Encoder{CompressionLevel: level}).Encode(&out, img); err != nil {
			return nil, ErrNoImage
		}
		if out.Len() <= api.MaxPasteImage {
			return out.Bytes(), nil
		}
	}
	return nil, ErrTooLarge
}

func parseDIB(data []byte) (d dib, err error) {
	le := binary.LittleEndian
	if len(data) < 40 {
		return d, ErrNoImage
	}
	header := le.Uint32(data)
	switch header {
	case 40, 52, 56, 108, 124:
	default:
		return d, ErrNoImage
	}
	width, height := int64(int32(le.Uint32(data[4:]))), int64(int32(le.Uint32(data[8:])))
	d.topDown = height < 0
	height = max(height, -height)
	switch {
	case uint64(len(data)) < uint64(header) || width <= 0 || height == 0 || le.Uint16(data[12:]) != 1:
		return d, ErrNoImage
	case width > maxSide || height > maxSide || width*height > maxPixels:
		return d, ErrTooLarge
	}
	d.width, d.height = int(width), int(height)
	masks, ok := d.format(data, header)
	depth := int64(d.bytes)
	stride := (width*depth + 3) / 4 * 4
	from := int64(header) + int64(masks) + int64(le.Uint32(data[32:]))*4 // a palette, which pixels do not need
	if !ok || from+stride*height > int64(len(data)) {
		return d, ErrNoImage
	}
	d.stride, d.pixels = int(stride), data[from:from+stride*height]
	return d, nil
}

// format finds how a pixel is stored, and how many bytes of masks follow the
// header.
func (d *dib) format(data []byte, header uint32) (masks int, ok bool) {
	depth, compression := binary.LittleEndian.Uint16(data[14:]), binary.LittleEndian.Uint32(data[16:])
	d.bytes = int(depth / 8)
	count := 3
	switch {
	case (depth == 24 || depth == 32) && compression == dibRGB:
		d.channels = [4]channel{{0xff0000, 16}, {0xff00, 8}, {0xff, 0}, {}}
		return 0, true
	case depth != 32 || compression != dibFields && compression != dibAlphaFields:
		return 0, false
	case header == 52 && compression == dibAlphaFields: // has no room for the fourth mask
		return 0, false
	case header >= 56 || compression == dibAlphaFields:
		count = 4
	}
	if header == 40 {
		masks = 4 * count
	}
	return masks, len(data) >= 40+4*count && d.readMasks(data[40:40+4*count])
}

func (d *dib) readMasks(data []byte) bool {
	var all uint32
	for i := range len(data) / 4 {
		mask := binary.LittleEndian.Uint32(data[4*i:])
		if i == 3 && mask == 0 {
			break
		}
		c := channel{mask, bits.TrailingZeros32(mask)}
		if !c.valid() || all&mask != 0 {
			return false
		}
		d.channels[i], all = c, all|mask
	}
	return true
}

func (d *dib) image() image.Image {
	out := image.NewNRGBA(image.Rect(0, 0, d.width, d.height))
	seen := false // a pixel that is not fully transparent
	for y := range d.height {
		row := d.height - 1 - y
		if d.topDown {
			row = y
		}
		from := d.pixels[row*d.stride:]
		to := out.Pix[y*out.Stride:]
		for x := range d.width {
			p := from[x*d.bytes:]
			pixel := uint32(p[0]) | uint32(p[1])<<8 | uint32(p[2])<<16
			if d.bytes == 4 {
				pixel |= uint32(p[3]) << 24
			}
			for i, c := range d.channels[:3] {
				to[4*x+i] = c.of(pixel)
			}
			to[4*x+3] = 255
			if c := d.channels[3]; c.mask != 0 {
				to[4*x+3] = c.of(pixel)
			}
			seen = seen || to[4*x+3] != 0
		}
	}
	if !seen { // Windows names a mask for alpha also where nothing has set it
		for i := 3; i < len(out.Pix); i += 4 {
			out.Pix[i] = 255
		}
	}
	return out
}

// trimPNG cuts off what the memory of the clipboard holds after the end of a
// PNG. It returns nil for anything else.
func trimPNG(data []byte) []byte {
	if api.ImageType(data) != "png" {
		return nil
	}
	for at := 8; len(data)-at >= 12; {
		size := int64(binary.BigEndian.Uint32(data[at:]))
		if size > int64(len(data)-at-12) {
			return nil
		}
		end := at + 12 + int(size)
		if string(data[at+4:at+8]) == "IEND" {
			return data[:end]
		}
		at = end
	}
	return nil
}
