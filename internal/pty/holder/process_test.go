package holder

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/charmbracelet/x/term"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// The tests in this file run real programs in real terminals, with the host
// and the client that crashes in processes of their own. All of them are the
// test binary, so that the tests are the same on every system.

const (
	envRole    = "QCREW_TEST_HOLDER_ROLE"
	envAddr    = "QCREW_TEST_HOLDER_ADDR"
	envTracker = "QCREW_TEST_HOLDER_TRACKER"
)

func TestMain(m *testing.M) {
	// Use the ConPTY of the system, so that no test touches the data directory.
	os.Setenv("QCREW_CONPTY_DIR", "none")
	role := os.Getenv(envRole)
	if role == "" {
		os.Exit(m.Run())
	}
	time.AfterFunc(5*time.Minute, func() { os.Exit(1) }) // a broken test run has left it behind
	os.Unsetenv(envRole)
	if err := play(role); err != nil {
		fmt.Println("test helper:", err)
		os.Exit(1)
	}
}

func play(role string) error {
	// The connection to the tracker ends with the process, however that ends.
	life, err := proto.Dial(os.Getenv(envTracker))
	if err != nil {
		return err
	}
	defer life.Close()
	if _, err := life.Write([]byte{1}); err != nil {
		return err
	}
	switch role {
	case "host":
		l, err := proto.Listen(os.Getenv(envAddr))
		if err != nil {
			return err
		}
		return Serve(context.Background(), l, HostOptions{IdleTimeout: 2 * time.Minute})
	case "client":
		return playClient()
	case "count":
		go func() {
			for i := 1; ; i++ {
				fmt.Printf("count=%d.\r\n", i)
				time.Sleep(5 * time.Millisecond)
			}
		}()
		return playShell()
	case "shell":
		fmt.Println("ready.")
		return playShell()
	case "late": // ends when the tracker says so
		fmt.Println("ready.")
		_, _ = life.Read(make([]byte, 1))
		fmt.Println("bye.")
		life.Close()
		os.Exit(7)
	}
	return errors.New("unknown role " + role)
}

func playShell() error {
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		switch line := strings.TrimSpace(in.Text()); line {
		case "size":
			cols, rows, err := term.GetSize(os.Stdout.Fd())
			fmt.Printf("size:%dx%d %v.\n", cols, rows, err)
		case "exit":
			os.Exit(7)
		default:
			fmt.Printf("got:%s.\n", line)
		}
	}
	return in.Err()
}

// playClient starts a program that counts, reads it as fast as it can and
// stores all output so far as its state now and then, until it is killed.
func playClient() error {
	c, err := Connect(os.Getenv(envAddr), "client")
	if err != nil {
		return err
	}
	size := pty.Size{Cols: pty.DefaultCols, Rows: pty.DefaultRows}
	term, err := c.Start("p", helper("count", os.Getenv(envTracker)))
	if err != nil {
		return err
	}
	var all []byte
	b, saves := make([]byte, 1024), 0
	for {
		n, err := term.Read(b)
		if err != nil {
			return err
		}
		all = append(all, b[:n]...)
		if len(all) > (saves+1)*500 && saves < 3 {
			if err := term.Checkpoint(term.Position(), all, size); err != nil {
				return err
			}
			saves++
		}
		if saves == 3 {
			fmt.Println("read", len(all))
		}
	}
}

// helper describes this test binary in a role.
func helper(role, tracker string) pty.Options {
	exe, err := os.Executable()
	if err != nil {
		panic(err)
	}
	return pty.Options{Command: []string{exe}, Env: []string{envRole + "=" + role, envTracker + "=" + tracker}}
}

// tracker knows how many helper processes are alive.
type tracker struct {
	addr string
	mu   sync.Mutex
	live map[io.ReadWriteCloser]bool
}

// track returns a tracker. At the end of the test it proves that no helper is
// left. Call it before anything that starts one.
func track(t *testing.T) *tracker {
	t.Helper()
	tr := &tracker{addr: testAddr(t), live: map[io.ReadWriteCloser]bool{}}
	l, err := proto.Listen(tr.addr)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			rw, err := l.Accept()
			if err != nil {
				return
			}
			go tr.follow(rw)
		}
	}()
	t.Cleanup(func() {
		tr.wait(t, 0)
		l.Close()
	})
	return tr
}

func (tr *tracker) follow(rw io.ReadWriteCloser) {
	defer rw.Close()
	if _, err := rw.Read(make([]byte, 1)); err != nil {
		return
	}
	tr.mu.Lock()
	tr.live[rw] = true
	tr.mu.Unlock()
	_, _ = io.Copy(io.Discard, rw)
	tr.mu.Lock()
	defer tr.mu.Unlock()
	delete(tr.live, rw)
}

func (tr *tracker) wait(t *testing.T, n int) {
	t.Helper()
	testutil.WaitFor(t, deadline, fmt.Sprintf("%d live helpers", n), func() bool {
		tr.mu.Lock()
		defer tr.mu.Unlock()
		return len(tr.live) == n
	})
}

// release ends every "late" helper.
func (tr *tracker) release() {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	for rw := range tr.live {
		_, _ = rw.Write([]byte{1})
	}
}

// spawn runs a helper outside a terminal. The channel gets its end.
func (tr *tracker) spawn(t *testing.T, role, addr string) (*exec.Cmd, io.Reader, <-chan error) {
	t.Helper()
	o := helper(role, tr.addr)
	cmd := exec.Command(o.Command[0])
	cmd.Env = append(append(os.Environ(), o.Env...), envAddr+"="+addr)
	cmd.Stderr = os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stdout = w
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	w.Close()
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	t.Cleanup(func() { _ = cmd.Process.Kill(); r.Close() })
	return cmd, r, ended
}

func (tr *tracker) spawnHost(t *testing.T) (*exec.Cmd, *Client, <-chan error) {
	t.Helper()
	addr := testAddr(t)
	cmd, _, ended := tr.spawn(t, "host", addr)
	var c *Client
	testutil.WaitFor(t, deadline, "the host", func() (ok bool) {
		var err error
		c, err = Connect(addr, "test")
		return err == nil
	})
	t.Cleanup(c.Close)
	return cmd, c, ended
}

var countRE = regexp.MustCompile(`count=(\d+)\.`)

// checkCount returns the highest number and fails if one before it is
// missing. A console may repeat lines when it repaints.
func checkCount(t *testing.T, text string) int {
	t.Helper()
	seen, highest := map[int]bool{}, 0
	for _, m := range countRE.FindAllStringSubmatch(text, -1) {
		n, _ := strconv.Atoi(m[1])
		seen[n] = true
		highest = max(highest, n)
	}
	for n := 1; n <= highest; n++ {
		if !seen[n] {
			t.Fatalf("%d of %d is missing", n, highest)
		}
	}
	return highest
}

// crashClient runs a client that starts a program and dies while it reads.
func (tr *tracker) crashClient(t *testing.T, addr string) {
	t.Helper()
	client, stdout, clientEnded := tr.spawn(t, "client", addr)
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil || !strings.HasPrefix(line, "read ") {
		t.Fatalf("client: %q, %v", line, err)
	}
	if err := client.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	waitCh(t, clientEnded, "the end of the client")
	tr.wait(t, 2) // host and program
}

func TestProgramSurvivesClientCrash(t *testing.T) {
	tr := track(t)
	_, c, hostEnded := tr.spawnHost(t)
	tr.crashClient(t, c.addr)
	if ps, err := c.List(); err != nil || len(ps) != 1 || ps[0].Key != "p" || ps[0].Ended {
		t.Fatalf("programs %+v, %v", ps, err)
	}
	term, r := attach(t, c, "p")
	if len(r.State) == 0 || r.Lost != 0 || r.Withheld {
		t.Fatalf("state of %d bytes, lost %d, withheld %v", len(r.State), r.Lost, r.Withheld)
	}
	before := checkCount(t, string(r.State)+r.text())
	if err := term.Confirm(); err != nil {
		t.Fatal(err)
	}
	out := readAll(term, string(r.State)+r.text())
	testutil.WaitFor(t, deadline, "the count to go on", func() bool {
		return strings.Contains(out.String(), fmt.Sprintf("count=%d.", before+20))
	})
	checkCount(t, out.String())
	if _, err := term.Write([]byte("hello\r")); err != nil {
		t.Fatal(err)
	}
	out.wait(t, "got:hello.")

	if err := c.Stop(); err != nil {
		t.Fatal(err)
	}
	if err := waitCh(t, hostEnded, "the end of the host"); err != nil {
		t.Errorf("host: %v", err)
	}
	tr.wait(t, 0)
	if _, err := Connect(c.addr, "test"); err == nil {
		t.Error("the address is still served")
	}
	if res, err := term.Wait(); err != nil || res.ExitCode != -1 {
		t.Errorf("result of the stopped program: %+v, %v", res, err)
	}
}

func TestResultWaitsForTheNextClient(t *testing.T) {
	tr := track(t)
	_, c, _ := tr.spawnHost(t)
	term, err := c.Start("p", helper("late", tr.addr))
	if err != nil {
		t.Fatal(err)
	}
	out := readAll(term, "")
	out.wait(t, "ready.")
	term.Detach()
	tr.wait(t, 2) // the host and the program, or the release would miss it
	tr.release()
	testutil.WaitFor(t, deadline, "the program to end", func() bool {
		ps, err := c.List()
		return err == nil && len(ps) == 1 && ps[0].Ended && ps[0].Result == pty.Result{ExitCode: 7}
	})
	term, r := attach(t, c, "p")
	if res, err := term.Wait(); err != nil || res != (pty.Result{ExitCode: 7}) {
		t.Errorf("Wait: %+v, %v", res, err)
	}
	rest := readAll(term, r.text())
	testutil.WaitFor(t, deadline, "the end of the output", func() bool { return rest.failure() != nil })
	if text := rest.String(); rest.failure() != io.EOF || !strings.Contains(text, "ready.") || !strings.Contains(text, "bye.") {
		t.Errorf("output %q, %v", text, rest.failure())
	}
	if err := term.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := term.Kill(); err != nil {
		t.Errorf("second Kill: %v", err)
	}
	if left := keys(t, c); len(left) != 0 {
		t.Errorf("programs left: %v", left)
	}
	if err := c.Stop(); err != nil {
		t.Fatal(err)
	}
}

// When the host dies, its programs lose their terminal and end, and the
// client learns it.
func TestHostCrash(t *testing.T) {
	tr := track(t)
	host, c, ended := tr.spawnHost(t)
	term, err := c.Start("p", helper("count", tr.addr))
	if err != nil {
		t.Fatal(err)
	}
	out := readAll(term, "")
	out.wait(t, "count=3.")
	if err := host.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	waitCh(t, ended, "the end of the host")
	waitCh(t, c.Done(), "the client to notice")
	if _, err := term.Wait(); !errors.Is(err, ErrDisconnected) {
		t.Errorf("Wait: %v", err)
	}
	testutil.WaitFor(t, deadline, "Read to fail", func() bool { return errors.Is(out.failure(), ErrDisconnected) })
	if _, err := c.List(); !errors.Is(err, ErrDisconnected) {
		t.Errorf("List: %v", err)
	}
}

// The terminal behaves as the one of pty.Start.
func TestTerminalContract(t *testing.T) {
	tr := track(t)
	addr, _ := startHost(t, HostOptions{})
	opts := helper("shell", tr.addr)
	opts.Dir = t.TempDir()
	opts.Size = pty.Size{Cols: 90, Rows: 25}
	term, err := dialHost(t, addr).Starter("p").Start(opts)
	if err != nil {
		t.Fatal(err)
	}
	out := readAll(term.(*Terminal), "")
	out.wait(t, "ready.")
	checkSizes(t, term, out)
	checkQueries(t, term, opts)
	typeLine(t, term, "exit")
	if res, err := term.Wait(); err != nil || res != (pty.Result{ExitCode: 7}) {
		t.Fatalf("Wait = %+v, %v", res, err)
	}
	testutil.WaitFor(t, deadline, "the end of the output", func() bool { return out.failure() == io.EOF })
	checkEnded(t, term)
	if err := term.Kill(); err != nil {
		t.Errorf("Kill once ended: %v", err)
	}
}

func typeLine(t *testing.T, term pty.Terminal, s string) {
	t.Helper()
	if _, err := term.Write([]byte(s + "\r")); err != nil {
		t.Fatal(err)
	}
}

func checkSizes(t *testing.T, term pty.Terminal, out *output) {
	t.Helper()
	typeLine(t, term, "size")
	out.wait(t, "size:90x25 <nil>.")
	if err := term.Resize(pty.Size{Cols: 100, Rows: 30}); err != nil {
		t.Fatal(err)
	}
	typeLine(t, term, "size")
	out.wait(t, "size:100x30 <nil>.")
	if term.Resize(pty.Size{Cols: 0, Rows: 5}) == nil {
		t.Error("zero size accepted")
	}
}

func checkQueries(t *testing.T, term pty.Terminal, opts pty.Options) {
	t.Helper()
	name := strings.TrimSuffix(filepath.Base(opts.Command[0]), ".exe")
	testutil.WaitFor(t, deadline, "the program in the foreground", func() bool {
		p, err := term.Foreground()
		return err == nil && p.Own && strings.EqualFold(p.Name, name) && len(p.Args) == 1
	})
	if job, err := term.ForegroundJob(); err != nil || len(job) == 0 || !job[0].Own {
		t.Errorf("ForegroundJob = %+v, %v", job, err)
	} else if place, err := term.Place(job[0].ID); job[0].ID.PID == 0 || place != pty.Gone || err != nil {
		t.Errorf("Place of the program itself, %+v: %q, %v", job[0].ID, place, err)
	}
	if got, err := os.Stat(term.Dir()); err != nil {
		t.Errorf("Dir: %v", err)
	} else if want, _ := os.Stat(opts.Dir); !os.SameFile(got, want) {
		t.Errorf("Dir = %q, want %q", term.Dir(), opts.Dir)
	}
}

func checkEnded(t *testing.T, term pty.Terminal) {
	t.Helper()
	if _, err := term.Write([]byte("x")); !errors.Is(err, pty.ErrClosed) {
		t.Errorf("Write after the end: %v", err)
	}
	if err := term.Resize(pty.Size{Cols: 9, Rows: 9}); !errors.Is(err, pty.ErrClosed) {
		t.Errorf("Resize after the end: %v", err)
	}
	if _, err := term.Foreground(); !errors.Is(err, pty.ErrNoForeground) {
		t.Errorf("Foreground after the end: %v", err)
	}
	if _, err := term.ForegroundJob(); !errors.Is(err, pty.ErrNoForeground) {
		t.Errorf("ForegroundJob after the end: %v", err)
	}
	if _, err := term.Place(pty.ProcessID{}); !errors.Is(err, pty.ErrNoForeground) {
		t.Errorf("Place after the end: %v", err)
	}
	if dir := term.Dir(); dir != "" {
		t.Errorf("Dir after the end: %q", dir)
	}
}

func TestStartErrorIsThatOfTheSystem(t *testing.T) {
	addr, _ := startHost(t, HostOptions{})
	c := dialHost(t, addr)
	_, want := pty.Start(pty.Options{Command: []string{"/nonexistent/program"}})
	_, err := c.Start("p", pty.Options{Command: []string{"/nonexistent/program"}})
	if err == nil || err.Error() != want.Error() || errors.Is(err, fs.ErrNotExist) != errors.Is(want, fs.ErrNotExist) {
		t.Errorf("missing program: %v, want %v", err, want)
	}
}

func TestKillRunningProgram(t *testing.T) {
	tr := track(t)
	addr, _ := startHost(t, HostOptions{})
	c := dialHost(t, addr)
	term, err := c.Start("p", helper("count", tr.addr))
	if err != nil {
		t.Fatal(err)
	}
	tr.wait(t, 1) // nobody reads its output
	if err := term.Kill(); err != nil {
		t.Fatal(err)
	}
	tr.wait(t, 0)
	if res, err := term.Wait(); err != nil || res.ExitCode != -1 || res.Signal == 0 {
		t.Errorf("Wait = %+v, %v", res, err)
	}
	testutil.WaitFor(t, deadline, "the end of the output", func() bool {
		_, err := term.Read(make([]byte, 4096))
		return err == io.EOF
	})
}
