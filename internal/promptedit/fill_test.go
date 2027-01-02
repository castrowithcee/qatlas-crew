package promptedit

import (
	"errors"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/promptedit/fakeagent"
)

func TestEmpty(t *testing.T) {
	for name, tc := range map[string]struct {
		agent fakeagent.Agent
		text  string
		want  bool
	}{
		"nothing":             {want: true},
		"a suggestion":        {agent: fakeagent.Agent{Hint: "Try this"}, want: true},
		"no cursor":           {agent: fakeagent.Agent{Plain: true}, want: true},
		"text":                {text: "a"},
		"blanks":              {text: "  "},
		"an empty line":       {text: "\n"},
		"a shell command":     {text: "!"},
		"a question":          {agent: fakeagent.Agent{Dialog: "────\n Esc to cancel"}},
		"nothing in Codex":    {agent: fakeagent.Agent{Codex: true}, want: true},
		"text in Codex":       {agent: fakeagent.Agent{Codex: true}, text: "a"},
		"blanks in Codex":     {agent: fakeagent.Agent{Codex: true}, text: " "},
		"Codex offers a file": {agent: fakeagent.Agent{Codex: true}, text: "@"},
	} {
		t.Run(name, func(t *testing.T) {
			tc.agent.Set(tc.text)
			p := newTestPane(t, &tc.agent)
			s, err := p.Screen()
			if err != nil {
				t.Fatal(err)
			}
			if got := Empty(s, p.kind()); got != tc.want {
				t.Errorf("empty %v", got)
			}
			err = Fill(p, p.kind(), "one\ntwo")
			if tc.want != (err == nil) || !tc.want && (p.sent != 0 || tc.agent.Text() != tc.text) {
				t.Errorf("filled: %v, sent %d times, the field holds %q", err, p.sent, tc.agent.Text())
			}
			p.unharmed()
		})
	}
}

func TestEndsAndRemove(t *testing.T) {
	const text = "one\n- @a/b.go: 12 lines\n1\n2\n3\n4\n5\n6\n7\n8\n9\nend"
	for _, codex := range []bool{false, true} {
		p := newTestPane(t, &fakeagent.Agent{Codex: codex})
		if err := Fill(p, p.kind(), text); err != nil {
			t.Fatal(err)
		}
		ends := func() bool {
			s, err := p.Screen()
			return err == nil && Ends(s, p.kind(), text)
		}
		if !ends() {
			t.Error("the end is not seen")
		}
		p.agent.Input("x")
		p.draw()
		if ends() {
			t.Error("more at the end is not seen")
		}
		if err := Remove(p, p.kind(), text); !errors.Is(err, ErrChanged) || p.agent.Text() != text+"x" {
			t.Errorf("removed %v, the field holds %q", err, p.agent.Text())
		}
		if err := Remove(p, p.kind(), text+"x"); err != nil || p.agent.Text() != "" {
			t.Errorf("removed %v, the field holds %q", err, p.agent.Text())
		}
		p.unharmed()
	}
}
