package holder

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
)

// dialogStep sends frames to the host and expects a number of answers.
type dialogStep struct {
	before  func() // what the program does first
	send    []frame
	answers int
}

func control(m *message) frame { return frame{message: m} }

// dialogLine renders a frame: who sends it, the header in hex and the payload.
func dialogLine(who string, t frameType, payload []byte) string {
	text := string(payload)
	if t != frameControl {
		text = strconv.Quote(text)
	}
	return fmt.Sprintf("%s %08x%02x %s", who, len(payload), byte(t), text)
}

// parseDialogLine is the reverse of dialogLine.
func parseDialogLine(line string) ([]byte, error) {
	part := strings.SplitN(line, " ", 3)
	if len(part) != 3 || len(part[1]) != 2*headerLen {
		return nil, errors.New("not a frame")
	}
	b, err := hex.DecodeString(part[1])
	if err != nil {
		return nil, err
	}
	if frameType(b[4]) == frameControl {
		return append(b, part[2]...), nil
	}
	text, err := strconv.Unquote(part[2])
	return append(b, text...), err
}

// dialog is a list of connections that covers every message.
func dialog(f *fakes) [][]dialogStep {
	hello := dialogStep{send: []frame{control(&message{Op: "hello", Version: 1, MinVersion: 1, Program: "0.1.0"})}, answers: 1}
	ask := func(m *message) dialogStep { return dialogStep{send: []frame{control(m)}, answers: 1} }
	prints := func(s string) dialogStep {
		return dialogStep{before: func() { f.term("sh").print(s) }, answers: 1}
	}
	return [][]dialogStep{
		{{send: []frame{control(&message{Op: "hello", Version: 9, MinVersion: 8, Program: "9.0.0"})}, answers: 1}},
		{
			hello,
			ask(&message{Op: "list", ID: 1}),
			ask(&message{Op: "start", ID: 2, Key: "p1", Launch: &wireLaunch{
				Command: []string{"sh", "-c", "x"}, Dir: "/work", Env: []string{"A=1"}, Size: wireSize{Cols: 80, Rows: 24}, Version: "0.1.0",
			}}),
			prints("one\r\n"),
			{send: []frame{{t: frameInput, payload: []byte("hi\r")}}, answers: 1},
			ask(&message{Op: "dir", ID: 3}),
			ask(&message{Op: "foreground", ID: 4}),
			ask(&message{Op: "job", ID: 5}),
			{send: []frame{control(&message{Op: "ack", Pos: 5})}},
			{send: []frame{
				{t: frameState, payload: []byte("\x1b[H")},
				control(&message{Op: "checkpoint", ID: 6, Pos: 5, Size: &wireSize{Cols: 80, Rows: 24}}),
			}, answers: 1},
			prints("two"),
			ask(&message{Op: "resize", ID: 7, Size: &wireSize{Cols: 100, Rows: 30}}),
			prints("three"),
			ask(&message{Op: "resize", ID: 8, Size: &wireSize{Cols: 0, Rows: 0}}),
			ask(&message{Op: "unheard-of", ID: 9}),
			ask(&message{Op: "place", ID: 10, Process: pty.ProcessID{PID: 7, Start: 1}}),
		},
		{
			hello,
			ask(&message{Op: "attach", ID: 1, Key: "p2"}),
			ask(&message{Op: "start", ID: 9, Key: "p1", Launch: &wireLaunch{}}),
			{send: []frame{control(&message{Op: "attach", ID: 2, Key: "p1"})}, answers: 6},
			ask(&message{Op: "confirm", ID: 3}),
			{before: func() { f.term("sh").exit(pty.Result{ExitCode: 7}) }, answers: 1},
			{before: func() { f.term("sh").out.Close() }, answers: 1},
			ask(&message{Op: "list", ID: 4}),
			ask(&message{Op: "kill", ID: 5}),
			ask(&message{Op: "stop", ID: 6}),
		},
	}
}

// recording compares lines with the example file, or collects them for it.
type recording struct {
	t      *testing.T
	update bool
	file   []string
	lines  []string
}

// add returns the frame of the line.
func (r *recording) add(line string) []byte {
	r.t.Helper()
	if n := len(r.lines); !r.update && (n >= len(r.file) || r.file[n] != line) {
		r.t.Fatalf("line %d differs from the file:\nnow:  %s\nfile: %q", n+1, line, r.file[min(n, len(r.file)):min(n+1, len(r.file))])
	}
	r.lines = append(r.lines, line)
	b, _ := parseDialogLine(line)
	return b
}

func (r *recording) play(c *conn, s dialogStep) {
	r.t.Helper()
	if s.before != nil {
		s.before()
	}
	for _, f := range s.send {
		if f.message != nil {
			f.t = frameControl
			f.payload, _ = json.Marshal(f.message)
		}
		if _, err := c.rw.Write(r.add(dialogLine("client", f.t, f.payload))); err != nil {
			r.t.Fatal(err)
		}
	}
	for range s.answers {
		got := make(chan string, 1)
		go func() {
			t, b, err := c.read(maxFrame)
			if err != nil {
				got <- err.Error()
				return
			}
			got <- dialogLine("host", t, b)
		}()
		r.add(waitCh(r.t, got, "an answer"))
	}
}

// The recorded client gets the recorded answers from this host. So a client
// of another version finds what it knows.
func TestRecordedDialog(t *testing.T) {
	path := filepath.Join("testdata", "dialog.txt")
	r := &recording{t: t, update: os.Getenv("QCREW_SNAP_UPDATE") == "1"}
	if !r.update {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		r.file = strings.Split(strings.TrimSpace(string(b)), "\n")
	}
	f := &fakes{}
	addr, _ := startHost(t, HostOptions{Starter: f, Version: "0.2.0"})
	for i, steps := range dialog(f) {
		r.add(fmt.Sprintf("# connection %d", i+1))
		rw, err := proto.Dial(addr)
		if err != nil {
			t.Fatal(err)
		}
		c := &conn{rw: rw}
		t.Cleanup(c.close)
		for _, s := range steps {
			r.play(c, s)
		}
	}
	if r.update {
		if err := os.WriteFile(path, []byte(strings.Join(r.lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	} else if len(r.lines) != len(r.file) {
		t.Errorf("the file has %d lines, the dialog %d", len(r.file), len(r.lines))
	}
}

// Fields a later version adds do not disturb this one.
func TestUnknownFieldsAreIgnored(t *testing.T) {
	addr, _ := startHost(t, HostOptions{Starter: &fakes{}})
	rw, err := proto.Dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	c := &conn{rw: rw}
	defer c.close()
	for _, m := range []string{
		`{"op":"hello","version":2,"min_version":1,"program":"9.0.0","future":{"a":[1]}}`,
		`{"op":"future"}`,
		`{"op":"list","id":1,"future":true}`,
	} {
		if err := c.write(frameControl, []byte(m)); err != nil {
			t.Fatal(err)
		}
	}
	if m, err := c.readHello("welcome"); err != nil || m.Error != nil || m.Version != 1 {
		t.Fatalf("welcome %+v, %v", m, err)
	}
	if m, err := c.readHello("reply"); err != nil || m.ID != 1 || m.Error != nil {
		t.Fatalf("reply %+v, %v", m, err)
	}
}

func TestVersionMismatch(t *testing.T) {
	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() { // a host of the future
		for _, answer := range []string{
			`{"op":"welcome","version":9,"min_version":8,"error":{"code":"version","message":"too old"}}`,
			`{"op":"welcome","version":9,"min_version":8}`,
		} {
			rw, err := l.Accept()
			if err != nil {
				return
			}
			c := &conn{rw: rw}
			_, _, _ = c.read(helloLimit)
			_ = c.write(frameControl, []byte(answer))
		}
	}()
	for range 2 {
		if _, err := Connect(addr, "test"); !errors.Is(err, ErrVersion) {
			t.Errorf("Connect: %v", err)
		}
	}
}
