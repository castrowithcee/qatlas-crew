// The cases of images that change, hide, return and give way are adapted from
// herdr (src/server/headless/tests/pane_graphics.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package server

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

const (
	hideAll   = "\x1b_Ga=d,d=a,q=2\x1b\\" // the images stay stored
	deleteAll = "\x1b_Ga=d,d=A,q=2\x1b\\"
	red       = "\xff\x00\x00\xff"
	green     = "\x00\xff\x00\xff"
	blue      = "\x00\x00\xff\xff"
)

func (c *testClient) takeImages(in *proto.Incoming) {
	var err error
	if in.Image != nil {
		c.pixels[in.Image.Key] += len(in.Image.Data)
		err = c.images.Add(in.Image)
	} else {
		c.lists++
		err = c.images.Place(in.Placements)
	}
	if err != nil {
		c.t.Errorf("image frame: %v", err)
	}
}

// kitty is an image command with its data in chunks, as programs send them.
func kitty(control, data string) string {
	text := base64.StdEncoding.EncodeToString([]byte(data))
	var b strings.Builder
	for first := true; first || text != ""; first = false {
		part := text[:min(len(text), 4096)]
		text = text[len(part):]
		more := 0
		if text != "" {
			more = 1
		}
		if first {
			fmt.Fprintf(&b, "\x1b_G%s,q=2,m=%d;%s\x1b\\", control, more, part)
		} else {
			fmt.Fprintf(&b, "\x1b_Gm=%d;%s\x1b\\", more, part)
		}
	}
	return b.String()
}

// pixel shows an image of one pixel in a cell. Its placement has the same ID.
func pixel(id int, rgba string) string {
	return kitty(fmt.Sprintf("a=T,f=32,i=%d,p=%d,s=1,v=1,c=1,r=1", id, id), rgba)
}

func show(id int) string { return fmt.Sprintf("\x1b_Ga=p,i=%d,p=%d,c=1,r=1,q=2\x1b\\", id, id) }

// bigImage is a square image of w RGB pixels per side.
func bigImage(id, w int, value byte) string {
	return kitty(fmt.Sprintf("a=T,f=24,i=%d,p=%d,s=%d,v=%d,c=2,r=2,C=1", id, id, w, w),
		strings.Repeat(string([]byte{value}), 3*w*w))
}

// flood prints more than fits into one read.
func (f *fakeTerm) flood(t *testing.T, s string) {
	t.Helper()
	for len(s) > 0 {
		n := min(len(s), 16<<10)
		f.print(t, s[:n])
		s = s[n:]
	}
}

func imageSettings(t *testing.T) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(file, []byte("format: 1\nterminal_images: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func startImages(t *testing.T, starter pty.Starter) *testServer {
	t.Helper()
	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	file := imageSettings(t)
	return serveOn(t, starter, addr, l, nil, func(o *Options) { o.ConfigFile = file })
}

var imageSize = api.Size{Cols: 80, Rows: 24, Cell: state.Cell{Width: 10, Height: 20}}

// attachImages connects a client that takes images.
func (s *testServer) attachImages() *testClient {
	s.t.Helper()
	c := s.connect(proto.CapScreenDelta, proto.CapScreenImages)
	c.must(api.MethodClientAttach, imageSize, nil)
	return c
}

// imagePane is a client with one pane whose program the test plays.
type imagePane struct {
	*testClient
	s     *testServer
	fake  *fakeStarter
	term  *fakeTerm
	id    state.ID
	marks int
}

func newImagePane(t *testing.T) *imagePane {
	t.Helper()
	fake := newFake()
	s := startImages(t, fake)
	c := s.attachImages()
	made := c.space(api.Launch{})
	p := &imagePane{testClient: c, s: s, fake: fake, term: fake.next(t), id: made.Pane}
	p.term.waitCell(t, 10, 20)
	return p
}

// settle waits until the client has everything that follows from the output so
// far, given that no image is larger than a chunk.
func (p *imagePane) settle() {
	p.t.Helper()
	for range 2 { // pixels come between two screens
		p.marks++
		mark := fmt.Sprintf("<%d>", p.marks)
		p.term.print(p.t, "\x1b7\x1b[24;60H"+mark+"\x1b8")
		p.waitScreen(p.id, mark)
	}
}

func (p *imagePane) print(s string) {
	p.t.Helper()
	p.term.flood(p.t, s)
	p.settle()
}

// placed returns the placements and the kept images as the client knows them.
func (c *testClient) placed(pane state.ID) (list []proto.ImagePlacement, keep []uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if p := c.images.Placements(string(pane)); p != nil {
		return p.List, p.Keep
	}
	return nil, nil
}

func (c *testClient) picture(pane state.ID, key uint64) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	pic, _ := c.images.Picture(string(pane), key)
	return string(pic.Pixels)
}

// received returns how much of an image and of all images has come.
func (c *testClient) received(key uint64) (one, all int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, n := range c.pixels {
		all += n
	}
	return c.pixels[key], all
}

// one returns the only placement, whose pixels must be there and have come
// only once.
func (p *imagePane) one(rgba string) proto.ImagePlacement {
	p.t.Helper()
	list, _ := p.placed(p.id)
	if len(list) != 1 {
		p.t.Fatalf("%d placements", len(list))
	}
	if got := p.picture(p.id, list[0].Key); got != rgba {
		p.t.Errorf("pixels %.20q, want %.20q", got, rgba)
	}
	if n, _ := p.received(list[0].Key); n != len(rgba) {
		p.t.Errorf("%d bytes of pixels came, want %d", n, len(rgba))
	}
	return list[0]
}

func (p *imagePane) none(what string) {
	p.t.Helper()
	if list, keep := p.placed(p.id); len(list) != 0 || len(keep) != 0 {
		p.t.Errorf("%s: %d placements, %d kept", what, len(list), len(keep))
	}
}

func (p *imagePane) kept(what string, want ...uint64) {
	p.t.Helper()
	if list, keep := p.placed(p.id); len(list) != 0 || !slices.Equal(keep, want) {
		p.t.Errorf("%s: %d placements, kept %v, want %v", what, len(list), keep, want)
	}
}

func TestImagesAndText(t *testing.T) {
	p := newImagePane(t)
	p.print("text before\r\n")
	if p.lists != 0 {
		t.Error("a list without images")
	}
	p.print("  " + pixel(7, red))
	first := p.one(red)
	if first.ID != 7 || first.Col != 2 || first.Row != 1 || first.Cols != 1 || first.Width != 10 || first.Behind {
		t.Errorf("placement %+v", first)
	}
	p.mu.Lock()
	lists := p.lists
	screen := p.views[p.id].Screen().Revision
	if at := p.images.Placements(string(p.id)).Revision; at == 0 || at > screen {
		t.Errorf("the list belongs to screen %d, the client has %d", at, screen)
	}
	p.mu.Unlock()
	p.print("\rupdated text")
	if p.one(red) != first || p.lists != lists {
		t.Error("text changed the image")
	}
	p.print(deleteAll)
	p.none("deleted")
}

func TestEqualImagesAndResync(t *testing.T) {
	p := newImagePane(t)
	p.print(pixel(7, red) + pixel(8, red))
	list, _ := p.placed(p.id)
	if len(list) != 2 || list[0].Key == list[1].Key || p.picture(p.id, list[0].Key) != red || p.picture(p.id, list[1].Key) != red {
		t.Errorf("placements %+v", list)
	}
	_, all := p.received(0)
	p.mu.Lock()
	lists := p.lists
	p.mu.Unlock()
	p.must(proto.MethodScreenResync, api.Target{ID: p.id}, nil)
	testutil.WaitFor(t, deadline, "the list again", func() bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		return p.lists > lists
	})
	p.settle()
	again, _ := p.placed(p.id)
	if _, now := p.received(0); now != all || !slices.Equal(again, list) {
		t.Errorf("after a resync %d bytes more, placements %+v", now-all, again)
	}
}

func TestHiddenImagesStayUntilDeleted(t *testing.T) {
	p := newImagePane(t)
	p.print(pixel(7, red))
	key := p.one(red).Key
	p.print(hideAll)
	p.kept("hidden", key)
	p.print("\rtext while hidden")
	p.kept("text while hidden", key)
	p.print(show(7))
	if p.one(red).Key != key {
		t.Error("another key")
	}
	// New pixels for a hidden image drop the old ones.
	p.print(hideAll + kitty("a=t,f=32,i=7,s=1,v=1", blue))
	p.none("replaced while hidden")
	p.print(show(7))
	next := p.one(blue).Key
	p.print(hideAll)
	p.kept("hidden again", next)
	p.print("\x1b_Ga=d,d=I,i=7,q=2\x1b\\")
	p.none("deleted while hidden")
	p.print(pixel(7, green))
	if got := p.one(green).Key; got == key || got == next {
		t.Error("a key is used again")
	}
}

func TestLastSeenHiddenImagesStay(t *testing.T) {
	p := newImagePane(t)
	for id := 1; id <= 17; id++ {
		p.term.print(t, pixel(id, red))
	}
	p.settle()
	keys := map[int]uint64{}
	list, _ := p.placed(p.id)
	for _, pl := range list {
		keys[int(pl.ID)] = pl.Key
	}
	if len(keys) != 17 {
		t.Fatalf("%d placements", len(list))
	}
	var first16, then []uint64
	for id := 1; id <= 16; id++ {
		first16 = append(first16, keys[id])
	}
	p.print(hideAll)
	p.kept("first", first16...)
	p.print(show(17)) // was given up, so its pixels come again
	if n, _ := p.received(keys[17]); n != 2*len(red) || p.picture(p.id, keys[17]) != red {
		t.Errorf("%d bytes came", n)
	}
	p.print(hideAll)
	then = append(append(then, keys[17]), first16[:15]...)
	p.kept("then", then...)
}

func TestPlaceholderImage(t *testing.T) {
	p := newImagePane(t)
	p.print("\x1b[?1049h")
	upload := kitty("a=t,f=32,i=1193046,s=1,v=1", red)
	const place = "\x1b_Ga=p,U=1,i=1193046,c=1,r=1,q=2\x1b\\"
	for _, part := range []string{upload[:len(upload)-4], upload[len(upload)-4:], place} {
		p.term.print(t, part)
	}
	p.settle()
	p.none("before the text")
	p.print("\x1b[2;3H\x1b[38;2;18;52;86m\U0010eeee\u0305\u0305\x1b[0m")
	first := p.one(red)
	if first.Col != 2 || first.Row != 1 || first.Behind {
		t.Errorf("placement %+v", first)
	}
	p.print(kitty("a=t,f=32,i=1193046,s=1,v=1", green))
	p.none("sent again without a place")
	p.print(place)
	if p.one(green).Key == first.Key {
		t.Error("new pixels under the old key")
	}
}

func TestImagesFollowTheScreen(t *testing.T) {
	p := newImagePane(t)
	p.print("\x1b[10;5H" + pixel(1, red) + "\x1b[24;1H")
	first := p.one(red)
	p.print("\n\n\n")
	if got := p.one(red); got.Row != first.Row-3 || got.Col != first.Col || got.Key != first.Key {
		t.Errorf("after scrolling %+v, before %+v", got, first)
	}
	p.print(strings.Repeat("\n", 20))
	p.kept("scrolled out", first.Key)
	p.must(api.MethodPaneScroll, api.PaneScroll{Pane: p.id, Lines: 20}, nil)
	testutil.WaitFor(t, deadline, "the image to return", func() bool { list, _ := p.placed(p.id); return len(list) == 1 })
	if got := p.one(red); got.Row != first.Row-3 {
		t.Errorf("scrolled back to %+v", got)
	}
	p.must(api.MethodPaneScrollTo, api.PaneScrollTo{Pane: p.id}, nil)

	// The other screen has images of its own, and the first come back whole.
	p.print("\x1b[?1049h\x1b[H" + pixel(1, blue))
	if got := p.one(blue); got.Key == first.Key || got.Row != 0 {
		t.Errorf("on the other screen %+v", got)
	}
	p.term.waitSize(t, 80, 24)
	p.print("\x1b[?1049l")
	p.term.waitSize(t, 79, 24)
	p.must(api.MethodPaneScroll, api.PaneScroll{Pane: p.id, Lines: 20}, nil)
	testutil.WaitFor(t, deadline, "the image to return", func() bool { list, _ := p.placed(p.id); return len(list) == 1 })
	if got := p.one(red); got.Key != first.Key {
		t.Errorf("back on the first screen %+v", got)
	}
	p.must(api.MethodPaneScrollTo, api.PaneScrollTo{Pane: p.id}, nil)

	// Another size of the cells is another size of the image.
	p.print("\x1b[2J\x1b[12;1H" + pixel(2, green))
	size := imageSize
	size.Cell = state.Cell{Width: 12, Height: 24}
	p.must(api.MethodClientResize, size, nil)
	testutil.WaitFor(t, deadline, "the new size", func() bool {
		list, _ := p.placed(p.id)
		return len(list) == 1 && list[0].Width == 12 && list[0].Height == 24
	})
	size.Cols, size.Rows = 60, 20
	p.must(api.MethodClientResize, size, nil)
	p.term.waitSize(t, 59, 20)
	p.term.print(t, "\x1b[2;1Hsmaller")
	p.waitScreen(p.id, "smaller")
	p.one(green)
}

// What a client holds outlasts a look at another tab, but not the pane.
func TestImagesAndTabs(t *testing.T) {
	p := newImagePane(t)
	p.print(pixel(1, red) + pixel(2, green))
	p.print(hideAll + show(1))
	before, keep := p.placed(p.id)
	_, all := p.received(0)
	if len(before) != 1 || len(keep) != 1 || all != 8 {
		t.Fatalf("%d placed, %d kept, %d bytes", len(before), len(keep), all)
	}
	var st api.State
	p.must(api.MethodStateGet, nil, &st)
	home := st.View.Tab
	var other api.Created
	p.must(api.MethodTabCreate, api.TabCreate{Space: st.View.Space, Focus: true}, &other)
	term := p.fake.next(t)
	term.waitCell(t, 10, 20)
	term.print(t, "other tab")
	p.waitScreen(other.Pane, "other tab")
	p.term.print(t, "\r\n\n"+show(2)) // unseen
	p.must(api.MethodTabSelect, api.Target{ID: home}, nil)
	p.settle()
	list, _ := p.placed(p.id)
	if _, now := p.received(0); len(list) != 2 || now != all {
		t.Errorf("back again: %d placements, %d bytes more", len(list), now-all)
	}
	for _, pl := range list {
		if p.picture(p.id, pl.Key) == "" {
			t.Errorf("no pixels for %+v", pl)
		}
	}
	p.must(api.MethodTabSelect, api.Target{ID: other.Tab}, nil)
	p.must(api.MethodPaneClose, api.Target{ID: p.id}, nil)
	testutil.WaitFor(t, deadline, "the closed pane to be forgotten", func() bool {
		return p.picture(p.id, before[0].Key) == ""
	})

	// A popup, which another one may follow.
	out := run(p.testClient, other.Pane, api.CommandInPopup)
	term = p.fake.next(t)
	term.print(t, pixel(1, blue))
	testutil.WaitFor(t, deadline, "the image of the popup", func() bool {
		list, _ := p.placed(out.Pane)
		return len(list) == 1 && p.picture(out.Pane, list[0].Key) == blue
	})
	list, _ = p.placed(out.Pane)
	p.must(api.MethodPopupClose, api.Target{ID: out.Pane}, nil)
	testutil.WaitFor(t, deadline, "the popup to be forgotten", func() bool {
		return p.picture(out.Pane, list[0].Key) == ""
	})
}

func TestBrokenImagesEndNothing(t *testing.T) {
	p := newImagePane(t)
	plain, _ := p.s.attach(80, 24) // takes no images, any image frame would end it
	p.must(api.MethodClientAttach, imageSize, nil)
	for _, in := range []string{
		"\x1b_Ga=T,i=1,f=24,s=1,v=1;!!!\x1b\\",
		kitty("a=T,i=1,f=24,s=100,v=100", "abc"),
		kitty("a=T,i=1,f=32,s=4294967295,v=4294967295", "abcd"),
		kitty("a=T,i=1,f=24,s=10001,v=1", strings.Repeat("x", 30003)),
		kitty("a=T,i=1,f=100", "\x89PNG\r\n\x1a\nno image"),
		"\x1b_Ga=T,i=1,f=24,s=2,v=2,m=1;AAAA\x1b\\",
		// One command above the limit.
		"\x1b_Ga=T,i=1,f=24,s=2400,v=2400,q=2;" + strings.Repeat("AAAA", 2400*2400) + "\x1b\\",
	} {
		p.print(in + "\x1b[m" + deleteAll)
		p.none(fmt.Sprintf("%.40q", in))
	}
	var many strings.Builder
	many.WriteString(kitty("a=t,i=1,f=24,s=1,v=1", "abc"))
	for i := range vt.MaxPlacements + 50 {
		fmt.Fprintf(&many, "\x1b_Ga=p,i=1,p=%d,C=1,q=2\x1b\\", i+1)
	}
	p.print(many.String())
	if list, _ := p.placed(p.id); len(list) != proto.MaxPlacements {
		t.Errorf("%d placements", len(list))
	}
	p.print(deleteAll + "alive")
	p.none("all deleted")
	p.waitScreen(p.id, "alive")
	plain.waitScreen(p.id, "alive")
	plain.must(api.MethodStateGet, nil, nil)
	if plain.lists != 0 || len(plain.pixels) != 0 {
		t.Error("a client without the capability got images")
	}
}

// More pixels than a client takes for a pane are left out, not sent.
func TestImageViewStaysWithinTheLimits(t *testing.T) {
	got := vt.Images{}
	for i := range 5 {
		ref := vt.ImageRef{ID: uint32(i), Key: uint64(i + 1)}
		got.Images = append(got.Images, vt.Image{
			ImageRef: ref, Width: 2048, Height: 2048, Format: vt.PixelRGBA, Bytes: proto.MaxImageBytes / 4,
		})
		got.Placements = append(got.Placements, vt.Placement{Image: ref})
	}
	got.Images[1].Width = proto.MaxImageSide + 1
	got.Images[2].Bytes = 0
	var v imageView
	v.update(got)
	if len(v.images) != 3 || len(v.list) != 3 || v.revision != 1 {
		t.Errorf("%d images, %d placements, revision %d", len(v.images), len(v.list), v.revision)
	}
	got.Images = append(got.Images[:1], slices.Repeat(got.Images[3:4], 6)...)
	for i := range got.Images {
		got.Images[i].Key = uint64(i + 1)
	}
	if v.update(got); len(v.images) != 4 {
		t.Errorf("%d images", len(v.images))
	}
	if v.update(got); v.revision != 2 {
		t.Errorf("revision %d without a change", v.revision)
	}
}

func TestImageSetting(t *testing.T) {
	const query = "\x1b_Gi=9,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\\x1b[5n"
	fake := newFake()
	s := startImages(t, fake)
	c := s.attachImages()
	first := c.space(api.Launch{})
	on := fake.next(t)
	on.print(t, query)
	if got := on.takeInput(t, answered); !strings.Contains(got, "\x1b_Gi=9;OK\x1b\\") {
		t.Errorf("replies %q", got)
	}
	if err := os.WriteFile(s.opts.ConfigFile, []byte("format: 1\nterminal_images: false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.must(api.MethodConfigReload, nil, nil)
	c.space(api.Launch{})
	off := fake.next(t)
	off.print(t, query)
	if got := off.takeInput(t, answered); strings.Contains(got, "i=9") {
		t.Errorf("replies %q while it is off", got)
	}
	// A running program was told that there are images.
	c.must(api.MethodSpaceSelect, api.Target{ID: first.Space}, nil)
	on.print(t, pixel(1, red))
	testutil.WaitFor(t, deadline, "the image", func() bool { list, _ := c.placed(first.Pane); return len(list) == 1 })
}
