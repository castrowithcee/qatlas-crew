package scenario

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// sshScenario is set where the scenario must not be skipped: a missing sshd is then a failure.
const sshScenario = "QCREW_SSH_SCENARIO"

// findSSHD returns the sshd of this system. It is started by the test itself, never the service of the system.
func findSSHD(t *testing.T) string {
	t.Helper()
	wanted := os.Getenv(sshScenario) != ""
	candidates := []string{"/usr/sbin/sshd"}
	if runtime.GOOS == "windows" {
		if !wanted { // it may need the rights of an administrator
			t.Skip(sshScenario + " is not set")
		}
		candidates = []string{
			filepath.Join(os.Getenv("SystemRoot"), "System32", "OpenSSH", "sshd.exe"),
			filepath.Join(os.Getenv("ProgramFiles"), "OpenSSH", "sshd.exe"),
			filepath.Join(os.Getenv("ProgramFiles"), "Git", "usr", "bin", "sshd.exe"),
		}
	}
	for _, path := range candidates {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	if wanted {
		t.Fatalf("no sshd at %q", candidates)
	}
	t.Skipf("no sshd at %q", candidates)
	return ""
}

// shellSetup is what the forced command of sshd gives everything a client runs.
type shellSetup struct {
	Env  []string
	Dir  string
	Pids string // file that notes the processes of each connection
}

// testSSHD serves far on the loopback address and returns the ssh configuration that reaches it as "far".
func testSSHD(t *testing.T, far *machine) (config string) {
	t.Helper()
	sshd := findSSHD(t)
	dir := filepath.Join(far.root, "ssh")
	far.write("ssh/.keep", nil)
	hostKey, key := filepath.Join(dir, "host"), filepath.Join(dir, "id")
	sshKey(t, hostKey)
	sshKey(t, key)
	port := freePort(t)
	config = sshClientConfig(t, far, port, hostKey, key)
	slash := filepath.ToSlash
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	setup := filepath.Join(dir, "shell.json")
	writeShellSetup(t, setup, far, config)
	server := fmt.Sprintf(`Port %d
ListenAddress 127.0.0.1
HostKey "%s"
AuthorizedKeysFile "%s"
PidFile none
StrictModes no
PasswordAuthentication no
KbdInteractiveAuthentication no
LogLevel VERBOSE
ForceCommand "%s" test-shell "%s"
`, port, slash(hostKey), slash(filepath.Join(dir, "authorized")), slash(exe), slash(setup))
	if runtime.GOOS != "windows" {
		server += "UsePAM no\n"
	}
	far.write("ssh/sshd_config", []byte(server))
	startSSHD(t, sshd, dir, port)
	return config
}

// sshClientConfig writes what ssh needs to reach the sshd on port as "far", and nothing of the person who runs the test.
func sshClientConfig(t *testing.T, far *machine, port int, hostKey, key string) string {
	t.Helper()
	public := func(path string) string {
		b, err := os.ReadFile(path + ".pub")
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(b))
	}
	name, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	login := name.Username[strings.LastIndexByte(name.Username, '\\')+1:]
	dir := filepath.Dir(key)
	known := filepath.ToSlash(filepath.Join(dir, "known"))
	far.write("ssh/known", fmt.Appendf(nil, "[127.0.0.1]:%d %s\n", port, public(hostKey)))
	far.write("ssh/authorized", []byte(public(key)+"\n"))
	far.write("ssh/config", fmt.Appendf(nil, `Host far
  HostName 127.0.0.1
  Port %d
  User "%s"
  IdentityFile "%s"
  IdentitiesOnly yes
  IdentityAgent none
  UserKnownHostsFile "%s"
  GlobalKnownHostsFile "%s"
`, port, login, filepath.ToSlash(key), known, known))
	return filepath.Join(dir, "config")
}

func writeShellSetup(t *testing.T, path string, far *machine, config string) {
	t.Helper()
	// Everything that could lead to the data of the person who runs the test points into far.
	env := append([]string{}, far.env...)
	env = append(env,
		"PATH="+filepath.Dir(far.program())+string(os.PathListSeparator)+os.Getenv("PATH"),
		"XDG_DATA_HOME="+filepath.Join(far.root, "data"),
		"XDG_CONFIG_HOME="+filepath.Join(far.root, "xdg"),
		"LOCALAPPDATA="+filepath.Join(far.root, "local"),
		"APPDATA="+filepath.Join(far.root, "roaming"),
		"GIT_SSH_COMMAND=ssh -F "+filepath.ToSlash(config),
		"SHELL=/bin/sh")
	b, err := json.Marshal(shellSetup{Env: env, Dir: far.root, Pids: filepath.Join(far.root, "ssh", "pids")})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// sshKey makes a key that only its owner may read, which both ssh and sshd insist on.
func sshKey(t *testing.T, path string) {
	t.Helper()
	keygen, err := exec.LookPath("ssh-keygen")
	if err != nil {
		t.Fatal(err)
	}
	runTool(t, keygen, "-q", "-t", "ed25519", "-N", "", "-f", path)
	if runtime.GOOS == "windows" {
		runTool(t, "icacls", path, "/inheritance:r", "/grant:r", os.Getenv("USERNAME")+":F",
			"*S-1-5-18:F", "*S-1-5-32-544:F")
	}
}

// runTool runs a program of the system to its end and returns what it printed.
func runTool(t *testing.T, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.WaitDelay = time.Minute
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
	return string(out)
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

func startSSHD(t *testing.T, sshd, dir string, port int) {
	t.Helper()
	log := filepath.Join(dir, "sshd.log")
	cmd := exec.Command(sshd, "-D", "-f", filepath.Join(dir, "sshd_config"), "-E", log)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() { _ = cmd.Wait(); close(ended) }()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-ended
		if t.Failed() {
			b, _ := os.ReadFile(log)
			t.Logf("sshd:\n%s", b)
		}
	})
	testutil.WaitFor(t, deadline, "sshd", func() bool {
		select {
		case <-ended:
			b, _ := os.ReadFile(log)
			t.Fatalf("sshd ended at once:\n%s", b)
		default:
		}
		c, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err != nil {
			return false
		}
		_ = c.Close()
		return true
	})
}

// testShell is the forced command of sshd: it runs what the client asked for with the environment of the other machine.
func testShell(path string) {
	var setup shellSetup
	b, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(b, &setup)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if f, err := os.OpenFile(setup.Pids, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		fmt.Fprintf(f, "%d %d\n", os.Getpid(), os.Getppid())
		_ = f.Close()
	}
	line := os.Getenv("SSH_ORIGINAL_COMMAND")
	cmd := shellCommand(line)
	// git quotes for a POSIX shell, which Windows does not have.
	if repo, ok := strings.CutPrefix(line, "git-upload-pack "); ok {
		repo = strings.Trim(repo, "'")
		if len(repo) > 2 && repo[0] == '/' && repo[2] == ':' {
			repo = repo[1:]
		}
		cmd = exec.Command("git", "upload-pack", repo)
	}
	cmd.Env, cmd.Dir = setup.Env, setup.Dir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); cmd.ProcessState == nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(cmd.ProcessState.ExitCode())
}
