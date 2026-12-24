package ui

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

// written collects the output of a program and tells of each write.
type written struct {
	mu    sync.Mutex
	all   bytes.Buffer
	wrote chan struct{}
}

func (w *written) Write(p []byte) (int, error) {
	w.mu.Lock()
	w.all.Write(p)
	w.mu.Unlock()
	select {
	case w.wrote <- struct{}{}:
	default:
	}
	return len(p), nil
}

func (w *written) bytes() []byte {
	w.mu.Lock()
	defer w.mu.Unlock()
	return bytes.Clone(w.all.Bytes())
}

// wantScreen waits until the screen of a terminal fed with the output has rows
// and the cursor at at.
func (w *written) wantScreen(t *testing.T, step string, rows []string, at hostPlace) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		got, c := w.screen(t, len(rows))
		if got == strings.Join(rows, "\n") && c.X == at.x && c.Y == at.y && c.Visible == at.visible {
			return
		}
		select {
		case <-w.wrote:
		case <-deadline:
			t.Fatalf("%s: rows %q, cursor %+v, want %q and %+v", step, got, c, rows, at)
		}
	}
}

// screen is the first rows of such a terminal and its cursor. The terminal is
// not in raw mode, which the renderer assumes for a buffer.
func (w *written) screen(t *testing.T, rows int) (string, vt.Cursor) {
	t.Helper()
	e, err := vt.New(30, 5)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.Write(bytes.ReplaceAll(w.bytes(), []byte("\n"), []byte("\r\n")))
	s, err := e.Screen()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, line := range s.Lines[:rows] {
		var text strings.Builder
		for _, c := range line {
			if c.Text == "" {
				text.WriteByte(' ')
			}
			text.WriteString(c.Text)
		}
		got = append(got, strings.TrimRight(text.String(), " "))
	}
	return strings.Join(got, "\n"), s.Cursor
}

type frame struct {
	content string
	at      hostPlace
}

type frames struct {
	out     *cursorOutput
	content string
}

func (f *frames) Init() tea.Cmd  { return nil }
func (f *frames) View() tea.View { v := tea.NewView(f.content); v.AltScreen = true; return v }

func (f *frames) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if next, ok := msg.(frame); ok {
		f.out.park(&next.at, next.content != f.content)
		f.content = next.content
	}
	return f, nil
}

// The renderer of Bubble Tea moves the cursor from where it believes it is, so
// parking must not disturb it from one frame to the next.
func TestCursorStaysAcrossFrames(t *testing.T) {
	w := &written{wrote: make(chan struct{}, 1)}
	out := newCursorOutput(nil, w, false)
	p := tea.NewProgram(&frames{out: out}, tea.WithInput(nil), tea.WithOutput(out), tea.WithWindowSize(30, 5),
		tea.WithColorProfile(colorprofile.TrueColor), tea.WithoutSignalHandler())
	done := make(chan error, 1)
	go func() {
		_, err := p.Run()
		done <- err
	}()
	defer func() {
		p.Kill()
		<-done
	}()

	for _, step := range []struct {
		name string
		frame
	}{
		{"first frame", frame{"alpha\nbeta", hostPlace{x: 7, y: 3, visible: true}}},
		{"second frame", frame{"alpha\nbetamax\ngamma", hostPlace{x: 2, y: 0, visible: true}}},
		{"cursor alone", frame{"alpha\nbetamax\ngamma", hostPlace{x: 9, y: 4, visible: true}}},
		{"hidden alone", frame{"alpha\nbetamax\ngamma", hostPlace{x: 1, y: 1}}},
		{"frame after it", frame{"alpha\nbetaray\ngammas", hostPlace{x: 4, y: 2, visible: true}}},
	} {
		p.Send(step.frame)
		w.wantScreen(t, step.name, strings.Split(step.content, "\n"), step.at)
	}
}
