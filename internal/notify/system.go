package notify

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	// runTimeout ends a tool that hangs.
	runTimeout = 10 * time.Second
	// clickTimeout is how long a notification waits for a click.
	clickTimeout = 5 * time.Minute
)

// Outcome is how a call to the system ended.
type Outcome struct {
	Missing bool // this machine has no tool that could do it
	Clicked bool // the user clicked the notification
	// NoPlayer says that no program for sounds is installed.
	NoPlayer bool
}

// System runs the tools of the system of this machine. Texts reach them only
// as arguments or environment variables, never as part of a script.
type System struct {
	goos    string
	env     func(string) string
	look    func(string) (string, error)
	command func(ctx context.Context, path string, args ...string) *exec.Cmd

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu      sync.Mutex
	waiting map[string]context.CancelFunc // notifications by pane
}

// NewSystem returns the tools of this machine. Close ends what still runs.
func NewSystem() *System {
	s := &System{
		goos: runtime.GOOS, env: os.Getenv, look: exec.LookPath, command: exec.CommandContext,
		waiting: map[string]context.CancelFunc{},
	}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	return s
}

// Close ends every program that still runs and waits for it.
func (s *System) Close() {
	s.mu.Lock()
	s.cancel()
	s.mu.Unlock()
	s.wg.Wait()
}

// start runs fn aside. The channel gets its outcome.
func (s *System) start(ctx context.Context, fn func(context.Context) Outcome) <-chan Outcome {
	out := make(chan Outcome, 1)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx.Err() != nil {
		out <- Outcome{}
		return out
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		out <- fn(ctx)
	}()
	return out
}

// remote reports a session through SSH: the tools here would reach a machine
// the user does not sit at.
func (s *System) remote() bool { return s.env("SSH_CONNECTION") != "" || s.env("SSH_TTY") != "" }

// Notify shows a notification of the system about a pane. A newer one for the
// same pane stops waiting for a click on the older one.
func (s *System) Notify(pane, title, body string) <-chan Outcome {
	s.mu.Lock()
	if old := s.waiting[pane]; old != nil {
		old()
	}
	ctx, cancel := context.WithCancel(s.ctx)
	s.waiting[pane] = cancel
	s.mu.Unlock()
	return s.start(ctx, func(ctx context.Context) Outcome {
		if s.remote() {
			return Outcome{Missing: true}
		}
		switch s.goos {
		case "windows":
			return s.toast(ctx, title, body)
		case "darwin":
			return s.mac(ctx, title, body)
		}
		return s.linux(ctx, title, body)
	})
}

// run runs the program name with more variables in its environment and returns
// what it wrote. found is false if there is no such program.
func (s *System) run(ctx context.Context, limit time.Duration, env []string, name string, args ...string) (
	out string, found bool, err error,
) {
	path, err := s.look(name)
	if err != nil {
		return "", false, err
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	cmd := s.command(ctx, path, args...)
	cmd.WaitDelay = time.Second
	if len(env) > 0 {
		cmd.Env = append(cmd.Environ(), env...)
	}
	b, err := cmd.Output()
	return string(b), true, err
}

func (s *System) linux(ctx context.Context, title, body string) Outcome {
	if s.env("DISPLAY") == "" && s.env("WAYLAND_DISPLAY") == "" {
		return Outcome{Missing: true}
	}
	// notify-send reads backslash escapes in the body, and the body is markup.
	body = strings.NewReplacer(`\`, `\\`, "&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(body)
	text := []string{"--", title, body}
	start := time.Now()
	out, found, err := s.run(ctx, clickTimeout, nil, "notify-send",
		append([]string{"--app-name=qcrew", "--action=default=Open"}, text...)...)
	switch {
	case !found:
		return Outcome{Missing: true}
	case err == nil:
		return Outcome{Clicked: strings.TrimSpace(out) == "default"}
	case ctx.Err() != nil || time.Since(start) >= clickTimeout:
		return Outcome{} // shown, nobody clicked
	}
	// An older notify-send knows no actions.
	_, _, err = s.run(ctx, runTimeout, nil, "notify-send", append([]string{"--app-name=qcrew"}, text...)...)
	return Outcome{Missing: err != nil && ctx.Err() == nil}
}

func (s *System) mac(ctx context.Context, title, body string) Outcome {
	_, found, err := s.run(ctx, runTimeout, nil, "terminal-notifier",
		"-title", escapeNotifier(title), "-message", escapeNotifier(body))
	if found && err == nil {
		return Outcome{}
	}
	_, _, err = s.run(ctx, runTimeout, nil, "osascript", "-e", "on run argv",
		"-e", "display notification (item 2 of argv) with title (item 1 of argv)", "-e", "end run",
		"--", title, body)
	return Outcome{Missing: err != nil && ctx.Err() == nil}
}

// escapeNotifier keeps terminal-notifier from reading a value as an option or a
// list; it drops the backslash.
func escapeNotifier(s string) string {
	if s != "" && strings.ContainsRune("-[({<\"", rune(s[0])) {
		return `\` + s
	}
	return s
}

// toastScript reads the texts from the environment and puts them into the XML
// of the toast as text nodes. It shows under the name of Windows PowerShell.
const toastScript = `$ErrorActionPreference = 'Stop'
$null = [Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime]
$xml = [Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent('ToastText02')
$text = $xml.GetElementsByTagName('text')
$null = $text.Item(0).AppendChild($xml.CreateTextNode($env:QCREW_NOTIFY_TITLE))
$null = $text.Item(1).AppendChild($xml.CreateTextNode($env:QCREW_NOTIFY_BODY))
$app = '{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\WindowsPowerShell\v1.0\powershell.exe'
[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier($app).Show(
    [Windows.UI.Notifications.ToastNotification]::new($xml))`

func (s *System) powershell(ctx context.Context, script string, env ...string) (found bool, err error) {
	_, found, err = s.run(ctx, runTimeout, env, "powershell.exe",
		"-NoLogo", "-NoProfile", "-NonInteractive", "-Command", script)
	return found, err
}

func (s *System) toast(ctx context.Context, title, body string) Outcome {
	_, err := s.powershell(ctx, toastScript, "QCREW_NOTIFY_TITLE="+title, "QCREW_NOTIFY_BODY="+body)
	return Outcome{Missing: err != nil && ctx.Err() == nil}
}
