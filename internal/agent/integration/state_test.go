package integration

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// stateAgents report states, with what a user may have in the settings file.
var stateAgents = []struct{ id, folder, file, foreign string }{
	{"kimi", ".kimi-code", "config.toml", "default_model = \"x\" # mine\n\n[[hooks]]\nevent = \"Stop\"\ncommand = \"echo keep\"\n"},
	{"mastracode", ".mastracode", "hooks.json",
		"{\n  \"other\": {\"a\": 1},\n  \"Stop\": [{\"type\": \"command\", \"command\": \"echo keep\"}]\n}\n"},
}

// hooks returns the commands of qcrew in a settings file by event and, for
// Kimi Code, matcher.
func hooks(t *testing.T, id, content string) map[string]string {
	t.Helper()
	type entry struct{ Event, Matcher, Command string }
	var all []entry
	if id == "kimi" {
		var file struct{ Hooks []entry }
		if err := toml.Unmarshal([]byte(strings.TrimPrefix(content, "\ufeff")), &file); err != nil {
			t.Fatal(err)
		}
		all = file.Hooks
	} else {
		var file map[string]json.RawMessage
		if err := json.Unmarshal([]byte(content), &file); err != nil {
			t.Fatal(err)
		}
		for event, list := range file {
			var entries []entry
			if json.Unmarshal(list, &entries) == nil {
				for _, e := range entries {
					all = append(all, entry{Event: event, Command: e.Command})
				}
			}
		}
	}
	out := map[string]string{}
	for _, e := range all {
		command := e.Command
		if _, encoded, ok := strings.Cut(command, "-EncodedCommand "); ok {
			data, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil {
				t.Fatal(err)
			}
			command = strings.ReplaceAll(string(data), "\x00", "")
		}
		if strings.Contains(command, "qcrew-agent-state") {
			key := strings.TrimSpace(e.Event + " " + e.Matcher)
			out[key] += command[strings.LastIndexByte(command, ' ')+1:]
		}
	}
	return out
}

func TestStateAgentEntries(t *testing.T) {
	question, other := " ^AskUserQuestion$", " ^(?!AskUserQuestion$).*$"
	want := map[string]map[string]string{
		"kimi": {
			"SessionStart": "session", "UserPromptSubmit": "working", "PreToolUse" + other: "working",
			"PreToolUse" + question: "blocked", "PostToolUse" + question: "working",
			"PostToolUseFailure" + question: "working", "SubagentStart": "working", "PreCompact": "working",
			"PermissionRequest": "blocked", "PermissionResult": "working", "Stop": "idle", "Interrupt": "idle",
		},
		"mastracode": {
			"SessionStart": "session", "UserPromptSubmit": "working", "AgentStart": "working",
			"PreToolUse": "working", "PermissionRequest": "blocked", "PermissionResult": "working",
			"SubagentStart": "working", "SubagentEnd": "working", "Interrupt": "idle", "AgentEnd": "idle", "Stop": "idle",
		},
	}
	for _, a := range stateAgents {
		for _, goos := range []string{"linux", "windows"} {
			e, dir := homeOnly(t, goos, a.folder)
			path := filepath.Join(dir, a.file)
			must(t)(Install(e, a.id))
			got := hooks(t, a.id, read(t, path))
			if len(got) != len(want[a.id]) {
				t.Errorf("%s %s: %v", a.id, goos, got)
			}
			for event, action := range want[a.id] {
				if got[event] != action {
					t.Errorf("%s %s %s: %q, want %q", a.id, goos, event, got[event], action)
				}
			}
		}
	}
}

func TestStateAgentsInstallAndRemove(t *testing.T) {
	for _, a := range stateAgents {
		for _, content := range []string{a.foreign, "\ufeff" + strings.ReplaceAll(a.foreign, "\n", "\r\n"),
			strings.TrimRight(a.foreign, "\n")} {
			e, dir := homeOnly(t, "linux", a.folder)
			path := filepath.Join(dir, a.file)
			write(t, path, content)
			preview := must(t)(Preview(e, a.id, false))
			if done := must(t)(Install(e, a.id)); !slices.Equal(preview, done) || read(t, path) == content {
				t.Errorf("%s: preview %v, install %v", a.id, preview, done)
			}
			if again := must(t)(Install(e, a.id)); len(again) != 0 {
				t.Errorf("%s: a second install changes %v", a.id, again)
			}
			must(t)(Remove(e, a.id))
			if got := read(t, path); got != content {
				t.Errorf("%s: after removal %q, want %q", a.id, got, content)
			}
		}
		checkStateEdited(t, a.id, a.folder, a.file, a.foreign)
	}
}

// checkStateEdited changes the file after installing, so that no backup can be
// restored and only the own entries have to go.
func checkStateEdited(t *testing.T, id, folder, file, content string) {
	t.Helper()
	e, dir := homeOnly(t, "linux", folder)
	path := filepath.Join(dir, file)
	must(t)(Install(e, id))
	must(t)(Remove(e, id))
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("%s: the file that install made is still there", id)
	}
	write(t, path, content)
	must(t)(Install(e, id))
	added := "\n[extra]\nb = 2\n"
	edited := read(t, path) + added
	if id != "kimi" {
		added = `"added":1,`
		edited = strings.Replace(read(t, path), "{", "{"+added, 1)
	}
	write(t, path, edited)
	must(t)(Remove(e, id))
	got := read(t, path)
	if len(hooks(t, id, got)) != 0 || !strings.Contains(got, added) || !strings.Contains(got, "echo keep") {
		t.Errorf("%s: after removal of a changed file %q", id, got)
	}
}

func TestStateAgentsRefuse(t *testing.T) {
	for _, tt := range []struct{ id, folder, file, content string }{
		{"kimi", ".kimi-code", "config.toml", "[broken"},
		{"kimi", ".kimi-code", "config.toml", "hooks = []\n"},
		{"kimi", ".kimi-code", "config.toml", "[hooks]\na = 1\n"},
		{"kimi", ".kimi-code", "config.toml", kimiIntegration.begin + "\nmodel = \"x\"\n"},
		{"kimi", ".kimi-code", "config.toml", "a = 1\n" + kimiIntegration.end + "\n"},
		{"kimi", ".kimi-code", "config.toml", kimiIntegration.begin + "\n[[hooks]]\nevent = \"Stop\"\ncommand = \"mine\"\n" + kimiIntegration.end + "\n"},
		{"kimi", ".kimi-code", "config.toml", kimiIntegration.begin + "\n[mine]\na = 1\n" + kimiIntegration.end + "\n"},
		{"mastracode", ".mastracode", "hooks.json", "{"},
		{"mastracode", ".mastracode", "hooks.json", "[]"},
		{"mastracode", ".mastracode", "hooks.json", `{"SessionStart":{}}`},
	} {
		e, dir := homeOnly(t, "linux", tt.folder)
		path := filepath.Join(dir, tt.file)
		write(t, path, tt.content)
		if _, err := Install(e, tt.id); err == nil || read(t, path) != tt.content {
			t.Errorf("%s %q: %v", tt.id, tt.content, err)
		}
		// Without a block of qcrew there is nothing to take out of a readable file.
		noBlock := strings.Contains(tt.content, "hooks") && tt.id == "kimi" && !strings.Contains(tt.content, kimiIntegration.begin)
		if _, err := Remove(e, tt.id); (err == nil) != noBlock || read(t, path) != tt.content {
			t.Errorf("%s %q: removal: %v", tt.id, tt.content, err)
		}
	}
}

// A setting behind the block without a table of its own belongs to the last
// hook, so removing would move it.
func TestKimiKeyBehindTheBlock(t *testing.T) {
	e, dir := homeOnly(t, "linux", ".kimi-code")
	path := filepath.Join(dir, "config.toml")
	must(t)(Install(e, "kimi"))
	content := read(t, path) + "model = \"x\"\n"
	write(t, path, content)
	if _, err := Remove(e, "kimi"); err == nil || read(t, path) != content {
		t.Errorf("removed: %v", err)
	}
}

func TestStateAgentFolders(t *testing.T) {
	e, dir := homeOnly(t, "linux", "custom")
	e.Vars["KIMI_CODE_HOME"] = dir
	must(t)(Install(e, "kimi"))
	if _, err := os.Stat(filepath.Join(dir, "config.toml")); err != nil {
		t.Error(err)
	}
	e, _ = homeOnly(t, "linux", "other")
	for _, id := range []string{"kimi", "mastracode"} {
		if _, err := Install(e, id); err == nil {
			t.Errorf("%s: installed without the agent", id)
		}
	}
	if runtime.GOOS == "windows" {
		return
	}
	// MastraCode may not have made its folder yet.
	e.Vars["PATH"] = t.TempDir()
	fakeAgent(t, e, "mastracode", "")
	must(t)(Install(e, "mastracode"))
	if _, err := os.Stat(filepath.Join(e.Home, ".mastracode", "hooks.json")); err != nil {
		t.Error(err)
	}
}

func fakeAgent(t *testing.T, e Env, name, output string) {
	t.Helper()
	path := filepath.Join(e.Vars["PATH"], name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\necho '"+output+"'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestKimiVersion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script as agent")
	}
	for output, ok := range map[string]bool{
		"0.13.9": false, "kimi, version 0.9": false, "0.14.0": true, "kimi v1.2.3-rc": true, "unknown": true,
	} {
		e, dir := homeOnly(t, "linux", ".kimi-code")
		e.Vars["PATH"] = t.TempDir()
		fakeAgent(t, e, "kimi", output)
		_, err := Install(e, "kimi")
		if (err == nil) != ok || !ok && len(files(t, dir)) != 0 {
			t.Errorf("%q: %v", output, err)
		}
	}
}

func TestReadActionHooks(t *testing.T) {
	large := `{"session_id":"a","x":"` + strings.Repeat("x", maxHookInput) + `"}`
	for _, agent := range []string{"kimi", "mastracode"} {
		for _, tt := range []struct {
			action, input string
			want          Hook // zero: not reported
		}{
			{"session", `{"session_id":"a"}`, Hook{SessionID: "a", Start: "startup"}},
			{"session", `{}`, Hook{}},
			{"session", `{"session_id":5}`, Hook{}},
			{"session", large, Hook{}},
			{"working", `{"session_id":"a"}`, Hook{SessionID: "a", State: "working"}},
			{"blocked", "\ufeff{\"session_id\":\"a\"}", Hook{SessionID: "a", State: "blocked"}},
			{"idle", `nonsense`, Hook{State: "idle"}},
			{"idle", ``, Hook{State: "idle"}},
			{"blocked", large, Hook{State: "blocked"}},
			{"release", `{"session_id":"a"}`, Hook{}},
			{"", `{"session_id":"a"}`, Hook{}},
		} {
			in := strings.NewReader(tt.input)
			h, ok := ReadHook(agent, tt.action, in, lookupIn(nil))
			if ok != (tt.want != Hook{}) || ok && h != tt.want {
				t.Errorf("%s %s %.40s: %v %v", agent, tt.action, tt.input, h, ok)
			}
			if rest, _ := io.ReadAll(in); tt.action != "release" && tt.action != "" && len(rest) != 0 {
				t.Errorf("%s %s: %d bytes left unread", agent, tt.action, len(rest))
			}
		}
	}
}
