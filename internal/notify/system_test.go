package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The tools of the system are imitated by this test program itself, started
// again under their name.
const (
	fakeLog  = "QCREW_FAKE_LOG"
	fakeMode = "QCREW_FAKE_MODE" // "name=mode,..."
)

type call struct {
	Args               []string
	Title, Body, Sound string
}

func TestMain(m *testing.M) {
	if log := os.Getenv(fakeLog); log != "" {
		os.Exit(fake(log))
	}
	os.Exit(m.Run())
}

func fake(log string) int {
	b, _ := json.Marshal(call{os.Args[1:], os.Getenv("QCREW_NOTIFY_TITLE"), os.Getenv("QCREW_NOTIFY_BODY"),
		os.Getenv("QCREW_SOUND_PATH")})
	f, err := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return 2
	}
	_, _ = f.Write(append(b, '\n'))
	_ = f.Close()
	for _, m := range strings.Split(os.Getenv(fakeMode), ",") {
		name, mode, _ := strings.Cut(m, "=")
		if name != os.Args[1] {
			continue
		}
		switch mode {
		case "fail":
			return 1
		case "old": // knows no actions
			if strings.Contains(strings.Join(os.Args, " "), "--action") {
				return 1
			}
		case "click":
			fmt.Println("default")
		case "hang":
			time.Sleep(time.Hour)
		}
	}
	return 0
}

type system struct {
	*System
	log string
}

func (s *system) calls(t *testing.T) (out []call) {
	t.Helper()
	b, err := os.ReadFile(s.log)
	if err != nil {
		return nil
	}
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		var c call
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			t.Fatal(err)
		}
		out = append(out, c)
	}
	return out
}

func newFake(t *testing.T, goos, modes string, env map[string]string, installed ...string) *system {
	t.Helper()
	s := &system{System: NewSystem(), log: filepath.Join(t.TempDir(), "calls")}
	s.goos = goos
	s.env = func(k string) string { return env[k] }
	s.look = func(name string) (string, error) {
		if slices.Contains(installed, name) {
			return name, nil
		}
		return "", exec.ErrNotFound
	}
	s.command = func(ctx context.Context, path string, args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, os.Args[0], append([]string{path}, args...)...)
		cmd.Env = append(os.Environ(), fakeLog+"="+s.log, fakeMode+"="+modes)
		return cmd
	}
	t.Cleanup(s.Close)
	return s
}

func wait(t *testing.T, ch <-chan Outcome) Outcome {
	t.Helper()
	select {
	case o := <-ch:
		return o
	case <-time.After(30 * time.Second):
		t.Fatal("no outcome")
		return Outcome{}
	}
}

var display = map[string]string{"DISPLAY": ":0"}

// hostile is what a space or agent could be named.
const hostile = "-e \"q\" 'r' $(touch x) `id` \x1b]0;t\a\u009c\u202e <b>&amp; \\033[1m"

func TestHostileTextStaysData(t *testing.T) {
	title, body := Message(hostile, hostile, Blocked)
	for _, s := range []string{title, body} {
		if strings.ContainsAny(s, "\x1b\a\u009c\u202e") || !strings.Contains(s, "$(touch x)") {
			t.Fatalf("not clean: %q", s)
		}
	}
	for _, term := range []string{"xterm-ghostty", "xterm-kitty"} {
		seq, ok := Sequence(func(k string) string { return map[string]string{"TERM": term}[k] }, title, body)
		parts := strings.Count(seq, "\x1b\\")
		if !ok || strings.Count(seq, "\x1b") != 2*parts || strings.ContainsAny(seq, "\a\u009c") {
			t.Errorf("%s: %q", term, seq)
		}
	}
}

func TestHostileTextToNotifySend(t *testing.T) {
	title, body := Message(hostile, hostile, Blocked)
	linux := newFake(t, "linux", "", display, "notify-send")
	wait(t, linux.Notify("p", title, body))
	args := linux.calls(t)[0].Args
	i := slices.Index(args, "--")
	if i < 0 || args[i+1] != title || strings.Contains(args[i+2], "<b>") || !strings.Contains(args[i+2], `\\033`) {
		t.Errorf("notify-send got %q", args)
	}
}

func TestHostileTextToMac(t *testing.T) {
	title, body := Message(hostile, hostile, Blocked)
	for _, tool := range []string{"terminal-notifier", "osascript"} {
		mac := newFake(t, "darwin", "", nil, tool)
		wait(t, mac.Notify("p", "-title", "[body]"))
		wait(t, mac.Notify("p", title, body))
		c := mac.calls(t)
		if tool == "osascript" {
			i := slices.Index(c[1].Args, "--")
			if !slices.Equal(c[1].Args[i+1:], []string{title, body}) || strings.Contains(strings.Join(c[1].Args[:i], " "), "touch") {
				t.Errorf("osascript got %q", c[1].Args)
			}
		} else if c[0].Args[2] != `\-title` || c[0].Args[4] != `\[body]` {
			t.Errorf("terminal-notifier got %q", c[0].Args)
		}
	}
}

func TestHostileTextToPowerShell(t *testing.T) {
	title, body := Message(hostile, hostile, Blocked)
	win := newFake(t, "windows", "", nil, "powershell.exe")
	wait(t, win.Notify("p", title, body))
	wait(t, win.Sound(Blocked, `C:\a $(x)'.wav`))
	for i, c := range win.calls(t) {
		if strings.Contains(strings.Join(c.Args, " "), "touch") || strings.Contains(strings.Join(c.Args, " "), "$(x)") {
			t.Errorf("text in the script: %q", c.Args)
		}
		if i == 0 && (c.Title != title || c.Body != body) || i == 1 && c.Sound != `C:\a $(x)'.wav` {
			t.Errorf("environment: %+v", c)
		}
	}
}

func TestNotifyOutcomes(t *testing.T) {
	tests := []struct {
		name, goos, modes string
		env               map[string]string
		installed         []string
		want              Outcome
		calls             int
	}{
		{"clicked", "linux", "notify-send=click", display, []string{"notify-send"}, Outcome{Clicked: true}, 1},
		{"old notify-send", "linux", "notify-send=old", display, []string{"notify-send"}, Outcome{}, 2},
		{"no daemon", "linux", "notify-send=fail", display, []string{"notify-send"}, Outcome{Missing: true}, 2},
		{"no tool", "linux", "", display, nil, Outcome{Missing: true}, 0},
		{"no display", "linux", "", nil, []string{"notify-send"}, Outcome{Missing: true}, 0},
		{"through ssh", "darwin", "", map[string]string{"SSH_TTY": "x"}, []string{"osascript"}, Outcome{Missing: true}, 0},
		{"mac fallback", "darwin", "terminal-notifier=fail", nil, []string{"terminal-notifier", "osascript"}, Outcome{}, 2},
		{"mac none", "darwin", "", nil, nil, Outcome{Missing: true}, 0},
		{"windows", "windows", "", nil, []string{"powershell.exe"}, Outcome{}, 1},
		{"windows fails", "windows", "powershell.exe=fail", nil, []string{"powershell.exe"}, Outcome{Missing: true}, 1},
	}
	for _, tt := range tests {
		s := newFake(t, tt.goos, tt.modes, tt.env, tt.installed...)
		if got := wait(t, s.Notify("p", "t", "b")); got != tt.want || len(s.calls(t)) != tt.calls {
			t.Errorf("%s: got %+v after %d calls", tt.name, got, len(s.calls(t)))
		}
	}
}

func TestWaitingNotificationEnds(t *testing.T) {
	s := newFake(t, "linux", "notify-send=hang", display, "notify-send")
	first := s.Notify("p", "t", "b")
	second := s.Notify("p", "t", "b")
	if got := wait(t, first); got != (Outcome{}) {
		t.Errorf("replaced: %+v", got)
	}
	s.Close() // returns only once the program is gone
	if got := wait(t, second); got != (Outcome{}) {
		t.Errorf("closed: %+v", got)
	}
	if got := wait(t, s.Notify("p", "t", "b")); got != (Outcome{}) {
		t.Errorf("after closing: %+v", got)
	}
}

func TestSound(t *testing.T) {
	tests := []struct {
		name, goos, modes, custom string
		installed                 []string
		want                      Outcome
		last                      string // the file of the last call
	}{
		{"system", "linux", "", "", []string{"paplay"}, Outcome{}, "complete.oga"},
		{"custom", "linux", "", "/s/own.mp3", []string{"pw-play"}, Outcome{}, "own.mp3"},
		{"aplay only raw", "linux", "", "/s/own.wav", []string{"aplay"}, Outcome{}, "own.wav"},
		{"aplay and no raw file", "linux", "", "", []string{"aplay"}, Outcome{Missing: true}, ""},
		{"broken custom", "darwin", "", "", []string{"afplay"}, Outcome{}, "Glass.aiff"},
		{"no player", "linux", "", "", nil, Outcome{Missing: true, NoPlayer: true}, ""},
		{"player fails", "darwin", "afplay=fail", "", []string{"afplay"}, Outcome{Missing: true}, "Glass.aiff"},
	}
	for _, tt := range tests {
		s := newFake(t, tt.goos, tt.modes, nil, tt.installed...)
		got := wait(t, s.Sound(Finished, tt.custom))
		last := ""
		if c := s.calls(t); len(c) > 0 {
			last = c[len(c)-1].Args[1]
		}
		if got != tt.want || !strings.HasSuffix(last, tt.last) || (tt.last == "") != (last == "") {
			t.Errorf("%s: got %+v, played %q", tt.name, got, last)
		}
	}
}

func TestSequence(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	for _, tt := range []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{"TERM_PROGRAM": "iTerm.app"}, "\x1b]9;t: b\x1b\\"},
		{map[string]string{"KITTY_WINDOW_ID": "1"}, "\x1b]99;i=1:d=0;t\x1b\\\x1b]99;i=1:p=body;b\x1b\\"},
		{map[string]string{"TERM": "wezterm", "TMUX": "x"}, "\x1bPtmux;\x1b\x1b]9;t: b\x1b\x1b\\\x1b\\"},
		{map[string]string{"TERM": "xterm-256color"}, ""},
	} {
		if got, _ := Sequence(env(tt.env), "t", "b"); got != tt.want {
			t.Errorf("%v: %q", tt.env, got)
		}
	}
	if got := Clean(strings.Repeat("ä", 500), maxBody); len([]rune(got)) != maxBody {
		t.Errorf("length %d", len([]rune(got)))
	}
}

// The real osascript takes what follows "--" as data, also with a leading "-".
func TestOsascriptArguments(t *testing.T) {
	path, err := exec.LookPath("osascript")
	if err != nil {
		t.Skip("no osascript")
	}
	out, err := exec.Command(path, "-e", "on run argv", "-e", "return item 1 of argv", "-e", "end run",
		"--", `-e "x" & 1`).Output()
	if got := strings.TrimSpace(string(out)); err != nil || got != `-e "x" & 1` {
		t.Errorf("got %q, %v", got, err)
	}
}
