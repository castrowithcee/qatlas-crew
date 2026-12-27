package preview

import (
	"bufio"
	"context"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

const deadline = 30 * time.Second

// rig is a runner for files of this machine, which it reads as those of another one. At the end it checks that
// nothing is left.
type rig struct {
	t      *testing.T
	runner Runner
	dir    string
	open   atomic.Int32 // connections
	dials  atomic.Int32
	ports  sync.Map
}

type counted struct {
	transfer.Side
	close func() error
}

func (c counted) Close() error { return c.close() }

func newRig(t *testing.T, files map[string]string) *rig {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{t: t, dir: filepath.Join(dir, ".rig")} // hidden, so that no .git above it counts
	for name, content := range files {
		r.put(name, content)
	}
	t.Cleanup(func() {
		r.runner.Close()
		if n := r.open.Load(); n != 0 {
			t.Errorf("%d connections are left", n)
		}
		r.ports.Range(func(port, _ any) bool { r.free(port.(int)); return true })
	})
	return r
}

// put writes a file, or a folder if the name ends with a slash.
func (r *rig) put(name, content string) {
	r.t.Helper()
	p := filepath.Join(r.dir, filepath.FromSlash(name))
	err := os.MkdirAll(filepath.Dir(p), 0o755)
	if strings.HasSuffix(name, "/") {
		err = errors.Join(err, os.MkdirAll(p, 0o755))
	} else {
		err = errors.Join(err, os.WriteFile(p, []byte(content), 0o644))
	}
	if err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) dial(context.Context) (transfer.Side, error) {
	r.dials.Add(1)
	r.open.Add(1)
	side := transfer.Local()
	return counted{side, sync.OnceValue(func() error { r.open.Add(-1); return side.Close() })}, nil
}

// order is for the file name, whose folder is given from the folder of the rig on.
func (r *rig) order(name string) Order {
	p := filepath.Join(r.dir, filepath.FromSlash(name))
	return Order{From: transfer.Place{Machine: "m", Name: "one", Open: r.dial}, Folder: filepath.Dir(p), File: filepath.Base(p)}
}

func (r *rig) start(o Order) Result {
	r.t.Helper()
	select {
	case res := <-r.runner.Start(o):
		if res.Page != nil {
			r.ports.Store(portOf(r.t, res.Page), true)
		}
		return res
	case <-time.After(deadline):
		r.t.Fatal("no result")
		return Result{}
	}
}

func (r *rig) shows(o Order) *Page {
	r.t.Helper()
	res := r.start(o)
	if res.Err != nil {
		r.t.Fatal(res.Err)
	}
	return res.Page
}

func portOf(t *testing.T, p *Page) int {
	t.Helper()
	n, err := strconv.Atoi(p.Forward()[strings.LastIndex(p.Forward(), ":")+1:])
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// free checks that nothing listens on a port. It does not bind it, which an outgoing connection may prevent.
func (r *rig) free(port int) {
	r.t.Helper()
	if c, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port))); err == nil {
		_ = c.Close()
		r.t.Error("the port is not free")
	}
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// visitor is a browser without scripts.
func visitor(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	transport := &http.Transport{}
	t.Cleanup(transport.CloseIdleConnections)
	return &http.Client{Jar: jar, Transport: transport}
}

func get(t *testing.T, c *http.Client, address string) (*http.Response, string) {
	t.Helper()
	res, err := c.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, string(body)
}

func at(base *url.URL, ref string) string { return base.ResolveReference(&url.URL{Path: ref}).String() }

var site = map[string]string{
	"site/.git/HEAD": "ref", "site/style.css": "h1 {}", "site/app.js": "run()", "site/docs/pic.png": "png",
	"site/docs/orders.html": `<link href="../style.css"><img src="pic.png"><script src="../app.js"></script>`,
	"secret.txt":            "secret",
}

func TestPageWithAllItNeeds(t *testing.T) {
	for _, safe := range []bool{false, true} {
		t.Run(map[bool]string{false: "normal", true: "safe"}[safe], func(t *testing.T) {
			r := newRig(t, site)
			o := r.order("site/docs/orders.html")
			o.Safe = safe
			page, c := r.shows(o), visitor(t)
			res, body := get(t, c, page.Address())
			if res.StatusCode != http.StatusOK || !strings.Contains(body, site["site/docs/orders.html"]) {
				t.Fatalf("%d %q", res.StatusCode, body)
			}
			if policy := res.Header.Get("Content-Security-Policy"); safe != strings.Contains(policy, "sandbox") ||
				safe != strings.Contains(policy, "script-src 'none'") || strings.Contains(policy, "allow-scripts") {
				t.Errorf("the policy is %q", policy)
			}
			base := res.Request.URL
			for ref, want := range map[string]string{"../style.css": "h1 {}", "pic.png": "png", "../app.js": "run()"} {
				if got, body := get(t, c, at(base, ref)); got.StatusCode != http.StatusOK || body != want {
					t.Errorf("%s: %d %q", ref, got.StatusCode, body)
				}
			}
			for _, ref := range []string{"/.git/HEAD", "/secret.txt"} {
				if got, _ := get(t, c, at(base, ref)); got.StatusCode != http.StatusNotFound {
					t.Errorf("%s: %d", ref, got.StatusCode)
				}
			}
			if got, _ := get(t, visitor(t), at(base, "")); got.StatusCode == http.StatusOK {
				t.Error("the page shows without a key")
			}
		})
	}
}

var timed = regexp.MustCompile(`preview;desc="([^"]+)"`)

// follow opens the stream that tells a page about changes.
func follow(t *testing.T, c *http.Client, page *http.Response) *bufio.Reader {
	t.Helper()
	desc := timed.FindStringSubmatch(page.Header.Get("Server-Timing"))
	if desc == nil {
		t.Fatalf("no state in %v", page.Header)
	}
	events := page.Request.URL.ResolveReference(&url.URL{Path: "/.preview/events", RawQuery: url.Values{"f": {desc[1]}}.Encode()})
	res, err := c.Get(events.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	return bufio.NewReader(res.Body)
}

func TestChangeIsTold(t *testing.T) {
	r, c := newRig(t, site), visitor(t)
	page, _ := get(t, c, r.shows(r.order("site/docs/orders.html")).Address())
	told := follow(t, c, page)
	r.put("site/docs/orders.html", "changed and of another size")
	got := make(chan string, 1)
	go func() {
		all, _ := io.ReadAll(told)
		got <- string(all)
	}()
	select {
	case all := <-got:
		if !strings.Contains(all, "data: reload") {
			t.Errorf("told %q", all)
		}
	case <-time.After(deadline):
		t.Fatal("the change is not told")
	}
	if _, body := get(t, c, page.Request.URL.String()); !strings.Contains(body, "changed and of another size") {
		t.Errorf("it still shows %q", body)
	}
}

func TestStopFreesThePort(t *testing.T) {
	for name, stop := range map[string]func(*Runner){"stop": (*Runner).Stop, "close": (*Runner).Close} {
		t.Run(name, func(t *testing.T) {
			r, c := newRig(t, site), visitor(t)
			page := r.shows(r.order("site/docs/orders.html"))
			res, _ := get(t, c, page.Address())
			follow(t, c, res) // an open page
			stop(&r.runner)
			r.free(portOf(t, page))
			if page.Live() || len(r.runner.Machines()) != 0 {
				t.Error("a preview is left")
			}
			testutil.WaitFor(t, deadline, "the end of the connection", func() bool { return r.open.Load() == 0 })
		})
	}
}

// Another folder or view takes the place of the preview on the same port, while a page is open.
func TestAnotherOneTakesItsPlace(t *testing.T) {
	r, c := newRig(t, site), visitor(t)
	r.put("other/a.svg", "<svg/>")
	one := r.order("site/docs/orders.html")
	one.Port = freePort(t)
	first := r.shows(one)
	res, _ := get(t, c, first.Address())
	follow(t, c, res)

	sibling := one
	sibling.File = "pic.png"
	second := r.shows(sibling)
	if !first.Live() || second.of != first.of {
		t.Error("another file of the same folder has a server of its own")
	}
	if _, body := get(t, visitor(t), second.Address()); body != "png" {
		t.Errorf("the other file is %q", body)
	}
	safe := one
	safe.Safe = true
	third := r.shows(safe)
	if first.Live() || !third.Live() {
		t.Error("the other view did not take its place")
	}
	other := r.order("other/a.svg")
	other.Port = one.Port
	last := r.shows(other)
	if _, body := get(t, visitor(t), last.Address()); third.Live() || body != "<svg/>" {
		t.Errorf("the other folder shows %q", body)
	}
	testutil.WaitFor(t, deadline, "the end of the old connections", func() bool { return r.open.Load() == 1 })
}

func TestNewestWins(t *testing.T) {
	r := newRig(t, site)
	o := r.order("site/docs/orders.html")
	slow := o
	asked, release := make(chan bool, 1), make(chan bool)
	slow.From.Open = func(ctx context.Context) (transfer.Side, error) {
		asked <- true
		<-release // comes too late although ctx has ended
		return r.dial(ctx)
	}
	shown := false
	slow.Show = func(string) error { shown = true; return nil }
	late := r.runner.Start(slow)
	<-asked
	page := r.shows(o)
	close(release)
	if res := <-late; !errors.Is(res.Err, ErrReplaced) || shown {
		t.Errorf("the older one: %+v, shown %t", res, shown)
	}
	if !page.Live() {
		t.Error("the older one ended the newer one")
	}
	testutil.WaitFor(t, deadline, "the end of its connection", func() bool { return r.open.Load() == 1 })
}

func TestStopWhileItStarts(t *testing.T) {
	r := newRig(t, site)
	o := r.order("site/docs/orders.html")
	asked := make(chan bool, 1)
	o.From.Open = func(ctx context.Context) (transfer.Side, error) {
		asked <- true
		<-ctx.Done()
		return nil, ctx.Err()
	}
	answer := r.runner.Start(o)
	<-asked
	if got := r.runner.Machines(); len(got) != 1 || got[0] != "m" {
		t.Errorf("it starts for %q", got)
	}
	r.runner.Stop()
	if res := <-answer; !errors.Is(res.Err, ErrReplaced) {
		t.Errorf("%+v", res)
	}
}

func TestShow(t *testing.T) {
	r := newRig(t, site)
	o := r.order("site/docs/orders.html")
	var shown string
	o.Show = func(address string) error { shown = address; return nil }
	if res := r.start(o); res.Err != nil || !res.Shown {
		t.Fatalf("%+v", res)
	}
	if res, _ := get(t, visitor(t), shown); res.StatusCode != http.StatusOK {
		t.Errorf("the address does not work: %d", res.StatusCode)
	}
	o.Show = func(string) error { return errors.New("no program") }
	if res := r.start(o); res.Err != nil || res.Shown || !res.Page.Live() {
		t.Errorf("without a browser: %+v", res)
	}
}

func TestTakenPort(t *testing.T) {
	r := newRig(t, site)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	o := r.order("site/docs/orders.html")
	o.Port = l.Addr().(*net.TCPAddr).Port
	if res := r.start(o); !errors.Is(res.Err, ErrTaken) || !errors.Is(res.Err, ErrPort) {
		t.Errorf("%+v", res)
	}
	if len(r.runner.Machines()) != 0 {
		t.Error("a preview is left")
	}
}

// What cannot be shown leaves the running preview alone.
func TestFilesThatCannotBeShown(t *testing.T) {
	r := newRig(t, site)
	page := r.shows(r.order("site/docs/orders.html"))
	r.put("site/docs/folder.html/", "")
	r.put("site/.hidden.html", "x")
	cases := map[string]error{"site/none.html": fs.ErrNotExist, "site/docs/folder.html": fs.ErrNotExist, "site/.hidden.html": ErrHidden}
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		r.put("site/root.html", "x")
		if err := os.Chmod(filepath.Join(r.dir, "site", "root.html"), 0); err != nil {
			t.Fatal(err)
		}
		cases["site/root.html"] = fs.ErrPermission
	}
	for name, want := range cases {
		if res := r.start(r.order(name)); !errors.Is(res.Err, want) || errors.Is(res.Err, ErrPort) {
			t.Errorf("%s: %+v", name, res)
		}
	}
	gone := r.order("site/docs/orders.html")
	gone.From.Open = func(context.Context) (transfer.Side, error) { return nil, errors.New("no route") }
	if res := r.start(gone); !errors.Is(res.Err, transfer.ErrLost) {
		t.Errorf("without a connection: %+v", res)
	}
	if !page.Live() {
		t.Error("the running preview ended")
	}
}
