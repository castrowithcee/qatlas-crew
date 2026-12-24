package integration

import (
	"strings"
	"testing"
)

func TestHookCommand(t *testing.T) {
	for _, tt := range []struct{ goos, path, want string }{
		{"linux", "/h/a b/it's.sh", `bash '/h/a b/it'"'"'s.sh'`},
		{"darwin", "/h/x.sh", `bash '/h/x.sh'`},
		{"windows", `C:\Users\O'Neil Q\x.ps1`, `powershell -NoProfile -ExecutionPolicy Bypass -File "C:\Users\O'Neil Q\x.ps1"`},
	} {
		if got := hookCommand(tt.goos, tt.path); got != tt.want {
			t.Errorf("%s: %s, want %s", tt.goos, got, tt.want)
		}
	}
}

func TestConfigDir(t *testing.T) {
	dir := t.TempDir()
	get := configDir("X", ".agent")
	for _, value := range []string{"relative", "./x"} {
		if got, err := get(Env{Home: dir, Vars: map[string]string{"X": value}}); err == nil {
			t.Errorf("%q: %q", value, got)
		}
	}
	if got, err := get(Env{}); err == nil {
		t.Errorf("no home: %q", got)
	}
	e := FromEnviron("windows", []string{"UserProfile=" + dir, "x=~/y", "=C:=C:\\"})
	if got, err := get(e); err != nil || !strings.HasPrefix(got, dir) || !strings.HasSuffix(got, "y") {
		t.Errorf("tilde: %q, %v", got, err)
	}
}

func TestReadHook(t *testing.T) {
	const ok = `"hook_event_name":"SessionStart","session_id":"abc","source":"clear","transcript_path":"/t"`
	tests := []struct {
		agent, input string
		env          map[string]string
		want         bool
	}{
		{"claude", "{" + ok + "}", nil, true},
		{"claude", "\ufeff{" + ok + "}\ufeff", nil, true},
		{"claude", "{" + ok + `,"agent_id":"sub"}`, nil, false},
		{"claude", "{" + ok + `,"cursor_version":"1"}`, nil, false},
		{"claude", "{" + ok + "}", map[string]string{"CURSOR_VERSION": ""}, false},
		{"claude", `{"hook_event_name":"Stop","session_id":"abc"}`, nil, false},
		{"claude", `{"hook_event_name":"SessionStart"}`, nil, false},
		{"claude", "nonsense", nil, false},
		{"claude", "{" + ok + `,"x":"` + strings.Repeat("x", maxHookInput) + `"}`, nil, false},
		{"codex", "{" + ok + "}", nil, true},
		{"codex", "{" + ok + "}", map[string]string{"CODEX_THREAD_ID": "abc"}, true},
		{"codex", "{" + ok + "}", map[string]string{"CODEX_THREAD_ID": "other"}, false},
		{"codex", `{"hook_event_name":"SessionStart","session_id":"abc"}`, nil, false},
		{"other", "{" + ok + "}", nil, false},
	}
	for _, tt := range tests {
		h, got := ReadHook(tt.agent, "", strings.NewReader(tt.input), func(k string) (string, bool) {
			v, ok := tt.env[k]
			return v, ok
		})
		if got != tt.want || got && h != (Hook{SessionID: "abc", Start: "clear"}) {
			t.Errorf("%s %.80s %v: %v %v", tt.agent, tt.input, tt.env, h, got)
		}
	}
}
