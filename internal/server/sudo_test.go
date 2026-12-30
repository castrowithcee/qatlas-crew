//go:build unix

package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/sudosftp"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

const (
	rightPassword = "invented-right"
	wrongPassword = "invented-wrong"
	secretText    = "invented-content\n"
)

// fakeSudo gives no rights. It notes its processes and how it is called in the folder it gets in place of LOG,
// where files say how it behaves.
const fakeSudo = `#!/bin/sh
log='LOG'
echo $$ >>"$log/pids"
echo "$*" >>"$log/calls"
if [ "$2" = -n ]; then [ -e "$log/nopasswd" ]; exit; fi
prompt=$4; shift 7
if [ ! -e "$log/nopasswd" ]; then
	tries=0
	while printf %s "$prompt" >&2; read -r got; do
		if [ "$got" = ` + rightPassword + ` ]; then break; fi
		tries=$((tries+1))
		if [ $tries = 3 ]; then echo 'sudo: 3 incorrect password attempts' >&2; exit 1; fi
	done
	[ "$got" = ` + rightPassword + ` ] || exit 1
fi
if [ -e "$log/denied" ]; then echo "me is not in the sudoers file: $got" >&2; exit 1; fi
if [ -e "$log/strange" ]; then echo "strange: $got" >&2; exit 1; fi
exec "$@"
`

// sudoHost is this machine with a fake sudo and a fake service.
type sudoHost struct {
	*testServer
	tr       *tracker
	bin, log string
	dir      string // holds what only root can read
	file     api.FilesAt
}

// Start runs the script with nothing but fakes in PATH, or not at all.
func (h *sudoHost) Start(ctx context.Context, script string, said io.Writer) (io.ReadWriteCloser, error) {
	services := regexp.MustCompile(`for s in [^;]+; do`)
	if len(services.FindAllString(script, -1)) != 1 {
		return nil, errors.New("the script is not the known one")
	}
	script = services.ReplaceAllLiteralString(script, "for s in "+h.bin+"/server; do")
	return sudosftp.Device{}.Start(ctx, "PATH='"+h.bin+"'; export PATH\n"+script, said)
}

func newSudoHost(t *testing.T, minute time.Duration, behaves ...string) *sudoHost {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root has all rights already")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	h := &sudoHost{tr: track(t), bin: t.TempDir(), log: t.TempDir(), dir: t.TempDir()}
	for name, text := range map[string]string{
		"id": "#!/bin/sh\necho 1000\n", "sudo": strings.ReplaceAll(fakeSudo, "LOG", h.log),
		"server": fmt.Sprintf("#!/bin/sh\n%s=sftp %s='%s' %s='%s' exec '%s'\n",
			envProgram, envTracker, h.tr.addr, envRoot, h.dir, self),
	} {
		if err := os.WriteFile(filepath.Join(h.bin, name), []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range behaves {
		h.note(t, name)
	}
	t.Setenv("PATH", h.bin)
	t.Setenv("ENV", "")
	t.Cleanup(func() { h.noProcess(t) })

	h.file = api.FilesAt{Root: h.dir, Path: "etc/service.conf"}
	put(t, h.path(), secretText)
	h.mode(t, h.path(), 0o060) // not even its owner, which the test is, may read it
	h.mode(t, filepath.Dir(h.path()), 0o555)
	t.Cleanup(func() { _ = os.Chmod(filepath.Dir(h.path()), 0o755) })

	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	h.testServer = serveOn(t, newFake(), addr, l, nil, func(o *Options) {
		o.StateDir, o.CacheDir, o.Sudo = state, filepath.Join(state, "cache"), SudoOptions{Starter: h, Minute: minute}
	})
	return h
}

func (h *sudoHost) path() string { return filepath.Join(h.dir, "etc", "service.conf") }

func (h *sudoHost) note(t *testing.T, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(h.log, name), nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

func (h *sudoHost) mode(t *testing.T, path string, mode fs.FileMode) {
	t.Helper()
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

// noProcess waits until every process of the fake sudo has ended. The service runs in the same process.
func (h *sudoHost) noProcess(t *testing.T) {
	t.Helper()
	pids, _ := os.ReadFile(filepath.Join(h.log, "pids"))
	for _, line := range strings.Fields(string(pids)) {
		pid, err := strconv.Atoi(line)
		if err != nil {
			t.Fatal(err)
		}
		testutil.WaitFor(t, deadline, "the end of sudo", func() bool { return syscall.Kill(pid, 0) != nil })
	}
}

func (c *testClient) sudo(method string, params any) (out api.SudoState) {
	c.t.Helper()
	c.must(method, params, &out)
	return out
}

func (c *testClient) openSudo(keep string) {
	c.t.Helper()
	if got := c.sudo(api.MethodSudoStart, api.SudoStart{Keep: keep}); got.Status != api.SudoAsksPassword || got.Again {
		c.t.Fatalf("start: %+v", got)
	}
	got := c.sudo(api.MethodSudoAnswer, api.SudoAnswer{Password: []byte(rightPassword)})
	if got.Status != api.SudoOpen || got.Keep != keep || (got.LeftMS == 0) != (keep == api.SudoConnection) {
		c.t.Fatalf("answer: %+v", got)
	}
}

func (c *testClient) waitClosed() {
	c.t.Helper()
	testutil.WaitFor(c.t, deadline, "the end of sudo", func() bool {
		return c.sudo(api.MethodSudoState, nil).Status == api.SudoClosed
	})
}

func (h *sudoHost) read(sudo bool) api.FilesRead { return api.FilesRead{FilesAt: h.file, Sudo: sudo} }

func (h *sudoHost) write(text, revision string, sudo bool) api.FilesWrite {
	return api.FilesWrite{FilesAt: h.file, Text: text, Revision: revision, Encoding: "utf-8", EOL: api.EOLLF, Sudo: sudo}
}

func (h *sudoHost) content(t *testing.T) string {
	t.Helper()
	info, err := os.Lstat(h.path())
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode() != 0o060 {
		t.Errorf("mode %v", info.Mode())
	}
	h.mode(t, h.path(), 0o600)
	defer h.mode(t, h.path(), 0o060)
	b, err := os.ReadFile(h.path())
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSudoReadsAndSaves(t *testing.T) {
	h := newSudoHost(t, 0)
	c, _ := h.attach(80, 24)
	c.wantCode(api.CodeNoRights, api.MethodFilesRead, h.read(false))
	c.wantCode(api.CodeSudoClosed, api.MethodFilesRead, h.read(true))
	c.openSudo(api.SudoFiveMinutes)
	var read api.FileContent
	c.must(api.MethodFilesRead, h.read(true), &read)
	if read.Text != secretText || !read.Sudo || read.Owner == "" {
		t.Fatalf("%+v", read)
	}
	c.wantCode(api.CodeInvalid, api.MethodDraftWrite, api.DraftWrite{FilesAt: h.file, Text: "x"})

	link := h.write("new\n", read.Revision, true)
	link.Path = "link"
	if err := os.Symlink("etc/service.conf", filepath.Join(h.dir, "link")); err != nil {
		t.Fatal(err)
	}
	var saved, changed api.FileWritten
	c.must(api.MethodFilesWrite, link, &saved)
	c.must(api.MethodFilesWrite, h.write("newer\n", read.Revision, true), &changed)
	if saved.Status != api.FileSaved || changed.Status != api.FileChanged || changed.Revision != saved.Revision {
		t.Errorf("%+v %+v", saved, changed)
	}
	if to, _ := os.Readlink(filepath.Join(h.dir, "link")); to != "etc/service.conf" || h.content(t) != "new\n" {
		t.Errorf("link %q, content %q", to, h.content(t))
	}
	if left, _ := os.ReadDir(filepath.Dir(h.path())); len(left) != 1 {
		t.Errorf("left behind: %v", left)
	}

	// What was read with sudo is no draft either once the file is gone.
	h.mode(t, filepath.Dir(h.path()), 0o755)
	if err := os.Remove(h.path()); err != nil {
		t.Fatal(err)
	}
	c.wantCode(api.CodeInvalid, api.MethodDraftWrite, api.DraftWrite{FilesAt: h.file, Text: "x"})
	put(t, h.path(), "open\n")
	var own api.FileContent
	c.must(api.MethodFilesRead, h.read(true), &own)
	if own.Sudo || own.Owner != "" {
		t.Errorf("own rights are enough: %+v", own)
	}
	c.must(api.MethodDraftWrite, api.DraftWrite{FilesAt: h.file, Text: "x"}, nil)
}

// The border: an open sudo serves nothing but marked requests of its own connection.
func TestSudoServesNobodyElse(t *testing.T) {
	h := newSudoHost(t, 0)
	c, _ := h.attach(80, 24)
	c.openSudo(api.SudoConnection)
	var read api.FileContent
	c.must(api.MethodFilesRead, h.read(true), &read)

	other, _ := h.attach(80, 24)
	command := h.connect() // as qcrew does for a command
	for name, who := range map[string]*testClient{"another client": other, "a command": command, "the same client": c} {
		t.Log(name)
		who.wantCode(api.CodeNoRights, api.MethodFilesRead, h.read(false))
		who.wantCode(api.CodeNoRights, api.MethodFilesWrite, h.write("x\n", read.Revision, false))
		if who == c {
			continue
		}
		who.wantCode(api.CodeSudoClosed, api.MethodFilesRead, h.read(true))
		who.wantCode(api.CodeSudoClosed, api.MethodFilesWrite, h.write("x\n", read.Revision, true))
		who.wantCode(api.CodeSudoClosed, api.MethodSudoAnswer, api.SudoAnswer{Password: []byte(rightPassword)})
		if got := who.sudo(api.MethodSudoState, nil); got != (api.SudoState{Status: api.SudoClosed}) {
			t.Errorf("%s sees %+v", name, got)
		}
		who.must(api.MethodSudoStop, nil, nil)
	}
	command.wantCode(api.CodeNotAttached, api.MethodSudoStart, api.SudoStart{Keep: api.SudoConnection})
	// Nothing but reading and saving gets more rights.
	sealed := api.FilesAt{Root: h.dir, Path: "etc/new"}
	c.wantCode(api.CodeInvalid, api.MethodFilesCreate, api.FilesCreate{FilesAt: sealed})
	c.wantCode(api.CodeInvalid, api.MethodFilesRemove, api.FilesRemove{FilesAt: h.file})
	if got := c.sudo(api.MethodSudoState, nil); got.Status != api.SudoOpen || h.content(t) != secretText {
		t.Errorf("%+v, content %q", got, h.content(t))
	}
}

func TestSudoEnds(t *testing.T) {
	for name, c := range map[string]struct {
		keep   string
		minute time.Duration
		end    func(h *sudoHost, c *testClient)
		gone   bool // the connection too
	}{
		"in time": {keep: api.SudoFiveMinutes, minute: 100 * time.Millisecond, end: func(*sudoHost, *testClient) {}},
		"unused":  {keep: api.SudoOnce, minute: 100 * time.Millisecond, end: func(*sudoHost, *testClient) {}},
		"at once": {keep: api.SudoConnection, end: func(_ *sudoHost, c *testClient) { c.must(api.MethodSudoStop, nil, nil) }},
		"after one request": {keep: api.SudoOnce, end: func(h *sudoHost, c *testClient) {
			c.must(api.MethodFilesRead, h.read(true), nil)
		}},
		"after a request that did not need it": {keep: api.SudoOnce, end: func(h *sudoHost, c *testClient) {
			put(h.t, filepath.Join(h.dir, "mine"), "")
			c.must(api.MethodFilesRead, api.FilesRead{FilesAt: api.FilesAt{Root: h.dir, Path: "mine"}, Sudo: true}, nil)
		}},
		"with the connection": {keep: api.SudoConnection, gone: true, end: func(_ *sudoHost, c *testClient) { c.conn.Close() }},
		"with the server":     {keep: api.SudoFifteenMinutes, gone: true, end: func(h *sudoHost, _ *testClient) { h.stop() }},
	} {
		t.Run(name, func(t *testing.T) {
			h := newSudoHost(t, c.minute)
			client, _ := h.attach(80, 24)
			client.openSudo(c.keep)
			c.end(h, client)
			h.tr.waitLive(t, 0)
			h.noProcess(t)
			if c.gone {
				return
			}
			client.waitClosed()
			client.wantCode(api.CodeSudoClosed, api.MethodFilesRead, h.read(true))
		})
	}
}

func TestSudoServiceThatDies(t *testing.T) {
	h := newSudoHost(t, 0)
	c, _ := h.attach(80, 24)
	c.openSudo(api.SudoConnection)
	pids, err := os.ReadFile(filepath.Join(h.log, "pids"))
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Fields(string(pids))
	pid, _ := strconv.Atoi(all[len(all)-1])
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	c.waitClosed()
	c.wantCode(api.CodeSudoClosed, api.MethodFilesRead, h.read(true))
}

func TestSudoTimeIsOverAfterSleep(t *testing.T) {
	now := time.Now()
	g := &sudoGrant{until: now.Add(time.Minute)}
	if g.expired(now) || !g.expired(now.Round(0).Add(2*time.Minute)) || (&sudoGrant{}).expired(now) {
		t.Error("the wall clock does not count")
	}
}

func TestSudoQuestionGivenUp(t *testing.T) {
	h := newSudoHost(t, 0)
	c, _ := h.attach(80, 24)
	start := api.SudoStart{Keep: api.SudoFiveMinutes}
	c.wantCode(api.CodeInvalid, api.MethodSudoStart, api.SudoStart{})
	c.sudo(api.MethodSudoStart, start)
	c.wantCode(api.CodeInvalid, api.MethodSudoAnswer, api.SudoAnswer{})
	if got := c.sudo(api.MethodSudoState, nil); got.Status != api.SudoAsksPassword {
		t.Errorf("%+v", got)
	}
	c.must(api.MethodSudoStop, nil, nil)
	h.noProcess(t)
	c.wantCode(api.CodeSudoClosed, api.MethodSudoAnswer, api.SudoAnswer{Password: []byte(rightPassword)})
	c.sudo(api.MethodSudoStart, start)
	c.openSudo(api.SudoOnce) // in place of the question before
	c.sudo(api.MethodSudoStart, start)
	c.wantCode(api.CodeSudoClosed, api.MethodFilesRead, h.read(true))
	c.conn.Close()
	h.noProcess(t)
}

func TestSudoWithoutPassword(t *testing.T) {
	h := newSudoHost(t, 0, "nopasswd")
	c, _ := h.attach(80, 24)
	if got := c.sudo(api.MethodSudoStart, api.SudoStart{Keep: api.SudoFiveMinutes}); got.Status != api.SudoAsksConsent {
		t.Fatalf("%+v", got)
	}
	c.wantCode(api.CodeSudoClosed, api.MethodFilesRead, h.read(true))
	if got := c.sudo(api.MethodSudoAnswer, api.SudoAnswer{}); got.Status != api.SudoOpen {
		t.Fatalf("%+v", got)
	}
	c.must(api.MethodFilesRead, h.read(true), nil)
}

func TestSudoFailures(t *testing.T) {
	answer := api.SudoAnswer{Password: []byte(rightPassword)}
	for behaves, message := range map[string]string{
		"denied": sudosftp.ErrNotAllowed.Error(), "strange": sudosftp.ErrFailed.Error(),
	} {
		h := newSudoHost(t, 0, behaves)
		c, _ := h.attach(80, 24)
		c.sudo(api.MethodSudoStart, api.SudoStart{Keep: api.SudoOnce})
		var e *proto.Error
		if err := c.call(api.MethodSudoAnswer, answer, nil); !errors.As(err, &e) || e.Code != api.CodeSudoUnavailable || e.Message != message {
			t.Errorf("%s: %v", behaves, err)
		}
	}
	h := newSudoHost(t, 0)
	c, _ := h.attach(80, 24)
	if err := os.Remove(filepath.Join(h.bin, "server")); err != nil {
		t.Fatal(err)
	}
	c.sudo(api.MethodSudoStart, api.SudoStart{Keep: api.SudoOnce})
	c.wantCode(api.CodeSudoUnavailable, api.MethodSudoAnswer, answer)
	if err := os.Remove(filepath.Join(h.bin, "sudo")); err != nil {
		t.Fatal(err)
	}
	c.wantCode(api.CodeSudoUnavailable, api.MethodSudoStart, api.SudoStart{Keep: api.SudoOnce})
	c.wantCode(api.CodeSudoUnavailable, api.MethodFilesRead, h.read(true))
	c.wantCode(api.CodeInvalid, api.MethodFilesRead, h.read(false)) // there is nothing to offer
}

// allFiles returns the names and contents of all files below dir.
func allFiles(t *testing.T, dir string) (out []string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		out = append(out, path, string(b))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Neither the password nor what only sudo can read stays anywhere, nor does another client hear of it.
func TestSudoLeavesNoPassword(t *testing.T) {
	h := newSudoHost(t, 0)
	other, _ := h.attach(80, 24)
	c, _ := h.attach(80, 24)
	c.sudo(api.MethodSudoStart, api.SudoStart{Keep: api.SudoFiveMinutes})
	wrong := api.SudoAnswer{Password: []byte(wrongPassword)}
	var told []string
	fails := func(params any) {
		t.Helper()
		err := c.call(api.MethodSudoAnswer, params, nil)
		if err == nil {
			t.Fatalf("%v was taken", params)
		}
		told = append(told, err.Error())
	}
	for range 2 {
		if got := c.sudo(api.MethodSudoAnswer, wrong); got.Status != api.SudoAsksPassword || !got.Again {
			t.Fatalf("%+v", got)
		}
	}
	fails(map[string]string{"password": wrongPassword}) // not base64
	fails(map[string][]string{"password": {wrongPassword}})
	fails(map[string]int{"password": 20261225})
	fails(api.SudoAnswer{Password: []byte(wrongPassword + "\n" + wrongPassword)})
	c.wantCode(api.CodeSudoWrong, api.MethodSudoAnswer, wrong)
	c.openSudo(api.SudoFiveMinutes)
	var read api.FileContent
	c.must(api.MethodFilesRead, h.read(true), &read)
	c.wantCode(api.CodeInvalid, api.MethodDraftWrite, api.DraftWrite{FilesAt: h.file, Text: read.Text})
	c.must(api.MethodFilesWrite, h.write(secretText+secretText, read.Revision, true), nil)
	other.must(api.MethodStateGet, nil, nil)
	other.mu.Lock()
	events, _ := json.Marshal(other.events)
	for _, e := range other.events {
		told = append(told, e.name, fmt.Sprintf("%+v", e.Event))
	}
	other.mu.Unlock()
	h.stop()

	told = append(told, string(events), h.testServer.log.String())
	told = append(append(told, allFiles(t, h.opts.StateDir)...), allFiles(t, h.log)...)
	for _, text := range told {
		for _, secret := range []string{rightPassword, wrongPassword, "20261225", strings.TrimSpace(secretText)} {
			if strings.Contains(text, secret) || strings.Contains(text, base64.StdEncoding.EncodeToString([]byte(secret))) {
				t.Errorf("%q is in %q", secret, text)
			}
		}
	}
	if !strings.Contains(h.testServer.log.String(), "sudo opened") {
		t.Error("the log was not looked at")
	}
}
