package files

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"image"
	"image/color/palette"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

func drawing(width, height int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	random := rand.New(rand.NewPCG(1, 2))
	for i := range img.Pix {
		img.Pix[i] = byte(random.Uint32())
	}
	return img
}

func encoded(t *testing.T, format string, width, height int) string {
	t.Helper()
	var b bytes.Buffer
	var err error
	switch format {
	case "png":
		err = png.Encode(&b, drawing(width, height))
	case "jpeg":
		err = jpeg.Encode(&b, drawing(width, height), nil)
	case "gif":
		img := image.NewPaletted(image.Rect(0, 0, width, height), palette.Plan9)
		err = gif.Encode(&b, img, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// tinyWebP is an image of one pixel.
func tinyWebP(t *testing.T) string {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString("UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// hugePNG is the start of a PNG of more pixels than are decoded.
func hugePNG() string {
	head := binary.BigEndian.AppendUint32([]byte("IHDR"), 20000)
	head = binary.BigEndian.AppendUint32(head, 20000)
	head = append(head, 8, 6, 0, 0, 0)
	out := binary.BigEndian.AppendUint32([]byte("\x89PNG\r\n\x1a\n"), 13)
	out = append(out, head...)
	return string(binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(head)))
}

// pictured is the user interface with files that are read over further connections.
type pictured struct {
	*fixture
	remote *clienttest.Files

	mu    sync.Mutex
	conns []*proto.Conn
	// gate holds back every part but the first of a file until it is closed.
	gate    chan struct{}
	release func()
}

const picturesDir = "pics"

func pictures(t *testing.T, width int, contents map[string]string) *pictured {
	t.Helper()
	d := demo()
	all := map[string]string{}
	var entries []api.FileEntry
	for name, content := range contents {
		entries = append(entries, file(name))
		d.files[key(d.root, picturesDir+"/"+name)] = api.FileContent{Status: api.FileBinary, Size: int64(len(content))}
		all[d.root+"/"+picturesDir+"/"+name] = content
	}
	d.folders[key(d.root, picturesDir)] = entries
	d.folders[key(d.root, "")] = append(d.folders[key(d.root, "")], dir(picturesDir))
	p := &pictured{remote: clienttest.NewFiles(d.root, all), release: func() {}}
	side := &ui.Sidebar{Extra: func(context.Context) (*proto.Conn, error) {
		s, conn := clienttest.Start(t, nil)
		t.Cleanup(p.release) // first, or a held answer keeps the server from ending
		p.remote.Serve(s)
		p.holdBack(s)
		p.mu.Lock()
		defer p.mu.Unlock()
		p.conns = append(p.conns, conn)
		return conn, nil
	}}
	p.fixture = startWith(t, side, "", width, 30, d)
	p.listed()
	p.open(picturesDir + "/")
	return p
}

func (p *pictured) holdBack(s *clienttest.Server) {
	s.Answer(api.MethodTransferRead, func(raw json.RawMessage) (any, string) {
		in := decode[api.TransferRead](raw)
		p.mu.Lock()
		gate := p.gate
		p.mu.Unlock()
		if gate != nil && in.Parts[0].Offset > 0 {
			<-gate
		}
		out := api.TransferContents{}
		for _, w := range in.Parts {
			all := p.remote.Has(in.Root + "/" + w.Path)
			all = all[min(int(w.Offset), len(all)):]
			out.Parts = append(out.Parts, api.TransferData{Status: api.TransferDone, Data: []byte(all[:min(w.Size, len(all))])})
		}
		return out, ""
	})
}

// hold holds back all but the start of each file until the returned function is called.
func (p *pictured) hold() (release func()) {
	gate := make(chan struct{})
	p.mu.Lock()
	p.gate = gate
	p.mu.Unlock()
	p.release = sync.OnceFunc(func() { close(gate) })
	return p.release
}

// terminalDraws tells that the terminal shows images.
func (p *pictured) terminalDraws() {
	p.send(tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty, CellWidth: 10, CellHeight: 20})
}

// drawn are the images of files on the screen, without those of icons.
func (p *pictured) drawn() (out []tea.Image) {
	for _, im := range p.model.View().Images {
		if im.Width != 2 || im.Height != 1 {
			out = append(out, im)
		}
	}
	return out
}

func (p *pictured) await(what string, cond func() bool) {
	p.t.Helper()
	testutil.WaitFor(p.t, deadline, what, func() bool {
		p.wake()
		return cond()
	})
}

func (p *pictured) awaitImages(n int) {
	p.t.Helper()
	p.await("the images", func() bool { return len(p.drawn()) == n })
}

func (p *pictured) awaitText(want string) {
	p.t.Helper()
	p.await(want, func() bool { return p.shows(want) })
}

// ends reports that no further connection is left open.
func (p *pictured) ends() {
	p.t.Helper()
	testutil.WaitFor(p.t, deadline, "the connections to end", func() bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		for _, c := range p.conns {
			if c.Send(&proto.Message{Kind: proto.KindRequest, ID: 1 << 40, Method: api.MethodStateGet}) == nil {
				return false
			}
		}
		return true
	})
}

func TestPicturesShowByTheirContent(t *testing.T) {
	for name, tt := range map[string]struct{ format, info string }{
		"shot.png":  {"png", "PNG  200 × 100"},
		"shot.jpg":  {"jpeg", "JPEG  200 × 100"},
		"shot.gif":  {"gif", "GIF  200 × 100"},
		"shot.webp": {"webp", "WebP  1 × 1"},
		"shot.dat":  {"png", "PNG  200 × 100"},
	} {
		t.Run(name, func(t *testing.T) {
			content := ""
			if tt.format == "webp" {
				content = tinyWebP(t)
			} else {
				content = encoded(t, tt.format, 200, 100)
			}
			p := pictures(t, 100, map[string]string{name: content})
			p.terminalDraws()
			p.open(name)
			p.awaitImages(1)
			p.see(tt.info, "Preview in browser")
			p.gone("Binary file.")
			if im := p.drawn()[0]; tt.format != "webp" && (im.Width != 20 || im.Height != 5) {
				t.Errorf("drawn in %d × %d cells, not in its own size", im.Width, im.Height)
			}
			p.ends()
		})
	}
}

// A file over what files.read takes, which the server tells as too large for a text.
func TestALargePictureShows(t *testing.T) {
	content := encoded(t, "png", 900, 600)
	p := pictures(t, 100, map[string]string{"large.png": content})
	p.disk.set(func() {
		p.disk.files[key(p.disk.root, picturesDir+"/large.png")] = api.FileContent{Status: api.FileTooLarge, Size: int64(len(content))}
	})
	p.terminalDraws()
	p.open("large.png")
	p.awaitImages(1)
	p.see("PNG  900 × 600")
	p.refresh()
	p.gone("Stop", "Too large")
}

func TestPicturesThatCannotShow(t *testing.T) {
	broken := tinyWebP(t)[:20]
	for name, tt := range map[string]struct{ content, want string }{
		"broken.webp": {broken, "This picture is damaged"},
		"huge.png":    {hugePNG(), "Too large to show"},
		"data.bin":    {"\x00\x01\x02", "Binary file."},
	} {
		t.Run(name, func(t *testing.T) {
			p := pictures(t, 100, map[string]string{name: tt.content})
			p.terminalDraws()
			p.open(name)
			p.awaitText(tt.want)
			if name == "broken.webp" {
				p.snapshot("picture_damaged")
			}
			p.ends()
			if n := len(p.drawn()); n != 0 {
				t.Errorf("%d images", n)
			}
		})
	}
}

func TestATerminalWithoutPicturesSaysWhatTheFileIs(t *testing.T) {
	p := pictures(t, 100, map[string]string{"shot.png": encoded(t, "png", 1280, 720)})
	p.open("shot.png")
	p.awaitText("This terminal shows no pictures")
	p.see("PNG  1,280 × 720", "Preview in browser")
	if len(p.drawn()) != 0 {
		t.Error("an image without a terminal for it")
	}
	p.snapshot("picture_none")
	// Once one attaches that draws them, the picture comes.
	p.terminalDraws()
	p.awaitImages(1)
}

func TestAMenuAndAResizeAroundAPicture(t *testing.T) {
	p := pictures(t, 120, map[string]string{"shot.png": encoded(t, "png", 2000, 1000)})
	p.terminalDraws()
	p.open("shot.png")
	p.awaitImages(1)
	before := p.drawn()[0]

	p.send(tea.WindowSizeMsg{Width: 90, Height: 30})
	p.terminalDraws()
	p.await("the smaller image", func() bool {
		d := p.drawn()
		return len(d) == 1 && d[0].Width < before.Width
	})

	at := p.drawn()[0]
	p.file().host.OpenMenu(at.Width/2, at.Height/2, []ui.Choice{{Label: "Over the picture"}})
	p.wake()
	p.see("Over the picture")
	if len(p.drawn()) != 0 {
		t.Error("the menu does not hide the whole image")
	}
	p.press(esc)
	p.awaitImages(1)

	p.click("  1  ")
	p.awaitImages(0)
}

func TestLoadingAPictureCanBeStopped(t *testing.T) {
	p := pictures(t, 100, map[string]string{"big.png": encoded(t, "png", 500, 400)})
	p.terminalDraws()
	release := p.hold()
	p.open("big.png")
	p.awaitText("Loading ")
	p.see("%", "Cancel")

	p.click("Cancel")
	p.see("Stopped loading.", "Load again")
	release()
	p.click("Load again")
	p.awaitImages(1)
	p.ends()
}

func TestATerminalStaysUsableWhileAPictureLoads(t *testing.T) {
	p := pictures(t, 100, map[string]string{"big.png": encoded(t, "png", 500, 400)})
	p.terminalDraws()
	p.hold()
	p.open("big.png")
	p.awaitText("Loading ")
	p.click("  1  ")
	p.server.Requests()
	p.type_("ls")
	p.await("the keys", func() bool {
		for _, r := range p.server.Requests() {
			if r.Method == api.MethodPaneKey || r.Method == api.MethodPaneInput {
				return true
			}
		}
		return false
	})
}

func TestAChangedPictureComesAgain(t *testing.T) {
	p := pictures(t, 100, map[string]string{"shot.png": encoded(t, "png", 200, 100)})
	p.terminalDraws()
	p.open("shot.png")
	p.awaitImages(1)

	next := encoded(t, "png", 100, 100)
	p.remote.Add(p.disk.root+"/"+picturesDir+"/shot.png", next)
	p.disk.set(func() {
		p.disk.files[key(p.disk.root, picturesDir+"/shot.png")] = api.FileContent{Status: api.FileBinary, Size: int64(len(next))}
	})
	p.refresh()
	p.await("the new image", func() bool { return p.shows("PNG  100 × 100") && len(p.drawn()) == 1 })
}

func TestTwoPicturesSideBySide(t *testing.T) {
	p := pictures(t, 160, map[string]string{"a.png": encoded(t, "png", 100, 100), "b.png": encoded(t, "png", 100, 100)})
	p.terminalDraws()
	p.open("a.png")
	p.awaitImages(1)
	p.click("Files      a.png")
	p.open("b.png")
	p.awaitImages(1)
	_, tab := p.client.Tab()
	p.client.Act(api.MethodStackSplitTab, api.StackSplitTab{Tab: tab.ID, Stack: tab.Stack, Direction: api.Right})
	p.settle()
	p.click("a.png")
	p.awaitImages(2)
	sp, _ := p.client.Tab()
	var open []state.ID
	for _, tab := range sp.Tabs {
		if tab.Kind == state.KindFile {
			open = append(open, tab.ID)
		}
	}
	for _, id := range open {
		p.client.Act(api.MethodTabClose, api.Target{ID: id})
		p.settle()
	}
	p.awaitImages(0)
	p.ends()
	if s := strings.Join(p.screen(), "\n"); strings.ContainsRune(s, 0x10F000) {
		t.Error("a placeholder is on the screen")
	}
}
