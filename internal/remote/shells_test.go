package remote

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

// seen returns the kinds of the commands since the last call.
func seen(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(os.Getenv(envSeen))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	_ = os.Remove(os.Getenv(envSeen))
	return strings.Join(strings.Fields(string(b)), " ")
}

func TestShellIsFoundOut(t *testing.T) {
	s := fake(t, "server")
	t.Setenv(envSeen, filepath.Join(t.TempDir(), "seen"))
	connects := func(want string) {
		t.Helper()
		conn, err := s.Connect(context.Background(), "default")
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.Close()
		if got := seen(t); got != want {
			t.Errorf("commands %q, want %q", got, want)
		}
	}
	t.Setenv(envShell, "posix")
	connects("posix")
	// Once it is known, a single command is enough, also after the target has changed.
	t.Setenv(envShell, "windows")
	connects("posix windows")
	connects("windows")
	t.Setenv(envShell, "posix")
	connects("windows posix")
	connects("posix")
}

// Only a command that has not run is tried again.
func TestCommandsRunOnce(t *testing.T) {
	for _, tt := range []struct {
		mode, shell string
		known       bool // to be Windows
		kind        error
		want        string
	}{
		{"missing", "", false, ErrNotInstalled, "posix"},
		{"old", "", false, ErrNotInstalled, "posix"},
		{"auth", "", false, ErrAuthRequired, "posix"},
		{"unreachable", "", false, ErrUnreachable, "posix"},
		{"unreachable", "", true, ErrUnreachable, "windows"},
		{"windows-missing", "windows", false, ErrNotInstalled, "posix windows"},
		{"windows-missing", "windows", true, ErrNotInstalled, "windows"},
		{"windows-old", "windows", true, ErrNotInstalled, "windows"},
		{"drop", "windows", true, nil, "windows"},
		{"server", "neither", false, ErrFailed, "posix windows"},
	} {
		s := fake(t, tt.mode)
		s.noteWindows(tt.known)
		t.Setenv(envShell, tt.shell)
		t.Setenv(envSeen, filepath.Join(t.TempDir(), "seen"))
		conn, err := s.Connect(context.Background(), "default")
		if conn != nil {
			_ = conn.Close()
		}
		if got := seen(t); !errors.Is(err, tt.kind) || got != tt.want {
			t.Errorf("%+v: commands %q, %v", tt, got, err)
		}
	}
	// This one runs and then fails, which is no reason to run it again.
	s := fake(t, "run")
	t.Setenv(envShell, "")
	t.Setenv(envSeen, filepath.Join(t.TempDir(), "seen"))
	err := s.understood(commandLine{"fail", "powershell.exe fail"}, func(line string) error {
		return s.run(context.Background(), line, nil, io.Discard)
	})
	if got := seen(t); !errors.Is(err, ErrFailed) || got != "posix" {
		t.Errorf("commands %q, %v", got, err)
	}
}

func TestOwnStatus(t *testing.T) {
	for in, want := range map[string]struct {
		rest   string
		status int
		ok     bool
	}{
		"why\n" + statusMarker + "3\n":        {"why\n", 3, true},
		"\n" + statusMarker + "127\r\nlater":  {"\nlater", 127, true},
		"\n" + statusMarker + "255\n":         {"\n", 1, true},
		"\n" + statusMarker + "-1073741819\n": {"\n", 1, true},
		"\n" + statusMarker + "x\n":           {"\n" + statusMarker + "x\n", 0, false},
		"Permission denied":                   {"Permission denied", 0, false},
	} {
		rest, status, ok := ownStatus(in)
		if rest != want.rest || status != want.status || ok != want.ok {
			t.Errorf("%q = %q, %d, %v", in, rest, status, ok)
		}
	}
}

func decode(t *testing.T, line string) string {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(line[strings.LastIndexByte(line, ' ')+1:])
	if err != nil {
		t.Fatal(err)
	}
	units := make([]uint16, len(b)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return string(utf16.Decode(units))
}

// The properties are those that herdr tests for its commands (src/remote/attach.rs,
// windows_remote_commands_use_one_encoded_powershell_grammar and
// windows_remote_commands_suppress_powershell_progress_records).
func TestPowershellLines(t *testing.T) {
	const dir = `C:\Users\Jörg O'Neil & Söhne 测试\AppData\Local\Programs\qcrew\bin\`
	sum := strings.Repeat("a", 64)
	program := dir + strings.Repeat("x", maxWindowsPath-len(dir)-len("qcrew.exe")) + "qcrew.exe"
	files := []string{licenseFile, "share/doc/qcrew/THIRD_PARTY_NOTICES.md"}
	token := strings.Repeat("0", 32)
	with, without := windowsInstall{program, files, token, sum}, windowsInstall{program, nil, token, sum}
	for name, line := range map[string]string{
		"bridge": powershell(startQcrew(BridgeCommand + " work")), "sessions": qcrewLine("session list").windows,
		"detect": powershell(sayReady + detectWindows), "receive": with.receive(files[1], sum),
		"commit": with.commit(sum), "commit without files": without.commit(sum), "discard": with.discard(),
	} {
		if strings.ContainsAny(line, "\"'$%&|<>^`\\;\n") || len(line) > maxLine-100 {
			t.Errorf("%s: cmd.exe cannot take %d characters: %s", name, len(line), line)
		}
		script := decode(t, line)
		if strings.Contains(strings.ToLower(script), "$input") {
			t.Errorf("%s: PowerShell would read stdin itself", name)
		}
		if quiet := strings.Index(script, "$ProgressPreference='SilentlyContinue'"); quiet < 0 || quiet > 100 {
			t.Errorf("%s: progress would get into the output", name)
		}
		if says := strings.Contains(script, "\n"+sayReady); says != (name != "bridge") {
			t.Errorf("%s: marker of the script: %v", name, says)
		}
	}
	if got := decode(t, with.commit(sum)); !strings.Contains(got, "$d="+literal(program)+";") {
		t.Errorf("the path is not in the script as it is:\n%s", got)
	}
}

func TestLiteral(t *testing.T) {
	for in, want := range map[string]string{
		`C:\Users\Jörg & Söhne\$x`: `'C:\Users\Jörg & Söhne\$x'`,
		"O'Neil":                   "'O''Neil'",
		"‘a’ ‚b‛":                  "'‘‘a’’ ‚‚b‛‛'", // PowerShell takes these for quotes
	} {
		if got := literal(in); got != want {
			t.Errorf("%s = %s, want %s", in, got, want)
		}
	}
}
