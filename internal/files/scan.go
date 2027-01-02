package files

import (
	"context"
	"path"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/filesearch"
	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/textsearch"
)

// maxScanned is how many entries a scan reads at most.
const maxScanned = 1_000_000

// scanPace is how often a scan takes what has been found.
const scanPace = 50 * time.Millisecond

// ScanQuery is what a Scan looks for, in names or in the lines of text files.
type ScanQuery struct {
	Text    string
	Content bool
	Regexp  bool // Text is a regular expression of Go; else, in names, * stands for any characters
	Hidden  bool // also hidden entries
}

// ScanTree is where a Scan looks, see MachineTree and Tree.ScanTree.
type ScanTree struct {
	Files fsys.FS
	Root  string // for the kit
	// Show and Dir are the root and the folder below it that hits name. Without Show they lie on the machine.
	Show, Dir string
	GOOS      string
	Network   func(ctx context.Context, root string) []string
	// MaxMatches and MaxEntries are for tests, 0 takes MaxMatches and maxScanned.
	MaxMatches, MaxEntries int

	close func() error
}

// ScanHit is a name or a line that matches.
type ScanHit struct {
	Root, Path string // Path is below Root, with slashes
	Dir        bool
	Line       int64 // from 1, 0 for a name
	Text       string
	Marks      [][2]int // the bytes of Text that match
}

// ScanState is how a Scan stands.
type ScanState struct {
	Hits  []ScanHit // those after the ones the caller has
	Total int
	Done  bool
	End   End // EndEntries or EndMatches once a limit was reached
	Limit int
	// Network are the network drives left out, Skipped the folders that are not looked into.
	Network, Skipped []string
	Unreadable       int // folders and files that gave nothing
	Large            int // files too large to search
	Err              error
}

// Scan is a search of a large tree that gives its hits while it goes on. Its methods are safe for concurrent use.
type Scan struct {
	query ScanQuery
	name  filesearch.NamePattern
	done  chan struct{}

	mu    sync.Mutex
	state ScanState
}

// NewScan checks the query. The error wraps filesearch.ErrExpression for an invalid regular expression.
func NewScan(q ScanQuery) (*Scan, error) {
	s := &Scan{query: q, name: filesearch.Wildcard(q.Text), done: make(chan struct{})}
	if !q.Regexp {
		return s, nil
	}
	var err error
	s.name, err = filesearch.Expression(q.Text)
	return s, err
}

// Done is closed when Run has ended.
func (s *Scan) Done() <-chan struct{} { return s.done }

// Since returns how the scan stands, with the hits after the first n.
func (s *Scan) Since(n int) ScanState {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.state
	out.Hits = s.state.Hits[max(0, min(n, len(s.state.Hits))):len(s.state.Hits):len(s.state.Hits)]
	return out
}

// Fail ends a scan that cannot run, in place of Run.
func (s *Scan) Fail(err error) {
	s.update(func(st *ScanState) { st.Done, st.Err = true, err })
	close(s.done)
}

// Run searches t until ctx ends or all is read, with low priority, and starts no program.
func (s *Scan) Run(ctx context.Context, t ScanTree) {
	defer close(s.done)
	if t.MaxMatches <= 0 {
		t.MaxMatches = MaxMatches
	}
	if t.MaxEntries <= 0 {
		t.MaxEntries = maxScanned
	}
	skipped := filesearch.Excluded()
	if t.Show == "" {
		skipped = append(skipped, systemFolders(t.GOOS)...)
	}
	s.update(func(st *ScanState) { st.Skipped = skipped })
	if s.query.Content {
		s.lines(ctx, t)
	} else {
		s.names(ctx, t)
	}
	s.update(func(st *ScanState) { st.Done = true })
}

func (s *Scan) update(change func(*ScanState)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change(&s.state)
}

// names reads the tree and matches the names of what is there so far.
func (s *Scan) names(ctx context.Context, t ScanTree) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	index := filesearch.Read(ctx, filesearch.Tree{Files: t.Files, Root: t.Root, Hidden: s.query.Hidden,
		MaxEntries: t.MaxEntries, LowPriority: true, NetworkDrives: t.Network})
	finder := filesearch.NewFinder(index, t.MaxMatches)
	seen := map[string]bool{}
	tick := time.NewTicker(scanPace)
	defer tick.Stop()
	for ctx.Err() == nil {
		read := index.Status() // before the matching, so a done answer holds all
		hits, ok := finder.FindName(ctx, s.name)
		if !ok || s.addNames(t, hits, seen, read) || read.Done {
			break
		}
		select {
		case <-ctx.Done():
		case <-tick.C:
		}
	}
	cancel()
	read := index.Wait()
	network := t.networkNames(index.NetworkDrives())
	s.update(func(st *ScanState) {
		st.Network, st.Unreadable, st.Err = network, read.Unreadable, read.Err
		if read.Cut && st.End == EndDone {
			st.End, st.Limit = EndEntries, t.MaxEntries
		}
	})
}

// addNames appends the matches that are new and reports whether there are too many.
func (s *Scan) addNames(t ScanTree, hits filesearch.Hits, seen map[string]bool, read filesearch.Status) (full bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := &s.state
	for _, h := range hits.Best {
		if len(st.Hits) == t.MaxMatches {
			break
		}
		if seen[h.Path] {
			continue
		}
		seen[h.Path] = true
		if root, at, ok := t.place(h.Path); ok {
			st.Hits = append(st.Hits, ScanHit{Root: root, Path: at, Dir: h.Dir})
		}
	}
	st.Total, st.Unreadable = hits.Total, read.Unreadable
	full = hits.Total > t.MaxMatches || len(st.Hits) == t.MaxMatches && !read.Done
	if full {
		st.End, st.Limit = EndMatches, t.MaxMatches
	}
	return full
}

// lines searches the contents of the text files.
func (s *Scan) lines(ctx context.Context, t ScanTree) {
	// As in the search of a folder, case counts only for a text with a capital letter.
	exact := !s.query.Regexp && s.query.Text != strings.ToLower(s.query.Text)
	search := textsearch.Start(ctx, textsearch.Tree{Files: t.Files, Root: t.Root, Hidden: s.query.Hidden,
		MaxEntries: t.MaxEntries, MaxMatches: t.MaxMatches, LowPriority: true, NetworkDrives: t.Network},
		textsearch.Query{Text: s.query.Text, Regexp: s.query.Regexp, Case: exact})
	tick := time.NewTicker(scanPace)
	defer tick.Stop()
	for n := 0; ; <-tick.C { // a canceled search is done soon
		found, status := search.Since(n)
		n += len(found)
		s.addLines(t, found, status, t.networkNames(search.NetworkDrives()))
		if status.Done {
			return
		}
	}
}

func (s *Scan) addLines(t ScanTree, found []textsearch.Match, status textsearch.Status, network []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := &s.state
	for _, m := range found {
		if root, at, ok := t.place(m.Path); ok {
			st.Hits = append(st.Hits, ScanHit{Root: root, Path: at, Line: m.Line, Text: sameBytes(m.Text), Marks: m.Hits})
		}
	}
	st.Total, st.Network, st.Unreadable, st.Large, st.Err = len(st.Hits), network, status.Unreadable, status.Large, status.Err
	switch {
	case status.Full:
		st.End, st.Limit = EndMatches, t.MaxMatches
	case status.Cut:
		st.End, st.Limit = EndEntries, t.MaxEntries
	}
}

// place is how a hit at rel below Root is named. It fails for what an answer cannot name and for a drive itself.
func (t ScanTree) place(rel string) (root, at string, ok bool) {
	switch {
	case !utf8.ValidString(rel):
		return "", "", false
	case t.Show != "":
		return t.Show, path.Join(t.Dir, rel), true
	case t.GOOS == "windows":
		drive, rest, ok := strings.Cut(rel, "/")
		return drive + `\`, rest, ok
	}
	return t.Root, rel, true
}

// networkNames are the paths of drives left out, which are relative to Root.
func (t ScanTree) networkNames(drives []string) []string {
	out := slices.Clone(drives)
	for i, name := range out {
		if t.GOOS == "windows" {
			out[i] = name + `\`
		} else {
			out[i] = path.Join(t.Root, name)
		}
	}
	return out
}

// sameBytes replaces each byte that is no UTF-8 by one other, so the marks stay where they are.
func sameBytes(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	var out strings.Builder
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			out.WriteByte('?')
		} else {
			out.WriteString(s[i : i+size])
		}
		i += size
	}
	return out.String()
}
