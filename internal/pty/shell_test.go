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

// The cases adapt those of herdr (src/pane.rs), Apache-2.0.
func TestShellLine(t *testing.T) {
	ps := func(shell string, more ...string) []string {
		return append(append([]string{shell}, more...), "-NoExit", "-Command", promptReport)
	}
	for _, c := range []struct {
		goos, configured, env string
		pwsh                  bool
		mode                  string
		want                  []string
	}{
		{"linux", "", "/bin/zsh", false, "auto", []string{"/bin/zsh"}},
		{"linux", " nu ", "/bin/zsh", false, "auto", []string{"nu"}},
		{"linux", "  ", " ", false, "non_login", []string{"/bin/sh"}},
		{"linux", "/bin/sh", "", false, "login", []string{"/bin/sh", "-l"}},
		{"linux", "pwsh", "", false, "non_login", []string{"pwsh"}},
		{"darwin", "/bin/sh", "", false, "auto", []string{"/bin/sh", "-l"}},
		{"darwin", "/bin/sh", "", false, "non_login", []string{"/bin/sh"}},
		{"windows", "bash.exe", "", true, "login", []string{"bash.exe", "-l"}},
		{"windows", `C:\Git\bin\BASH.EXE`, "", true, "login", []string{`C:\Git\bin\BASH.EXE`, "-l"}},
		{"windows", "cmd.exe", "", true, "login", []string{"cmd.exe"}},
		{"windows", "cmd.exe", "", true, "auto", []string{"cmd.exe"}},
		{"windows", "", "/bin/zsh", true, "auto", ps("pwsh.exe")},
		{"windows", "", "", false, "login", ps("powershell.exe")},
		{"windows", `C:\Program Files\PowerShell\7\pwsh.exe`, "", false, "non_login",
			ps(`C:\Program Files\PowerShell\7\pwsh.exe`)},
	} {
		if got := shellLine(c.goos, c.configured, c.env, c.pwsh, c.mode); !slices.Equal(got, c.want) {
			t.Errorf("%s %q %s: %q", c.goos, c.configured, c.mode, got)
		}
	}
	if cmd, env := ConfiguredShell("", "auto"); cmd != nil || env != nil {
		t.Errorf("without settings: %q %q", cmd, env)
	}
}
