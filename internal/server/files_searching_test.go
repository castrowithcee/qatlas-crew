package server

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// stalled holds the listing of folders named "slow" and the reading of files named "slow.txt" until it is opened or the
// search is stopped.
type stalled struct {
	fsys.FS
	open chan struct{}
}

func (h stalled) wait(ctx context.Context, name, last string) error {
	if strings.HasSuffix(name, "/"+last) {
		select {
		case <-h.open:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (h stalled) List(ctx context.Context, name string) (fsys.Listing, error) {
	if err := h.wait(ctx, name, "slow"); err != nil {
		return nil, err
	}
	return h.FS.List(ctx, name)
}

func (h stalled) Open(ctx context.Context, name string) (fsys.File, error) {
	if err := h.wait(ctx, name, "slow.txt"); err != nil {
		return nil, err
	}
	return h.FS.Open(ctx, name)
}

// holdSearches puts stalled into the way of searches. Call it before the server starts.
func holdSearches(t *testing.T) chan struct{} {
	t.Helper()
	open := make(chan struct{})
	old := scanFiles
	scanFiles = func(f fsys.FS) fsys.FS { return stalled{f, open} }
	t.Cleanup(func() { scanFiles = old })
	return open
}

// fakeMachine makes dir the whole machine, with the drives network in the network. Call it before the server starts.
func fakeMachine(t *testing.T, dir string, change func(*files.ScanTree), network ...string) {
	t.Helper()
	root, err := fsys.AbsPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	old := machineTree
	machineTree = func(ctx context.Context) (files.ScanTree, error) {
		at, err := files.MachineTree(ctx, "linux", root)
		at.Network = func(context.Context, string) []string { return network }
		if change != nil {
			change(&at)
		}
		return at, err
	}
	t.Cleanup(func() { machineTree = old })
}

func searchClient(t *testing.T) *testClient {
	t.Helper()
	return startServer(t, newFake()).connect(proto.CapFilesSearch)
}

func startSearch(c *testClient, p api.FileSearchStart) string {
	c.t.Helper()
	var out api.FileSearchStarted
	c.must(api.MethodFilesSearchStart, p, &out)
	return out.Job
}

func readSearch(c *testClient, job string, since int) (out api.FileSearch) {
	c.t.Helper()
	c.must(api.MethodFilesSearchRead,
		api.FileSearchRead{FileSearchRef: api.FileSearchRef{Job: job}, Since: since}, &out)
	return out
}

// searched reads until the search is done and gives all hits in the last answer.
func searched(c *testClient, job string) (out api.FileSearch) {
	c.t.Helper()
	var hits []api.FileSearchHit
	testutil.WaitFor(c.t, deadline, "the search", func() bool {
		out = readSearch(c, job, len(hits))
		hits = append(hits, out.Hits...)
		return out.Done
	})
	out.Hits = hits
	return out
}

func hitPaths(s api.FileSearch) (out []string) {
	for _, h := range s.Hits {
		out = append(out, h.Path)
	}
	slices.Sort(out)
	return out
}

func scanning() bool {
	buf := make([]byte, 1<<20)
	return strings.Contains(string(buf[:runtime.Stack(buf, true)]), "files.(*Scan).Run(")
}

func noScan(t *testing.T) {
	t.Helper()
	testutil.WaitFor(t, deadline, "the search to end", func() bool { return !scanning() })
}

func searchTree(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	put(t, filepath.Join(dir, "bills", "Abrechnung 2025.pdf"), "x")
	put(t, filepath.Join(dir, "bills", "Abrechnung 2025.txt"), "Summe 25 Euro\n")
	put(t, filepath.Join(dir, "other", "note.txt"), "summe 25\nnothing\n")
	put(t, filepath.Join(dir, ".hidden", "summe.txt"), "Summe\n")
	put(t, filepath.Join(dir, "node_modules", "summe.txt"), "Summe\n")
	return dir
}

func TestSearchOfNamesAndText(t *testing.T) {
	dir := searchTree(t)
	fakeMachine(t, dir, nil)
	c := searchClient(t)
	if !c.conn.Agreed().Has(proto.CapFilesSearch) {
		t.Error("the server does not say that it searches")
	}
	folder := api.FilesAt{Root: dir}
	for name, tc := range map[string]struct {
		req  api.FileSearchStart
		want []string
	}{
		"names, star":   {api.FileSearchStart{FilesAt: folder, Query: "*abrechnung*25*.pdf"}, []string{"bills/Abrechnung 2025.pdf"}},
		"names, part":   {api.FileSearchStart{Machine: true, Query: "note"}, []string{"other/note.txt"}},
		"names, regexp": {api.FileSearchStart{FilesAt: folder, Query: `\d{4}\.pdf$`, Regexp: true}, []string{"bills/Abrechnung 2025.pdf"}},
		"text":          {api.FileSearchStart{FilesAt: folder, Content: true, Query: "summe"}, []string{"bills/Abrechnung 2025.txt", "other/note.txt"}},
		"text, capital": {api.FileSearchStart{Machine: true, Content: true, Query: "Summe"}, []string{"bills/Abrechnung 2025.txt"}},
		"text, regexp":  {api.FileSearchStart{Machine: true, Content: true, Regexp: true, Query: `summe \d+$`}, []string{"other/note.txt"}},
		"hidden":        {api.FileSearchStart{Machine: true, Query: "summe", Hidden: true}, []string{".hidden/summe.txt"}},
		"below a path": {api.FileSearchStart{FilesAt: api.FilesAt{Root: dir, Path: "bills"}, Query: ".pdf"},
			[]string{"bills/Abrechnung 2025.pdf"}},
	} {
		got := searched(c, startSearch(c, tc.req))
		if !slices.Equal(hitPaths(got), tc.want) || got.Failed || !slices.Contains(got.Skipped, "node_modules") {
			t.Errorf("%s: %v %+v", name, hitPaths(got), got)
		}
	}
	noScan(t)
}

func TestSearchTellsWhatItFound(t *testing.T) {
	dir := searchTree(t)
	c := searchClient(t)
	got := searched(c, startSearch(c, api.FileSearchStart{FilesAt: api.FilesAt{Root: dir}, Content: true, Query: "25",
		Search: "a"}))
	i := slices.IndexFunc(got.Hits, func(h api.FileSearchHit) bool { return h.Path == "other/note.txt" })
	if i < 0 {
		t.Fatalf("%+v", got)
	}
	h := got.Hits[i]
	if h.Root != dir || h.Kind != api.FileKindFile || h.Line != 1 || h.Text != "summe 25" ||
		!slices.Equal(h.Marks, [][2]int{{6, 8}}) || got.Total != len(got.Hits) || got.Next != len(got.Hits) {
		t.Errorf("%+v %+v", h, got)
	}
}

func TestSearchWithABadExpression(t *testing.T) {
	c := searchClient(t)
	for _, content := range []bool{false, true} {
		c.wantCode(api.CodeExpression, api.MethodFilesSearchStart,
			api.FileSearchStart{FilesAt: api.FilesAt{Root: t.TempDir()}, Query: "a(", Regexp: true, Content: content})
	}
	c.wantCode(api.CodeInvalid, api.MethodFilesSearchStart, api.FileSearchStart{Machine: true})
	c.wantCode(api.CodeNotFound, api.MethodFilesSearchRead, api.FileSearchRead{FileSearchRef: api.FileSearchRef{Job: "9"}})
}

func TestSearchOfAFolderThatIsNotThere(t *testing.T) {
	c := searchClient(t)
	got := searched(c, startSearch(c, api.FileSearchStart{FilesAt: api.FilesAt{Root: t.TempDir(), Path: "gone"}, Query: "a"}))
	if !got.Failed || got.Reason == "" {
		t.Errorf("%+v", got)
	}
}

func TestSearchLeavesOutNetworkAndSystem(t *testing.T) {
	dir := t.TempDir()
	for _, path := range []string{"net/a.txt", "proc/a.txt", "sys/a.txt", "dev/a.txt", "run/x/a.txt", "run/media/a.txt",
		"home/proc/a.txt"} {
		put(t, filepath.Join(dir, filepath.FromSlash(path)), "a\n")
	}
	fakeMachine(t, dir, nil, "net")
	c := searchClient(t)
	want := []string{"home/proc/a.txt", "run/media/a.txt"}
	for _, content := range []bool{false, true} {
		query := "a.txt"
		if content {
			query = "a"
		}
		got := searched(c, startSearch(c, api.FileSearchStart{Machine: true, Query: query, Content: content}))
		if !slices.Equal(hitPaths(got), want) || len(got.Network) != 1 || !strings.HasSuffix(got.Network[0], "/net") ||
			!slices.Contains(got.Skipped, "/proc") {
			t.Errorf("content %v: %v %+v", content, hitPaths(got), got)
		}
	}
}

func TestSearchCountsWhatCannotBeRead(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("the folder stays readable")
	}
	dir := t.TempDir()
	put(t, filepath.Join(dir, "shut", "in"), "in")
	shut := filepath.Join(dir, "shut")
	if err := os.Chmod(shut, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(shut, 0o755) })
	c := searchClient(t)
	for _, content := range []bool{false, true} {
		got := searched(c, startSearch(c, api.FileSearchStart{FilesAt: api.FilesAt{Root: dir}, Query: "in", Content: content}))
		if got.Unreadable != 1 || got.Failed {
			t.Errorf("content %v: %+v", content, got)
		}
	}
}

func TestSearchStopsAtItsLimits(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a1", "a2", "a3", "a4", "a5"} {
		put(t, filepath.Join(dir, name), "a\n")
	}
	var matches, entries int
	fakeMachine(t, dir, func(at *files.ScanTree) { at.MaxMatches, at.MaxEntries = matches, entries })
	c := searchClient(t)
	for _, content := range []bool{false, true} {
		matches, entries = 3, 100
		got := searched(c, startSearch(c, api.FileSearchStart{Machine: true, Query: "a", Content: content}))
		if got.End != "matches" || got.Limit != 3 || len(got.Hits) != 3 {
			t.Errorf("content %v: %+v", content, got)
		}
		matches, entries = 100, 2
		got = searched(c, startSearch(c, api.FileSearchStart{Machine: true, Query: "a", Content: content}))
		if got.End != "entries" || got.Limit != 2 || len(got.Hits) != 2 {
			t.Errorf("content %v: %+v", content, got)
		}
		matches, entries = 5, 100
		got = searched(c, startSearch(c, api.FileSearchStart{Machine: true, Query: "a", Content: content}))
		if got.End != "" || len(got.Hits) != 5 {
			t.Errorf("content %v, just as many: %+v", content, got)
		}
	}
}

func TestSearchGivesHitsBeforeItEnds(t *testing.T) {
	for _, content := range []bool{false, true} {
		open := holdSearches(t)
		dir := t.TempDir()
		put(t, filepath.Join(dir, "match.txt"), "match\n")
		put(t, filepath.Join(dir, "slow.txt"), "match\n")
		put(t, filepath.Join(dir, "slow", "match2.txt"), "match\n")
		if content {
			// The names are read before any file, so no folder may hold them up.
			if err := os.RemoveAll(filepath.Join(dir, "slow")); err != nil {
				t.Fatal(err)
			}
		}
		c := searchClient(t)
		job := startSearch(c, api.FileSearchStart{FilesAt: api.FilesAt{Root: dir}, Query: "match", Content: content})
		var so api.FileSearch
		testutil.WaitFor(t, deadline, "a hit", func() bool { so = readSearch(c, job, 0); return len(so.Hits) == 1 })
		if so.Done || so.Hits[0].Path != "match.txt" {
			t.Fatalf("content %v: %+v", content, so)
		}
		close(open)
		if got := searched(c, job); len(got.Hits) != 2 {
			t.Errorf("content %v: %+v", content, got)
		}
		noScan(t)
	}
}

func TestSearchStops(t *testing.T) {
	for name, stop := range map[string]func(c *testClient, job string){
		"end":        func(c *testClient, job string) { c.must(api.MethodFilesSearchEnd, api.FileSearchRef{Job: job}, nil) },
		"connection": func(c *testClient, _ string) { _ = c.conn.Close() },
		"next": func(c *testClient, _ string) {
			startSearch(c, api.FileSearchStart{FilesAt: api.FilesAt{Root: t.TempDir()}, Query: "a", Search: "one"})
		},
	} {
		for _, content := range []bool{false, true} {
			t.Run(name, func(t *testing.T) {
				holdSearches(t)
				dir := t.TempDir()
				put(t, filepath.Join(dir, "slow.txt"), "a")
				if !content {
					put(t, filepath.Join(dir, "slow", "b"), "b")
				}
				c := searchClient(t)
				job := startSearch(c, api.FileSearchStart{FilesAt: api.FilesAt{Root: dir}, Query: "a", Content: content,
					Search: "one"})
				testutil.WaitFor(t, deadline, "the search to run", scanning)
				stop(c, job)
				noScan(t)
				if name != "connection" {
					c.wantCode(api.CodeNotFound, api.MethodFilesSearchRead,
						api.FileSearchRead{FileSearchRef: api.FileSearchRef{Job: job}})
				}
			})
		}
	}
}

func TestTwoSearchesAtATime(t *testing.T) {
	open := holdSearches(t)
	dir := t.TempDir()
	put(t, filepath.Join(dir, "slow", "a"), "a")
	c := searchClient(t)
	req := api.FileSearchStart{FilesAt: api.FilesAt{Root: dir}, Query: "a"}
	req.Search = "left"
	left := startSearch(c, req)
	req.Search = "right"
	right := startSearch(c, req)
	if readSearch(c, left, 0).Done || readSearch(c, right, 0).Done {
		t.Fatal("a search has ended")
	}
	close(open)
	for _, job := range []string{left, right} {
		if got := searched(c, job); !slices.Equal(hitPaths(got), []string{"slow/a"}) {
			t.Errorf("%+v", got)
		}
	}
}

// Keys reach a terminal while a search of the whole machine hangs on a folder and is read.
func TestSearchHoldsUpNoTerminal(t *testing.T) {
	holdSearches(t)
	dir := t.TempDir()
	put(t, filepath.Join(dir, "slow", "a"), "a")
	fakeMachine(t, dir, nil)
	starter := newFake()
	c := startServer(t, starter).connect(proto.CapFilesSearch)
	var made api.Created
	c.must(api.MethodSpaceCreate, api.SpaceCreate{}, &made)
	term := starter.next(t)
	job := startSearch(c, api.FileSearchStart{Machine: true, Query: "a"})
	testutil.WaitFor(t, deadline, "the search to run", scanning)
	reading := make(chan error, 1)
	go func() {
		reading <- c.call(api.MethodFilesSearchRead,
			api.FileSearchRead{FileSearchRef: api.FileSearchRef{Job: job}}, nil)
	}()
	c.sends(term, "x", api.MethodPaneInput, api.PaneInput{Pane: made.Pane, Data: []byte("x")})
	if err := <-reading; err != nil {
		t.Fatal(err)
	}
	c.must(api.MethodFilesSearchEnd, api.FileSearchRef{Job: job}, nil)
	noScan(t)
}
