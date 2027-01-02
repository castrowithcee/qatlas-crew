package files

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// The limits of a search that sets none.
const (
	MaxMatches = 1000
	MaxVisited = 200_000
	MaxTime    = 10 * time.Second
)

// maxSearched is the largest file whose content is searched.
const maxSearched = 1 << 20

// maxLine is how much of a matching line is kept, in runes.
const maxLine = 200

// End says why a search stopped before it had read everything.
type End string

// Why a search can stop.
const (
	EndDone     End = ""
	EndEntries  End = "entries"
	EndTime     End = "time"
	EndMatches  End = "matches"
	EndCanceled End = "canceled"
)

// Query is a search below a folder. Zero limits take the defaults.
type Query struct {
	Dir string
	// Text is looked for in names or in lines. Where it has no capital letter, case does not count.
	Text    string
	Content bool // search the contents of text files instead of the names
	Matches int
	Visited int
	Time    time.Duration
	// Skip leaves out an entry and what is below it. It is asked once for each entry that is read.
	Skip func(rel string, dir bool) bool
}

// Match is one finding. Line counts from 1 and is 0, as Text is empty, for a name.
type Match struct {
	Path   string
	Kind   Kind
	Hidden bool // the entry or a folder above it, below the searched one, is hidden
	Line   int
	Text   string
}

// Found is what a search gave.
type Found struct {
	Matches []Match
	End     End
	Limit   int // the limit that was reached, in entries, seconds or matches
}

type folder struct {
	path   string
	hidden bool
}

type search struct {
	t    *Tree
	q    Query
	ctx  context.Context
	fold bool
	seen int
	size int
	out  Found
	todo []folder
}

// Search walks the folder, level by level. It follows no link and never enters ".git". It ends early, with what it
// has, when ctx ends.
func (t *Tree) Search(ctx context.Context, q Query) (Found, error) {
	f, _, err := t.open(q.Dir, true)
	if err != nil {
		return Found{}, err
	}
	_ = f.Close()
	q.Matches, q.Visited, q.Time = cmp.Or(q.Matches, MaxMatches), cmp.Or(q.Visited, MaxVisited), cmp.Or(q.Time, MaxTime)
	ctx, cancel := context.WithTimeout(ctx, q.Time)
	defer cancel()
	s := &search{t: t, q: q, ctx: ctx, fold: q.Text == strings.ToLower(q.Text), out: Found{Matches: []Match{}}}
	s.todo = []folder{{path: q.Dir}}
	for len(s.todo) > 0 && !s.stopped() {
		next := s.todo[0]
		s.todo = s.todo[1:]
		s.folder(next)
	}
	s.stopped()
	return s.out, nil
}

// stopped notes why the search has to end, if it has to.
func (s *search) stopped() bool {
	switch {
	case s.out.End != EndDone:
	case errors.Is(s.ctx.Err(), context.DeadlineExceeded):
		s.out.End, s.out.Limit = EndTime, int(s.q.Time.Seconds())
	case s.ctx.Err() != nil:
		s.out.End = EndCanceled
	default:
		return false
	}
	return true
}

func (s *search) folder(dir folder) {
	f, _, err := s.t.open(dir.path, true)
	if err != nil {
		return // gone or not readable
	}
	defer func() { _ = f.Close() }()
	for !s.stopped() {
		entries, err := f.ReadDir(256)
		slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
		for _, d := range entries {
			if s.stopped() {
				return
			}
			if s.seen == s.q.Visited {
				s.out.End, s.out.Limit = EndEntries, s.q.Visited
				return
			}
			s.seen++
			s.look(dir, d)
		}
		if err != nil {
			return
		}
	}
}

func (s *search) look(dir folder, d fs.DirEntry) {
	name := d.Name()
	// A name that is not UTF-8 cannot be named in an answer.
	if strings.EqualFold(name, ".git") || !utf8.ValidString(name) {
		return
	}
	path := join(dir.path, name)
	if s.q.Skip != nil && s.q.Skip(path, d.IsDir()) {
		return
	}
	m := Match{Path: path, Kind: KindOther, Hidden: dir.hidden || strings.HasPrefix(name, ".")}
	if info, err := d.Info(); err == nil {
		m.Hidden = m.Hidden || hiddenAttr(info)
	}
	switch mode := d.Type(); {
	case mode.IsDir():
		m.Kind = KindDir
		s.todo = append(s.todo, folder{path: path, hidden: m.Hidden})
	case mode.IsRegular():
		m.Kind = KindFile
	case mode&(fs.ModeSymlink|fs.ModeIrregular) != 0:
		m.Kind = KindLink
	}
	switch {
	case !s.q.Content:
		if s.index(name) >= 0 {
			s.add(m)
		}
	case m.Kind == KindFile:
		s.content(m)
	}
}

// index returns where the text stands in line, -1 where it does not.
func (s *search) index(line string) int {
	if s.fold {
		line = strings.ToLower(line)
	}
	return strings.Index(line, s.q.Text)
}

func (s *search) content(m Match) {
	f, info, err := s.t.open(m.Path, false)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	if info.Size() > maxSearched {
		return
	}
	data, err := io.ReadAll(io.LimitReader(f, maxSearched))
	if err != nil {
		return
	}
	text, _, ok := decode(data)
	if !ok {
		return
	}
	n := 0
	for line := range strings.Lines(text) {
		n++
		if s.stopped() {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		if at := s.index(line); at >= 0 {
			m.Line, m.Text = n, shorten(line, at)
			s.add(m)
		}
	}
}

// add keeps a match as long as the matches fit a frame.
func (s *search) add(m Match) {
	if s.out.End != EndDone {
		return
	}
	wire, _ := json.Marshal(m)
	s.size += len(wire)
	if len(s.out.Matches) == s.q.Matches || s.size > maxEncoded {
		s.out.End, s.out.Limit = EndMatches, len(s.out.Matches)
		return
	}
	s.out.Matches = append(s.out.Matches, m)
}

// shorten keeps maxLine runes of line around the byte at.
func shorten(line string, at int) string {
	runes := []rune(line)
	if len(runes) <= maxLine {
		return line
	}
	from := utf8.RuneCountInString(line[:min(at, len(line))]) - maxLine/4
	from = max(0, min(from, len(runes)-maxLine))
	return string(runes[from : from+maxLine])
}
