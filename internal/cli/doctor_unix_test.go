//go:build unix

package cli

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	cpty "github.com/creack/pty"
	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-crew/internal/doctor"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
)

const envDoctorDir = "QCREW_TEST_DOCTOR_DIR"

// TestDoctorChild runs doctor for TestDoctorQuestion, which gives it a terminal of its own.
func TestDoctorChild(t *testing.T) {
	dir := os.Getenv(envDoctorDir)
	if dir == "" {
		t.Skip("run by TestDoctorQuestion")
	}
	d := fakeSetup(dir, false)
	// The last check before the question waits until the test has typed a line ahead of it.
	bin := filepath.Join(dir, "ssh")
	if err := os.WriteFile(bin, nil, 0o700); err != nil {
		t.Fatal(err)
	}
	d.Environ = []string{"PATH=" + dir}
	asked := false
	d.Machines = func() ([]remote.Machine, error) {
		if asked { // the run after the repair
			return nil, nil
		}
		asked = true
		fmt.Println("typed-ahead?")
		_, err := unix.Poll([]unix.PollFd{{Fd: int32(os.Stdin.Fd()), Events: unix.POLLIN}}, int(deadline.Milliseconds()))
		return nil, err
	}
	doctorDeps = func() (doctor.Deps, error) { return d, nil }
	os.Exit(RunControl([]string{"doctor"}, os.Stdin, os.Stdout, os.Stderr))
}

func TestDoctorQuestion(t *testing.T) {
	for _, c := range []struct {
		name, answer string
		repaired     bool
	}{{"yes", "y\r", true}, {"no", "n\r", false}, {"end of input", "\x04", false}, {"interrupt", "\x03", false}} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			cmd := exec.Command(os.Args[0], "-test.run=^TestDoctorChild$")
			cmd.Env = []string{envDoctorDir + "=" + dir, "HOME=" + dir, "QCREW_HOME=" + dir + "/crew", "TERM=xterm"}
			tty, err := cpty.StartWithSize(cmd, &cpty.Winsize{Rows: 50, Cols: 200})
			if err != nil {
				t.Fatal(err)
			}
			defer tty.Close()
			output := make(chan string)
			go func() {
				var all strings.Builder
				buf := make([]byte, 4096)
				asked, typed := false, false
				for {
					n, err := tty.Read(buf)
					all.Write(buf[:n])
					if !typed && strings.Contains(all.String(), "typed-ahead?") {
						typed = true
						_, _ = io.WriteString(tty, "stray\r")
					}
					if !asked && strings.Contains(all.String(), "[y/N]") {
						asked = true
						_, _ = io.WriteString(tty, c.answer)
					}
					if err != nil {
						output <- all.String()
						return
					}
				}
			}()
			var got string
			select {
			case got = <-output:
			case <-time.After(deadline):
				_ = cmd.Process.Kill()
				got = <-output
				t.Errorf("no end: %q", got)
			}
			_ = cmd.Wait()
			if strings.Count(got, "[y/N]") != 1 || !strings.Contains(got, "Replace the older server of session work") {
				t.Errorf("one question that names the repair: %q", got)
			}
			if renewedIn(dir) != c.repaired {
				t.Errorf("repaired %v, want %v: %q", !c.repaired, c.repaired, got)
			}
		})
	}
}
