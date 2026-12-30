package vt

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// candidates are the candidates as "text", "text 12" or "text 12 5".
func candidates(t testing.TB, e *Emulator, windows bool) (all []PathCandidate, short []string) {
	t.Helper()
	text, err := e.PathText()
	if err != nil {
		t.Fatal(err)
	}
	all, whole := text.Candidates(windows, 10000)
	if !whole {
		t.Error("not all candidates")
	}
	for _, c := range all {
		s := c.Text
		if c.Line > 0 {
			s += fmt.Sprintf(" %d", c.Line)
		}
		if c.Column > 0 {
			s += fmt.Sprintf(" %d", c.Column)
		}
		short = append(short, s)
	}
	return all, short
}

func TestPathCandidatesOfALine(t *testing.T) {
	for _, tc := range []struct {
		line    string
		windows bool
		want    []string // in this order, among others
		never   []string
	}{
		{line: "see src/a.go, then b.go.", want: []string{"src/a.go", "then", "b.go"}, never: []string{"src/a.go,", "b.go."}},
		{line: "/tmp/a.go:12: broken", want: []string{"/tmp/a.go 12", "/tmp/a.go:12"}},
		{line: "~/a.go:12:5", want: []string{"~/a.go 12 5"}},
		{line: "a.go:12:func f()", want: []string{"a.go 12"}},
		{line: "a.go:func f()", want: []string{"a.go:func", "a.go"}},
		{line: "(at a.go:3).", want: []string{"a.go 3"}},
		{line: "edit(src/a.go)", want: []string{"edit(src/a.go)", "edit", "src/a.go"}},
		{line: "app/[id]/page.tsx", want: []string{"app/[id]/page.tsx"}},
		{line: "--file=src/a.go", want: []string{"--file=src/a.go", "src/a.go"}},
		{line: `open "my notes/a b.txt" now`, want: []string{"my notes/a b.txt"}},
		{line: `don't open 'a b.txt':7`, want: []string{"a b.txt 7"}},
		{line: `File "/tmp/a b.py", line 9, in f`, want: []string{"/tmp/a b.py 9"}},
		{line: "‘a b’ and “c d”", want: []string{"a b", "c d"}},
		{line: "│ a.go │ | b.go |", want: []string{"a.go", "b.go"}, never: []string{"│", "|"}},
		{line: "├── a.go", want: []string{"a.go"}},
		{line: "/ . .. ~ -", never: []string{"/", ".", "..", "~", "-"}},
		{line: "https://example.invalid/tmp/a.go (http://example.invalid/b)", never: []string{"https", "//example.invalid/tmp/a.go"}},
		{line: "file:///tmp/a.go", want: []string{"file:///tmp/a.go"}},
		{line: `C:\dir\a.go:12`, windows: true, want: []string{`C:\dir\a.go 12`}, never: []string{"C", `C:\dir\a.go:12`}},
		{line: `(C:/dir/a.go:12:5)`, windows: true, want: []string{`C:/dir/a.go 12 5`}},
		{line: `src\a.go: broken`, windows: true, want: []string{`src\a.go`}},
		{line: `"C:\my dir\"`, windows: true, want: []string{`C:\my dir\`}},
	} {
		_, got := candidates(t, emulatorShowing(t, 80, 5, tc.line), tc.windows)
		at := 0
		for _, want := range tc.want {
			i := slices.Index(got[at:], want)
			if i < 0 {
				t.Errorf("%s: got %q, want %q in this order", tc.line, got, tc.want)
				break
			}
			at += i + 1
		}
		for _, never := range tc.never {
			if slices.Contains(got, never) {
				t.Errorf("%s: got %q, without %q", tc.line, got, never)
			}
		}
	}
}

func spansOf(t *testing.T, all []PathCandidate, text string) []Span {
	t.Helper()
	i := slices.IndexFunc(all, func(c PathCandidate) bool { return c.Text == text })
	if i < 0 {
		t.Fatalf("no %q among %+v", text, all)
	}
	return all[i].Spans
}

func TestPathCandidateHasItsCells(t *testing.T) {
	for name, tc := range map[string]struct {
		cols, rows  uint16
		lines, path string
		want        []Span
	}{
		"with its line":      {20, 3, "at a.go:12:5: x", "a.go", []Span{{0, 3, 11}}},
		"in quotes":          {20, 3, `at "a b" x`, "a b", []Span{{0, 4, 6}}},
		"wide characters":    {20, 3, "見 dir/見本.go:7 x", "dir/見本.go", []Span{{0, 3, 15}}},
		"combining":          {20, 3, "u\u0308/a x", "u\u0308/a", []Span{{0, 0, 2}}},
		"wrapped":            {10, 4, "see dir/longer/name.go x", "dir/longer/name.go", []Span{{0, 4, 9}, {1, 0, 9}, {2, 0, 1}}},
		"wrapped wide":       {10, 4, "/temporar見/a", "/temporar見/a", []Span{{0, 0, 8}, {1, 0, 3}}},
		"broken in a frame":  {12, 4, "│ dir/long │\r\n│ er/a.go  │", "dir/longer/a.go", []Span{{0, 2, 9}, {1, 2, 8}}},
		"broken twice":       {8, 4, "dir/long\r\n  er/nam\r\n  e.go x", "dir/longer/name.go", []Span{{0, 0, 7}, {1, 2, 7}, {2, 2, 5}}},
		"begins above":       {10, 2, "dir/longer/name.go\r\nx", "dir/longer/name.go", []Span{{0, 0, 7}}},
		"broken above":       {10, 2, "dir/longer\r\n/name.go\r\nx", "dir/longer/name.go", []Span{{0, 0, 7}}},
		"not on a full line": {20, 3, "dir/a\r\nb.go", "dir/a", []Span{{0, 0, 4}}},
	} {
		all, short := candidates(t, emulatorShowing(t, tc.cols, tc.rows, tc.lines), false)
		if got := spansOf(t, all, tc.path); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
		if name == "not on a full line" && slices.Contains(short, "dir/ab.go") {
			t.Error("joined two lines that are not full")
		}
	}
}

// Wrapped text goes on below the screen of a pane that is scrolled back.
func TestPathCandidateGoesOnBelow(t *testing.T) {
	e := emulatorShowing(t, 10, 2, "x\r\ndir/longer/name.go\r\n1\r\n2")
	e.ScrollBy(-1000)
	all, _ := candidates(t, e, false)
	if got, want := spansOf(t, all, "dir/longer/name.go"), []Span{{1, 0, 9}}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestHyperlinksToFilesAreCandidates(t *testing.T) {
	link := func(url, text string) string { return "\x1b]8;;" + url + "\x1b\\" + text + "\x1b]8;;\x1b\\" }
	e := emulatorShowing(t, 20, 4, link("file:///tmp/a%20b", "tmp/a.go:12")+" "+link("https://example.invalid/", "c.go"))
	all, short := candidates(t, e, false)
	want := []PathCandidate{{Text: "file:///tmp/a%20b", URL: true, Line: 12, Spans: []Span{{0, 0, 10}}}}
	if !reflect.DeepEqual(all, want) {
		t.Errorf("got %+v %q, want %+v", all, short, want)
	}
}

func TestPathCandidatesAreBounded(t *testing.T) {
	text, err := emulatorShowing(t, 80, 24, strings.Repeat("a ", 40*24)).PathText()
	if err != nil {
		t.Fatal(err)
	}
	if got, all := text.Candidates(false, 100); len(got) != 100 || all {
		t.Errorf("got %d candidates, all %v", len(got), all)
	}
	if got, all := text.Candidates(false, 40*24); len(got) != 40*24 || !all {
		t.Errorf("got %d candidates, all %v", len(got), all)
	}
	// Text without an end does not count as a path.
	if all, _ := candidates(t, emulatorShowing(t, 80, 24, strings.Repeat("a", 80*24)), false); len(all) != 0 {
		t.Errorf("got %d candidates of a text without an end", len(all))
	}
}

func BenchmarkPathText(b *testing.B) {
	e := emulatorShowing(b, 200, 60, strings.Repeat("internal/vt/a.go:12 (see 'b c') ", 200*59/32))
	for b.Loop() {
		if _, err := e.PathText(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPathCandidates(b *testing.B) {
	for name, s := range map[string]string{
		"words": strings.Repeat("internal/vt/a.go:12 (see 'b c') ", 200*59/32), "quotes": strings.Repeat("' ", 100*59),
		"full": strings.Repeat(strings.Repeat("a(", 99)+" \r\n", 59), "endless": strings.Repeat("a:1(", 50*59),
	} {
		text, err := emulatorShowing(b, 200, 60, s).PathText()
		if err != nil {
			b.Fatal(err)
		}
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				text.Candidates(false, 4096)
			}
		})
	}
}
