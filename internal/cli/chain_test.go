package cli

import (
	"os"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// shellMark is a command whose output names the shell's process.
func shellMark(n int) string {
	pid := "$$"
	if runtime.GOOS == "windows" {
		pid = "$PID"
	}
	return `echo "mark-` + strconv.Itoa(n) + ` pid=` + pid + `="` + "\r"
}

// The whole chain: the built program starts a session, splits, detaches and
// attaches again. Stopping the session leaves no process behind.
func TestAttachSplitDetachAttach(t *testing.T) {
	l := newHome(t)
	if err := os.RemoveAll(l.State()); err != nil { // nobody has used it yet
		t.Fatal(err)
	}
	first := openSession(t, 100, 30)
	first.waitText("Welcome to Qatlas Crew")
	first.send("\r")
	first.wait("the first prompt", func(s string) bool { return strings.TrimSpace(s) != "" })
	first.send(shellMark(1))
	first.wait("the first shell", func(s string) bool { return mark(1).MatchString(s) })
	first.send("\x02sr\r")
	first.waitText("│ ❯ 2 ") // the row of the second group
	first.send(shellMark(2))
	first.wait("the second shell", func(s string) bool { return mark(2).MatchString(s) })
	server := serverPID(t, l, "default")
	first.detach()

	second := openSession(t, 100, 30)
	var pids []int
	second.wait("both panes as before", func(s string) bool {
		one, two := mark(1).FindStringSubmatch(s), mark(2).FindStringSubmatch(s)
		if one == nil || two == nil || strings.Contains(s, "Welcome to") {
			return false
		}
		a, _ := strconv.Atoi(one[1])
		b, _ := strconv.Atoi(two[1])
		pids = []int{a, b}
		return true
	})
	if got := serverPID(t, l, "default"); got != server {
		t.Errorf("the server is %d, not %d", got, server)
	}
	second.detach()
	qcrew(t, 0, "stop")
	for _, pid := range append(pids, server) {
		waitGone(t, pid)
	}
}

func mark(n int) *regexp.Regexp {
	return regexp.MustCompile(`mark-` + strconv.Itoa(n) + ` pid=(\d+)=`)
}

// Fifteen panes, one of them writing without end: the time from a key to its
// echo on the screen.
func TestLatencyWithManyPanes(t *testing.T) {
	const (
		panes = 15
		// The first keys share the client with the terminal's answers about
		// itself, each of which can cost a frame, so they do not count.
		early = 5
		// Of 20 keys, the p95 would be the slowest one.
		few  = 40
		keys = 200
		// Far above what a busy machine needs: this test reports the time and
		// only catches a session that no longer keeps up.
		limit = 5 * time.Second
	)
	l := newHome(t)
	startSession(t, l, "default")
	ids := grid(t, connect(t, l, "default"), 3, panes/3)
	o := openSession(t, 200, 60)
	o.waitText("echo up")
	o.wait("the flood", func(s string) bool { return strings.Contains(s, "flood ") })

	var times []time.Duration
	var start time.Time
	for n := 1; len(times) < keys && (len(times) < few || time.Since(start) < 3*time.Second); n++ {
		sent := time.Now()
		o.send("a")
		o.waitText("key " + strconv.Itoa(n) + ".")
		if n > early {
			times = append(times, time.Since(sent))
		} else {
			start = time.Now()
		}
	}
	slices.Sort(times)
	median, p95 := times[len(times)/2], times[len(times)*95/100]
	t.Logf("key to screen with %d panes, one flooding: median %v, p95 %v, slowest %v (%d keys)",
		len(ids), median, p95, times[len(times)-1], len(times))
	if p95 > limit {
		t.Errorf("p95 is %v, more than %v", p95, limit)
	}
	o.detach()
	qcrew(t, 0, "stop")
	testutil.WaitFor(t, deadline, "the end of the session", func() bool {
		s, err := session.List(l)
		return err == nil && !slices.ContainsFunc(s, func(i session.Info) bool { return i.Running })
	})
}

// grid makes rows of panes. The first runs playEcho, the second playFlood, the
// others only wait.
func grid(t *testing.T, conn *proto.Conn, rows, cols int) []state.ID {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program := func(name string) api.Launch { return api.Launch{Command: []string{exe, name}} }
	var first api.Created
	create := api.SpaceCreate{Launch: program("test-echo")}
	if err := call(conn, api.MethodSpaceCreate, create, &first); err != nil {
		t.Fatal(err)
	}
	split := func(of state.ID, direction string, share float64, name string) state.ID {
		var made api.Created
		p := api.PaneSplit{Pane: of, Direction: direction, Ratio: share, Launch: program(name)}
		if err := call(conn, api.MethodPaneSplit, p, &made); err != nil {
			t.Fatal(err)
		}
		return made.Pane
	}
	column := []state.ID{first.Pane}
	for r := rows - 1; r > 0; r-- {
		column = append(column, split(column[len(column)-1], api.Down, float64(r)/float64(r+1), "test-echo"))
	}
	ids := slices.Clone(column)
	flood := "test-flood"
	for _, id := range column {
		for c := cols - 1; c > 0; c-- {
			id = split(id, api.Right, float64(c)/float64(c+1), flood)
			ids = append(ids, id)
			flood = "test-echo"
		}
	}
	return ids
}
