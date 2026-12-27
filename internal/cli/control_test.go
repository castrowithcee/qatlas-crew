package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// playAnswer reports to the tracker and answers every line of input with it. A
// line that is an agent status it also reports, as an agent does.
func playAnswer(tracker string) error {
	conn, err := proto.Dial(tracker)
	if err != nil {
		return err
	}
	defer conn.Close()
	time.AfterFunc(lifetime, func() { os.Exit(1) })
	if err := json.NewEncoder(conn).Encode(report{}); err != nil {
		return err
	}
	fmt.Println("echo ready")
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		line := strings.TrimRight(in.Text(), "\r")
		if slices.Contains([]string{"working", "blocked", "clear"}, line) {
			fmt.Printf("\x1b]7501;state=%s:app=claude-code\x1b\\", line)
		}
		fmt.Println("got: " + line)
	}
	return nil
}

// ctl runs a control command and returns what it wrote.
func ctl(t *testing.T, stdin string, wantCode int, args ...string) (stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	if code := RunControl(args, strings.NewReader(stdin), &out, &errb); code != wantCode {
		t.Fatalf("qcrew %q = %d, want %d: %s%s", args, code, wantCode, out.String(), errb.String())
	}
	return out.String(), errb.String()
}

var objectID = regexp.MustCompile(`^(sp|tb|pn)_[0-9a-z]+$`)

// normal replaces what differs between runs and systems; ids numbers the IDs
// as they appear.
func normal(ids map[string]string, key string, v any) any {
	switch x := v.(type) {
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(x)) { // the order numbers the IDs
			x[k] = normal(ids, k, x[k])
		}
	case []any:
		for i, e := range x {
			x[i] = normal(ids, key, e)
		}
	case string:
		switch {
		case objectID.MatchString(x):
			if ids[x] == "" {
				ids[x] = x[:2] + "#" + strconv.Itoa(len(ids)+1)
			}
			return ids[x]
		case (key == "title" || key == "dir") && x != "":
			return "<" + key + ">"
		}
	case float64:
		if key == "seq" || key == "position" {
			return "<n>"
		}
	}
	return v
}

// golden compares JSON with a file in testdata. QCREW_SNAP_UPDATE rewrites the
// file.
func golden(t *testing.T, name string, docs ...string) {
	t.Helper()
	ids := map[string]string{}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	for _, doc := range docs {
		var v any
		if err := json.Unmarshal([]byte(doc), &v); err != nil {
			t.Fatalf("%s: %v: %s", name, err, doc)
		}
		if err := enc.Encode(normal(ids, "", v)); err != nil {
			t.Fatal(err)
		}
	}
	compare(t, name, out.String())
}

func compare(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if os.Getenv("QCREW_SNAP_UPDATE") != "" {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("%s differs, see 'just snap-update':\n%s", name, got)
	}
}

// startAnswering starts the session with a space whose pane runs playAnswer, and
// returns the IDs. The session ends with the test, and its program with it.
func startAnswering(t *testing.T, name string) (l store.Layout, created map[string]string, output string) {
	t.Helper()
	l = newHome(t)
	for _, v := range []string{envSession, envPane} {
		t.Setenv(v, "")
	}
	tr := track(t)
	startSession(t, l, name)
	t.Cleanup(func() {
		qcrew(t, 0, "stop", name)
		tr.waitLive(t, 0)
	})
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	output, _ = ctl(t, "", 0, "space", "create", "--session", name, "--name", "main", "--output", "json",
		"--", exe, "test-answer", tr.addr)
	if err := json.Unmarshal([]byte(output), &created); err != nil {
		t.Fatal(err)
	}
	tr.waitLive(t, 1)
	return l, created, output
}

func TestControlSendWaitRead(t *testing.T) {
	_, ids, _ := startAnswering(t, "default")
	pane := ids["pane"]
	ctl(t, "", 0, "pane", "wait", "w1:p1", "--text", "echo ready", "--timeout", "60s")

	// Sending and waiting are two commands, nothing in between gets lost.
	ctl(t, "", 0, "pane", "send", "w1:p1", "one", "--enter")
	out, _ := ctl(t, "", 0, "pane", "wait", pane, "--regex", "got: o.e", "--timeout", "60s")
	if !strings.Contains(out, "got: one") {
		t.Errorf("wait printed %q", out)
	}
	ctl(t, "two\u202e\r", 0, "pane", "send", "w1:p1")
	out, _ = ctl(t, "", 0, "pane", "wait", "w1:p1", "--text", "got: two", "--timeout", "60s")
	if strings.ContainsRune(out, '\u202e') || !strings.Contains(out, `got: two\u202e`) {
		t.Errorf("wait printed %q", out)
	}
	out, _ = ctl(t, "", 0, "pane", "read", "w1:p1")
	if !strings.Contains(out, "got: one\n") || strings.ContainsRune(out, '\u202e') {
		t.Errorf("read printed %q", out)
	}
	out, _ = ctl(t, "", 0, "pane", "read", "w1:p1", "--lines", "1", "--output", "json")
	if !strings.Contains(out, `"text":"got: two`) {
		t.Errorf("read printed %q", out)
	}
	out, _ = ctl(t, "", 0, "pane", "wait", "w1:p1", "--text", "got: one", "--after", "0", "--output", "json")
	golden(t, "pane-wait.json", out)

	ctl(t, "", ExitTimeout, "pane", "wait", "w1:p1", "--text", "never", "--timeout", "1ms")
	ctl(t, "", 2, "pane", "wait", "w1:p1")
	ctl(t, "", 2, "pane", "wait", "w1:p1", "--text", "a", "--regex", "b")
	ctl(t, "", 2, "pane", "read", "w1:p1", "--source", "all")
	ctl(t, "", 1, "pane", "read", "w1:p9")
	ctl(t, "", 1, "pane", "wait", "w1", "--text", "a") // a space

	// The program ends at the end of its input, while a command waits.
	ended := make(chan int)
	go func() {
		var sink bytes.Buffer
		ended <- RunControl([]string{"pane", "wait", pane, "--text", "never"}, strings.NewReader(""), &sink, &sink)
	}()
	ctl(t, "", 0, "pane", "close", pane)
	if code := <-ended; code != ExitPaneEnded && code != 1 { // 1 if the pane was gone first
		t.Errorf("wait on a closed pane = %d", code)
	}
}

func TestControlCommandsAndTargets(t *testing.T) {
	_, ids, created := startAnswering(t, "work")
	ctl(t, "", 1, "pane", "list") // the default session does not run
	t.Setenv(envSession, "work")
	golden(t, "created.json", created)

	ctl(t, "", 2, "pane", "split", "w1:p1")
	ctl(t, "", 2, "pane", "split", "w1:p1", "--direction", "sideways")
	ctl(t, "", 2, "pane", "split", "--direction", "right") // not in a pane
	ctl(t, "", 2, "pane", "close")
	ctl(t, "", 2, "tab", "close")
	ctl(t, "", 2, "space", "close")

	t.Setenv(envPane, ids["pane"])
	ctl(t, "", 0, "pane", "split", "--direction", "down")
	ctl(t, "", 0, "tab", "create", "--name", "logs\u202eevil")
	ctl(t, "", 0, "space", "create", "--name", "other", "--dir", ".")
	ctl(t, "", 2, "space", "create", "oops")

	spaces, _ := ctl(t, "", 0, "space", "list", "--output", "json")
	golden(t, "space-list.json", spaces)
	tabs, _ := ctl(t, "", 0, "tab", "list", "--space", "w1", "--output", "json")
	golden(t, "tab-list.json", tabs)
	if !strings.ContainsRune(tabs, '\u202e') {
		t.Errorf("JSON changed the name: %s", tabs)
	}
	table, _ := ctl(t, "", 0, "tab", "list")
	if strings.ContainsRune(table, '\u202e') || !strings.Contains(table, `logs\u202eevil`) || !strings.Contains(table, "w1:t2") {
		t.Errorf("tab list: %q", table)
	}
	panes, _ := ctl(t, "", 0, "pane", "list", "--tab", "w1:t2", "--output", "json")
	if strings.Count(panes, `"short":"w1:p`) != 1 || !strings.Contains(panes, `"w1:p2"`) {
		t.Errorf("pane list: %s", panes)
	}

	// Without a view there is nothing to focus.
	if _, msg := ctl(t, "", 1, "pane", "focus", "w1:p2"); !strings.Contains(msg, "no client is attached") {
		t.Errorf("focus: %s", msg)
	}
	ctl(t, "", 0, "pane", "close", "w1:p2")
	ctl(t, "", 0, "tab", "close", "w1:t2")
	ctl(t, "", 0, "space", "close", "w2")
	out, _ := ctl(t, "", 0, "pane", "list", "--output", "json")
	golden(t, "pane-list.json", paneFields(t, out))
}

// paneFields leaves out what depends on how far a program has come.
func paneFields(t *testing.T, list string) string {
	t.Helper()
	var rows []map[string]any
	if err := json.Unmarshal([]byte(list), &rows); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		delete(r, "title")
		delete(r, "status")
		delete(r, "dir")
	}
	b, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestControlEvents(t *testing.T) {
	l, ids, _ := startAnswering(t, "default")
	read, write := io.Pipe()
	done := make(chan int)
	go func() {
		var errb bytes.Buffer
		code := RunControl([]string{"events", "--after", "0"}, strings.NewReader(""), write, &errb)
		write.Close()
		done <- code
	}()
	ctl(t, "", 0, "pane", "close", ids["pane"])
	limit := time.AfterFunc(deadline, func() { read.CloseWithError(fmt.Errorf("the events did not come")) })
	defer limit.Stop()
	var lines []string
	in := bufio.NewScanner(read)
	for in.Scan() {
		var e eventLine
		if err := json.Unmarshal(in.Bytes(), &e); err != nil {
			t.Fatal(err)
		}
		switch e.Event {
		case "space.created", "tab.created", "pane.created":
			lines = append(lines, in.Text())
		}
		if e.Event == "space.closed" {
			lines = append(lines, in.Text())
			break
		}
	}
	qcrew(t, 0, "stop")
	go func() { _, _ = io.Copy(io.Discard, read) }()
	if code := <-done; code != 0 {
		t.Errorf("events = %d", code)
	}
	golden(t, "events.json", lines...)

	// Events that are gone are told as a line of their own.
	startSession(t, l, "default") // the end of the test stops it again
	again, write := io.Pipe()
	var errb bytes.Buffer
	go func() {
		code := RunControl([]string{"events", "--after", "999999"}, strings.NewReader(""), write, &errb)
		write.Close()
		done <- code
	}()
	stuck := time.AfterFunc(deadline, func() { again.CloseWithError(fmt.Errorf("no line came")) })
	defer stuck.Stop()
	in = bufio.NewScanner(again)
	if !in.Scan() || !strings.Contains(in.Text(), `"event":"state.reset"`) {
		t.Errorf("got %q, want state.reset", in.Text())
	}
	go func() { _, _ = io.Copy(io.Discard, again) }()
	qcrew(t, 0, "stop")
	if code := <-done; code != 0 {
		t.Errorf("events = %d: %s", code, errb.String())
	}
	startSession(t, l, "default")
}

func TestControlWithoutSession(t *testing.T) {
	newHome(t)
	t.Setenv(envSession, "")
	for _, args := range [][]string{{"pane", "list"}, {"events"}, {"space", "create", "--session", "other"}} {
		if _, msg := ctl(t, "", 1, args...); !strings.Contains(msg, "is not running") {
			t.Errorf("%v: %s", args, msg)
		}
	}
	qcrew(t, 0, "list") // nothing was started
	ctl(t, "", 2, "pane", "nope")
}

func TestAPI(t *testing.T) {
	out, _ := ctl(t, "", 0, "api")
	compare(t, "api.json", out)
}

func TestVisible(t *testing.T) {
	got := visible("a\x1b[31m\u009b\n\t\u202e\u2028ü", "")
	if want := `a\x1b[31m\x9b\n\t\u202e\u2028ü`; got != want {
		t.Errorf("visible = %s, want %s", got, want)
	}
	if got := visible("a\nb\tc\r", "\n\t"); got != "a\nb\tc\\r" {
		t.Errorf("visible = %q", got)
	}
}
