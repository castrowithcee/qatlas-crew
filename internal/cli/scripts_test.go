package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/server"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// desk is the interface of somebody who looks at another machine.
type desk struct {
	t     *testing.T
	c     *client.Client
	m     *ui.Model
	mine  string // the own source of snippets, on this machine
	cache string // of the server there
}

func deskAt(t *testing.T, s *station, cache, snippets string) *desk {
	t.Helper()
	size := api.Size{Cols: 200, Rows: 50}
	c, err := client.Attach(s.connect(clientCapabilities...), size, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	d := &desk{t: t, c: c, mine: filepath.Join(snippets, "mine"), cache: cache}
	d.m = ui.NewModel(c, size, &ui.Sidebar{Narrow: func() int { return 0 }, Host: "other", SnippetsDir: snippets}, nil)
	d.do(tea.WindowSizeMsg{Width: 240, Height: 55})
	d.until("a pane", func() bool { return c.Focused() != "" && c.Screen(c.Focused()) != nil })
	return d
}

func (d *desk) do(msgs ...tea.Msg) {
	for _, m := range msgs {
		d.m.Update(m)
	}
}

func (d *desk) until(what string, ok func() bool) {
	d.t.Helper()
	testutil.WaitFor(d.t, deadline, what, func() bool { d.do(ui.Wake()); return ok() })
}

func (d *desk) write(name, text string) {
	d.t.Helper()
	file := filepath.Join(d.mine, filepath.FromSlash(name))
	if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o700), os.WriteFile(file, []byte(text), 0o600)); err != nil {
		d.t.Fatal(err)
	}
}

// insert picks a snippet in the list of actions.
func (d *desk) insert(name string) {
	d.do(tea.KeyPressMsg{Code: tea.KeySpace, Mod: tea.ModCtrl}, tea.PasteMsg{Content: name}, tea.KeyPressMsg{Code: tea.KeyEnter})
}

func (d *desk) terminal() string {
	var out strings.Builder
	if s := d.c.Screen(d.c.Focused()); s != nil {
		for _, cell := range s.Cells {
			out.WriteString(cell.Text)
		}
	}
	return out.String()
}

// kept is where the server keeps a script, and how many there are.
func (d *desk) kept(name, text string) (file string, count int) {
	d.t.Helper()
	dir := filepath.Join(d.cache, "scripts")
	file = filepath.Join(dir, api.ScriptFile(name, []byte(text)))
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		d.t.Fatal(err)
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".lock") {
			count++
		}
	}
	return file, count
}

func (d *desk) wantKept(name, text string, of int) string {
	d.t.Helper()
	file, count := d.kept(name, text)
	if got, err := os.ReadFile(file); err != nil || string(got) != text || count != of {
		d.t.Errorf("%s holds %q, %v, as one of %d files", file, got, err, count)
	}
	return file
}

func TestScriptsReachAnotherMachine(t *testing.T) {
	cache := t.TempDir()
	d := deskAt(t, newStation(t, 0, func(o *server.Options) { o.CacheDir = cache }), cache, t.TempDir())
	const first, second = "#!/bin/sh\necho first\n", "#!/bin/sh\necho second\n"
	d.write("scripts/backup/db.sh", first)
	d.write("scripts/other.sh", "echo not chosen\n")
	d.write("snippets/night.yaml", "name: nightly backup\ntext: bash {{script:backup/db.sh}} shop\n")

	file, _ := d.kept("db.sh", first)
	d.insert("db.sh")
	d.until("the call", func() bool { return strings.Contains(d.terminal(), "'"+file+"'") })
	d.wantKept("db.sh", first, 1)
	d.insert("nightly")
	d.until("the snippet", func() bool { return strings.Contains(d.terminal(), "bash '"+file+"' shop") })
	d.wantKept("db.sh", first, 1)

	d.write("scripts/backup/db.sh", second)
	d.insert("db.sh")
	next, _ := d.kept("db.sh", second)
	d.until("the new call", func() bool { return strings.Contains(d.terminal(), "'"+next+"'") })
	d.wantKept("db.sh", second, 2)
	d.wantKept("db.sh", first, 2) // it may be running
}

func TestScriptIsLostWithTheConnection(t *testing.T) {
	cache := t.TempDir()
	s := newStation(t, 0, func(o *server.Options) { o.CacheDir = cache })
	d := deskAt(t, s, cache, t.TempDir()) // leaves the pane to the next one
	d.c.Close()
	s.cut.Store(300 << 10)
	d = deskAt(t, s, cache, t.TempDir())
	large := strings.Repeat("echo large\n", 60_000)
	d.write("scripts/large.sh", large)
	d.insert("large.sh")
	d.until("the end of the connection", func() bool { return s.lines.Load() == 0 })

	d = deskAt(t, s, cache, t.TempDir())
	press(t, d.c, 1)
	if got := strings.TrimSpace(d.terminal()); got != "x" {
		t.Errorf("the terminal shows %q", got)
	}
	if _, count := d.kept("large.sh", large); count != 0 {
		t.Errorf("%d files are left", count)
	}
}
