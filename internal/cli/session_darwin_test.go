package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"
)

const launchctl = "/bin/launchctl"

func guiDomain() string { return fmt.Sprintf("gui/%d", os.Getuid()) }

// coalition returns the id of the resource coalition of a process. macOS ends
// that of a terminal app when the app quits.
func coalition(t *testing.T, pid int) uint64 {
	t.Helper()
	const pidInfo, coalitionInfo = 2, 20 // PROC_INFO_CALL_PIDINFO, PROC_PIDCOALITIONINFO
	var info [5]uint64
	n, _, errno := unix.Syscall6(unix.SYS_PROC_INFO, pidInfo, uintptr(pid), coalitionInfo, 0,
		uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info))
	if errno != 0 || n == 0 || info[0] == 0 {
		t.Fatalf("coalition of process %d: %d bytes, %v", pid, n, errno)
	}
	return info[0]
}

// canCreateJobs tries it with the simplest job there is, so that a fault in
// the jobs of qcrew does not pass for a missing GUI domain.
func canCreateJobs(t *testing.T) error {
	t.Helper()
	label := fmt.Sprintf("io.github.castrowithcee.qcrew-test.%d", os.Getpid())
	path := filepath.Join(t.TempDir(), "job.plist")
	job := `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>Label</key><string>` + label +
		`</string><key>ProgramArguments</key><array><string>/usr/bin/true</string></array></dict></plist>`
	if err := os.WriteFile(path, []byte(job), 0o600); err != nil {
		t.Fatal(err)
	}
	defer exec.Command(launchctl, "bootout", guiDomain()+"/"+label).Run()
	if out, err := exec.Command(launchctl, "bootstrap", guiDomain(), path).CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", err, out)
	}
	return nil
}

// jobsOf returns the labels of the jobs that the client pid has created.
func jobsOf(pid int) []string {
	out, _ := exec.Command(launchctl, "print", guiDomain()).Output()
	return regexp.MustCompile(fmt.Sprintf(`io\.github\.castrowithcee\.qcrew\.launcher\.%d\.\d+`, pid)).FindAllString(string(out), -1)
}

func TestServerLeavesTheTerminalApp(t *testing.T) {
	noJobs := canCreateJobs(t)
	tests := map[string]struct {
		ssh     string
		launchd bool
	}{
		"local": {"", noJobs == nil},
		"SSH":   {"192.0.2.1 50000 192.0.2.2 22", false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			l, tr := newHome(t), track(t)
			secret := "only-for-the-program ü"
			mask := syscall.Umask(0o027)
			c := startClient(t, "app", tr, withValue(secret), func(cmd *exec.Cmd) {
				cmd.Env = append(cmd.Env, "SSH_CONNECTION="+tt.ssh, "XPC_SERVICE_NAME=of-the-client")
			})
			syscall.Umask(mask)
			client := c.cmd.Process.Pid
			t.Cleanup(func() {
				for _, label := range jobsOf(client) {
					_ = exec.Command(launchctl, "bootout", guiDomain()+"/"+label).Run()
				}
			})
			c.release()
			c.waitReady()
			tr.waitLive(t, 1)
			pid := serverPID(t, l, "app")

			t.Logf("SSH %q, creating a job: %v", tt.ssh, noJobs)
			checkCoalition(t, client, pid, tt.launchd)
			checkCoalition(t, client, holderPID(t, l), tt.launchd)
			if jobs := jobsOf(client); len(jobs) > 0 {
				t.Errorf("jobs are left: %q", jobs)
			}
			checkCommandLine(t, pid, "server app", secret)

			c.kill()
			tr.waitBeats(t)
			checkReport(t, tr, secret)
			tr.note(func() {
				if r := tr.reports[0]; r.Service != "of-the-client" || r.Mode != 0o640 {
					t.Errorf("the program got the service name %q and creates files with mode %v", r.Service, r.Mode)
				}
			})
			qcrew(t, 0, "stop", "app")
			waitGone(t, pid)
			tr.waitLive(t, 0)
			checkLog(t, l, "app", secret, "program up")
			if warned := strings.Contains(readLog(t, l, "app"), "without launchd"); warned != (!tt.launchd && tt.ssh == "") {
				t.Errorf("the log tells of a start without launchd: %v", warned)
			}
		})
	}
}

// checkCoalition says how the server or the holder was started and checks that
// it had to be.
func checkCoalition(t *testing.T, client, server int, launchd bool) {
	t.Helper()
	own, started := coalition(t, client), coalition(t, server)
	how := "directly"
	if own != started {
		how = "through launchd in " + guiDomain()
	}
	t.Logf("case: started %s, coalition %d of the client, %d of process %d", how, own, started, server)
	if left := own != started; left != launchd {
		t.Errorf("process %d left the coalition of its client: %v, want %v", server, left, launchd)
	}
}

func checkCommandLine(t *testing.T, pid int, want, secret string) {
	t.Helper()
	out, err := exec.Command("/bin/ps", "-ww", "-o", "command=", "-p", fmt.Sprint(pid)).Output()
	if err != nil {
		t.Fatal(err)
	}
	if line := strings.TrimSpace(string(out)); !strings.HasSuffix(line, want) || strings.Contains(line, secret) {
		t.Errorf("the server was started as %q", line)
	}
}
