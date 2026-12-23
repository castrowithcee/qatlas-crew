package server

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
)

const oddName = `/work/it's "a" $(x) Büro ’q’\n`

func TestQuotePath(t *testing.T) {
	for _, c := range []struct {
		path string
		rule int
		want string
	}{
		{"/a b/ü", quotePosix, "'/a b/ü'"},
		{`/it's "x"`, quotePosix, `'/it'\''s "x"'`},
		{`/it's \x`, quoteFish, `'/it\'s \\x'`},
		{`C:\it's ’q’ $x`, quotePowerShell, `'C:\it''s ’’q’’ $x'`},
		{`C:\a & 100%`, quoteCmd, `"C:\a & 100%"`},
		{"/a/b", quoteAgent, "/a/b"},
		{"/a b", quoteAgent, `"/a b"`},
		{`/a "b"`, quoteAgent, `'/a "b"'`},
	} {
		if got, err := quotePath(c.path, c.rule); err != nil || got != c.want {
			t.Errorf("%d %q: %q %v, want %q", c.rule, c.path, got, err, c.want)
		}
	}
	if _, err := quotePath(`C:\%PATH%`, quoteCmd); err == nil {
		t.Error("cmd would expand the name")
	}
}

func TestPosixShellReadsOneArgument(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no sh")
	}
	quoted, err := quotePath(oddName, quotePosix)
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("sh", "-c", `set -- `+quoted+`; printf '%s:%s' "$#" "$1"`).Output()
	if want := "1:" + oddName; err != nil || string(out) != want {
		t.Errorf("sh read %q %v, want %q", out, err, want)
	}
}

func TestQuotingFollowsTheProgramInFront(t *testing.T) {
	for _, c := range []struct {
		program, goos string
		agent         bool
		want          int
	}{
		{"zsh", "linux", false, quotePosix},
		{"fish", "darwin", false, quoteFish},
		{"PowerShell", "windows", false, quotePowerShell},
		{"cmd", "windows", false, quoteCmd},
		{"bash", "linux", true, quotePosix},
		{"node", "linux", true, quoteAgent},
		{"vim", "linux", false, quotePosix},
		{"", "windows", false, quotePowerShell},
	} {
		if got := quotingOf(c.program, c.agent, c.goos); got != c.want {
			t.Errorf("%+v: %d", c, got)
		}
	}
}

func TestPathIsPastedForTheShellInFront(t *testing.T) {
	_, _, c, term, pane := onePane(t)
	paste := api.PanePaste{Pane: pane, Text: "/a b's", Path: true}
	term.front(pty.Process{Name: "bash", Own: true})
	c.sends(term, `'/a b'\''s'`, api.MethodPanePaste, paste)
	term.front(pty.Process{Name: "pwsh", Own: true})
	c.sends(term, `'/a b''s'`, api.MethodPanePaste, paste)
	term.front(pty.Process{Name: "claude", Args: []string{"claude"}})
	c.sends(term, `"/a b's"`, api.MethodPanePaste, paste)
	term.taken()
	for _, path := range []string{"/a\nb", "/a\rb", "/a\x1b[201~", "/a\u009b", ""} {
		c.wantCode(api.CodeInvalid, api.MethodPanePaste, api.PanePaste{Pane: pane, Text: path, Path: true})
	}
	if got := term.taken(); got != "" {
		t.Errorf("the program got %q", got)
	}
}

func TestPathOfAPaneASpaceAndAFile(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c, _ := s.attach(80, 24)
	dir := t.TempDir()
	made := c.space(api.Launch{Dir: dir})
	for _, at := range []api.PathAt{{Pane: made.Pane}, {FilesAt: api.FilesAt{Space: made.Space}},
		{FilesAt: api.FilesAt{Space: made.Space, Path: "x y"}}} {
		var got api.FullPath
		c.must(api.MethodPathOf, at, &got)
		if want := filepath.Join(dir, at.Path); got.Path != want {
			t.Errorf("%+v: %q, want %q", at, got.Path, want)
		}
	}
}
