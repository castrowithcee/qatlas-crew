//go:build unix

package scenario

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// The words with which the test binary runs as root, to make the files and to look at them without the server.
const (
	rootSeed = "test-root-seed"
	rootTree = "test-root-tree"
)

func init() {
	if len(os.Args) < 3 || os.Args[1] != rootSeed && os.Args[1] != rootTree {
		return
	}
	var err error
	if os.Args[1] == rootTree {
		err = printTree(os.Args[2])
	} else if len(os.Args) == 4 {
		err = seedTree(os.Args[2], os.Args[3])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

// ownFolder reports whether dir is a folder that newRootHost makes, the only kind that is changed or removed as root.
func ownFolder(dir string) bool {
	parent, name := filepath.Split(dir)
	return dir == filepath.Clean(dir) && (parent == "/tmp/" || parent == "/private/tmp/") && strings.HasPrefix(name, "qcsudo")
}

// seedTree replaces the folder work in base by fresh files of root, of which the group gid may read one.
func seedTree(base, gid string) error {
	group, err := strconv.Atoi(gid)
	if err != nil || !ownFolder(base) {
		return fmt.Errorf("not a folder of the scenario: %q %q", base, gid)
	}
	work := filepath.Join(base, "work")
	if err := os.RemoveAll(work); err != nil {
		return err
	}
	for _, e := range []struct {
		name string
		mode fs.FileMode
		gid  int
		text string
	}{
		{"", fs.ModeDir | 0o755, 0, ""},
		{"data", fs.ModeDir | 0o755, 0, ""},
		{"data/app.conf", 0o640, group, "setting = old\n"},
		{"data/a", 0o644, 0, "a\n"},
		{"data/b", 0o644, 0, "b\n"},
		{"data/sub", fs.ModeDir | 0o755, 0, ""},
		{"data/sub/c", 0o644, 0, "c\n"},
		{"dest", fs.ModeDir | 0o755, 0, ""},
		{"secret", fs.ModeDir | 0o700, 0, ""},
		{"secret/s", 0o600, 0, "s\n"},
	} {
		at := filepath.Join(work, e.name)
		if e.mode.IsDir() {
			err = os.Mkdir(at, e.mode.Perm())
		} else {
			err = os.WriteFile(at, []byte(e.text), e.mode.Perm())
		}
		if err == nil {
			err = os.Lchown(at, 0, e.gid)
		}
		if err == nil {
			err = os.Chmod(at, e.mode.Perm()) // whatever the umask is
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// entry is one entry of the tree as printTree tells it.
func entry(mode fs.FileMode, uid, gid int, content string) string {
	return fmt.Sprintf("%v %d:%d %q", mode, uid, gid, content)
}

func printTree(dir string) error {
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		var content []byte
		switch {
		case info.Mode().IsRegular():
			content, err = os.ReadFile(p)
		case info.Mode()&fs.ModeSymlink != 0:
			var to string
			to, err = os.Readlink(p)
			content = []byte(to)
		}
		if err != nil {
			return err
		}
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			return fmt.Errorf("%s: no owner", p)
		}
		rel, err := filepath.Rel(dir, p)
		out[rel] = entry(info.Mode(), int(st.Uid), int(st.Gid), string(content))
		return err
	})
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}

// moveTree renames an entry of the tree with all it holds.
func moveTree(tree map[string]string, from, to string) {
	for name, one := range maps.Clone(tree) {
		if rest, ok := strings.CutPrefix(name, from); ok && (rest == "" || rest[0] == '/') {
			delete(tree, name)
			tree[to+rest] = one
		}
	}
}

// rootHost is a new user of the runner who needs a password for sudo, and a folder for that user's server.
type rootHost struct {
	t               *testing.T
	self, base      string
	name, group     string
	uid, gid        int
	password, wrong string
	services        []string // processes of sftp-server that ran before
}

// rootStep is one part of the scenario with its two connections.
type rootStep struct {
	h        *rootHost
	c, other *rootClient
}

// on returns a step that reports to t.
func (h *rootHost) on(t *testing.T, c, other *rootClient) *rootStep {
	outer := h.t
	h.t = t
	t.Cleanup(func() { h.t = outer })
	return &rootStep{h, c, other}
}

// newRootHost makes the folder, the user and the rule of sudo, and removes them at the end of the test. Anything that
// is missing on the runner fails the test.
func newRootHost(t *testing.T) *rootHost {
	t.Helper()
	if os.Getenv("QCREW_BIN") == "" {
		t.Fatal("QCREW_BIN is not set")
	}
	bin := program(t)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	h := &rootHost{t: t, self: self, name: "qcsudo" + strings.ToLower(rand.Text()[:8]),
		password: "Pw1-" + rand.Text(), wrong: "No1-" + rand.Text()}
	h.group = h.name
	h.sudo("true")
	h.services = h.processes(func(_ int, args string) bool { return strings.Contains(args, "sftp-server") })

	// The path of a socket must be short, and the service takes no link on the way.
	made, err := os.MkdirTemp("/tmp", "qcsudo")
	if err == nil {
		h.base, err = filepath.EvalSymlinks(made)
	}
	if err != nil || !ownFolder(h.base) {
		t.Fatalf("folder %q: %v", made, err)
	}
	t.Cleanup(func() { h.cleanUp("rm", "-rf", "--", h.base) })
	b, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	for name, one := range map[string]struct {
		mode    fs.FileMode
		content []byte
	}{
		"qcrew":       {0o755, b},
		"config.yaml": {0o644, []byte("format: 1\nagent_rules_update: false\n")}, // no network
	} {
		at := filepath.Join(h.base, name)
		if err := os.WriteFile(at, one.content, one.mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(at, one.mode); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(h.base, 0o755); err != nil {
		t.Fatal(err)
	}
	h.addUser()
	home := filepath.Join(h.base, "home")
	for _, dir := range []string{home, filepath.Join(home, "crew")} {
		h.sudo("install", "-d", "-m", "0700", "-o", h.name, "-g", strconv.Itoa(h.gid), dir)
	}
	h.sudo("install", "-m", "0600", "-o", h.name, "-g", strconv.Itoa(h.gid),
		filepath.Join(h.base, "config.yaml"), filepath.Join(home, "crew", "config.yaml"))
	h.allowSudo()
	t.Cleanup(h.tell)
	t.Cleanup(h.kill)
	return h
}

// run runs a command with input on its standard input. Neither is secret in arguments.
func (h *rootHost) run(input string, args ...string) ([]byte, error) {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin = strings.NewReader(input)
	cmd.WaitDelay = time.Minute
	return cmd.CombinedOutput()
}

// sudo runs a command of the runner as root and fails the test if it does.
func (h *rootHost) sudo(args ...string) string {
	h.t.Helper()
	out, err := h.run("", append([]string{"sudo", "-n"}, args...)...)
	if err != nil {
		h.t.Fatalf("sudo %q: %v\n%s", args, err, out)
	}
	return string(out)
}

func (h *rootHost) cleanUp(args ...string) {
	if out, err := h.run("", append([]string{"sudo", "-n"}, args...)...); err != nil {
		h.t.Errorf("clean up, sudo %q: %v\n%s", args, err, out)
	}
}

func (h *rootHost) addUser() {
	h.t.Helper()
	if runtime.GOOS == "darwin" {
		h.addMacUser()
	} else {
		h.sudo("useradd", "-M", "-U", "-s", "/bin/sh", "-d", filepath.Join(h.base, "home"), h.name)
		h.t.Cleanup(func() { h.cleanUp("userdel", h.name) })
		if out, err := h.run(h.name+":"+h.password+"\n", "sudo", "-n", "chpasswd"); err != nil {
			h.t.Fatalf("chpasswd: %v\n%s", err, out)
		}
	}
	for flag, to := range map[string]*int{"-u": &h.uid, "-g": &h.gid} {
		out, err := h.run("", "id", flag, h.name)
		if err == nil {
			*to, err = strconv.Atoi(strings.TrimSpace(string(out)))
		}
		if err != nil {
			h.t.Fatalf("id %s %s: %v\n%s", flag, h.name, err, out)
		}
	}
}

// addMacUser uses dscl, which takes the password on its standard input in its interactive mode.
func (h *rootHost) addMacUser() {
	h.t.Helper()
	free := 600
	for _, list := range [][]string{{"/Users", "UniqueID"}, {"/Groups", "PrimaryGroupID"}} {
		out, err := h.run("", "dscl", ".", "-list", list[0], list[1])
		if err != nil {
			h.t.Fatalf("dscl -list %v: %v\n%s", list, err, out)
		}
		for line := range strings.Lines(string(out)) {
			fields := strings.Fields(line)
			if len(fields) == 2 {
				if id, err := strconv.Atoi(fields[1]); err == nil && id >= free && id < 1<<20 {
					free = id + 1
				}
			}
		}
	}
	id, user, group := strconv.Itoa(free), "/Users/"+h.name, "/Groups/"+h.name
	h.sudo("dscl", ".", "-create", group)
	h.t.Cleanup(func() { h.cleanUp("dscl", ".", "-delete", group) })
	h.sudo("dscl", ".", "-create", group, "PrimaryGroupID", id)
	h.sudo("dscl", ".", "-create", user)
	h.t.Cleanup(func() { h.cleanUp("dscl", ".", "-delete", user) })
	for _, set := range [][2]string{
		{"UserShell", "/bin/sh"}, {"RealName", h.name}, {"UniqueID", id}, {"PrimaryGroupID", id},
		{"NFSHomeDirectory", filepath.Join(h.base, "home")}, {"IsHidden", "1"},
	} {
		h.sudo("dscl", ".", "-create", user, set[0], set[1])
	}
	// What dscl prints here may repeat the line, so it stays out of the log.
	if _, err := h.run("passwd "+user+" "+h.password+"\n", "sudo", "-n", "dscl", "."); err != nil {
		h.t.Fatalf("dscl passwd: %v", err)
	}
	if out, err := h.run("", "dscl", ".", "-read", user, "AuthenticationAuthority"); err != nil {
		h.t.Fatalf("the user has no password: %v\n%s", err, out)
	}
}

// allowSudo lets the user use sudo with a password, and proves that sudo asks for it.
func (h *rootHost) allowSudo() {
	h.t.Helper()
	rule := filepath.Join(h.base, "sudoers")
	text := fmt.Sprintf("%[1]s ALL=(root) PASSWD: ALL\nDefaults:%[1]s passwd_tries=3, !lecture\n", h.name)
	if err := os.WriteFile(rule, []byte(text), 0o644); err != nil {
		h.t.Fatal(err)
	}
	h.sudo("visudo", "-cf", rule)
	installed := "/etc/sudoers.d/zz-" + h.name // the last rule that matches wins
	h.t.Cleanup(func() { h.cleanUp("rm", "-f", "--", installed) })
	h.sudo("install", "-m", "0440", "-o", "root", "-g", "0", rule, installed)
	out, err := h.run("", "sudo", "-n", "-u", h.name, "sudo", "-k", "-n", "true")
	// The words of sudo and of sudo-rs.
	asks := strings.Contains(string(out), "password is required") ||
		strings.Contains(string(out), "interactive authentication is required")
	if err == nil || !asks {
		h.t.Fatalf("sudo does not ask %s for a password: %v\n%s", h.name, err, out)
	}
}

// processes are the pids of the processes that want picks.
func (h *rootHost) processes(want func(uid int, args string) bool) (out []string) {
	h.t.Helper()
	all, err := h.run("", "ps", "-A", "-ww", "-o", "uid=", "-o", "pid=", "-o", "args=")
	if err != nil {
		h.t.Fatalf("ps: %v\n%s", err, all)
	}
	for line := range strings.Lines(string(all)) {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		if uid, err := strconv.Atoi(fields[0]); err == nil && want(uid, strings.Join(fields[2:], " ")) {
			out = append(out, fields[1])
		}
	}
	return out
}

// kill ends every process of the user and waits until none is left.
func (h *rootHost) kill() {
	mine := func(uid int, _ string) bool { return uid == h.uid }
	if !testutil.Wait(deadline, func() bool {
		if len(h.processes(mine)) == 0 {
			return true
		}
		_, _ = h.run("", "sudo", "-n", "pkill", "-KILL", "-U", strconv.Itoa(h.uid))
		return false
	}) {
		h.t.Errorf("processes of %s are left: %v", h.name, h.processes(mine))
	}
}

// stops ends the server and the connections and checks that neither it nor a service of sudo is left, and that its
// log never held the password.
func (h *rootHost) stops(c, other *rootClient) {
	h.t.Helper()
	c.must(api.MethodServerStop, nil, nil)
	c.stop() // a bridge that still has something to write would not end
	other.stop()
	program := filepath.Join(h.base, "qcrew")
	left := func() []string {
		return h.processes(func(_ int, args string) bool {
			return strings.Contains(args, program) || strings.Contains(args, "sftp-server")
		})
	}
	if !testutil.Wait(deadline, func() bool {
		return !slices.ContainsFunc(left(), func(pid string) bool { return !slices.Contains(h.services, pid) })
	}) {
		h.t.Errorf("processes are left after the server stopped: %v, before the test: %v", left(), h.services)
	}
	h.kill()
	if h.holdsPassword(h.serverLog()) {
		h.t.Error("the log of the server holds a password")
	}
}

func (h *rootHost) serverLog() string {
	out, _ := h.run("", "sudo", "-n", "cat", filepath.Join(h.base, "home", "crew", "logs", "default.log"))
	return string(out)
}

func (h *rootHost) holdsPassword(text string) bool {
	return slices.ContainsFunc([]string{h.password, h.wrong}, func(secret string) bool {
		return strings.Contains(text, secret) || strings.Contains(text, base64.StdEncoding.EncodeToString([]byte(secret)))
	})
}

// tell adds the log of the server to a failed test.
func (h *rootHost) tell() {
	if !h.t.Failed() {
		return
	}
	if log := h.serverLog(); !h.holdsPassword(log) {
		h.t.Logf("log of the server:\n%s", log)
	}
}

// seed makes the files fresh.
func (h *rootHost) seed() {
	h.t.Helper()
	h.sudo(h.self, rootSeed, h.base, strconv.Itoa(h.gid))
}

// tree is what is on the disk, seen by root and not through the server.
func (h *rootHost) tree() map[string]string {
	h.t.Helper()
	cmd := exec.Command("sudo", "-n", h.self, rootTree, filepath.Join(h.base, "work"))
	cmd.Stderr = os.Stderr
	b, err := cmd.Output()
	var out map[string]string
	if err == nil {
		err = json.Unmarshal(b, &out)
	}
	if err != nil {
		h.t.Fatalf("look at the files: %v\n%s", err, b)
	}
	return out
}

// difference names the entries that are not as wanted.
func (h *rootHost) difference(want, got map[string]string) string {
	names := slices.Collect(maps.Keys(want))
	for name := range got {
		names = append(names, name)
	}
	slices.Sort(names)
	var out []string
	for _, name := range slices.Compact(names) {
		if want[name] != got[name] {
			out = append(out, fmt.Sprintf("%s: want %q, got %q", name, want[name], got[name]))
		}
	}
	return strings.Join(out, "\n")
}

func (h *rootHost) wantTree(why string, want map[string]string) {
	h.t.Helper()
	if got := h.tree(); !maps.Equal(got, want) {
		h.t.Errorf("after %s the files differ:\n%s", why, h.difference(want, got))
	}
}

// skipToBridge reads what the bridge writes before the protocol.
func skipToBridge(r io.ByteReader) error {
	var line []byte
	for range 64 << 10 {
		b, err := r.ReadByte()
		if err != nil {
			return fmt.Errorf("%w after %q", err, line)
		}
		if b != '\n' {
			line = append(line, b)
			continue
		}
		if string(line) == "qcrew-remote-ready:1" {
			return nil
		}
		line = line[:0]
	}
	return fmt.Errorf("the bridge does not get ready")
}
