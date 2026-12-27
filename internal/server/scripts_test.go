package server

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// scriptServer is a server that keeps scripts, with a client.
func scriptServer(t *testing.T, change ...func(*Options)) (*testServer, *testClient, string) {
	t.Helper()
	cache := filepath.Join(t.TempDir(), "cache")
	s := startServerWithOptions(t, func(o *Options) {
		o.CacheDir = cache
		for _, fn := range change {
			fn(o)
		}
	})
	c, _ := s.attach(80, 24)
	return s, c, filepath.Join(cache, scriptsFolder)
}

// keepScript sends a script in parts of the given size and returns its file.
func (c *testClient) keepScript(name string, content []byte, part int) string {
	c.t.Helper()
	var kept api.ScriptKept
	for at := 0; at == 0 || at < len(content); at += part {
		if kept.Path != "" {
			c.t.Errorf("a part of the script lies in %s", kept.Path)
		}
		c.must(api.MethodScriptKeep, api.ScriptKeep{Name: name, Size: len(content), Offset: at,
			Data: content[at:min(at+part, len(content))]}, &kept)
	}
	return kept.Path
}

func scriptsIn(t *testing.T, dir string) (names []string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != ".lock" {
			names = append(names, e.Name())
		}
	}
	return names
}

func holds(t *testing.T, file, want string) {
	t.Helper()
	if got, err := os.ReadFile(file); err != nil || string(got) != want {
		t.Errorf("%s holds %.40q, %v", file, got, err)
	}
}

func TestScriptIsKept(t *testing.T) {
	_, c, dir := scriptServer(t)
	var folder api.ScriptFolder
	c.must(api.MethodScriptFolder, nil, &folder)
	if folder.Path != dir || scriptsIn(t, dir) != nil {
		t.Errorf("the folder is %s with %q, want %s without files", folder.Path, scriptsIn(t, dir), dir)
	}
	first := strings.Repeat("echo first\n", 20_000)
	file := c.keepScript("db.sh", []byte(first), 70_000)
	if want := filepath.Join(dir, api.ScriptFile("db.sh", []byte(first))); file != want {
		t.Errorf("lies in %s, want %s", file, want)
	}
	holds(t, file, first)
	if runtime.GOOS != "windows" {
		for path, want := range map[string]os.FileMode{file: 0o600, dir: 0o700} {
			if st, err := os.Stat(path); err != nil || st.Mode().Perm() != want {
				t.Errorf("%s has %v, want %v", path, st.Mode(), want)
			}
		}
	}

	// A new content leaves the file that may be running as it is, the same one brings no second file.
	before, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	second := c.keepScript("db.sh", []byte("echo second\n"), 100)
	holds(t, second, "echo second\n")
	if again := c.keepScript("db.sh", []byte(first), 70_000); again != file {
		t.Errorf("the same script lies in %s and %s", file, again)
	}
	if now, err := os.Stat(file); err != nil || !os.SameFile(before, now) || second == file {
		t.Errorf("the first file was replaced, %v", err)
	}
	empty := c.keepScript("empty.sh", []byte{}, 1)
	holds(t, empty, "")
	if got := scriptsIn(t, dir); len(got) != 3 {
		t.Errorf("kept %q", got)
	}
}

func TestScriptStaysInItsFolder(t *testing.T) {
	_, c, dir := scriptServer(t)
	for _, name := range []string{"../../out.sh", `..\..\out.sh`, "/etc/out.sh", `C:\out.sh`, "..", "", "CON.ps1", "a:b?.ps1", "-x.sh",
		"a\nb.sh", "\xff.sh", "end.", strings.Repeat("long", 200) + ".sh"} {
		file := c.keepScript(name, []byte("echo\n"), 100)
		if filepath.Dir(file) != dir || !keptScript.MatchString(filepath.Base(file)) || strings.ContainsAny(filepath.Base(file), "\\/:?\n") {
			t.Errorf("%q lies in %s", name, file)
		}
		holds(t, file, "echo\n")
		if ext := filepath.Ext(strings.TrimRight(name, ".")); ext != "" && filepath.Ext(file) != ext {
			t.Errorf("%q became %s", name, file)
		}
	}
	if beside := scriptsIn(t, filepath.Dir(dir)); !slices.Equal(beside, []string{scriptsFolder}) {
		t.Errorf("wrote %q", beside)
	}
}

func TestScriptLeavesWhatIsThere(t *testing.T) {
	_, c, dir := scriptServer(t)
	content := []byte("echo mine\n")
	first := c.keepScript("a.sh", content, 100)
	part := api.ScriptKeep{Name: "a.sh", Size: len(content), Data: content}

	put(t, first, "changed on this machine\n")
	c.wantCode(api.CodeInvalid, api.MethodScriptKeep, part)
	holds(t, first, "changed on this machine\n")

	outside := filepath.Join(t.TempDir(), "own.sh")
	put(t, outside, string(content))
	if err := os.Remove(first); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, first); err != nil {
		t.Skip(err)
	}
	c.wantCode(api.CodeInvalid, api.MethodScriptKeep, part)

	elsewhere := t.TempDir()
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, dir); err != nil {
		t.Fatal(err)
	}
	c.wantCode(api.CodeInvalid, api.MethodScriptKeep, part)
	if got := scriptsIn(t, elsewhere); got != nil {
		t.Errorf("wrote %q through a link", got)
	}
	holds(t, outside, string(content))
}

func TestScriptPartsThatDoNotFit(t *testing.T) {
	s, c, dir := scriptServer(t)
	content := bytes.Repeat([]byte("0123456789"), 10)
	part := func(size, from, to int) api.ScriptKeep {
		return api.ScriptKeep{Name: "a.sh", Size: size, Offset: from, Data: content[from:to]}
	}
	refuse := func(p api.ScriptKeep) {
		t.Helper()
		c.wantCode(api.CodeInvalid, api.MethodScriptKeep, p)
	}
	refuse(part(api.MaxScript+1, 0, 50))
	refuse(part(-1, 0, 0))
	refuse(part(50, 0, 100)) // more than announced
	refuse(part(100, 50, 100))
	refuse(part(100, 0, 0))
	other := part(100, 50, 100)
	other.Name = "b.sh"
	for _, wrong := range []api.ScriptKeep{part(100, 60, 100), part(100, 40, 90), part(99, 50, 99), part(100, 50, 50), other} {
		c.must(api.MethodScriptKeep, part(100, 0, 50), nil)
		refuse(wrong)
		refuse(part(100, 50, 100)) // the transfer has ended
	}
	stranger := s.connect()
	stranger.wantCode(api.CodeNotAttached, api.MethodScriptKeep, part(100, 0, 100))
	stranger.wantCode(api.CodeNotAttached, api.MethodScriptFolder, nil)

	// Nothing is left of what breaks off.
	c.must(api.MethodScriptKeep, part(100, 0, 50), nil)
	if err := c.conn.Close(); err != nil {
		t.Fatal(err)
	}
	wait(t, "the end of the connection", c.ended)
	c, _ = s.attach(80, 24)
	refuse(part(100, 50, 100))
	if got := scriptsIn(t, dir); got != nil {
		t.Errorf("left %q", got)
	}

	_, c = serveWithoutCache(t)
	refuse(part(100, 0, 100))
}

func serveWithoutCache(t *testing.T) (*testServer, *testClient) {
	t.Helper()
	s := startServerWithOptions(t, func(*Options) {})
	c, _ := s.attach(80, 24)
	return s, c
}

func TestOldScriptsGo(t *testing.T) {
	var mu sync.Mutex
	now := time.Now()
	_, c, dir := scriptServer(t, func(o *Options) {
		o.Now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	})
	pass := func(d time.Duration) { mu.Lock(); defer mu.Unlock(); now = now.Add(d) }
	old := c.keepScript("old.sh", []byte("echo old\n"), 100)
	used := c.keepScript("used.sh", []byte("echo used\n"), 100)
	edited := c.keepScript("edited.sh", []byte("echo edited\n"), 100)
	put(t, edited, "echo by hand\n")
	for _, name := range []string{"own.sh", newScript + "half"} {
		put(t, filepath.Join(dir, name), "x")
	}
	pass(scriptAge - time.Minute)
	for _, file := range []string{old, edited, filepath.Join(dir, "own.sh"), filepath.Join(dir, newScript+"half")} {
		long := now.Add(-scriptAge)
		if err := os.Chtimes(file, long, long); err != nil {
			t.Fatal(err)
		}
	}
	c.keepScript("used.sh", []byte("echo used\n"), 100) // its call goes into a pane again
	pass(2 * time.Minute)
	latest := c.keepScript("new.sh", []byte("echo new\n"), 100)
	want := []string{filepath.Base(used), filepath.Base(edited), "own.sh", filepath.Base(latest)}
	slices.Sort(want)
	if got := scriptsIn(t, dir); !slices.Equal(got, want) {
		t.Errorf("left %q, want %q", got, want)
	}
}

// Servers of several sessions share the folder.
func TestScriptsOfSeveralServers(t *testing.T) {
	cache := t.TempDir()
	var all sync.WaitGroup
	for i := range 8 {
		s := New(Options{CacheDir: cache})
		all.Go(func() {
			for j := range 10 {
				content := fmt.Sprintf("echo %d\n", (i+j)%5)
				file, err := s.keepScript("a.sh", []byte(content))
				if err != nil {
					t.Error(err)
					return
				}
				holds(t, file, content)
			}
		})
	}
	all.Wait()
	if got := scriptsIn(t, filepath.Join(cache, scriptsFolder)); len(got) != 5 {
		t.Errorf("kept %q", got)
	}
}
