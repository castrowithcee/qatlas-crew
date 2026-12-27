package files

import (
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// noBrowser is an environment as through SSH, so that no test starts one.
func noBrowser(t *testing.T) {
	t.Helper()
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("SSH_CONNECTION", "192.0.2.1 1 192.0.2.2 22")
}

// previewHost keeps what the area asks for.
type previewHost struct {
	ui.Host
	on    bool
	asked []string
}

func (h *previewHost) Preview(at api.FilesAt, safe bool) {
	h.asked = append(h.asked, at.Root+"|"+at.Path+"|"+strconv.FormatBool(safe))
	h.on = true
}
func (h *previewHost) Previewing() bool { return h.on }
func (h *previewHost) StopPreview()     { h.asked, h.on = append(h.asked, "stop"), false }

func (h *previewHost) was(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(h.asked, want) {
		t.Errorf("asked for %q, want %q", h.asked, want)
	}
	h.asked = nil
}

func pages(t *testing.T, width, height int) (*fixture, *previewHost) {
	t.Helper()
	d := demo()
	d.folders[key(d.root, "docs")] = []api.FileEntry{file("guide.md"), file("orders.html")}
	d.files[key(d.root, "docs/orders.html")] = text("<h1>Orders</h1>\n")
	f := opened(t, width, height, d)
	h := &previewHost{Host: f.area.host}
	f.area.host = h
	return f, h
}

func TestPreviewInTheMenu(t *testing.T) {
	f, h := pages(t, 90, 24)
	labels := func() (out []string) {
		for _, e := range f.area.MenuEntries() {
			if strings.Contains(e.Label, "review") {
				out = append(out, e.Label)
			}
		}
		return out
	}
	for name, want := range map[string][]string{
		"main.go": nil, "docs/": nil, "current": nil, "logo.png": {"Preview in browser", "Safe preview"},
	} {
		f.click(name)
		if got := labels(); !slices.Equal(got, want) {
			t.Errorf("%s offers %q", name, got)
		}
	}
	f.click("docs/")
	f.press(right)
	f.click("orders.html")
	f.press(tea.Key{Code: 'm', Text: "m"})
	f.snapshot("preview_menu")
	f.click("Preview in browser")
	h.was(t, "/work/demo|docs/orders.html|false")
	f.click("main.go")
	if got := labels(); !slices.Equal(got, []string{"Stop preview"}) {
		t.Errorf("while a preview runs, another file offers %q", got)
	}
	f.click("orders.html")
	f.more("Safe preview")
	f.more("Stop preview")
	h.was(t, "/work/demo|docs/orders.html|true", "stop")
}

func TestPreviewOverTheOpenFile(t *testing.T) {
	f, h := pages(t, 110, 16)
	f.open("main.go")
	f.gone("Preview")
	f.listed()
	f.click("docs/")
	f.press(right)
	f.open("orders.html")
	h.Host = f.file().host
	f.file().host = h
	f.click("Preview in browser")
	h.was(t, "/work/demo|docs/orders.html|false")
	f.snapshot("preview_file")
	f.click("Stop preview")
	h.was(t, "stop")
	f.gone("Stop preview")
	if got := f.descriptions(); !slices.Contains(got, "Safe preview: Without scripts and Internet") {
		t.Errorf("the list of actions has %q", got)
	}
	f.file().Update(ui.ActionMsg{ID: doSafePreview})
	h.was(t, "/work/demo|docs/orders.html|true")
	f.snapshotArea("preview_file_narrow", 40, 10)
}

func TestPreviewableNames(t *testing.T) {
	for name, want := range map[string]bool{
		"a.html": true, "A.HTM": true, "a.svg": true, "a.pdf": true, "a.b.JPeG": true, "a.webp": true,
		"a.md": false, "html": false, "a.html.txt": false, "": false,
	} {
		if canPreview(name) != want {
			t.Errorf("%q", name)
		}
	}
}

// A page on a saved machine shows here, stays while the user goes to another machine, and ends when they say so there.
func TestPreviewOfAnotherMachine(t *testing.T) {
	noBrowser(t)
	f := amongMachines(t, "one")
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := l.Addr().String()
	_ = l.Close()
	f.side.PreviewPort = func() int { _, port, _ := net.SplitHostPort(address); n, _ := strconv.Atoi(port); return n }
	f.disks["one"].Add("/srv/index.html", `<link href="docs/style.css">`)
	f.disks["one"].Add("/srv/docs/style.css", "h1 {}")
	f.disks[""].Add("/srv/index.html", "the wrong machine")
	f.goTo("one")
	f.click("index.html")
	f.more("Preview in browser")
	f.see("Open this address on your computer. It works once.", "LocalForward")
	f.click("Copy address")
	f.press(esc)
	f.click("demo ")
	f.until("this machine", func() bool { return f.all.Selected().Target == "" })

	jar, _ := cookiejar.New(nil)
	transport := &http.Transport{}
	defer transport.CloseIdleConnections()
	c := &http.Client{Jar: jar, Transport: transport}
	for _, one := range [][2]string{{f.clip, "docs/style.css"}, {"http://" + address + "/docs/style.css", "h1 {}"}} {
		res, err := c.Get(one[0])
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if !strings.Contains(string(body), one[1]) {
			t.Errorf("%s: %q", res.Request.URL.Path, body)
		}
	}
	f.click("Files")
	f.click("index.html")
	f.more("Stop preview")
	if c, err := net.Dial("tcp", address); err == nil {
		_ = c.Close()
		t.Error("the port is not free")
	}
}
