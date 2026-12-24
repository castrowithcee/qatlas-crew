package integration

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// agents are the integrations with a session hook, each with its settings file
// below the home folder and what a user may have in it.
var agents = []struct {
	id, folder, file, foreign string
	entries                   int // of qcrew in the file
}{
	{"copilot", ".copilot", "settings.json",
		`{"theme":"dark","hooks":{"SessionStart":[{"type":"command","bash":"say hi","timeoutSec":5}]}}`, 1},
	{"devin", ".config/devin", "config.json",
		"{\n  \"hooks\": {\n    \"Stop\": [{\"hooks\": [{\"type\": \"command\", \"command\": \"say done\"}]}]\n  }\n}\n", 6},
	{"droid", ".factory", "settings.json", foreign, 1},
	{"qodercli", ".qoder", "settings.json", foreign, 1},
	{"qwen", ".qwen", "settings.json", `{"permissions":{"allow":["Read"]},"hooks":{}}`, 1},
	{"cursor", ".cursor", "hooks.json", `{"hooks":{"stop":[{"command":"echo keep"}]}}`, 1},
	{"agy", ".gemini/config", "hooks.json",
		"{\n  \"lint\": {\"PreInvocation\": [{\"type\": \"command\", \"command\": \"echo keep\"}]}\n}\n", 1},
	{"grok", ".grok", "hooks/qcrew.json", `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"x"}]}]}}`, 1},
	{"letta", ".letta", "settings.json", foreign, 1},
}

// homeOnly is an Env with nothing but a temporary home, and the folder of the
// agent in it.
func homeOnly(t *testing.T, goos, folder string) (Env, string) {
	t.Helper()
	e := Env{GOOS: goos, Home: filepath.Join(t.TempDir(), "it's home"), Vars: map[string]string{}}
	dir := filepath.Join(e.Home, filepath.FromSlash(folder))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return e, dir
}

func TestAgentsInstallAndRemove(t *testing.T) {
	for _, a := range agents {
		for _, goos := range []string{"linux", "windows"} {
			if goos == "windows" && a.id == "letta" {
				continue
			}
			e, dir := homeOnly(t, goos, a.folder)
			path := filepath.Join(dir, filepath.FromSlash(a.file))
			must(t)(Install(e, a.id))
			installed := read(t, path)
			if got := entries(installed, a.id, goos); got != a.entries {
				t.Errorf("%s %s: %d entries in %s", a.id, goos, got, installed)
			}
			if again := must(t)(Install(e, a.id)); len(again) != 0 {
				t.Errorf("%s: a second install changes %v", a.id, again)
			}
			must(t)(Remove(e, a.id))
			if left := files(t, dir); slices.ContainsFunc(left, func(f string) bool { return !strings.Contains(f, "backups") && !strings.HasSuffix(f, ".lock") }) {
				t.Errorf("%s: files left after removal: %v", a.id, left)
			}

			write(t, path, a.foreign)
			must(t)(Install(e, a.id))
			if got := read(t, path); entries(got, a.id, goos) != a.entries || got == a.foreign {
				t.Errorf("%s: %s", a.id, got)
			}
			must(t)(Remove(e, a.id))
			if got := read(t, path); got != a.foreign {
				t.Errorf("%s: after removal %q, want %q", a.id, got, a.foreign)
			}
			checkEditedRemoval(t, e, a.id, path, a.foreign)
		}
	}
}

// checkEditedRemoval changes the file after installing, so that no backup can
// be restored and only the own entries have to go.
func checkEditedRemoval(t *testing.T, e Env, id, path, content string) {
	t.Helper()
	must(t)(Install(e, id))
	write(t, path, strings.Replace(read(t, path), "{", `{"added":1,`, 1))
	must(t)(Remove(e, id))
	got := read(t, path)
	if entries(got, id, e.GOOS) != 0 || !strings.Contains(got, `"added":1`) {
		t.Errorf("%s: after removal of a changed file %s", id, got)
	}
	for _, keep := range []string{"say hi", "say done", "echo keep", "herdr-agent-state", `"x"`, "Read"} {
		if strings.Contains(content, keep) && !strings.Contains(got, keep) {
			t.Errorf("%s: %q is gone: %s", id, keep, got)
		}
	}
}

// entries counts the commands of qcrew in a settings file.
func entries(content, id, goos string) int {
	if id == "agy" && goos == "windows" {
		return strings.Count(content, "-EncodedCommand")
	}
	return strings.Count(content, "qcrew-agent-state")
}

func files(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAgentsStatesAndRefusals(t *testing.T) {
	for _, a := range agents {
		e, dir := homeOnly(t, "linux", a.folder)
		path := filepath.Join(dir, filepath.FromSlash(a.file))
		must(t)(Install(e, a.id))
		status := func() State {
			for _, s := range Statuses(e) {
				if s.ID == a.id {
					return s.State
				}
			}
			return ""
		}
		if got := status(); got != Installed {
			t.Errorf("%s: %s", a.id, got)
		}
		write(t, path, strings.Replace(read(t, path), "timeout", "timeoutOld", 1))
		if a.id != "cursor" && status() != Outdated {
			t.Errorf("%s with a changed entry: %s", a.id, status())
		}
		write(t, path, "{")
		if _, err := Install(e, a.id); err == nil || read(t, path) != "{" {
			t.Errorf("%s: a broken file: %v", a.id, err)
		}
		if _, err := Remove(e, a.id); err == nil || read(t, path) != "{" {
			t.Errorf("%s: removal with a broken file: %v", a.id, err)
		}
	}
}

func TestEntryShapes(t *testing.T) {
	for id, want := range map[string][]string{
		"copilot":  {`"bash": "bash '`, `"timeoutSec": 10`},
		"qodercli": {`"matcher": "*"`, `"timeout": 10`},
		"qwen":     {`"matcher": "*"`, `"timeout": 10000`},
		"cursor":   {`"version": 1`, `"sessionStart"`},
		"agy":      {`"qcrew"`, `"PreInvocation"`},
		"grok":     {`"command": "sh '`},
		"letta":    {`"quiet": true`, `"timeout": 10000`},
	} {
		i := slices.IndexFunc(agents, func(a struct {
			id, folder, file, foreign string
			entries                   int
		}) bool {
			return a.id == id
		})
		e, dir := homeOnly(t, "linux", agents[i].folder)
		must(t)(Install(e, id))
		got := read(t, filepath.Join(dir, filepath.FromSlash(agents[i].file)))
		for _, part := range want {
			if !strings.Contains(got, part) {
				t.Errorf("%s: no %q in %s", id, part, got)
			}
		}
	}
}

func TestEncodedCommand(t *testing.T) {
	encoded, ok := strings.CutPrefix(encodedCommand("windows", `C:\O'Neil\x.ps1`),
		"powershell -NoProfile -ExecutionPolicy Bypass -EncodedCommand ")
	data, err := base64.StdEncoding.DecodeString(encoded)
	if !ok || err != nil || strings.ReplaceAll(string(data), "\x00", "") != `& 'C:\O''Neil\x.ps1'` {
		t.Errorf("%q, %v", data, err)
	}
}

func TestListPerSystem(t *testing.T) {
	list := func(goos string) []string {
		e, _ := homeOnly(t, goos, ".letta")
		var out []string
		for _, s := range Statuses(e) {
			out = append(out, s.ID)
		}
		return out
	}
	windows := []string{"claude", "codex", "copilot", "devin", "droid", "qodercli", "qwen", "cursor", "agy", "grok",
		"kimi", "mastracode", "pi", "omp", "hermes", "opencode", "kilo"}
	if got := list("windows"); !slices.Equal(got, windows) {
		t.Errorf("windows: %v", got)
	}
	for _, goos := range []string{"linux", "darwin"} {
		if got := list(goos); !slices.Equal(got, append(slices.Clone(windows), "letta")) {
			t.Errorf("%s: %v", goos, got)
		}
	}
	e, dir := homeOnly(t, "windows", ".letta")
	if _, err := Install(e, "letta"); err == nil || len(files(t, dir)) != 0 {
		t.Errorf("letta on windows: %v", err)
	}
}

func TestDevinAndAppData(t *testing.T) {
	root := t.TempDir()
	app, xdg := filepath.Join(root, "app"), filepath.Join(root, "xdg")
	for _, tt := range []struct {
		goos, want string
		vars       map[string]string
	}{
		{"linux", filepath.Join(root, ".config", "devin"), map[string]string{"APPDATA": app}},
		{"windows", filepath.Join(app, "devin"), map[string]string{"APPDATA": app}},
		{"windows", filepath.Join(xdg, "devin"), map[string]string{"APPDATA": app, "XDG_CONFIG_HOME": xdg}},
	} {
		if got, err := devinDir(Env{GOOS: tt.goos, Home: root, Vars: tt.vars}); err != nil || got != tt.want {
			t.Errorf("%s %v: %q, %v", tt.goos, tt.vars, got, err)
		}
	}
	if got, err := devinDir(Env{Home: root, Vars: map[string]string{"XDG_CONFIG_HOME": "rel"}}); err == nil {
		t.Errorf("relative: %q", got)
	}
}

func TestReadAgentHooks(t *testing.T) {
	tests := []struct {
		agent, input string
		env          map[string]string
		id, start    string // "" id: not reported
	}{
		{"copilot", `{"hook_event_name":"session_start","session_id":"a"}`, nil, "a", ""},
		{"copilot", `{"sessionId":"a","source":"new"}`, nil, "a", ""},
		{"copilot", `{"hookEventName":"Stop","sessionId":"a"}`, nil, "", ""},
		{"copilot", `{"sessionId":"a","prompt":""}`, nil, "", ""},
		{"copilot", `{"sessionId":"a","toolName":"x"}`, nil, "", ""},
		{"droid", `{"session_id":"a"}`, nil, "a", ""},
		{"droid", `{"sessionId":"a"}`, nil, "", ""},
		{"qodercli", `{"session_id":"a"}`, nil, "a", ""},
		{"qwen", `{"session_id":"a","source":"branch"}`, nil, "a", "branch"},
		{"qwen", `{"session_id":"a","source":"new"}`, nil, "a", ""},
		{"cursor", `junk{"conversationId":"a"}`, nil, "a", ""},
		{"cursor", `{"hook_event_name":"sessionStart","session_id":"a","conversation_id":"b"}`, nil, "a", ""},
		{"cursor", `{"hook_event_name":"stop","session_id":"a"}`, nil, "", ""},
		{"agy", `{"conversationId":"a","transcriptPath":"/t"}`, nil, "a", ""},
		{"agy", `{"session_id":"a"}`, nil, "", ""},
		{"grok", `{"hookEventName":"session_start","sessionId":"a","source":"new"}`, nil, "a", "new"},
		{"grok", `{"session_id":"a"}`, map[string]string{"GROK_SESSION_ID": "env"}, "env", ""},
		{"grok", `nonsense`, map[string]string{"GROK_SESSION_ID": "env"}, "env", ""},
		{"grok", `{"hook_event_name":"Stop","session_id":"a"}`, nil, "", ""},
		{"letta", `{"conversation_id":"c","is_new_session":true}`, nil, "c", "new"},
		{"letta", `{"conversation_id":"default","agent_id":"g"}`, nil, "default:g", "resume"},
		{"letta", `{"conversation_id":"default"}`, nil, "", ""},
	}
	for _, tt := range tests {
		h, ok := ReadHook(tt.agent, "", strings.NewReader(tt.input), lookupIn(tt.env))
		if ok != (tt.id != "") || ok && h != (Hook{SessionID: tt.id, Start: tt.start}) {
			t.Errorf("%s %s: %v %v", tt.agent, tt.input, h, ok)
		}
	}
}

func lookupIn(env map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	}
}

func TestReadDevinHook(t *testing.T) {
	project := t.TempDir()
	list := `[{"id":"other","working_directory":"/nowhere"},{"id":"listed","working_directory":"` +
		filepath.ToSlash(project) + `"}]`
	real := devinList
	t.Cleanup(func() { devinList = real })
	var fail error
	devinList = func(string) ([]byte, error) { return []byte(list), fail }
	for input, want := range map[string]string{
		`{"session_id":"a"}`: "a",
		`{"sessionId":"a"}`:  "a",
		`{}`:                 "listed",
		``:                   "listed",
		`{"hook_event_name":"SessionStart","source":"resume"}`:  "listed",
		`{"hook_event_name":"SessionStart","source":"startup"}`: "",
		`{"hook_event_name":"UserPromptSubmit"}`:                "",
	} {
		h, ok := ReadHook("devin", "", strings.NewReader(input), lookupIn(map[string]string{"DEVIN_PROJECT_DIR": project}))
		if ok != (want != "") || h.SessionID != want {
			t.Errorf("%q: %v %v", input, h, ok)
		}
	}
	fail = errors.New("no devin")
	if _, ok := ReadHook("devin", "", strings.NewReader("{}"), lookupIn(nil)); ok {
		t.Error("reported without a session")
	}
}
