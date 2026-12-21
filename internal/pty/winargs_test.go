package pty

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestWindowsCommandLine(t *testing.T) {
	for _, c := range []struct {
		argv []string
		want string
	}{
		{[]string{`C:\Program Files\PowerShell\7\pwsh.exe`, "-Command", "Write-Output 'a b'"},
			`"C:\Program Files\PowerShell\7\pwsh.exe" -Command "Write-Output 'a b'"`},
		{[]string{"x", "", `a"b`, `c\`, `d e\`, `f\"g`}, `x "" "a\"b" c\ "d e\\" "f\\\"g"`},
		// The cmd.exe tail stays shell text (herdr: raw command tails).
		{[]string{"cmd.exe", "/d", "/c", `echo "hi"`}, `cmd.exe /d /c echo "hi"`},
		{[]string{`C:\Windows\System32\CMD.EXE`, "/K", "a", "b c"}, `C:\Windows\System32\CMD.EXE /K a b c`},
		{[]string{"pwsh.exe", "/c", `"x"`}, `pwsh.exe /c "\"x\""`},
	} {
		got, err := windowsCommandLine(c.argv)
		if err != nil || got != c.want {
			t.Errorf("%q: got %s, %v; want %s", c.argv, got, err, c.want)
		}
	}
	got, _ := windowsCommandLine([]string{"cmd.exe", "/d", "/c", `echo "hi"`})
	if !strings.HasSuffix(got, `/d /c echo "hi"`) || strings.Contains(got, `\"hi\"`) {
		t.Errorf("cmd.exe tail was quoted: %s", got)
	}
	if _, err := windowsCommandLine([]string{"x", "a\x00b"}); err == nil {
		t.Error("NUL in an argument accepted")
	}
}

// Malformed entries are dropped instead of breaking the whole block (herdr:
// reject malformed Windows environments).
func TestEnvBlock(t *testing.T) {
	got := envBlock([]string{
		"=ignored", "B\x00AD=ignored", "MULTI=a\x00b", "NOVALUE",
		"=::=colon", `=C:=C:\valid`, "=ExitCode=hidden", "EMPTY=", "VALID=ok",
	})
	want := utf16.Encode([]rune("=::=colon\x00=C:=C:\\valid\x00=ExitCode=hidden\x00EMPTY=\x00VALID=ok\x00\x00"))
	if !slices.Equal(got, want) {
		t.Errorf("got %q", string(utf16.Decode(got)))
	}
	if got := envBlock([]string{"NOVALUE"}); !slices.Equal(got, []uint16{0, 0}) {
		t.Errorf("empty block: %v", got)
	}
}
