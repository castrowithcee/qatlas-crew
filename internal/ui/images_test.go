package ui

import (
	"image"
	"math"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// startImages is a user interface whose terminal draws images with p, with a
// screen in every pane.
func startImages(t *testing.T, p tea.ImageProtocol, setup func(*state.Session)) *fixture {
	t.Helper()
	f := start(t, wide, 24, setup)
	f.send(tea.ImageSupportMsg{Protocol: p, CellWidth: 10, CellHeight: 20})
	for _, id := range f.paneIDs() {
		f.show(id, nil)
	}
	return f
}

// picture sends the pixels of a red image of 4x2 cells under key.
func (f *fixture) picture(id state.ID, key uint64) {
	pixels := make([]byte, 40*40*3)
	for i := 0; i < len(pixels); i += 3 {
		pixels[i] = 0xff
	}
	f.server.Pixels(proto.ImageChunk{Pane: string(id), Key: key, Width: 40, Height: 40,
		Format: proto.PixelRGB, Total: uint32(len(pixels)), Data: pixels})
}

func placed(key uint64, col, row int32) proto.ImagePlacement {
	return proto.ImagePlacement{Key: key, Col: col, Row: row, Cols: 4, Rows: 2, Width: 40, Height: 40,
		SourceWidth: 40, SourceHeight: 40}
}

func (f *fixture) place(id state.ID, list ...proto.ImagePlacement) {
	f.t.Helper()
	p := proto.Placements{Pane: string(id), Revision: 1, List: list}
	f.server.Place(p)
	sent := map[uint64]bool{} // the pipe holds only a few frames
	for _, l := range list {
		if !sent[l.Key] {
			sent[l.Key] = true
			f.picture(id, l.Key)
		}
	}
	f.settle()
}

// images are those of panes, which have a key; the icons of the tab row have none.
func (f *fixture) images() []tea.Image {
	return slices.DeleteFunc(slices.Clone(f.model.View().Images), func(im tea.Image) bool { return im.Key == "" })
}

// shown are the cells of the screen the images of the view cover.
func (f *fixture) shown() map[image.Point]bool {
	out := map[image.Point]bool{}
	for _, im := range f.images() {
		r := image.Rect(im.X, im.Y, im.X+im.Width, im.Y+im.Height).Intersect(*im.Clip)
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				out[image.Pt(x, y)] = true
			}
		}
	}
	return out
}

// clear reports an image over one of the cells of r.
func (f *fixture) clear(what string, r Rect) {
	f.t.Helper()
	for at := range f.shown() {
		if r.contains(at.X, at.Y) {
			f.t.Errorf("an image lies over %s at %v", what, at)
			return
		}
	}
}

func TestImagesShowWhereTheTerminalDrawsThem(t *testing.T) {
	for p, shows := range map[tea.ImageProtocol]bool{
		tea.ImageProtocolAuto: false, tea.ImageProtocolHalfBlocks: false, tea.ImageProtocolKitty: true,
		tea.ImageProtocolSixel: true, tea.ImageProtocolITerm2: true,
	} {
		f := startImages(t, p, onePane)
		f.place(f.client.Focused(), placed(1, 2, 3))
		if got := len(f.images()) > 0; got != shows {
			t.Errorf("%v: images %t", p, got)
		}
	}
}

func TestImagesFollowTheirPane(t *testing.T) {
	f := startImages(t, tea.ImageProtocolKitty, onePane)
	id := f.client.Focused()
	pane := f.model.tiles(f.model.layout().panes)[0].inner
	behind := placed(2, 10, 3)
	behind.Behind = true
	f.place(id, placed(1, 2, 3), behind)
	got := f.images()
	if len(got) != 1 || got[0].X != pane.X+2 || got[0].Y != pane.Y+3 || got[0].Width != 4 || got[0].Height != 2 {
		t.Fatalf("images %+v in %+v", got, pane)
	}
	if size := got[0].Image.Bounds().Size(); size != image.Pt(40, 40) {
		t.Errorf("picture of %v", size)
	}
	if r, _, _, a := got[0].Image.At(39, 39).RGBA(); r != 0xffff || a != 0xffff {
		t.Errorf("pixel %v", got[0].Image.At(39, 39))
	}
	// Scrolled half out at the top: the same picture, moved and cut.
	f.place(id, placed(1, 2, -1))
	moved := f.images()
	want := image.Rect(pane.X+2, pane.Y, pane.X+6, pane.Y+1)
	if len(moved) != 1 || moved[0].Y != pane.Y-1 || *moved[0].Clip != want ||
		moved[0].Image != got[0].Image || moved[0].Key != got[0].Key {
		t.Errorf("after scrolling %+v, want the clip %v", moved, want)
	}
}

func TestImagesStayInTheirPane(t *testing.T) {
	f := startImages(t, tea.ImageProtocolKitty, panes)
	first := f.model.tiles(f.model.layout().panes)[0]
	large := placed(1, -3, -3)
	large.Cols, large.Rows, large.Width, large.Height = 200, 60, 2000, 1200
	f.place(first.id, large)
	shown := f.shown()
	if len(shown) == 0 {
		t.Fatal("no image")
	}
	for at := range shown {
		if !first.inner.contains(at.X, at.Y) {
			t.Fatalf("%v is outside %+v", at, first.inner)
		}
	}
}

func TestImagesLieUnderEverythingElse(t *testing.T) {
	f := startImages(t, tea.ImageProtocolSixel, onePane)
	id := f.client.Focused()
	all := placed(1, 0, 0)
	all.Cols, all.Rows, all.Width, all.Height = 80, 23, 800, 460
	f.place(id, all)
	pane := f.model.layout().panes
	if n := len(f.shown()); n < 70*20 {
		t.Fatalf("only %d cells", n)
	}

	f.model.openMenu(pane.X+5, 5, nil, []entry{{"one", func(*Model) {}}, {"two", func(*Model) {}}})
	box := f.model.pop.(*contextMenu).menu.Box(f.model.width, f.model.height)
	f.clear("the menu", Rect(box))
	if n := len(f.images()); n < 2 {
		t.Errorf("%d parts around the menu", n)
	}
	f.press("esc")

	f.model.show(&dialog{title: "Sure?", buttons: []string{"OK"}})
	if len(f.shown()) >= 80*23 {
		t.Error("the image lies over the dialog")
	}
	f.press("esc")

	f.press("ctrl+b")
	f.send(keyBarMsg{f.model.keys.n})
	f.clear("the key bar", f.model.keyBarBox())
	f.press("esc")

	f.server.Notify("something happened")
	f.settle()
	if r, _ := f.model.noticeBox(pane); r.Height == 0 {
		t.Fatal("no notice")
	} else {
		f.clear("the notice", r)
	}

	f.model.openSettings()
	f.clear("the settings", Rect{(f.model.width - 1) / 2, 12, 1, 1})
}

func TestAsManyImagesAsFitLieUnderAMenu(t *testing.T) {
	f := startImages(t, tea.ImageProtocolKitty, onePane)
	many := make([]proto.ImagePlacement, maxFrameImages+1)
	for i := range many {
		many[i] = placed(1, 5, 5)
	}
	f.place(f.client.Focused(), many...)
	if len(f.shown()) == 0 {
		t.Fatal("no image")
	}
	pane := f.model.layout().panes
	f.model.openMenu(pane.X+5, 5, nil, []entry{{"one", func(*Model) {}}, {"two", func(*Model) {}}})
	f.clear("the menu", Rect(f.model.pop.(*contextMenu).menu.Box(f.model.width, f.model.height)))
}

func TestAWideCharacterCoversBothCells(t *testing.T) {
	c := newCanvas(4, 1, ansi.GraphemeWidth)
	area := image.Rect(0, 0, 4, 1)
	c.addImage(drawnImage{at: area, area: area})
	c.layer++
	c.SetCell(1, 0, &uv.Cell{Content: "\u754c", Width: 2})
	want := []image.Rectangle{image.Rect(0, 0, 1, 1), image.Rect(3, 0, 4, 1)}
	if got := c.visible(area, 0); !slices.Equal(got, want) {
		t.Errorf("visible %v, want %v", got, want)
	}
}

func TestImagesLeaveNothingBehind(t *testing.T) {
	f := startImages(t, tea.ImageProtocolKitty, twoTabs)
	id := f.client.Focused()
	f.place(id, placed(1, 1, 1))
	if len(f.images()) != 1 {
		t.Fatalf("%d images", len(f.images()))
	}

	tabs := f.client.Spaces()[0].Tabs
	f.on("tab:" + string(tabs[1].ID))
	f.settle()
	if n := len(f.images()); n != 0 || len(f.model.images.pictures) != 0 {
		t.Errorf("another tab shows %d images and keeps %d", n, len(f.model.images.pictures))
	}
	f.on("tab:" + string(tabs[0].ID))
	f.settle()
	if len(f.images()) != 1 {
		t.Fatal("not back")
	}
	f.place(id) // deleted by the program
	if n := len(f.images()); n != 0 {
		t.Errorf("%d images after deleting", n)
	}
	f.place(id, placed(1, 1, 1))
	f.server.Change(func(s *state.Session) { _ = s.CloseTab(tabs[0].ID) })
	f.settle()
	if n := len(f.images()); n != 0 {
		t.Errorf("%d images after closing", n)
	}
}

func TestImagesOfAProgramAreBounded(t *testing.T) {
	f := startImages(t, tea.ImageProtocolKitty, onePane)
	id := f.client.Focused()
	f.model.cell.size = state.Cell{} // unknown
	huge := placed(1, math.MinInt32, math.MinInt32)
	huge.Cols, huge.Rows, huge.Width, huge.Height = math.MaxUint32, math.MaxUint32, math.MaxUint32, math.MaxUint32
	odd := placed(1, 0, 0)
	odd.Cols, odd.Rows, odd.Width, odd.Height = 0, 0, 0, 0
	odd.OffsetX, odd.OffsetY = math.MaxUint32, math.MaxUint32
	outside := placed(1, 1, 1)
	outside.SourceX, outside.SourceY, outside.SourceWidth = math.MaxUint32, 39, math.MaxUint32
	wideBox := placed(1, 0, 0)
	wideBox.Cols, wideBox.Rows, wideBox.Width, wideBox.Height = 100_000, 100_000, 1_000_000, 2_000_000
	f.place(id, huge, odd, outside, wideBox)
	for _, im := range f.images() {
		if size := im.Image.Bounds().Size(); size.X*size.Y > maxBoxPixels {
			t.Errorf("picture of %v", size)
		}
	}
	// Many large ones share one limit.
	var many []proto.ImagePlacement
	for i := range 100 {
		p := placed(1, 0, 0)
		p.Cols, p.Rows, p.Width, p.Height = 200, 200+uint32(i), 2000, 4000
		many = append(many, p)
	}
	f.place(id, many...)
	total := 0
	for _, picture := range f.model.images.pictures {
		total += picture.Rect.Dx() * picture.Rect.Dy()
	}
	if total == 0 || total > maxFramePixels {
		t.Errorf("%d pixels kept", total)
	}
}

func TestImagesInAPopup(t *testing.T) {
	f := startCommands(t)
	f.send(tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty, CellWidth: 10, CellHeight: 20})
	for _, id := range f.paneIDs() {
		f.show(id, nil)
	}
	f.place(f.client.Focused(), placed(1, 0, 0))
	f.send(keys("ctrl+b", "y")...)
	f.settle()
	if f.model.float == nil {
		t.Fatal("no popup")
	}
	float := f.model.floatTile()
	f.server.Show(popupID, clienttest.Screen(float.inner.Width, float.inner.Height))
	f.settle()
	under := f.shown() // the pane below has its image in a corner the popup leaves
	f.place(popupID, placed(2, 1, 1))
	got := f.shown()
	if len(got) != len(under)+8 || !got[image.Pt(float.inner.X+1, float.inner.Y+1)] {
		t.Errorf("%d cells before, %d with the image of the popup", len(under), len(got))
	}
}
