package pty

import (
	"runtime"
	"slices"
	"strings"
)

// The environment of a program in a pane. The variable lists follow herdr
// (Apache-2.0, see THIRD_PARTY_NOTICES.md): handles of outer terminals and of
// running agents must not leak into the pane.
var (
	envSet = []string{
		"TERM=xterm-256color",
		"COLORTERM=truecolor",
		"TERM_PROGRAM=qcrew",
		"QCREW=1",
	}
	// fish repaints on resize unless told the terminal reflows by itself.
	envFishDefault = "fish_handle_reflow=0"
	envRemoved     = []string{
		"ITERM_SESSION_ID", "LC_TERMINAL", "LC_TERMINAL_VERSION", "WEZTERM_PANE",
		"KITTY_WINDOW_ID", "WT_SESSION", "TMUX", "TMUX_PANE", "STY",
		"ZELLIJ", "ZELLIJ_SESSION_NAME", "ZELLIJ_PANE_ID",
		"CODEX_THREAD_ID", "OMPCODE", "CLAUDECODE",
		"CLAUDE_CODE_CHILD_SESSION", "CLAUDE_CODE_SESSION_ID", "CLAUDE_CODE_MESSAGING_TOKEN",
	}
)

// BuildEnv returns the environment of a program: base without the handles of
// outer terminals and agents, then the defaults (TERM, COLORTERM,
// TERM_PROGRAM, QCREW, fish_handle_reflow unless base has it, and
// TERM_PROGRAM_VERSION if version is not empty), then extra, which wins. An
// entry of extra without "=" removes the variable of that name.
func BuildEnv(base, extra []string, version string) []string {
	out := make([]string, 0, len(base)+len(envSet)+len(extra)+2)
	hasFish := false
	for _, kv := range base {
		k := envKey(kv)
		if envIsRemoved(k) {
			continue
		}
		hasFish = hasFish || envSame(k, "fish_handle_reflow")
		out = append(out, kv)
	}
	if !hasFish {
		out = envPut(out, envFishDefault)
	}
	for _, kv := range envSet {
		out = envPut(out, kv)
	}
	if version != "" {
		out = envPut(out, "TERM_PROGRAM_VERSION="+version)
	}
	for _, kv := range extra {
		if k := envKey(kv); k == kv {
			out = slices.DeleteFunc(out, func(e string) bool { return envSame(envKey(e), k) })
		} else {
			out = envPut(out, kv)
		}
	}
	return out
}

func envKey(kv string) string {
	// A leading '=' is a Windows drive entry such as "=C:=C:\", not a key end.
	start := 0
	if strings.HasPrefix(kv, "=") {
		start = 1
	}
	i := strings.IndexByte(kv[start:], '=')
	if i < 0 {
		return kv
	}
	return kv[:start+i]
}

// envSame compares names the way the platform does: Windows ignores case.
func envSame(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func envIsRemoved(key string) bool {
	for _, r := range envRemoved {
		if envSame(key, r) {
			return true
		}
	}
	return false
}

// envPut sets kv, replacing an entry with the same name.
func envPut(env []string, kv string) []string {
	k := envKey(kv)
	for i, e := range env {
		if envSame(envKey(e), k) {
			env[i] = kv
			return env
		}
	}
	return append(env, kv)
}
