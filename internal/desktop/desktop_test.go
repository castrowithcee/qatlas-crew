package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ncruces/zenity"
)

func TestShown(t *testing.T) {
	for _, c := range []struct {
		goos, env  string
		shown, far bool
	}{
		{"linux", "", false, false},
		{"linux", "DISPLAY", true, false},
		{"linux", "WAYLAND_DISPLAY", true, false},
		{"linux", "SSH_CONNECTION", false, true},
		{"linux", "SSH_TTY DISPLAY", true, true},
		{"darwin", "", true, false},
		{"darwin", "SSH_CONNECTION", false, true},
		{"darwin", "SSH_TTY DISPLAY", false, true},
		{"windows", "", true, false},
		{"windows", "SSH_CONNECTION", false, true},
	} {
		env := func(name string) string {
			if slices.Contains(strings.Fields(c.env), name) {
				return "x"
			}
			return ""
		}
		if s, f := shown(c.goos, env), far(env); s != c.shown || f != c.far {
			t.Errorf("%s with %q: shown %t, far %t", c.goos, c.env, s, f)
		}
	}
}

func TestAnswered(t *testing.T) {
	abs, err := filepath.Abs("x")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, goos string
		took       time.Duration
		paths      []string
		err        error
		want       int
		fails      bool
	}{
		{"chosen", "linux", time.Millisecond, []string{abs, abs}, nil, 2, false},
		{"no path of a file", "linux", time.Second, []string{""}, nil, 0, false},
		{"canceled", "linux", time.Second, []string{""}, zenity.ErrCanceled, 0, false},
		{"no display", "linux", 10 * time.Millisecond, nil, zenity.ErrCanceled, 0, true},
		{"canceled at once", "darwin", 10 * time.Millisecond, nil, zenity.ErrCanceled, 0, false},
		{"broken", "windows", time.Second, nil, errors.New("no"), 0, true},
	} {
		got, err := answered(c.goos, c.took, c.paths, c.err)
		if len(got) != c.want || errors.Is(err, ErrNoDialog) != c.fails {
			t.Errorf("%s: %q, %v", c.name, got, err)
		}
	}
}

func TestFirst(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"b, c.txt", "d"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	inner := filepath.Join(dir, "inner")
	if err := os.Mkdir(inner, 0o700); err != nil {
		t.Fatal(err)
	}
	if got, err := first(dir, []string{"a", "b, c.txt", "d"}); got != filepath.Join(dir, "b, c.txt") || err != nil {
		t.Errorf("%q, %v", got, err)
	}
	for _, names := range [][]string{nil, {"none"}, {"../d", `..\d`, "..", filepath.Join(dir, "d")}} {
		if got, err := first(inner, names); err == nil {
			t.Errorf("%q shows %q", names, got)
		}
	}
}

func TestCommandsKeepNames(t *testing.T) {
	args := showItems(`/srv/a, b"'$(x);ü%.txt`)
	if want := "array:string:file:///srv/a%2C%20b%22%27$%28x%29;%C3%BC%25.txt"; args[7] != want {
		t.Errorf("%q, want %q", args[7], want)
	}
	if line, ok := explorerLine(`C:\My files\a, b's & c.txt`); line != `explorer.exe /select,"C:\My files\a, b's & c.txt"` || !ok {
		t.Errorf("%s, %t", line, ok)
	}
	if _, ok := explorerLine(`C:\a" /root,"C:\`); ok {
		t.Error("a quote ends the path")
	}
}
