package vt

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	imgcolor "image/color"
	"image/png"
	"slices"
	"strings"
	"testing"
)

func imageEmulator(t testing.TB) *Emulator {
	t.Helper()
	e := newEmulator(t, 20, 6)
	if err := e.EnableImages(); err != nil {
		t.Fatal(err)
	}
	mustResize(t, e, 20, 6, 10, 20)
	return e
}

func kitty(control string, data []byte) string {
	return "\x1b_G" + control + ";" + base64.StdEncoding.EncodeToString(data) + "\x1b\\"
}

func images(t testing.TB, e *Emulator) Images {
	t.Helper()
	got, err := e.Images(func(ImageRef) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func one(t testing.TB, e *Emulator) (Image, Placement) {
	t.Helper()
	got := images(t, e)
	if len(got.Images) != 1 || len(got.Placements) != 1 {
		t.Fatalf("got %d images and %d placements", len(got.Images), len(got.Placements))
	}
	return got.Images[0], got.Placements[0]
}

func pngOf(t testing.TB, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// bombPNG is a header that names huge sides, with no pixels behind it.
func bombPNG(side uint32) []byte {
	ihdr := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32([]byte("IHDR"), side), side)
	ihdr = append(ihdr, 8, 6, 0, 0, 0)
	b := binary.BigEndian.AppendUint32([]byte("\x89PNG\r\n\x1a\n"), 13)
	return binary.BigEndian.AppendUint32(append(b, ihdr...), crc32.ChecksumIEEE(ihdr))
}

const query = "\x1b_Gi=9,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\"

func TestImagesOffByDefault(t *testing.T) {
	e := newEmulator(t, 20, 6)
	mustResize(t, e, 20, 6, 10, 20)
	wantReplies(t, e, query, "")
	e.Write([]byte(kitty("a=T,f=24,s=1,v=1,i=1", []byte{1, 2, 3}) + "\U0010EEEE"))
	if got := images(t, e); len(got.Placements) != 0 {
		t.Errorf("placements %v", got.Placements)
	}
	s := screen(t, e)
	if s.Images != 0 || !strings.Contains(lineText(s.Lines[0]), "\U0010EEEE") {
		t.Errorf("the screen changed: %d %q", s.Images, lineText(s.Lines[0]))
	}
}

func TestImagesReplies(t *testing.T) {
	e := imageEmulator(t)
	wantReplies(t, e, query, "\x1b_Gi=9;OK\x1b\\")
	wantReplies(t, e, kitty("i=2,f=24,s=1,v=1", []byte{1, 2, 3}), "\x1b_Gi=2;OK\x1b\\")
	wantReplies(t, e, kitty("i=2,f=24,s=1,v=1,q=1", []byte{1, 2, 3}), "")
	bad := kitty("i=3,f=24,s=2,v=2", []byte{1, 2, 3})
	if got := string(e.Write([]byte(bad)).Replies); !strings.HasPrefix(got, "\x1b_Gi=3;E") {
		t.Errorf("reply %q", got)
	}
	if got := e.Write([]byte(kitty("i=3,f=24,s=2,v=2,q=1", []byte{1}))).Replies; len(got) == 0 {
		t.Error("q=1 hides errors")
	}
	wantReplies(t, e, kitty("i=3,f=24,s=2,v=2,q=2", []byte{1}), "")
	e.Write([]byte("\x1bc"))
	wantReplies(t, e, query, "\x1b_Gi=9;OK\x1b\\")
	// A file or object that is not there is refused.
	for _, medium := range []string{"f", "t", "s"} {
		got := string(e.Write([]byte(kitty("i=4,a=q,f=24,s=1,v=1,t="+medium, []byte("/tmp/x")))).Replies)
		if !strings.Contains(got, "i=4;E") {
			t.Errorf("t=%s: reply %q", medium, got)
		}
	}
}

func TestImagesFormats(t *testing.T) {
	rgba := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	rgba.SetNRGBA(0, 0, imgcolor.NRGBA{10, 20, 30, 40})
	rgba.SetNRGBA(1, 0, imgcolor.NRGBA{50, 60, 70, 255})
	gray := image.NewGray(image.Rect(0, 0, 2, 1))
	gray.Pix = []byte{7, 9}
	raw := []byte{1, 2, 3, 4, 5, 6}
	for _, c := range []struct {
		control string
		data    []byte
		format  PixelFormat
		pixels  []byte
	}{
		{"f=24,s=2,v=1", raw, PixelRGB, raw},
		{"f=32,s=2,v=1", rgba.Pix, PixelRGBA, rgba.Pix},
		{"f=100", pngOf(t, rgba), PixelRGBA, rgba.Pix},
		{"f=100", pngOf(t, gray), PixelRGBA, []byte{7, 7, 7, 255, 9, 9, 9, 255}},
	} {
		e := imageEmulator(t)
		e.Write([]byte(kitty("a=T,i=1,p=5,q=2,"+c.control, c.data)))
		img, p := one(t, e)
		if img.Format != c.format || img.Width != 2 || img.Height != 1 || !bytes.Equal(img.Pixels, c.pixels) {
			t.Errorf("%s: %+v", c.control, img)
		}
		if p.Image != img.ImageRef || p.ID != 5 || p.Col != 0 || p.Row != 0 || p.Width != 2 || p.Behind {
			t.Errorf("%s: %+v", c.control, p)
		}
	}
}

func TestImagesChunks(t *testing.T) {
	e := imageEmulator(t)
	data := base64.StdEncoding.EncodeToString([]byte{1, 2, 3, 4, 5, 6})
	e.Write([]byte("\x1b_Ga=T,i=1,f=24,s=2,v=1,m=1,q=2;" + data[:4] + "\x1b\\"))
	if got := images(t, e); len(got.Placements) != 0 {
		t.Fatal("a half image is shown")
	}
	e.Write([]byte("\x1b_Gm=0;" + data[4:] + "\x1b\\"))
	if img, _ := one(t, e); !bytes.Equal(img.Pixels, []byte{1, 2, 3, 4, 5, 6}) {
		t.Errorf("pixels %v", img.Pixels)
	}
}

func TestImagesKeyAndPixelsOnDemand(t *testing.T) {
	e := imageEmulator(t)
	send := func(c byte) { e.Write([]byte(kitty("a=T,i=1,p=1,f=24,s=1,v=1,C=1,q=2", []byte{c, c, c}))) }
	send(1)
	first, _ := one(t, e)
	got, err := e.Images(nil)
	if err != nil || len(got.Images) != 1 || got.Images[0].Pixels != nil || got.Images[0].Bytes != 3 {
		t.Fatalf("%+v %v", got, err)
	}
	send(2)
	if second, _ := one(t, e); second.Key == first.Key || second.Pixels[0] != 2 {
		t.Errorf("the key stayed for new pixels: %+v %+v", first, second)
	}
}

func TestCopyPixels(t *testing.T) {
	e := imageEmulator(t)
	e.Write([]byte(kitty("a=T,i=1,f=24,s=2,v=1,q=2", []byte{1, 2, 3, 4, 5, 6})))
	img, _ := one(t, e)
	buf := make([]byte, 4)
	copied := func(ref ImageRef, offset int) string { return string(buf[:e.CopyPixels(ref, offset, buf)]) }
	for offset, want := range map[int]string{0: "\x01\x02\x03\x04", 4: "\x05\x06", 6: "", 7: "", -1: ""} {
		if got := copied(img.ImageRef, offset); got != want {
			t.Errorf("from %d: %q", offset, got)
		}
	}
	if got := copied(ImageRef{ID: 1, Key: img.Key + 1}, 0); got != "" {
		t.Errorf("another key gives %q", got)
	}
	e.Write([]byte("\x1b_Ga=d,d=A,q=2\x1b\\"))
	if got := copied(img.ImageRef, 0); got != "" {
		t.Errorf("a deleted image gives %q", got)
	}
}

func TestImagesChanges(t *testing.T) {
	e := imageEmulator(t)
	last := screen(t, e).Images
	changed := func(what string, want bool) {
		t.Helper()
		now := screen(t, e).Images
		if (now != last) != want {
			t.Errorf("%s: changed %t", what, now != last)
		}
		last = now
	}
	e.Write([]byte(kitty("a=T,i=1,f=24,s=1,v=1,c=2,r=2,q=2", []byte{1, 2, 3})))
	changed("shown", true)
	e.Write([]byte("text"))
	changed("text", false)

	e.Write([]byte(strings.Repeat("\r\n", 5)))
	changed("scrolled", true)
	if _, p := one(t, e); p.Row >= 0 || p.Rows != 2 {
		t.Errorf("partly above the view: %+v", p)
	}
	e.Write([]byte(strings.Repeat("\r\n", 5)))
	changed("out of view", true)
	if got := images(t, e); len(got.Placements) != 0 {
		t.Errorf("still shown: %+v", got.Placements)
	}
	e.ScrollBy(-6)
	changed("scrolled back", true)
	img, _ := one(t, e)

	mustResize(t, e, 30, 8, 12, 24)
	changed("resized", true)
	e.ScrollBy(100)
	e.Write([]byte("\x1b[?1049h"))
	changed("alternate screen", true)
	if got := images(t, e); len(got.Placements) != 0 {
		t.Errorf("the main image shows on the alternate screen: %+v", got)
	}
	e.Write([]byte(kitty("a=T,i=1,f=24,s=1,v=1,q=2", []byte{4, 5, 6})))
	if other, _ := one(t, e); other.Key == img.Key {
		t.Error("both screens use one key")
	}
	e.Write([]byte("\x1b_Ga=d,d=A,q=2\x1b\\"))
	changed("deleted", true)
	if got := images(t, e); len(got.Images) != 0 {
		t.Errorf("deleted: %+v", got)
	}
}

func TestImagesUnknownCellSize(t *testing.T) {
	e := newEmulator(t, 20, 6)
	if err := e.EnableImages(); err != nil {
		t.Fatal(err)
	}
	e.Write([]byte(kitty("a=T,i=1,f=24,s=1,v=1,q=2", []byte{1, 2, 3})))
	if got := images(t, e); len(got.Placements) != 0 {
		t.Errorf("%+v", got)
	}
}

func TestImagesPlaceholders(t *testing.T) {
	e := imageEmulator(t)
	e.Write([]byte(kitty("a=T,i=1,p=1,f=24,s=1,v=2,U=1,c=2,r=1,q=2", make([]byte, 6))))
	e.Write([]byte("\x1b[2;4H\x1b[38;5;1;58;5;1;4m\U0010EEEE\u0305\u0305\U0010EEEE\x1b[0mx"))
	_, p := one(t, e)
	if p.Row != 1 || p.Col < 3 || p.Behind || p.ID != 1 {
		t.Errorf("%+v", p)
	}
	line := screen(t, e).Lines[1]
	if got := strings.TrimRight(lineText(line), " "); got != "     x" {
		t.Errorf("line %q", got)
	}
	if c := line[3]; c.Underline != UnderlineNone || c.UnderlineColor != (Color{}) {
		t.Errorf("cell %+v", c)
	}
}

func TestImagesBroken(t *testing.T) {
	e := imageEmulator(t)
	good := pngOf(t, image.NewNRGBA(image.Rect(0, 0, 4, 4)))
	for _, in := range []string{
		"\x1b_Ga=T,i=1,f=24,s=1,v=1;!!!not base64\x1b\\",
		kitty("a=T,i=1,f=24,s=100,v=100", []byte{1, 2, 3}),
		kitty("a=T,i=1,f=32,s=4294967295,v=4294967295", []byte{1, 2, 3, 4}),
		kitty("a=T,i=1,f=24,s=0,v=0", nil),
		kitty("a=T,i=1,f=100", []byte("no png")),
		kitty("a=T,i=1,f=100", good[:len(good)-20]),
		kitty("a=T,i=1,f=100", bombPNG(10_000)),
		kitty("a=T,i=1,f=100", bombPNG(1<<30)),
		"\x1b_Ga=T,i=1,f=24,s=2,v=2,m=1;AAAA\x1b\\", // never finished
		"\x1b_Ga=T,i=1,f=24,s=1,v=1;AAAA",           // never closed
	} {
		e.Write([]byte(in))
		e.Write([]byte("\x1b\\\x1b_Ga=d,d=A\x1b\\"))
		if got := images(t, e); len(got.Images) != 0 {
			t.Errorf("%.40q is shown", in)
		}
	}
	e.Write([]byte(kitty("a=T,i=2,f=100,q=2", good) + "alive"))
	one(t, e)
	if !strings.Contains(visibleText(t, e), "alive") {
		t.Error("the emulator stopped")
	}
}

func TestDecodePNGChecksSizeFirst(t *testing.T) {
	for _, side := range []uint32{4_097, 10_000, 10_001, 1 << 31} {
		if img, err := decodePNG(bombPNG(side)); err == nil || img != nil {
			t.Errorf("side %d is accepted", side)
		}
	}
}

func TestImagesTooMany(t *testing.T) {
	e := imageEmulator(t)
	e.Write([]byte(kitty("i=1,f=24,s=1,v=1,q=2", []byte{1, 2, 3})))
	var b strings.Builder
	for i := range MaxPlacements + 50 {
		fmt.Fprintf(&b, "\x1b_Ga=p,i=1,p=%d,C=1,q=2\x1b\\", i+1)
	}
	e.Write([]byte(b.String()))
	got := images(t, e)
	if len(got.Images) != 1 || len(got.Placements) != MaxPlacements {
		t.Errorf("%d images, %d placements", len(got.Images), len(got.Placements))
	}
}

func TestImagesOffscreen(t *testing.T) {
	e := imageEmulator(t)
	var refs []ImageRef
	for i := range MaxOffscreenImages + 4 {
		e.Write([]byte(kitty(fmt.Sprintf("a=T,i=%d,f=24,s=1,v=1,C=1,q=2", i+1), []byte{1, 2, 3})))
	}
	for _, img := range images(t, e).Images {
		refs = append(refs, img.ImageRef)
	}
	stale := ImageRef{ID: refs[0].ID, Key: refs[0].Key + 1_000}
	got := e.Offscreen(append([]ImageRef{stale, {ID: 999, Key: 1}}, refs...))
	if !slices.Equal(got, refs[:MaxOffscreenImages]) {
		t.Errorf("kept %v", got)
	}
}

func TestImagesStayOutOfSavedState(t *testing.T) {
	for _, alternate := range []bool{false, true} {
		e := imageEmulator(t)
		// Noise, so that compression cannot hide pixels that were saved.
		noise := make([]byte, 600*600*3)
		for i, x := 0, uint32(1); i < len(noise); i++ {
			x ^= x << 13
			x ^= x >> 17
			x ^= x << 5
			noise[i] = byte(x)
		}
		send := func(id int) {
			e.Write([]byte(kitty(fmt.Sprintf("a=T,i=%d,f=24,s=600,v=600,c=2,r=2,q=2", id), noise)))
		}
		send(1)
		e.Write([]byte(program(alternate)))
		send(2)
		saved := save(t, e, testLimit)
		if len(saved) > 1<<19 {
			t.Errorf("alternate %t: %d bytes", alternate, len(saved))
		}
		got, _ := restore(t, saved)
		if err := got.EnableImages(); err != nil {
			t.Fatal(err)
		}
		mustResize(t, got, 20, 6, 10, 20)
		if a, b := visibleText(t, got), visibleText(t, e); a != b {
			t.Errorf("alternate %t: screen\n%s\nwant\n%s", alternate, a, b)
		}
		got.Write([]byte("\x1b[?1049l"))
		e.Write([]byte("\x1b[?1049l"))
		a, errA := got.Text(true, false)
		b, errB := e.Text(true, false)
		if a != b || errA != nil || errB != nil {
			t.Errorf("alternate %t: scrollback differs (%v, %v)", alternate, errA, errB)
		}
		wantReplies(t, got, query, "\x1b_Gi=9;OK\x1b\\")
	}
}
