package promptedit

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/promptedit/fakeagent"
)

func TestFoldedPastes(t *testing.T) {
	lines := func(word string, n int) string { return strings.Repeat(word+"\n", n) + word }
	a, b, c := lines("alpha", 4), lines("beta", 4), lines("gamma", 6)
	// Equal rows of a long line could not be read back in Codex.
	long, other := distinct("x", 1100), distinct("y", 1100)
	short := distinct("z", 900) // folded by Claude Code only
	for name, tc := range map[string]struct {
		codex  bool
		input  []string // pastes; every other one is preceded by a word
		delete string   // a block to remove afterwards
		known  []string // nil for input
		want   string   // "" for ErrFolded
	}{
		"one":                  {input: []string{a}, want: a},
		"several":              {input: []string{a, c, b}, want: a + c + b},
		"without lines":        {input: []string{short}, want: short},
		"deleted block":        {input: []string{a, c}, delete: "[Pasted text #1 +4 lines]", want: c},
		"deleted of same size": {input: []string{a, b}, delete: "[Pasted text #1 +4 lines]"},
		"unknown":              {input: []string{a}, known: []string{}},
		"not kept":             {input: []string{a}, known: []string{""}},
		"other order":          {input: []string{a, c}, known: []string{c, a}},
		"image":                {input: []string{a}, delete: "image"},
		"codex":                {codex: true, input: []string{long, other}, want: long + other},
		"codex deleted":        {codex: true, input: []string{long, other}, delete: "[Pasted Content 1100 chars] #2"},
	} {
		t.Run(name, func(t *testing.T) {
			kind := Claude
			if tc.codex {
				kind = Codex
			}
			p := pastedPane(t, kind, tc.input, tc.delete)
			if tc.known != nil {
				p.pasted = tc.known
			}
			checkUnfolded(t, p, kind, tc.want)
		})
	}
}

// distinct is a text of n characters without repeating rows.
func distinct(mark string, n int) string {
	var b strings.Builder
	for i := 0; b.Len() < n; i++ {
		fmt.Fprintf(&b, "%s%d ", mark, i)
	}
	return b.String()[:n-1] + "."
}

// pastedPane is an agent that was given the texts, of which it has deleted one.
func pastedPane(t *testing.T, kind Kind, texts []string, deleted string) *testPane {
	t.Helper()
	agent := &fakeagent.Agent{Codex: kind == Codex}
	p := newTestPane(t, agent)
	p.pasted = texts
	for _, text := range texts {
		if err := p.Paste(text); err != nil {
			t.Fatal(err)
		}
	}
	switch deleted {
	case "":
	case "image":
		agent.Set(agent.Text() + "[Image #1]")
	default:
		agent.Set(strings.Replace(agent.Text(), deleted, "", 1))
	}
	p.draw()
	return p
}

// checkUnfolded reads the field and writes it back changed. With want "" it
// must refuse and leave the field alone.
func checkUnfolded(t *testing.T, p *testPane, kind Kind, want string) {
	t.Helper()
	shown := p.agent.Text()
	now, err := Read(p, kind, "")
	if want == "" {
		if !errors.Is(err, ErrFolded) || p.agent.Text() != shown {
			t.Fatalf("got %q, %v", now.Text, err)
		}
		return
	}
	if err != nil || now.Text != want {
		t.Fatalf("got %q, %v", now.Text, err)
	}
	if err := Write(p, now, "new "+want); err != nil || p.agent.Text() != "new "+want {
		t.Fatalf("written %q, %v", p.agent.Text(), err)
	}
}

func TestPastedCount(t *testing.T) {
	// As counted by Claude Code 2.1.358 and Codex 0.180.0.
	text := Normalized("a\r\n\tb\rc\n\U0001F600é\n")
	if got := size(Claude, text); got != 4 {
		t.Errorf("lines: %d", got)
	}
	if got := size(Codex, text); got != 10 {
		t.Errorf("chars: %d", got)
	}
}
