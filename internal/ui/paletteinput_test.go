//go:build !windows

package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	cpty "github.com/creack/pty"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// paletteAnswers is what a terminal says when it is asked for all colors.
func paletteAnswers() string {
	var b strings.Builder
	for i := range 256 {
		fmt.Fprintf(&b, "\x1b]4;%d;rgb:%02x%02x/0000/ffff\a", i, i, i)
	}
	return b.String()
}

// queue counts how many messages the answers are in the line of the program
// before a key. With a wake always due, each of them costs a frame.
type queue struct {
	*Model
	begin          func()
	turns, atKey   int
	typed, started bool
}

func (q *queue) Init() tea.Cmd { return nil }

func (q *queue) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if !q.started {
		q.started = true
		q.begin()
	}
	switch msg := msg.(type) {
	case uv.UnknownOscEvent, paletteMsg:
		q.turns++
	case tea.KeyPressMsg:
		q.typed, q.atKey = q.typed || msg.Text == "a", q.turns
	}
	_, cmd := q.Model.Update(msg)
	if q.typed && len(q.colors.report.palette) == 256 {
		cmd = tea.Quit
	}
	return q, cmd
}

func TestKeyDoesNotWaitBehindThePalette(t *testing.T) {
	f := start(t, wide, 30, nil)
	outer, inner, err := cpty.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer outer.Close()
	defer inner.Close()

	written := make(chan error, 1)
	q := &queue{Model: f.model, begin: func() {
		go func() { // the terminal takes no more than its queue until it is read
			_, err := outer.WriteString(paletteAnswers() + "a")
			written <- err
		}()
	}}
	in := &paletteInput{File: inner}
	f.model.colors.report.apart = true
	ctx, cancel := context.WithTimeout(t.Context(), deadline)
	defer cancel()
	p := tea.NewProgram(q, append(programOptions(), tea.WithContext(ctx), tea.WithInput(in),
		tea.WithOutput(new(bytes.Buffer)), tea.WithWindowSize(wide, 30))...)
	in.send = p.Send
	go func() {
		for ctx.Err() == nil {
			p.Send(Wake())
		}
	}()
	if _, err := p.Run(); err != nil {
		t.Fatalf("%v, typed %v, %d colors", err, q.typed, len(f.model.colors.report.palette))
	}
	if err := <-written; err != nil {
		t.Fatal(err)
	}
	if q.atKey > 40 {
		t.Errorf("the key waited behind %d messages", q.atKey)
	}

	// Whoever reads the terminal next gets what comes after the end.
	if _, err := outer.WriteString("later\n"); err != nil {
		t.Fatal(err)
	}
	line := make([]byte, 64)
	if n, err := inner.Read(line); err != nil || string(line[:n]) != "later\n" {
		t.Errorf("read %q, %v after the end", line[:n], err)
	}

	f.wantKeyAndPalette()
}

// wantKeyAndPalette checks that the server got one key and all of paletteAnswers.
func (f *fixture) wantKeyAndPalette() {
	f.t.Helper()
	f.send(paletteDueMsg{})
	var keys int
	var theme api.ClientTheme
	for _, r := range f.requests() {
		if strings.HasPrefix(r, api.MethodPaneKey) {
			keys++
		}
		if params, ok := strings.CutPrefix(r, api.MethodClientTheme+" "); ok {
			if err := json.Unmarshal([]byte(params), &theme); err != nil {
				f.t.Fatal(err)
			}
		}
	}
	if keys != 1 || len(theme.Palette) != 256 || theme.Palette[171] != "#ab00ff" {
		f.t.Errorf("the server got %d keys and %d colors, one of them %s", keys, len(theme.Palette), theme.Palette[171])
	}
}

// strip removes the answers that are not part of a paste.
func strip(s string) string {
	var out strings.Builder
	for s != "" {
		before, paste, ok := strings.Cut(s, pasteStart)
		out.WriteString(paletteToken.ReplaceAllString(before, ""))
		if !ok {
			break
		}
		text, after, _ := strings.Cut(paste, pasteEnd)
		out.WriteString(pasteStart + text + pasteEnd)
		s = after
	}
	return out.String()
}

// Wherever the reads part the input, everything but the answers is there in
// its order, and each answer is taken once.
func TestInputKeepsAllButTheAnswers(t *testing.T) {
	const (
		one   = "\x1b]4;1;rgb:1111/2222/3333\a"
		two   = "\x1b]4;2;#aabbcc\x1b\\"
		three = "\x1b]4;3;rgb:11/22/33\x1b\\"
		other = "\x1b]11;rgb:ffff/ffff/ffff\x1b\\"
	)
	for name, tt := range map[string]struct {
		in   string
		want []tea.Msg
	}{
		"keys":       {"x" + one + two + three + "y\x1b[A", []tea.Msg{uv.UnknownOscEvent(one), uv.UnknownOscEvent(two), uv.UnknownOscEvent(three)}},
		"others":     {one + two + other + "\x1b]52;c;YQ==\a" + three + one, []tea.Msg{uv.UnknownOscEvent(one), uv.UnknownOscEvent(two), uv.UnknownOscEvent(three), uv.UnknownOscEvent(one)}},
		"escape":     {"\x1b" + one + two + "a", []tea.Msg{uv.UnknownOscEvent(one), uv.UnknownOscEvent(two)}},
		"paste":      {one + pasteStart + "a" + one + two + "b" + pasteEnd + three + two + "c", []tea.Msg{uv.UnknownOscEvent(one), uv.UnknownOscEvent(three), uv.UnknownOscEvent(two)}},
		"unfinished": {one + "\x1b]4;2;rgb:11" + three + two + "\x1b]4;7;rgb:12", []tea.Msg{uv.UnknownOscEvent(one), uv.UnknownOscEvent(three), uv.UnknownOscEvent(two)}},
		"no color":   {one + "\x1b]4;1;?\a\x1b]4;x\a", []tea.Msg{uv.UnknownOscEvent(one)}},
	} {
		t.Run(name, func(t *testing.T) {
			for i := range len(tt.in) + 1 {
				for j := i; j <= len(tt.in); j++ {
					p := &paletteInput{}
					var got string
					for _, chunk := range []string{tt.in[:i], tt.in[i:j], tt.in[j:]} {
						rest, _ := p.filter([]byte(chunk))
						got += string(rest)
					}
					if strip(got) != strip(tt.in) || !slices.Equal(p.take(), tt.want) {
						t.Fatalf("parted at %d and %d: %q", i, j, got)
					}
				}
			}
		})
	}
}

func TestInputHoldsNothingBack(t *testing.T) {
	p := &paletteInput{}
	for _, chunk := range []string{"\x1b", "\x1b]", "\x1b]4;1;rgb:11", "\x1b[20", "0~", "\x1b]4;1;#112233\a"} {
		if rest, _ := p.filter([]byte(chunk)); string(rest) != chunk {
			t.Errorf("%q became %q", chunk, rest)
		}
	}
}

// What Bubble Tea makes of the input must not change where answers are gone.
func TestInputWithoutAnswersReadsTheSame(t *testing.T) {
	const one, two = "\x1b]4;1;#112233\a", "\x1b]4;2;#112233\x1b\\"
	read := func(s string) (out []uv.Event) {
		var decoder uv.EventDecoder
		for b := []byte(s); len(b) > 0; {
			n, event := decoder.Decode(b)
			if _, answer := event.(uv.UnknownOscEvent); !answer {
				out = append(out, event)
			}
			b = b[n:]
		}
		return out
	}
	for _, before := range []string{"", "\x1b", "\x1b[", "\x1b[1;5", "\x1bO", "\x1bP", "\x1b]", "\x1b]4;3;rgb:11", "\x1b]11;rgb:ff", "é"} {
		for _, answers := range []string{one + one, two + two, one + two + one} {
			whole := before + answers + "b\x1b[A"
			rest, _ := (&paletteInput{}).filter([]byte(whole))
			if len(rest) == len(whole) {
				t.Errorf("%q: nothing was taken", before)
			}
			if got, want := read(string(rest)), read(whole); !slices.EqualFunc(got, want, func(a, b uv.Event) bool { return fmt.Sprint(a) == fmt.Sprint(b) }) {
				t.Errorf("%q reads as %q, want %q", whole, got, want)
			}
		}
	}
}

// The gathered answers overtake the rest of a stalled one, which must still not
// reach the program as keys.
func TestGatheredAnswersKeepTheRestOfACutOne(t *testing.T) {
	f := start(t, wide, 30, nil)
	f.model.colors.report.apart = true
	p := &paletteInput{File: os.Stdin}
	f.arrive("\x1b]4;1;rgb:11")
	p.filter([]byte("\x1b]4;1;rgb:11"))
	rest, _ := p.filter([]byte("/22/33\a\x1b]4;2;#445566\a"))
	f.send(paletteMsg{p})
	f.arrive(string(rest))
	f.send(paletteDueMsg{})
	f.clock.advance(time.Millisecond)
	f.want(`client.theme {"palette":{"1":"#112233","2":"#445566"}}`)
}
