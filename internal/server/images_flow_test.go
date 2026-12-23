package server

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

const bigSide = 1800 // 9.7 MB, far more than the connection holds back

// waitWhole waits for the only image of a pane with all its pixels. It is newer
// than the image after.
func (c *testClient) waitWhole(pane state.ID, size int, after uint64) (key uint64) {
	c.t.Helper()
	testutil.WaitFor(c.t, deadline, "the whole image", func() bool {
		list, _ := c.placed(pane)
		if len(list) != 1 || list[0].Key <= after {
			return false
		}
		key = list[0].Key
		return len(c.picture(pane, key)) == size
	})
	return key
}

// A client that does not read holds up neither the pane nor another client,
// and then gets only what is there now.
func TestSlowClientAndImages(t *testing.T) {
	p := newImagePane(t)
	slow := p.s.attachImages()
	p.must(api.MethodPaneInput, api.PaneInput{Pane: p.id, Data: []byte("x")}, nil)
	p.term.print(t, "ready")
	slow.waitScreen(p.id, "ready")
	slow.mu.Lock() // it takes nothing more
	const size = 3 * bigSide * bigSide
	keys := make([]uint64, 4)
	for i := range 3 {
		p.term.flood(t, "\x1b[H"+bigImage(1, bigSide, byte(i+1)))
		keys[i+1] = p.waitWhole(p.id, size, keys[i])
		p.term.print(t, fmt.Sprintf("\x1b[5;1Hround %d", i))
		p.waitScreen(p.id, fmt.Sprintf("round %d", i))
	}
	slow.mu.Unlock()
	slow.waitScreen(p.id, "round 2")
	if slow.waitWhole(p.id, size, keys[2]); slow.picture(p.id, keys[3])[size-1] != 3 {
		t.Error("the slow client ends with another image")
	}
	if n, _ := slow.received(keys[2]); n != 0 {
		t.Error("the slow client got an image that was gone")
	}
	for _, c := range []*testClient{p.testClient, slow} {
		if n, _ := c.received(keys[3]); n != size {
			t.Errorf("%d bytes for an image of %d", n, size)
		}
	}
}

// stopAtPixels lets the client read nothing after the next pixels until resume
// is called.
func (c *testClient) stopAtPixels() (stopped <-chan struct{}, resume func()) {
	reached, goOn := make(chan struct{}), make(chan struct{})
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stop = func() { close(reached); <-goOn }
	resume = sync.OnceFunc(func() { close(goOn) })
	c.t.Cleanup(resume)
	return reached, resume
}

// The transfer of an image ends when the image goes, and screens pass it.
func TestImageGoesDuringItsTransfer(t *testing.T) {
	p := newImagePane(t)
	stopped, resume := p.stopAtPixels()
	p.term.flood(t, bigImage(1, bigSide, 1))
	select {
	case <-stopped:
	case <-time.After(deadline):
		t.Fatal("no pixels came")
	}
	p.term.print(t, deleteAll+"\x1b[Hgone")
	p.term.print(t, "") // taken
	resume()
	p.waitScreen(p.id, "gone")
	p.settle()
	p.none("deleted")
	_, before := p.received(0)
	if before == 3*bigSide*bigSide {
		t.Error("all of a deleted image was sent")
	}
	p.print("\x1b[H" + pixel(2, red))
	p.one(red)
	if _, all := p.received(0); all != before+len(red) {
		t.Errorf("%d bytes after the end of the transfer", all-before-len(red))
	}
}

// Two panes share the way: the small image does not wait for the large one.
func TestImagesOfTwoPanes(t *testing.T) {
	p := newImagePane(t)
	var other api.Created
	p.must(api.MethodPaneSplit, api.PaneSplit{Pane: p.id, Direction: api.Right}, &other)
	term := p.fake.next(t)
	term.waitCell(t, 10, 20)
	p.mu.Lock()
	p.term.flood(t, bigImage(1, bigSide, 1))
	term.print(t, pixel(1, red))
	term.print(t, "")
	p.mu.Unlock()
	small := p.waitWhole(other.Pane, len(red), 0)
	big := p.waitWhole(p.id, 3*bigSide*bigSide, 0)
	if a, _ := p.received(small); a != len(red) {
		t.Errorf("%d bytes for the small image", a)
	}
	if b, _ := p.received(big); b != 3*bigSide*bigSide {
		t.Errorf("%d bytes for the large image", b)
	}
}

// noise is an image that does not compress.
func noise(id, w int) string {
	r := rand.New(rand.NewPCG(1, uint64(id)))
	b := make([]byte, 3*w*w)
	for i := range b {
		b[i] = byte(r.Uint32())
	}
	return kitty(fmt.Sprintf("a=T,f=24,i=%d,s=%d,v=%d,c=2,r=2,C=1", id, w, w), string(b))
}

func (h *holding) imageServer(settings string) *testServer {
	h.t.Helper()
	l, err := proto.Listen(h.addr + "s")
	if err != nil {
		h.t.Fatal(err)
	}
	return serveOn(h.t, nil, h.addr+"s", l, nil, func(o *Options) {
		o.Holder, o.StateDir, o.SaveEvery, o.ConfigFile = h.connect, h.dir, time.Hour, settings
	})
}

// paneText is all text of a pane, with the scrollback.
func (s *testServer) paneText(pane state.ID) (text string) {
	s.t.Helper()
	if err := s.pane(pane).withEmulator(func(emu *vt.Emulator) (err error) { text, err = emu.Text(true, false); return err }); err != nil {
		s.t.Fatal(err)
	}
	return text
}

func TestNextServerHasAllTextBesideLargeImages(t *testing.T) {
	fake := newFake()
	h := startHolder(t, fake, 0)
	settings := imageSettings(t)
	s := h.imageServer(settings)
	c := s.attachImages()
	made := c.space(api.Launch{})
	term := fake.next(t)
	term.waitCell(t, 10, 20)
	// Several times what the holder keeps of the output.
	for i := range 3 {
		term.flood(t, strings.ReplaceAll(lines(200), "line", fmt.Sprintf("part %d line", i)))
		term.flood(t, noise(i+1, 1500))
	}
	term.print(t, "last words")
	c.waitScreen(made.Pane, "last words")
	want, screen := s.paneText(made.Pane), c.screen(made.Pane)
	s.leave()

	s = h.imageServer(settings)
	c = s.attachImages()
	c.waitScreen(made.Pane, "last words")
	if got := s.paneText(made.Pane); got != want {
		t.Errorf("the scrollback has %d bytes, want %d", len(got), len(want))
	}
	if got := c.screen(made.Pane); got != screen {
		t.Errorf("screen\n%s\nwant\n%s", got, screen)
	}
	if !strings.Contains(s.log.String(), "lost=0 withheld=false") {
		t.Errorf("log:\n%s", s.log)
	}
	// Images work from here on, and one printed between two servers is shown.
	s.leave()
	term.print(t, "\x1b[2J\x1b[H"+pixel(9, red))
	term.print(t, ".")
	s = h.imageServer(settings)
	c = s.attachImages()
	c.waitScreen(made.Pane, ".")
	c.waitWhole(made.Pane, len(red), 0)
}

// An image whose start is lost must not show as text.
func TestAfterGap(t *testing.T) {
	data := strings.Repeat("QUJD", maxPartial)
	for in, want := range map[string]string{
		"rest of a line\nnext":            "\nnext",
		"31mred \x1b[mplain":              "\x1b[mplain",
		"short":                           "short",
		data + "\x1b\\text":               "\x1b_" + data + "\x1b\\text",
		strings.Repeat("a b", maxPartial): strings.Repeat("a b", maxPartial),
	} {
		if got := string(afterGap([]byte(in))); got != want {
			t.Errorf("%.30q gives %.30q", in, got)
		}
	}
	emu, err := vt.New(20, 5)
	if err != nil {
		t.Fatal(err)
	}
	defer emu.Close()
	emu.Write(afterGap([]byte(data)))
	emu.Write([]byte(data + "\x1b\\text"))
	if got, err := emu.Text(true, false); err != nil || strings.TrimSpace(got) != "text" {
		t.Errorf("screen %.40q, %v", got, err)
	}
}
