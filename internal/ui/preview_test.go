package ui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/cookiejar"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/client/preview"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// portFree reports that nothing listens on a port.
func portFree(port int) bool {
	c, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err == nil {
		_ = c.Close()
	}
	return err != nil
}

func somePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// visited is what a browser shows that has never been there.
func visited(t *testing.T, address string) string {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	transport := &http.Transport{}
	defer transport.CloseIdleConnections()
	res, err := (&http.Client{Jar: jar, Transport: transport}).Get(address)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK {
		return res.Status
	}
	return string(body)
}

// previews is the user interface of a session on another machine, with files in /work/demo there. The browser of this
// machine gets the addresses; without it none can be reached.
type previews struct {
	*fixture
	disk   *clienttest.Files
	opened []string
	port   int // of the settings
}

func startPreviews(t *testing.T, width int, browser bool) *previews {
	t.Helper()
	f := &previews{fixture: start(t, width, 24, onePane), port: somePort(t),
		disk: clienttest.NewFiles("/work/demo", map[string]string{
			"/work/demo/.git/HEAD": "ref", "/work/demo/docs/orders.html": "orders", "/work/demo/b.svg": "<svg/>",
			"/work/plain/c.html": "plain"})}
	f.model.side.Host = "example.com"
	f.model.side.Extra = func(context.Context) (*proto.Conn, error) {
		s, conn := clienttest.Start(t, nil)
		f.disk.Serve(s)
		return conn, nil
	}
	f.model.side.PreviewPort = func() int { return f.port }
	f.model.previews.reachable = func() error {
		if browser {
			return nil
		}
		return errors.New("no browser")
	}
	f.model.open = func(address string) error { f.opened = append(f.opened, address); return nil }
	t.Cleanup(func() {
		f.model.previews.all.Close()
		if f.port != 0 && !portFree(f.port) {
			t.Error("the port is not free")
		}
	})
	return f
}

func (f *previews) preview(path string, safe bool) {
	f.t.Helper()
	f.host(func(h areaHost) { h.Preview(api.FilesAt{Root: "/work", Path: path}, safe) })
}

func (f *previews) window() *dialog {
	f.t.Helper()
	d, ok := f.model.pop.(*dialog)
	if !ok {
		f.t.Fatalf("no window, but %T\n%s", f.model.pop, f.screen())
	}
	return d
}

// address is the one the window shows.
func (f *previews) address() string {
	f.t.Helper()
	for _, line := range f.window().lines {
		if line = unmarked.Replace(line); strings.HasPrefix(line, "http://") {
			return line
		}
	}
	f.t.Fatalf("no address in %q", f.window().lines)
	return ""
}

func (f *previews) chooses(button string) {
	f.t.Helper()
	i := slices.Index(f.window().buttons, button)
	f.window().at = i
	f.send(keys("enter")...)
	f.settle()
}

func TestPreviewOpensTheBrowser(t *testing.T) {
	f := startPreviews(t, wide, true)
	f.preview("demo/docs/orders.html", false)
	if len(f.opened) != 1 || f.model.hint.text != "Opened in the browser" || f.model.pop != nil {
		t.Fatalf("opened %d, hint %q, window %T", len(f.opened), f.model.hint.text, f.model.pop)
	}
	if got := visited(t, f.opened[0]); !strings.Contains(got, "orders") {
		t.Errorf("it shows %q", got)
	}
	if strings.Contains(f.screen(), "http://") || len(f.copies)+len(f.local) != 0 {
		t.Error("the address is a secret")
	}
	f.preview("demo/b.svg", true)
	if f.model.hint.text != "Opened in the browser, without scripts and Internet" || visited(t, f.opened[1]) != "<svg/>" {
		t.Errorf("hint %q", f.model.hint.text)
	}

	f.host(func(h areaHost) {
		if !h.Previewing() {
			t.Error("it does not say that a preview runs")
		}
		h.StopPreview()
		if h.Previewing() {
			t.Error("a preview still runs")
		}
	})
	if !portFree(f.port) || f.model.hint.text != "Preview stopped" {
		t.Errorf("free %t, hint %q", portFree(f.port), f.model.hint.text)
	}
}

func TestPreviewWithoutABrowser(t *testing.T) {
	for name, tt := range map[string]struct {
		browser bool
		open    error
	}{"not reachable": {}, "does not start": {true, errors.New("no program")}} {
		t.Run(name, func(t *testing.T) {
			f := startPreviews(t, wide, tt.browser)
			f.model.open = func(string) error { return tt.open }
			f.preview("demo/docs/orders.html", false)
			if d := f.window(); d.title != "Preview in browser" || !slices.Contains(d.lines, "LocalForward "+
				fmt.Sprintf("%d 127.0.0.1:%d", f.port, f.port)) {
				t.Errorf("%q says %q", d.title, d.lines)
			}
			// All that was copied and what shows works, in any order.
			var all []string
			for range 2 {
				f.chooses("Copy address")
				all = append(all, f.copies[len(f.copies)-1])
			}
			for range 100 {
				f.model.dirty = true
				f.model.View()
			}
			all = append(all, f.address())
			for i, address := range all {
				if got := visited(t, address); !strings.Contains(got, "orders") {
					t.Errorf("address %d shows %q", i, got)
				}
			}
			f.chooses("Copy address")
			if got := visited(t, f.address()); !strings.Contains(got, "orders") {
				t.Errorf("after the shown one was used, the next one shows %q", got)
			}
			f.chooses("Copy line")
			if got := f.copies[len(f.copies)-1]; got != fmt.Sprintf("LocalForward %d 127.0.0.1:%d", f.port, f.port) {
				t.Errorf("copied %q", got)
			}
			f.chooses("Close")
			if f.model.pop != nil || !f.model.previewing() {
				t.Error("closing the window has to leave the preview alone")
			}
			f.preview("demo/docs/orders.html", false)
			f.chooses("Stop preview")
			if f.model.pop != nil || f.model.previewing() || !portFree(f.port) {
				t.Error("the preview was not stopped")
			}
		})
	}
}

var secretPart = regexp.MustCompile(`=[A-Z0-9]+$`)

func TestPreviewWindow(t *testing.T) {
	for name, width := range map[string]int{"wide": wide, "narrow": 40} {
		t.Run(name, func(t *testing.T) {
			f := startPreviews(t, width, false)
			if width == 40 {
				f.model.side.Narrow = nil
			}
			f.preview("demo/docs/orders.html", name == "narrow")
			for i, line := range f.window().lines { // what changes with each run
				line = secretPart.ReplaceAllString(strings.ReplaceAll(unmarked.Replace(line), strconv.Itoa(f.port), "8765"), "=XXXXXXXXXXXXXXXXXXXXXXXXXX")
				if strings.HasPrefix(line, "http://") {
					line = standOut + line + standOutEnd
				}
				f.window().lines[i] = line
			}
			f.model.relayout()
			f.snapshot("preview_" + name)
		})
	}
}

// A preview goes on while the user looks at something else, and its window waits for the keyboard.
func TestPreviewWindowWaits(t *testing.T) {
	f := startPreviews(t, wide, false)
	f.send(does((*Model).showKeys))
	help := f.model.pop
	f.preview("demo/docs/orders.html", false)
	if f.model.pop != help {
		t.Fatalf("%T took the place of another window", f.model.pop)
	}
	f.send(keys("esc")...)
	if !strings.Contains(visited(t, f.address()), "orders") {
		t.Error("the address does not work")
	}
	old := f.window()
	f.preview("plain/c.html", true) // replaces the preview and its window
	if d := f.window(); d == old || d.title != "Safe preview" || !strings.Contains(visited(t, f.address()), "plain") {
		t.Errorf("%q shows", f.window().title)
	}
	f.chooses("Close")
	if f.model.pop != nil {
		t.Errorf("%T is left", f.model.pop)
	}
}

func TestStopPreviewIsInTheListOfActions(t *testing.T) {
	f := startPreviews(t, wide, true)
	stops := func() []command {
		return slices.DeleteFunc(f.model.commands(f.model.commandScope()), func(c command) bool { return c.name != "Stop preview" })
	}
	if len(stops()) != 0 {
		t.Error("there is nothing to stop")
	}
	f.preview("demo/b.svg", false)
	found := stops()
	if len(found) != 1 || found[0].key != "" {
		t.Fatalf("%+v", found)
	}
	f.send(does(found[0].run))
	if f.model.previewing() {
		t.Error("it still runs")
	}
}

func TestWhyThereIsNoPreview(t *testing.T) {
	f := startPreviews(t, wide, true)
	says := func(want string) {
		t.Helper()
		if d := f.window(); d.title != "No preview" || !strings.Contains(strings.Join(d.lines, " "), want) {
			t.Errorf("%q says %q, want %q", d.title, d.lines, want)
		}
		f.send(keys("esc")...)
	}
	l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(f.port)))
	if err != nil {
		t.Fatal(err)
	}
	f.preview("demo/b.svg", false)
	_ = l.Close()
	says(fmt.Sprintf("Port %d is taken", f.port))
	f.preview("demo/.hidden.html", false)
	says("no hidden files")
	o := preview.Order{From: transfer.Place{Name: "one"}, Port: 80}
	for want, err := range map[string]error{
		"never uses sudo":      &fs.PathError{Op: "open", Path: "x", Err: fs.ErrPermission},
		"This file is gone":    fs.ErrNotExist,
		"no connection to one": fmt.Errorf("%w (%w)", transfer.ErrLost, fs.ErrNotExist),
		"(preview_port)":       fmt.Errorf("%w: %w", preview.ErrPort, fs.ErrPermission),
	} {
		f.send(previewMsg{preview.Result{Err: err}, o})
		says(want)
	}
	f.send(previewMsg{preview.Result{Err: transfer.ErrOutdated}, o})
	if d := f.window(); d.title != outdatedTitle || !strings.Contains(d.lines[0], "A preview needs a newer version") {
		t.Errorf("an older server: %q %q", d.title, d.lines)
	}
	f.send(keys("esc")...)
	f.send(does((*Model).showKeys))
	f.send(previewMsg{preview.Result{Err: fs.ErrNotExist}, o})
	if !f.model.hint.bad || !strings.HasPrefix(f.model.hint.text, "No preview: This file is gone") {
		t.Errorf("over another window: %+v", f.model.hint)
	}
	f.model.side.Extra = nil
	f.send(keys("esc")...)
	f.preview("demo/b.svg", false)
	says("This qcrew cannot copy files")
}

func TestPortOfPreviews(t *testing.T) {
	f := startPreviews(t, wide, false)
	for _, c := range []struct {
		set, want int
		browser   error
	}{{0, 0, nil}, {0, 8765, errors.New("none")}, {9000, 9000, nil}, {9000, 9000, errors.New("none")}} {
		f.port, f.model.previews.reachable = c.set, func() error { return c.browser }
		if got := f.model.previewPort(); got != c.want {
			t.Errorf("%+v: %d", c, got)
		}
	}
	f.port = 0
	if f.model.side.PreviewPort = nil; f.model.previewPort() != 8765 {
		t.Error("without settings the port differs")
	}
}

// The connection for it is asked for and does not come.
func TestPreviewDoesNotHoldUpTheUser(t *testing.T) {
	f := startPreviews(t, wide, true)
	asked := make(chan bool, 1)
	f.model.side.Extra = func(ctx context.Context) (*proto.Conn, error) {
		asked <- true
		<-ctx.Done()
		return nil, ctx.Err()
	}
	f.model.Update(does(func(m *Model) {
		m.startPreview(m.machine.now.ID, api.FilesAt{Root: "/work", Path: "demo/b.svg"}, preview.Order{})
	}))
	<-asked
	f.model.Update(tea.WindowSizeMsg{Width: 60, Height: 20})
	if !f.model.previewing() {
		t.Error("it cannot be stopped")
	}
	f.model.Update(does((*Model).stopPreview))
	if f.model.previewing() {
		t.Error("it was not stopped")
	}
}

func TestPreviewEndsWithItsMachine(t *testing.T) {
	f := startPreviews(t, wide, true)
	answer := f.model.previews.all.Start(preview.Order{Folder: "/", File: "a.html", From: transfer.Place{Machine: "removed",
		Open: func(ctx context.Context) (transfer.Side, error) { <-ctx.Done(); return nil, ctx.Err() }}})
	f.send(wakeMsg{})
	if res := <-answer; !errors.Is(res.Err, preview.ErrReplaced) || f.model.previewing() {
		t.Errorf("%+v", res)
	}
}
