package pty

import (
	"slices"
	"testing"
)

func TestCommandShell(t *testing.T) {
	for _, c := range []struct {
		goos, comspec string
		want          []string
	}{
		{"linux", "", []string{"/bin/sh", "-c", `echo "a b"`}},
		{"windows", "", []string{"cmd.exe", "/d", "/s", "/c", `"echo "a b""`}},
		{"windows", `C:\w\cmd.exe`, []string{`C:\w\cmd.exe`, "/d", "/s", "/c", `"echo "a b""`}},
	} {
		if got := commandShell(c.goos, c.comspec, `echo "a b"`); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q", c.goos, got)
		}
	}
	line, err := windowsCommandLine(commandShell("windows", "", `echo "a b"`))
	if err != nil || line != `cmd.exe /d /s /c "echo "a b""` {
		t.Errorf("command line %q, %v", line, err)
	}
}
