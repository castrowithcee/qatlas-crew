package clipboard

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

const somePNG = "\x89PNG\r\n\x1a\nrest-of-image"

func write(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// The cases follow herdr (src/client/tests/mod.rs, remote_image_file_drop_*).
func TestDroppedImage(t *testing.T) {
	file := write(t, "space test's.PNG", somePNG)
	windows := runtime.GOOS == "windows"
	quoted := "\"" + file + "\"\n"
	escaped := strings.NewReplacer(" ", `\ `, "'", `\'`).Replace(file) + " "
	for _, text := range []string{file, quoted, escaped} {
		if windows && text == escaped {
			continue
		}
		path, ok := DroppedImage(text)
		if !ok || path != file {
			t.Errorf("%q: %q, %t", text, path, ok)
		}
	}
	for _, text := range []string{"", "relative.png\n", strings.TrimSuffix(file, ".PNG") + ".txt", file + "\nextra", "'", "text"} {
		if path, ok := DroppedImage(text); ok {
			t.Errorf("%q counts as the image %q", text, path)
		}
	}
	if path, _ := dropped(`"`+file+`"`, true); path != file {
		t.Errorf("with the rules of Windows: %q", path)
	}
}

func TestReadImageFile(t *testing.T) {
	if data, err := ReadImageFile(write(t, "a.png", somePNG)); err != nil || string(data) != somePNG {
		t.Errorf("%q, %v", data, err)
	}
	full := somePNG + strings.Repeat("x", api.MaxPasteImage-len(somePNG))
	if data, err := ReadImageFile(write(t, "full.png", full)); err != nil || len(data) != api.MaxPasteImage {
		t.Errorf("the largest image: %d bytes, %v", len(data), err)
	}
	if _, err := ReadImageFile(write(t, "large.png", full+"x")); !errors.Is(err, ErrTooLarge) {
		t.Errorf("too large: %v", err)
	}
	for _, path := range []string{t.TempDir(), "missing.png", write(t, "text.png", "text"), write(t, "empty.png", "")} {
		if _, err := ReadImageFile(path); !errors.Is(err, ErrNoImage) {
			t.Errorf("%s: %v", path, err)
		}
	}
}

func dibHeader(size, width, height, depth, compression int) []byte {
	out := make([]byte, size)
	le := binary.LittleEndian
	le.PutUint32(out, uint32(size))
	le.PutUint32(out[4:], uint32(int32(width)))
	le.PutUint32(out[8:], uint32(int32(height)))
	le.PutUint16(out[12:], 1)
	le.PutUint16(out[14:], uint16(depth))
	le.PutUint32(out[16:], uint32(compression))
	return out
}

func masks(list ...uint32) (out []byte) {
	for _, m := range list {
		out = binary.LittleEndian.AppendUint32(out, m)
	}
	return out
}

// The first case follows herdr (src/platform/windows/clipboard_image.rs,
// converts_bottom_up_24_bit_dib_to_png).
func TestDIBToPNG(t *testing.T) {
	red, green := color.NRGBA{255, 0, 0, 255}, color.NRGBA{0, 255, 0, 255}
	blue, white := color.NRGBA{0, 0, 255, 255}, color.NRGBA{255, 255, 255, 255}
	v5 := func(alpha uint32) []byte {
		h := dibHeader(124, 2, -1, 32, dibFields)
		copy(h[40:], masks(0xff, 0xff00, 0xff0000, alpha))
		return h
	}
	for name, c := range map[string]struct {
		header, pixels []byte
		want           []color.NRGBA
	}{
		"24 bits from below": {dibHeader(40, 2, 2, 24, dibRGB), []byte{
			255, 0, 0, 255, 255, 255, 0, 0,
			0, 0, 255, 0, 255, 0, 0, 0,
		}, []color.NRGBA{red, green, blue, white}},
		"32 bits":         {dibHeader(40, 2, -1, 32, dibRGB), []byte{0, 0, 255, 0, 0, 255, 0, 9}, []color.NRGBA{red, green}},
		"masks behind":    {append(dibHeader(40, 1, 1, 32, dibFields), masks(0xff, 0xff00, 0xff0000)...), []byte{255, 0, 0, 0}, []color.NRGBA{red}},
		"ten bits":        {append(dibHeader(40, 1, 1, 32, dibFields), masks(0x3ff, 0xffc00, 0x3ff00000)...), masks(0x3ff), []color.NRGBA{red}},
		"alpha":           {v5(0xff000000), []byte{255, 0, 0, 255, 0, 255, 0, 128}, []color.NRGBA{red, {0, 255, 0, 128}}},
		"alpha never set": {v5(0xff000000), []byte{255, 0, 0, 0, 0, 255, 0, 0}, []color.NRGBA{red, green}},
		"no alpha":        {v5(0), []byte{255, 0, 0, 0, 0, 255, 0, 7}, []color.NRGBA{red, green}},
	} {
		data, err := dibToPNG(append(c.header, c.pixels...))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(name, err)
		}
		var got []color.NRGBA
		for y := range img.Bounds().Dy() {
			for x := range img.Bounds().Dx() {
				got = append(got, color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA))
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
		if _, err := dibToPNG(append(c.header, c.pixels[:len(c.pixels)-1]...)); !errors.Is(err, ErrNoImage) {
			t.Errorf("%s, cut off: %v", name, err)
		}
	}
	for want, headers := range map[error][][]byte{
		ErrTooLarge: {dibHeader(40, maxSide+1, 1, 32, dibRGB), dibHeader(40, 1, -1<<31, 32, dibRGB), dibHeader(40, 8192, 8192, 32, dibRGB)},
		ErrNoImage: {
			nil, dibHeader(64, 1, 1, 32, dibRGB), dibHeader(40, 0, 1, 32, dibRGB), dibHeader(40, -1, 1, 32, dibRGB),
			dibHeader(40, 1, 1, 8, dibRGB), dibHeader(40, 1, 1, 32, dibFields), dibHeader(52, 1, 1, 32, dibAlphaFields),
			append(dibHeader(40, 1, 1, 32, dibFields), masks(0xff, 0xff, 0xff0000, 0)...),
		},
	} {
		for i, h := range headers {
			if _, err := dibToPNG(h); !errors.Is(err, want) {
				t.Errorf("%v: %d gives %v", want, i, err)
			}
		}
	}
}

// The case follows herdr (strips_registered_png_allocator_tail).
func TestTrimPNG(t *testing.T) {
	var file bytes.Buffer
	if err := png.Encode(&file, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	want := file.Bytes()
	if got := trimPNG(append(slices.Clone(want), make([]byte, 32)...)); !bytes.Equal(got, want) {
		t.Errorf("%q", got)
	}
	for _, data := range []string{"", "text", string(want[:len(want)-1]), somePNG, "\x89PNG\r\n\x1a\n\xff\xff\xff\xffIDATxxxxxxxx"} {
		if got := trimPNG([]byte(data)); got != nil {
			t.Errorf("%q gives %q", data, got)
		}
	}
}
