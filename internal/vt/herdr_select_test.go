// The test cases in this file are adapted from herdr (src/pane/terminal.rs,
// src/app/actions.rs, src/app/api/panes.rs and src/selection.rs), Copyright
// herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package vt

import (
	"strings"
	"testing"
)

// selectAt double-clicks the first cell of click in a one line terminal.
func selectAt(t *testing.T, line, click string, shift int) (string, bool) {
	t.Helper()
	e := emulatorShowing(t, 100, 2, line)
	found := e.Search(click)
	if len(found) == 0 {
		t.Fatalf("%q not in %q", click, line)
	}
	p := found[0].Start
	p.Col += shift
	if !e.SelectWord(p) {
		return "", false
	}
	return e.SelectedText()
}

func TestWordSelectionCoversTerminalText(t *testing.T) {
	cases := [][3]string{
		{"see https://example.com/a-b_c?q=x@y.", "example.com", "https://example.com/a-b_c?q=x@y"},
		{`open "https://example.com/a,b;c?q=x";`, "example.com", "https://example.com/a,b;c?q=x"},
		{"see https://en.wikipedia.org/wiki/Foo_(bar_(baz)),", "wikipedia", "https://en.wikipedia.org/wiki/Foo_(bar_(baz))"},
		{"see https://example.com/a(b[c{d}e]f),", "example.com", "https://example.com/a(b[c{d}e]f)"},
		{"see (https://example.com/a(b(c)d)))", "example.com", "https://example.com/a(b(c)d)"},
		{"open /tmp/foo-bar/baz_qux/", "foo-bar", "/tmp/foo-bar/baz_qux/"},
		{"open ./src/app/actions.rs:795", "actions", "./src/app/actions.rs:795"},
		{"open ../herdr-worktrees/issue-1", "herdr", "../herdr-worktrees/issue-1"},
		{"edit src/app/actions.rs,then", "actions", "src/app/actions.rs"},
		{`cat "/tmp/build output/log.txt"`, "output", "/tmp/build output/log.txt"},
		{"cat '/srv/demo/Application Support/app/config.json'", "Support", "/srv/demo/Application Support/app/config.json"},
		{"echo 你好-world done", "好", "你好-world"},
		{"註解已補（slice 4 5b5fcc0715）：整合原本", "5b5fcc0715", "5b5fcc0715"},
		{"先跑 cargo test", "cargo", "cargo"},
		{"export PATH=$HOME/.cargo/bin:$PATH", "$HOME", "PATH=$HOME/.cargo/bin:$PATH"},
		{"git checkout feature/foo-bar_baz", "foo", "feature/foo-bar_baz"},
		{"refs #123 and @owner/name", "#123", "#123"},
		{"refs #123 and @owner/name", "owner", "@owner/name"},
		{"cargo test --package=herdr", "--package", "--package=herdr"},
		{"cargo test app::actions::tests", "app::", "app::actions::tests"},
		{"image ghcr.io/org/app:latest", "ghcr", "ghcr.io/org/app:latest"},
		{"ERROR [worker-1] request_id=abc-123", "worker", "worker-1"},
		{"tmux|newhoo|fixhoo|newmoo|notification|window_bell|herdr", "newhoo", "newhoo"},
		{"render_status_line(app, area)", "render", "render_status_line"},
		{"render_status_line(app, area)", "app", "app"},
		{"render_status_line(app, area)", "area", "area"},
		{"if !enabled {", "enabled", "enabled"},
		{`println!("hi")`, "println", "println"},
		{"( master)$", "master", "master"},
		{"regex foo$", "foo", "foo$"},
	}
	for _, c := range cases {
		if got, _ := selectAt(t, c[0], c[1], 0); got != c[2] {
			t.Errorf("row %q, click %q: %q, want %q", c[0], c[1], got, c[2])
		}
	}
	if got, _ := selectAt(t, "echo 你好-world done", "好", 1); got != "你好-world" {
		t.Errorf("second cell of a wide character: %q", got)
	}
}

func TestWordSelectionIgnoresDelimiters(t *testing.T) {
	for _, d := range "（）：、。，" {
		line := "left" + string(d) + "right"
		for _, word := range []string{"left", "right"} {
			if got, _ := selectAt(t, line, word, 0); got != word {
				t.Errorf("%q: %q, want %q", line, got, word)
			}
		}
		for shift := range 2 {
			if got, ok := selectAt(t, line, string(d), shift); ok {
				t.Errorf("%q, cell %d of %q: selected %q", line, shift, d, got)
			}
		}
	}
	for _, c := range [][2]string{
		{"tmux|newhoo|fixhoo", "|"},
		{"alpha,beta;gamma", ","},
		{"alpha,beta;gamma", ";"},
		{"render_status_line(app, area)", "("},
		{"render_status_line(app, area)", ")"},
		{"if !enabled {", "!"},
		{"if !enabled {", "{"},
		{"(done).", "("},
		{"(done).", "."},
	} {
		if got, ok := selectAt(t, c[0], c[1], 0); ok {
			t.Errorf("row %q, click %q: selected %q", c[0], c[1], got)
		}
	}
}

// Unlike herdr, which looks at one screen row, a word goes on over a soft wrap.
func TestWordSelectionFollowsSoftWraps(t *testing.T) {
	e := emulatorShowing(t, 10, 3, "see https://example.com/x now")
	if !e.SelectWord(Pos{2, 0}) {
		t.Fatal("no word")
	}
	wantSelected(t, e, "https://example.com/x")
}

func TestSearchCrossesSoftWrapsButNotHardLines(t *testing.T) {
	e := emulatorShowing(t, 5, 3, "abcdefgh\r\nabc")
	wantMatches(t, e, "def", Match{Pos{0, 3}, Pos{1, 0}})
	wantMatches(t, e, "hab")
}

func TestSearchMapsWideAndCombiningGraphemesToCells(t *testing.T) {
	e := emulatorShowing(t, 5, 3, "A界e\u0301Z")
	wantMatches(t, e, "界e\u0301", matchOn(0, 1, 3))
	wantMatches(t, e, "\u0301")
}

func TestSearchSkipsWideSpacerHeadsAtSoftWraps(t *testing.T) {
	e := emulatorShowing(t, 5, 3, "abcd界xyz")
	wantMatches(t, e, "d界", Match{Pos{0, 3}, Pos{1, 1}})
}

func TestSearchIsLiteralAndUnicodeCaseAware(t *testing.T) {
	e := emulatorShowing(t, 12, 3, "CAFÉ a.b")
	wantMatches(t, e, "café", matchOn(0, 0, 3))
	wantMatches(t, e, "Café")
	wantMatches(t, e, "a.b", matchOn(0, 5, 7))
	wantMatches(t, e, "a?b")
}

type motionStep struct {
	from   Pos
	motion Motion
	want   Pos
}

func checkMotions(t *testing.T, e *Emulator, steps []motionStep) {
	t.Helper()
	for _, s := range steps {
		copyAt(t, e, s.from)
		e.CopyMove(s.motion)
		if got, _ := e.CopyCursor(); got != s.want {
			t.Errorf("motion %d from %v: %v, want %v", s.motion, s.from, got, s.want)
		}
	}
}

func TestWordMotionsUseTmuxSeparatorsAcrossRows(t *testing.T) {
	e := emulatorShowing(t, 6, 3, "a_b.c\r\n—d")
	checkMotions(t, e, []motionStep{
		{Pos{0, 0}, MoveNextWord, Pos{0, 3}},
		{Pos{0, 3}, MoveNextWord, Pos{0, 4}},
		{Pos{0, 4}, MoveNextWord, Pos{1, 0}},
		{Pos{1, 1}, MovePrevWord, Pos{1, 0}},
	})
}

func TestBigWordMotionsSeparateAtSpaceOnly(t *testing.T) {
	e := emulatorShowing(t, 24, 3, "foo.bar baz qux/quux")
	checkMotions(t, e, []motionStep{
		{Pos{0, 0}, MoveNextBigWord, Pos{0, 8}},
		{Pos{0, 8}, MoveNextBigWord, Pos{0, 12}},
		{Pos{0, 0}, MoveBigWordEnd, Pos{0, 6}},
		{Pos{0, 6}, MoveBigWordEnd, Pos{0, 10}},
		{Pos{0, 12}, MoveBigWordEnd, Pos{0, 19}},
		{Pos{0, 19}, MovePrevBigWord, Pos{0, 12}},
		{Pos{0, 12}, MovePrevBigWord, Pos{0, 8}},
		{Pos{0, 8}, MovePrevBigWord, Pos{0, 0}},
		{Pos{0, 0}, MoveNextWord, Pos{0, 3}},
		{Pos{0, 3}, MoveNextWord, Pos{0, 4}},
		{Pos{0, 4}, MovePrevWord, Pos{0, 3}},
	})
}

func TestBigWordMotionsCrossRowsAndBlankLines(t *testing.T) {
	e := emulatorShowing(t, 6, 4, "a.b-c\r\n\r\nd_e")
	checkMotions(t, e, []motionStep{
		{Pos{0, 0}, MoveNextBigWord, Pos{2, 0}},
		{Pos{2, 0}, MovePrevBigWord, Pos{0, 0}},
		{Pos{0, 0}, MoveBigWordEnd, Pos{0, 4}},
		{Pos{0, 4}, MoveBigWordEnd, Pos{2, 2}},
	})
}

func TestWordMotionCrossesLongBlankHistory(t *testing.T) {
	e := emulatorShowing(t, 10, 3, "origin\r\n"+strings.Repeat("\r\n", 80))
	e.CopyStart()
	e.CopyMove(MovePrevWord)
	wantCursor(t, e, Pos{})
}

func TestWordEndCrossesLongSoftWraps(t *testing.T) {
	for _, tc := range []struct {
		word string
		last Pos
	}{
		{strings.Repeat("a", 132), Pos{32, 3}},
		{strings.Repeat("界", 66), Pos{32, 2}},
	} {
		e := emulatorShowing(t, MinCols, 3, tc.word)
		copyAt(t, e, Pos{})
		e.CopyMove(MoveWordEnd)
		wantCursor(t, e, tc.last)
	}
}

func TestWordMotionDoesNotSplitAtAWideSpacerHead(t *testing.T) {
	e := emulatorShowing(t, 5, 3, "abcd界xyz")
	checkMotions(t, e, []motionStep{
		{Pos{0, 0}, MoveNextWord, Pos{0, 0}},
		{Pos{0, 0}, MoveWordEnd, Pos{1, 4}},
	})
}

func TestParagraphMotionKeepsTheColumn(t *testing.T) {
	e := emulatorShowing(t, 20, 5, "one\r\n\r\nthree")
	checkMotions(t, e, []motionStep{
		{Pos{0, 2}, MoveParagraphDown, Pos{1, 2}},
		{Pos{2, 2}, MoveParagraphUp, Pos{1, 2}},
		{Pos{0, 2}, MoveParagraphUp, Pos{0, 2}},
	})
}

func TestSelectionReadsScreenRowsNotTheViewport(t *testing.T) {
	e := emulatorShowing(t, 8, 3, numbered(0, 8))
	e.SetScrollOffset(3)
	mustSelect(t, e, SelectChars, Pos{3, 0}, Pos{5, 5})
	e.SetScrollOffset(0)
	wantSelected(t, e, "000003\n000004\n000005")
}

func TestSelectionIsOrderedAndCoversWholeMiddleRows(t *testing.T) {
	e := emulatorShowing(t, 20, 4, numbered(0, 8))
	for _, ends := range [][2]Pos{{{2, 5}, {4, 1}}, {{4, 1}, {2, 5}}} {
		mustSelect(t, e, SelectChars, ends[0], ends[1])
		if s, _ := e.Selection(); s.Start != (Pos{2, 5}) || s.End != (Pos{4, 1}) {
			t.Errorf("from %v to %v: %+v", ends[0], ends[1], s)
		}
		wantSelected(t, e, "2\n000003\n00")
	}
}
