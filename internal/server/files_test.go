package server

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFilesOfASpace(t *testing.T) {
	dir := t.TempDir()
	// Long names with control characters fill more than one frame.
	const count = 10_000
	long := fmt.Sprintf("%0150d", 0)
	for i := range count {
		put(t, filepath.Join(dir, "many", fmt.Sprintf("%05d-%s", i, long)), "")
	}
	put(t, filepath.Join(dir, "a.txt"), "needle")
	s := startServer(t, newFake())
	c, _ := s.attach(80, 24)
	space := c.space(api.Launch{Dir: dir}).Space

	listInParts(t, c, api.FilesAt{Space: space, Path: "many"}, count, dir)
	read := api.FilesRead{FilesAt: api.FilesAt{Space: space, Path: "a.txt"}}
	var text, again api.FileContent
	c.must(api.MethodFilesRead, read, &text)
	read.Revision = text.Revision
	c.must(api.MethodFilesRead, read, &again)
	put(t, filepath.Join(dir, "a.txt"), "Needle")
	var changed api.FileContent
	c.must(api.MethodFilesRead, read, &changed)
	if text.Status != api.FileText || text.Text != "needle" || !again.Unchanged || changed.Text != "Needle" {
		t.Errorf("read: %+v %+v %+v", text, again, changed)
	}

	var found api.FileMatches
	c.must(api.MethodFilesGrep, api.FilesSearch{FilesAt: api.FilesAt{Space: space}, Query: "needle"}, &found)
	if len(found.Matches) != 1 || found.Matches[0].Path != "a.txt" || found.Matches[0].Line != 1 {
		t.Errorf("grep: %+v", found)
	}

	// Outside the space only by naming another root.
	sub := filepath.Join(dir, "many")
	c.wantCode(api.CodeInvalid, api.MethodFilesRead, api.FilesRead{FilesAt: api.FilesAt{Root: sub, Path: "../a.txt"}})
	c.wantCode(api.CodeInvalid, api.MethodFilesList, api.FilesList{FilesAt: api.FilesAt{Root: "relative"}})
	c.wantCode(api.CodeNotFound, api.MethodFilesList, api.FilesList{FilesAt: api.FilesAt{Space: "none"}})
	c.must(api.MethodFilesRead, api.FilesRead{FilesAt: api.FilesAt{Root: dir, Path: "a.txt"}}, nil)
}

func TestFilesAndGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	repo := filepath.Join(dir, "repo")
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	put(t, filepath.Join(repo, ".gitignore"), "out/\n")
	put(t, filepath.Join(repo, "sub", "kept"), "x")
	git("init", "-q")
	git("add", ".")
	git("commit", "-qm", "first")
	put(t, filepath.Join(repo, "sub", "kept"), "needle")
	put(t, filepath.Join(repo, "new"), "needle")
	put(t, filepath.Join(repo, "staged"), "x")
	git("add", "staged")
	put(t, filepath.Join(repo, "out", "built"), "needle")
	c := startServer(t, newFake()).connect()

	marksOf := func(at api.FilesAt) (m api.FileMarks) {
		c.must(api.MethodFilesMarks, api.FilesMarks{FilesAt: at}, &m)
		return m
	}
	got := marksOf(api.FilesAt{Root: repo})
	want := map[string]string{
		"sub": api.MarkModified, "new": api.MarkNew, "staged": api.MarkStaged, "out": api.MarkIgnored,
	}
	if fmt.Sprint(got.Marks) != fmt.Sprint(want) {
		t.Errorf("marks: %v", got.Marks)
	}
	if !marksOf(api.FilesAt{Root: repo, Path: "out"}).Ignored {
		t.Error("an ignored folder is not marked")
	}
	if m := marksOf(api.FilesAt{Root: dir}).Marks; m["repo"] != api.MarkModified {
		t.Errorf("marks of a repository below: %v", m)
	}
	put(t, filepath.Join(repo, "fresh", "deep", "file"), "x")
	wantMatchMarks(t, c, dir)
	for _, all := range []bool{false, true} {
		var found api.FileMatches
		c.must(api.MethodFilesGrep,
			api.FilesSearch{FilesAt: api.FilesAt{Root: dir}, Query: "needle", Ignored: all}, &found)
		if want := map[bool]int{false: 2, true: 3}[all]; len(found.Matches) != want {
			t.Errorf("ignored %v: %+v", all, found.Matches)
		}
	}
}

// wantMatchMarks looks for names below dir, where TestFilesAndGit has its repository.
func wantMatchMarks(t *testing.T, c *testClient, dir string) {
	t.Helper()
	for query, want := range map[string]map[string]string{
		"kept": {"repo/sub/kept": api.MarkModified}, "sub": {"repo/sub": api.MarkModified}, "repo": {"repo": api.MarkModified},
		"e": {"repo": api.MarkModified, "repo/sub/kept": api.MarkModified, "repo/new": api.MarkNew, "repo/staged": api.MarkStaged,
			"repo/fresh": api.MarkNew, "repo/fresh/deep": api.MarkNew, "repo/fresh/deep/file": api.MarkNew, "repo/.gitignore": ""},
	} {
		var found api.FileMatches
		c.must(api.MethodFilesFind, api.FilesSearch{FilesAt: api.FilesAt{Root: dir}, Query: query}, &found)
		got := map[string]string{}
		for _, m := range found.Matches {
			if !strings.HasPrefix(m.Path, "repo/.git/") && m.Path != "repo/.git" {
				got[m.Path] = m.Mark
			}
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("matches of %q: %v, want %v", query, got, want)
		}
	}
}

// A new search of a connection ends the one before it.
func TestFileSearchEndsTheOneBefore(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "a"), "")
	c := &client{done: make(chan struct{})}
	p := api.FilesSearch{FilesAt: api.FilesAt{Root: dir}, Query: "a", Ignored: true}
	first, err := c.filesFind(p)
	if err != nil {
		t.Fatal(err)
	}
	second, err := c.filesFind(p)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{api.SearchCanceled, ""} {
		res, err := []any{first, second}[i].(deferred)()
		if err != nil || res.(api.FileMatches).End != want {
			t.Errorf("search %d: %+v, %v", i+1, res, err)
		}
	}
	if n := c.files.running.Load(); n != 0 {
		t.Errorf("%d requests still counted", n)
	}

	// An empty query ends the search and starts none.
	third, err := c.filesFind(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.filesFind(api.FilesSearch{}); err != nil {
		t.Fatal(err)
	}
	if res, err := third.(deferred)(); err != nil || res.(api.FileMatches).End != api.SearchCanceled {
		t.Errorf("stopped search: %+v, %v", res, err)
	}
}

// Searches with a name go on beside each other, and only one with the same name ends one.
func TestFileSearchesWithNames(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "a"), "a")
	c := &client{done: make(chan struct{})}
	search := func(name, query string) deferred {
		t.Helper()
		out, err := c.filesFind(api.FilesSearch{FilesAt: api.FilesAt{Root: dir}, Query: query, Ignored: true, Search: name})
		if err != nil {
			t.Fatal(err)
		}
		d, _ := out.(deferred)
		return d
	}
	ends := func(d deferred, want string) {
		t.Helper()
		if res, err := d(); err != nil || res.(api.FileMatches).End != want {
			t.Errorf("%+v, %v, want %q", res, err, want)
		}
	}
	left, right, older := search("left", "a"), search("right", "a"), search("", "a")
	again := search("left", "a")
	ends(left, api.SearchCanceled)
	ends(older, "")
	search("left", "")
	ends(again, api.SearchCanceled)
	ends(right, "")
	if len(c.files.searches.runs) != 0 {
		t.Errorf("%d searches are left", len(c.files.searches.runs))
	}
}

func listInParts(t *testing.T, c *testClient, at api.FilesAt, count int, root string) {
	t.Helper()
	var first, part api.FileList
	c.must(api.MethodFilesList, api.FilesList{FilesAt: at}, &first)
	n := len(first.Entries)
	for part = first; part.Next != 0; n += len(part.Entries) {
		next := part.Next
		part = api.FileList{}
		c.must(api.MethodFilesList, api.FilesList{FilesAt: at, Offset: next}, &part)
		if part.Revision != first.Revision {
			t.Fatal("the revision differs between parts")
		}
	}
	if first.Next == 0 || n != count || first.Total != count || first.Root != root {
		t.Fatalf("next %d, %d of %d entries, root %q", first.Next, n, first.Total, first.Root)
	}
	var same api.FileList
	c.must(api.MethodFilesList, api.FilesList{FilesAt: at, Revision: first.Revision}, &same)
	if !same.Unchanged || len(same.Entries) != 0 {
		t.Errorf("unchanged: %v, %d entries", same.Unchanged, len(same.Entries))
	}
}
