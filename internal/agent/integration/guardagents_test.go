package integration

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func guardStatus(t *testing.T, e Env, id string) GuardStatus {
	t.Helper()
	all := GuardStatuses(e, testGuard)
	i := slices.IndexFunc(all, func(s GuardStatus) bool { return s.ID == id })
	if i < 0 {
		t.Fatalf("no status of %s in %+v", id, all)
	}
	return all[i]
}

// claudeOnly is a machine without the settings folder of Codex.
func claudeOnly(t *testing.T) Env {
	t.Helper()
	e := sandbox(t)
	if err := os.Remove(e.Vars["CODEX_HOME"]); err != nil {
		t.Fatal(err)
	}
	return e
}

// agentDir is a sandbox for one agent, with its settings folder.
func agentDir(t *testing.T, goos, id string) (Env, string) {
	t.Helper()
	e := claudeOnly(t)
	if err := os.Remove(e.Vars["CLAUDE_CONFIG_DIR"]); err != nil {
		t.Fatal(err)
	}
	e.GOOS = goos
	dir, err := agent(id).dir(e)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return e, dir
}

const foreignToolHook = `{
  "hooks": {
    "PreToolUse": [ {"matcher": "x", "hooks": [{"type": "command", "command": "say mine"}]} ]
  }
}
`

var entryCases = []struct {
	id, file, foreign string
	parts             []string
}{
	{"codex", "hooks.json", foreignToolHook, []string{`"timeout":30,`, `"onFailure":"block"`}},
	{"qwen", "settings.json", foreignToolHook, []string{`"timeout":30000,`, `"onFailure":"block"`}},
	{"droid", "settings.json", foreignToolHook, []string{`"timeout":30,`, `"onFailure":"block"`}},
	{"kimi", "config.toml", "[[hooks]]\nevent = \"Stop\"\ncommand = \"say mine\"\n",
		[]string{`event="PreToolUse"`, "timeout=30\n"}},
	{"copilot", "hooks/qcrew-sentinel.json",
		`{"version": 1, "hooks": {"preToolUse": [{"type": "command", "bash": "say mine"}]}}` + "\n",
		[]string{`"preToolUse"`, `"timeoutSec":30,`}},
	{"cursor", "hooks.json", `{"version": 1, "hooks": {"preToolUse": [{"command": "say mine"}]}}` + "\n",
		[]string{`"timeout":30`}},
	{"grok", "hooks/qcrew-sentinel.json", foreignToolHook, []string{`"timeout":30,`, `"failClosed":true`}},
	{"devin", "config.json", foreignToolHook, []string{`"timeout":30`}},
	{"agy", "hooks.json", `{"mine": {"PreToolUse": [{"hooks": [{"command": "say mine"}]}]}}` + "\n",
		[]string{`"qcrew-sentinel"`, `"matcher":"*"`, `"timeout":30`}},
	{"gemini", "settings.json",
		`{"hooks": {"BeforeTool": [{"hooks": [{"type": "command", "command": "say mine"}]}]}}` + "\n",
		[]string{`"BeforeTool"`, `"name":"qcrew-sentinel"`, `"timeout":30000`}},
}

func TestGuardOfEveryAgent(t *testing.T) {
	for _, c := range entryCases {
		for _, goos := range []string{"linux", "darwin", "windows"} {
			t.Run(c.id+"/"+goos, func(t *testing.T) {
				e, dir := agentDir(t, goos, c.id)
				path := filepath.Join(dir, c.file)
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				write(t, path, c.foreign)
				if s := guardStatus(t, e, c.id); s.State != GuardMissing || s.Problem != "" {
					t.Fatalf("before %+v", s)
				}
				must(t)(SetGuards(e, testGuard, false))
				got := read(t, path)
				packed := strings.ReplaceAll(strings.ReplaceAll(got, " ", ""), "\r", "")
				for _, part := range append(c.parts, "saymine") {
					if !strings.Contains(strings.ReplaceAll(packed, "\n\n", "\n"), part) {
						t.Errorf("no %q in %s", part, got)
					}
				}
				if s := guardStatus(t, e, c.id); s.State != GuardPresent || s.Problem != "" {
					t.Fatalf("after %+v", s)
				}
				if again := must(t)(SetGuards(e, testGuard, false)); len(again) != 0 {
					t.Errorf("a second time changes %v", again)
				}
				other := Guard{Command: testGuard.Command, Timeout: 2 * testGuard.Timeout}
				if s := GuardStatuses(e, other); s[slices.IndexFunc(s, func(s GuardStatus) bool {
					return s.ID == c.id
				})].State != GuardOutdated {
					t.Error("not outdated")
				}
				must(t)(SetGuards(e, testGuard, true))
				if got := read(t, path); got != c.foreign {
					t.Errorf("removed: %s", got)
				}
			})
		}
	}
}

// Droid takes an event from hooks.json in place of that of settings.json.
func TestDroidEntryGoesWhereTheEventIs(t *testing.T) {
	e, dir := agentDir(t, runtime.GOOS, "droid")
	own, settings := filepath.Join(dir, "hooks.json"), filepath.Join(dir, "settings.json")
	const mine = `{"PreToolUse": [{"hooks": [{"type": "command", "command": "say mine"}]}]}` + "\n"
	must(t)(SetGuards(e, testGuard, false))
	write(t, own, mine) // the event of settings.json no longer counts
	if s := guardStatus(t, e, "droid"); s.State != GuardOutdated {
		t.Fatalf("replaced: %+v", s)
	}
	must(t)(SetGuards(e, testGuard, false))
	if got := read(t, own); !strings.Contains(got, "onFailure") || !strings.Contains(got, "say mine") ||
		strings.Contains(got, `"hooks": {`) {
		t.Errorf("hooks.json %s", got)
	}
	if data, _ := os.ReadFile(settings); strings.Contains(string(data), "onFailure") {
		t.Errorf("settings.json %s", data)
	}
	if s := guardStatus(t, e, "droid"); s.State != GuardPresent {
		t.Errorf("moved: %+v", s)
	}
	must(t)(SetGuards(e, testGuard, true))
	if got := read(t, own); got != mine {
		t.Errorf("removed %s", got)
	}
}

func TestCodexIsNeverConfirmed(t *testing.T) {
	e, dir := agentDir(t, runtime.GOOS, "codex")
	must(t)(SetGuards(e, testGuard, false))
	config, key := filepath.Join(dir, "config.toml"), filepath.Join(dir, "hooks.json")+":pre_tool_use:0:0"
	state := "[hooks.state." + tomlQuote(key) + "]\n"
	for _, c := range []struct {
		config, want string
		unsure       bool
	}{
		{"", "does not trust", false},
		{state + "trusted_hash = \"sha256:1\"\n", "cannot tell", true},
		{state + "trusted_hash = \"sha256:1\"\nenabled = false\n", "switched off in /hooks", false},
		{"[features]\nhooks = false\n", "switched off in config.toml", false},
	} {
		write(t, config, c.config)
		s := guardStatus(t, e, "codex")
		if !strings.Contains(s.Doubt, c.want) || s.Unsure != c.unsure || s.Problem != "" {
			t.Errorf("%q: %+v", c.config, s)
		}
	}
}

func TestHooksSwitchedOff(t *testing.T) {
	for id, file := range map[string]map[string]string{
		"qwen":  {"settings.json": `{"disableAllHooks": true}`},
		"droid": {"settings.json": `{"hooks": {"hooksDisabled": true}}`},
	} {
		e, dir := agentDir(t, runtime.GOOS, id)
		for name, content := range file {
			write(t, filepath.Join(dir, name), content)
		}
		must(t)(SetGuards(e, testGuard, false))
		if s := guardStatus(t, e, id); s.State != GuardPresent || !strings.Contains(s.Doubt, "switched off") {
			t.Errorf("%s: %+v", id, s)
		}
	}
}

func TestSwitchingOnUndoesAFailedWrite(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder that cannot be written")
	}
	e := sandbox(t)
	if err := os.Chmod(e.Vars["CODEX_HOME"], 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(e.Vars["CODEX_HOME"], 0o700) })
	if done, err := SetGuards(e, testGuard, false); err == nil || len(done) != 0 {
		t.Fatalf("done %v %v", done, err)
	}
	if _, err := os.Stat(settingsPath(e, "claude")); !os.IsNotExist(err) {
		t.Errorf("the entry of the first agent is left: %v", err)
	}
}
