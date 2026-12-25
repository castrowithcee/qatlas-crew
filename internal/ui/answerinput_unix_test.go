//go:build !windows

package ui

import (
	"context"
	"io"
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	cpty "github.com/creack/pty"
)

// keyLog notes the keys until "q".
type keyLog struct{ keys []string }

func (k *keyLog) Init() tea.Cmd  { return nil }
func (k *keyLog) View() tea.View { return tea.NewView("") }

func (k *keyLog) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if msg, ok := msg.(tea.KeyPressMsg); ok {
		if msg.String() == "q" {
			return k, tea.Quit
		}
		k.keys = append(k.keys, msg.String())
	}
	return k, nil
}

// The whole way from a terminal to the program, with real pauses: the reader of
// Bubble Tea gives up on a sequence after 50 ms.
func TestSlowAnswersReachNoProgram(t *testing.T) {
	outer, inner, err := cpty.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer outer.Close()
	defer inner.Close()
	asked := &queries{}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	log := &keyLog{}
	p := tea.NewProgram(log, append(programOptions(), tea.WithContext(ctx), tea.WithOutput(io.Discard),
		tea.WithInput(&paletteInput{File: inner, hold: newAnswerHold(asked), send: func(tea.Msg) {}}),
		tea.WithWindowSize(wide, 30))...)
	written := make(chan error, 1)
	go func() {
		write := func(s string, pause time.Duration) {
			if _, err := outer.WriteString(s); err != nil {
				written <- err
			}
			time.Sleep(pause) // the pause of a slow connection, not a wait for a result
		}
		for i, name := range []string{"background", "window cells", "synchronized", "version", "kitty graphics"} {
			tt := splitAnswers[name]
			asked.sent([]byte(tt.query), time.Now())
			pause := []time.Duration{60 * time.Millisecond, 500 * time.Millisecond}[i%2]
			write("a"+tt.answer[:1], pause)
			write(tt.answer[1:3], pause)
			write(tt.answer[3:len(tt.answer)-1], pause)
			write(tt.answer[len(tt.answer)-1:]+"b", 0)
		}
		asked.sent([]byte("\x1b]11;?\a"), time.Now())
		write("\x1b", escWait+200*time.Millisecond)
		write("q", 0)
		close(written)
	}()
	if _, err := p.Run(); err != nil {
		t.Fatal(err)
	}
	if err := <-written; err != nil {
		t.Fatal(err)
	}
	want := append(slices.Repeat([]string{"a", "b"}, 5), "esc")
	if !slices.Equal(log.keys, want) {
		t.Errorf("got %q, want %q", log.keys, want)
	}
}
