package pty

import (
	"slices"
	"strings"
	"testing"
)

func TestBuildEnv(t *testing.T) {
	base := []string{
		"PATH=/bin", "TMUX=/tmp/x,1,0", "STY=1", "KITTY_WINDOW_ID=3", "CLAUDECODE=1",
		"CLAUDE_CODE_SESSION_ID=abc", "CODEX_THREAD_ID=t", "TERM=screen", "TERM_PROGRAM=other",
	}
	got := BuildEnv(base, []string{"QCREW_PANE_ID=p1", "TERM_PROGRAM_VERSION=custom"}, "1.2.3")
	for _, gone := range []string{"TMUX", "STY", "KITTY_WINDOW_ID", "CLAUDECODE", "CLAUDE_CODE_SESSION_ID", "CODEX_THREAD_ID"} {
		for _, kv := range got {
			if envKey(kv) == gone {
				t.Errorf("%s survived: %q", gone, kv)
			}
		}
	}
	want := []string{
		"PATH=/bin", "TERM=xterm-256color", "COLORTERM=truecolor", "TERM_PROGRAM=qcrew", "QCREW=1",
		"fish_handle_reflow=0", "QCREW_PANE_ID=p1", "TERM_PROGRAM_VERSION=custom",
	}
	for _, w := range want {
		if !slices.Contains(got, w) {
			t.Errorf("missing %q in %v", w, got)
		}
	}
	if n := len(got); n != len(want) {
		t.Errorf("got %d entries, want %d: %v", n, len(want), got)
	}
}

func TestBuildEnvKeepsOwnClaudeSettings(t *testing.T) {
	got := BuildEnv([]string{
		"CLAUDE_CODE_USE_BEDROCK=1", "CLAUDE_CODE_CHILD_SESSION=1", "CLAUDE_CODE_SESSION_ID=s",
		"CLAUDE_CODE_MESSAGING_TOKEN=t",
	}, nil, "")
	var names []string
	for _, kv := range got {
		if k := envKey(kv); strings.HasPrefix(k, "CLAUDE") {
			names = append(names, k)
		}
	}
	if !slices.Equal(names, []string{"CLAUDE_CODE_USE_BEDROCK"}) {
		t.Errorf("got %v", names)
	}
}

func TestBuildEnvRemovesByName(t *testing.T) {
	got := BuildEnv([]string{"DISPLAY=:0", "WAYLAND_DISPLAY=w"}, []string{"DISPLAY"}, "")
	if slices.Contains(got, "DISPLAY") || slices.Contains(got, "DISPLAY=:0") || !slices.Contains(got, "WAYLAND_DISPLAY=w") {
		t.Errorf("got %v", got)
	}
}

func TestBuildEnvKeepsFishChoice(t *testing.T) {
	got := BuildEnv([]string{"fish_handle_reflow=1"}, nil, "")
	if !slices.Contains(got, "fish_handle_reflow=1") || slices.Contains(got, "fish_handle_reflow=0") {
		t.Errorf("fish setting overwritten: %v", got)
	}
	for _, kv := range got {
		if envKey(kv) == "TERM_PROGRAM_VERSION" {
			t.Errorf("version set without a value: %q", kv)
		}
	}
}

func TestEnvKey(t *testing.T) {
	for in, want := range map[string]string{"A=b": "A", "A=": "A", "=C:=C:\\x": "=C:", "A": "A"} {
		if got := envKey(in); got != want {
			t.Errorf("envKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDefaultCommand(t *testing.T) {
	for _, c := range []struct {
		goos, shell string
		pwsh        bool
		want        []string
	}{
		{"linux", "/bin/zsh", false, []string{"/bin/zsh"}},
		{"linux", "", false, []string{"/bin/sh"}},
		{"darwin", "/bin/zsh", false, []string{"/bin/zsh", "-l"}},
		{"windows", "", true, []string{"pwsh.exe"}},
		{"windows", "", false, []string{"powershell.exe"}},
	} {
		if got := defaultCommand(c.goos, c.shell, c.pwsh); !slices.Equal(got, c.want) {
			t.Errorf("%+v: got %v", c, got)
		}
	}
}
