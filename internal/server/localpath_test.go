package server

import (
	"context"
	"io/fs"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

// These tests decide about the paths of every system on each of them.

func TestLocalPath(t *testing.T) {
	const win, share = `C:\work\dir`, `\\server.invalid\share`
	for _, c := range []struct{ goos, dir, path, want string }{
		{"linux", "/work", "src/a.go", "/work/src/a.go"},
		{"linux", "/work", "../a b", "/a b"},
		{"linux", "/work", "/tmp//x/", "/tmp/x"},
		{"linux", "/work", "//server.invalid/x", "/server.invalid/x"}, // no share here
		{"linux", "/work", `a\b`, `/work/a\b`},
		{"linux", "", "a", ""},
		{"linux", "/work", "/net/server.invalid/x", ""},
		{"linux", "/net/server.invalid", "a", ""},
		{"darwin", "/work", "x/../../Network/Servers/server.invalid/x", ""},
		{"linux", "/work", "a\x00b", ""},
		{"linux", "/work", strings.Repeat("a", maxDir), ""},

		{"windows", win, `src\a.go`, `C:\work\dir\src\a.go`},
		{"windows", win, "src/a.go", `C:\work\dir\src\a.go`},
		{"windows", win, `..\a b`, `C:\work\a b`},
		{"windows", win, `\x`, `C:\x`},
		{"windows", win, "/x", `C:\x`},
		{"windows", win, `d:/x\y`, `d:\x\y`},
		{"windows", win, `C:\USERS~1\x`, `C:\USERS~1\x`},
		{"windows", win, `C:\..\..\\server.invalid\share`, `C:\server.invalid\share`},
		{"windows", win, `C://server.invalid/share`, `C:\server.invalid\share`},
		{"windows", win, `x\..\..\..\..\\server.invalid\share`, `C:\server.invalid\share`},

		{"windows", win, `\\server.invalid\share\x`, ""},
		{"windows", win, "//server.invalid/share/x", ""},
		{"windows", win, `/\server.invalid\share`, ""},
		{"windows", win, `\/server.invalid/share`, ""},
		{"windows", win, `\\?\UNC\server.invalid\share`, ""},
		{"windows", win, `\\?\C:\x`, ""},
		{"windows", win, `//?/UNC/server.invalid/share`, ""},
		{"windows", win, `\??\UNC\server.invalid\share`, ""},
		{"windows", win, `\\.\UNC\server.invalid\share`, ""},
		{"windows", win, `\\.\pipe\x`, ""},
		{"windows", win, `C:\x\..\\?\UNC\server.invalid`, ""},
		{"windows", win, "C:x", ""},
		{"windows", win, `x:stream`, ""},
		{"windows", win, `CON`, ""},
		{"windows", win, `a\nul.txt`, ""},
		{"windows", win, `com1`, ""},
		{"windows", win, `a\...`, ""},
		{"windows", win, "consul", `C:\work\dir\consul`},
		{"windows", share, "a", ""},
		{"windows", share, `\a`, ""},
		{"windows", share, `C:\a`, `C:\a`},
		{"windows", `\\?\C:\work`, "a", ""},
		{"windows", "", "a", ""},
	} {
		if got := localPath(c.goos, c.dir, c.path); got != c.want {
			t.Errorf("%s: %q in %q = %q, want %q", c.goos, c.path, c.dir, got, c.want)
		}
	}
}

func TestWrittenPath(t *testing.T) {
	url := func(s string) vt.PathCandidate { return vt.PathCandidate{Text: s, URL: true, Line: 3} }
	text := func(s string) vt.PathCandidate { return vt.PathCandidate{Text: s, Line: 3, Column: 4} }
	for _, c := range []struct {
		goos         string
		c            vt.PathCandidate
		want         string
		line, column int
	}{
		{"linux", text("~/a"), "/home/ada/a", 3, 4},
		{"linux", text("~bob/a"), "/work/~bob/a", 3, 4},
		{"linux", url("file:///tmp/a%20b"), "/tmp/a b", 3, 0},
		{"linux", url("file://localhost/a#L12"), "/a", 12, 0},
		{"linux", url("file://BOX/a:12:5"), "/a", 12, 5},
		{"linux", url("file://server.invalid/a"), "", 3, 0},
		{"linux", url("file:///a%00"), "", 3, 0},
		{"windows", text(`~\a`), `C:\Users\ada\a`, 3, 4},
		{"windows", url("file:///D:/a%20b:7"), `D:\a b`, 7, 0},
		{"windows", url("file://box/D:/a#7"), `D:\a`, 7, 0},
		{"windows", url("file:///a"), "", 3, 0},
		{"windows", url("file://server.invalid/share/a"), "", 3, 0},
		{"windows", url("file://server.invalid/C:/a"), "", 3, 0},
		{"windows", url("file:////server.invalid/share/a"), "", 3, 0},
		{"windows", url("file://///server.invalid/share/a"), "", 3, 0},
		{"windows", url("file:///%5C%5Cserver.invalid%5Cshare"), "", 3, 0},
		{"windows", url(`file:\\server.invalid\share`), "", 3, 0},
	} {
		dir, home := "/work", "/home/ada"
		if c.goos == "windows" {
			dir, home = `C:\work`, `C:\Users\ada`
		}
		got := writtenPath(c.goos, dir, home, "box", c.c)
		if got.Path != c.want || c.want != "" && (got.Line != c.line || got.Column != c.column) {
			t.Errorf("%s: %q = %+v, want %q %d %d", c.goos, c.c.Text, got, c.want, c.line, c.column)
		}
	}
	if got := writtenPath("windows", `C:\work`, `\\server.invalid\home`, "box", text("~/a")); got.Path != "" {
		t.Errorf("a home on a share gives %q", got.Path)
	}
	if got := writtenPath("linux", "/work", "", "box", text("~/a")); got.Path != "" {
		t.Errorf("without a home got %q", got.Path)
	}
}

// fakeFiles maps paths to "dir", "file", "irregular" or "-> target", and counts what is
// asked for.
type fakeFiles struct {
	files map[string]string
	asked []string
}

type fakeInfo struct{ mode fs.FileMode }

func (fakeInfo) Name() string        { return "" }
func (fakeInfo) Size() int64         { return 0 }
func (i fakeInfo) Mode() fs.FileMode { return i.mode }
func (fakeInfo) ModTime() time.Time  { return time.Time{} }
func (i fakeInfo) IsDir() bool       { return i.mode.IsDir() }
func (fakeInfo) Sys() any            { return nil }

func (f *fakeFiles) lstat(p string) (fs.FileInfo, error) {
	f.asked = append(f.asked, p)
	switch kind := f.files[p]; {
	case kind == "":
		return nil, fs.ErrNotExist
	case kind == "dir":
		return fakeInfo{fs.ModeDir}, nil
	case kind == "irregular" || strings.HasPrefix(kind, "junction -> "):
		return fakeInfo{fs.ModeIrregular}, nil
	case strings.HasPrefix(kind, "-> "):
		return fakeInfo{fs.ModeSymlink}, nil
	}
	return fakeInfo{}, nil
}

func (f *fakeFiles) readlink(p string) (string, error) {
	if _, target, ok := strings.Cut(f.files[p], "-> "); ok {
		return target, nil
	}
	return "", fs.ErrInvalid
}

func TestLookupFollowsLinksOnThisMachineOnly(t *testing.T) {
	windows := map[string]string{
		`C:\`: "dir", `C:\w`: "dir", `C:\w\f`: "file", `C:\w\up`: `-> ..\w`, `C:\w\root`: `-> \w\f`, `C:\w\cloud`: "irregular",
		`C:\w\share`: `-> \\server.invalid\share`, `C:\w\junction`: `junction -> C:\w`, `C:\w\loop`: "-> loop",
		`C:\w\device`: `-> \\?\UNC\server.invalid\share`, `C:\w\far`: "-> share", `C:\w\slash`: "-> //server.invalid/share",
	}
	unix := map[string]string{
		"/": "dir", "/var": "-> private/var", "/private": "dir", "/private/var": "dir", "/private/var/f": "file",
		"/auto": "-> /net/server.invalid", "/gone": "-> nothing", "/up": "-> ../..",
	}
	for _, c := range []struct {
		goos, path string
		dir, found bool
	}{
		{"windows", `C:\`, true, true},
		{"windows", `C:\w`, true, true},
		{"windows", `C:\w\f`, false, true},
		{"windows", `C:\w\f\x`, false, false},
		{"windows", `C:\w\up\up\f`, false, true},
		{"windows", `C:\w\up`, true, true},
		{"windows", `C:\w\root`, false, true},
		{"windows", `C:\w\cloud`, false, true},
		{"windows", `C:\w\junction\f`, false, true},
		{"windows", `C:\w\loop`, false, false},
		{"windows", `C:\w\share`, false, false},
		{"windows", `C:\w\share\x`, false, false},
		{"windows", `C:\w\slash\x`, false, false},
		{"windows", `C:\w\device\x`, false, false},
		{"windows", `C:\w\up\far\x`, false, false},
		{"linux", "/var/f", false, true},
		{"linux", "/var", true, true},
		{"linux", "/up/var/f", false, true},
		{"linux", "/auto/x", false, false},
		{"linux", "/gone", false, false},
		{"linux", "/missing/f", false, false},
	} {
		files := &fakeFiles{files: windows}
		if c.goos == "linux" {
			files.files = unix
		}
		l := &lookup{goos: c.goos, lstat: files.lstat, readlink: files.readlink, seen: map[string]pathEntry{}}
		if dir, found := l.find(context.Background(), c.path); dir != c.dir || found != c.found {
			t.Errorf("%s %s: dir %v, found %v", c.goos, c.path, dir, found)
		}
		for _, p := range files.asked {
			if strings.Contains(p, "server.invalid") || c.goos == "windows" && !strings.HasPrefix(p, `C:\`) {
				t.Errorf("%s: asked for %s", c.path, p)
			}
		}
		if slices.Sort(files.asked); len(slices.Compact(slices.Clone(files.asked))) != len(files.asked) {
			t.Errorf("%s: asked twice: %q", c.path, files.asked)
		}
		if c.path == "/missing/f" && slices.Contains(files.asked, path.Clean(c.path)) {
			t.Error("asked for what is in a missing folder")
		}
	}
}
