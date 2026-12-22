//go:build !windows

// A Windows console redraws what a program writes, so the recordings would not
// arrive as they were made.

package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

// agentPane is one of the two recorded programs.
type agentPane struct {
	recording string
	shows     string // text on its recorded screen
	log       string
	left      int // column of its first cell on the screen
}

func (p *agentPane) input(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(p.log)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

func (p *agentPane) waitInput(t *testing.T, want string) {
	t.Helper()
	testutil.WaitFor(t, deadline, fmt.Sprintf("%q in %s: %q", want, p.recording, p.input(t)), func() bool {
		return strings.Contains(p.input(t), want)
	})
}

// compare checks that the pane on the screen shows what a terminal of its size
// shows after the recording.
func (p *agentPane) compare(t *testing.T, o *outer) {
	t.Helper()
	var size [2]int
	testutil.WaitFor(t, deadline, "the replay of "+p.recording, func() bool {
		b, err := os.ReadFile(p.log + ".size")
		return err == nil && json.Unmarshal(b, &size) == nil
	})
	emu, err := vt.New(uint16(size[0]), uint16(size[1]))
	if err != nil {
		t.Fatal(err)
	}
	defer emu.Close()
	b, err := os.ReadFile(filepath.Join("testdata", p.recording))
	if err != nil {
		t.Fatal(err)
	}
	emu.Write(b)
	want := screenLines(t, emu)
	if !strings.Contains(strings.Join(want, "\n"), p.shows) {
		t.Fatalf("%s does not show %q", p.recording, p.shows)
	}
	var got []string
	o.wait("the picture of "+p.recording, func(string) bool {
		got = got[:0]
		for y, line := range o.lines()[2 : 2+len(want)] {
			cells := []rune(line) // the recordings have no wide characters
			got = append(got, string(cells[p.left:p.left+len([]rune(want[y]))]))
		}
		return strings.Join(got, "\n") == strings.Join(want, "\n")
	})
}

// startAgents starts the recorded programs in two panes side by side.
func startAgents(t *testing.T, conn *proto.Conn) (agents []*agentPane, made [2]api.Created) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := shortDir(t)
	// Columns 26 and 76 hold the left borders of the frames, beside the sidebar.
	agents = []*agentPane{
		{recording: "claude-code.vt", shows: "Claude Code", left: 27},
		{recording: "codex.vt", shows: "Codex", left: 77},
	}
	launch := func(p *agentPane) api.Launch {
		p.log = filepath.Join(dir, p.recording+".input")
		data, err := filepath.Abs(filepath.Join("testdata", p.recording))
		if err != nil {
			t.Fatal(err)
		}
		return api.Launch{Command: []string{exe, "test-replay", data, p.log}}
	}
	if err := call(conn, api.MethodSpaceCreate, api.SpaceCreate{Launch: launch(agents[0])}, &made[0]); err != nil {
		t.Fatal(err)
	}
	split := api.PaneSplit{Pane: made[0].Pane, Direction: api.Right, Launch: launch(agents[1])}
	if err := call(conn, api.MethodPaneSplit, split, &made[1]); err != nil {
		t.Fatal(err)
	}
	return agents, made
}

// Claude Code and Codex in panes side by side: both pictures arrive, keys and
// pastes reach each in the encoding it asked for, and output does not move the
// focus.
func TestRecordedAgentsInSplitPanes(t *testing.T) {
	l := newHome(t)
	startSession(t, l, "default")
	conn := connect(t, l, "default")
	agents, made := startAgents(t, conn)
	left, right := made[0], made[1]
	o := openSession(t, 126, 30)
	o.waitText("┐┌")
	send := func(c *proto.Conn, pane api.Created, b string) {
		t.Helper()
		if err := call(c, api.MethodPaneInput, api.PaneInput{Pane: pane.Pane, Data: []byte(b)}, nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range agents { // before that the terminal would echo the input
		testutil.WaitFor(t, deadline, p.recording+" to read keys", func() bool {
			_, err := os.Stat(p.log)
			return err == nil
		})
	}
	send(conn, left, "g")
	send(conn, right, "g")
	for _, p := range agents {
		p.compare(t, o)
	}

	// The client is focused on the left pane. Both programs asked for the kitty
	// keyboard protocol and bracketed paste.
	const shiftEnter, ctrlC, paste = "\x1b[13;2u", "\x1b[99;5u", "\x1b[200~two lines\x1b[201~"
	type_ := func(p *agentPane) {
		t.Helper()
		o.send("\x1b[13;2u\x1b[99;5u\x1b[200~two lines\x1b[201~")
		for _, want := range []string{shiftEnter, ctrlC, paste} {
			p.waitInput(t, want)
		}
	}
	type_(agents[0])

	// The other program, without the focus, rings, sets a title and writes.
	send(conn, right, "!")
	o.waitText("shout-done")
	o.send("q")
	agents[0].waitInput(t, "q")
	if in := agents[1].input(t); strings.Contains(in, "q") || strings.Contains(in, shiftEnter) {
		t.Errorf("input reached the pane without the focus: %q", in)
	}

	o.send("\x1b[<0;86;10M\x1b[<0;86;10m") // a click into the right pane
	type_(agents[1])
	o.detach()
	qcrew(t, 0, "stop")
}
