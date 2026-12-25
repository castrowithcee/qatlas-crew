//go:build !windows

package cli

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/castrowithcee/qatlas-kit/ptytest"

	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// atTerminal opens the default session from a shell at a terminal. The shell
// says how qcrew ended and then waits. It returns the terminal and the process
// id of qcrew.
func atTerminal(t *testing.T, env ...string) (*ptytest.Terminal, int) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := shortDir(t)
	pidFile := filepath.Join(dir, "pid")
	term, err := ptytest.Start(ptytest.Command{
		Path: "/bin/sh",
		Args: []string{"-c", `"$0" test-attach "$1"; echo "code $?"; read line`, exe, pidFile},
		Env: append([]string{
			"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "SHELL=/bin/sh", "TERM=xterm-256color",
			store.EnvHome + "=" + os.Getenv(store.EnvHome),
		}, env...),
		Dir: dir,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = term.Close() })
	if err := term.WaitForText(deadline, "\x1b[?1049h"); err != nil {
		t.Fatalf("no user interface: %v\n%q", err, term.Output())
	}
	b, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(string(b))
	if err != nil {
		t.Fatal(err)
	}
	return term, pid
}

func TestSessionInsideAPaneIfAllowed(t *testing.T) {
	allowNested(t, newHome(t))
	term, _ := atTerminal(t, envInPane+"=1")
	if _, err := term.Write([]byte(detachKeys)); err != nil {
		t.Fatal(err)
	}
	if err := term.WaitForText(deadline, "code 0"); err != nil {
		t.Fatalf("%v\n%q", err, term.Output())
	}
	qcrew(t, 0, "stop")
}

// Whatever ends the client, the terminal is as before and the session goes on.
func TestTerminalIsRestored(t *testing.T) {
	signal := func(s syscall.Signal) func(*testing.T, *ptytest.Terminal, int) {
		return func(t *testing.T, _ *ptytest.Terminal, pid int) {
			if err := syscall.Kill(pid, s); err != nil {
				t.Fatal(err)
			}
		}
	}
	tests := map[string]struct {
		end  func(*testing.T, *ptytest.Terminal, int)
		says []string
	}{
		"detach": {func(t *testing.T, term *ptytest.Terminal, _ int) {
			if _, err := term.Write([]byte(detachKeys)); err != nil {
				t.Fatal(err)
			}
		}, []string{"keeps running", "code 0"}},
		"terminate": {signal(syscall.SIGTERM), []string{"keeps running", "code 0"}},
		"hang up":   {signal(syscall.SIGHUP), []string{"keeps running", "code 0"}},
		// Only the watchdog is left then, like after a panic in a goroutine of
		// a library.
		"kill":  {signal(syscall.SIGKILL), []string{"code 137"}},
		"crash": {signal(syscall.SIGQUIT), []string{"code 2"}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			l := newHome(t)
			term, pid := atTerminal(t)
			tt.end(t, term, pid)
			if err := term.WaitForText(deadline, "code "); err != nil {
				t.Fatalf("%v\n%q", err, term.Output())
			}
			restored := func() bool {
				_, after, _ := strings.Cut(term.Output(), "\x1b[?1049h")
				for _, off := range []string{"\x1b[?1049l", "\x1b[?1003l", "\x1b[?1004l", "\x1b[?2004l", "\x1b[?25h", "\x1b[<"} {
					if !strings.Contains(after, off) {
						return false
					}
				}
				echo, err := term.Echo()
				return err == nil && echo
			}
			if !testutil.Wait(deadline, restored) {
				t.Errorf("the terminal is not restored:\n%q", term.Output())
			}
			out := term.Output()
			for _, part := range tt.says {
				if !strings.Contains(out, part) {
					t.Errorf("%q is missing:\n%q", part, out)
				}
			}
			serverPID(t, l, "default")
			startSession(t, l, "default") // connects, or fails if it hangs
			qcrew(t, 0, "stop")
		})
	}
}
