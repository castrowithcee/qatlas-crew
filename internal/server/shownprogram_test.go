package server

import (
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/pty"
)

func TestShownProgram(t *testing.T) {
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"python3", []string{"python3", "/usr/bin/xonsh"}, "xonsh"},
		{"python3.13", []string{"/usr/bin/python3.13", "-u", "/home/a/.local/bin/xonsh", "-i"}, "xonsh"},
		{"python", []string{"python", "-m", "xonsh"}, "xonsh"},
		{"python.exe", []string{`C:\py\python.exe`, `C:\py\Scripts\xonsh.exe`}, "xonsh"},
		{"python3", []string{"python3", "/opt/xonsh/tool.py"}, "python3"},
		{"python3", []string{"python3", "tool.py", "xonsh"}, "python3"},
		{"python3", []string{"python3", "-c", "xonsh"}, "python3"},
		{"python3", []string{"python3"}, "python3"},
		{"xonsh", []string{"xonsh"}, "xonsh"},
		{"vi", []string{"vi", "xonsh"}, "vi"},
	} {
		if got := shownProgram(pty.Process{Name: c.name, Args: c.args}); got != c.want {
			t.Errorf("%q: %q, want %q", c.args, got, c.want)
		}
	}
}
