package testutil

import (
	"os"
	"os/exec"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

const withoutConsole = "QCREW_TEST_WITHOUT_CONSOLE"

// WithoutConsole runs the calling test once more in a process without a console, as the server is one. It reports true
// in that process, and false in the first one, where nothing is left to do.
func WithoutConsole(t *testing.T) bool {
	t.Helper()
	if os.Getenv(withoutConsole) != "" {
		return true
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self, "-test.run=^"+t.Name()+"$", "-test.count=1", "-test.v")
	cmd.Env = append(os.Environ(), withoutConsole+"=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("without a console: %v\n%s", err, out)
	}
	return false
}

var getConsoleWindow = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleWindow")

// HasConsoleWindow reports whether the console of this process has a window.
func HasConsoleWindow() bool {
	window, _, _ := getConsoleWindow.Call()
	return window != 0
}
