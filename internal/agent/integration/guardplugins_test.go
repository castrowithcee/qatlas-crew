package integration

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSentinelPluginBesideOthers(t *testing.T) {
	for id, files := range map[string][]pluginFile{
		"opencode": opencodeSentinel, "pi": piSentinel, "hermes": hermesSentinel, "amp": ampSentinel,
	} {
		t.Run(id, func(t *testing.T) {
			e, dir := agentDir(t, "linux", id)
			installBeside(t, e, dir, id, files)
			foreignStays(t, e, filepath.Join(dir, filepath.FromSlash(files[0].name)))
		})
	}
}

// installBeside adds and removes the plugin of Sentinel beside the integration and a plugin of someone else.
func installBeside(t *testing.T, e Env, dir, id string, files []pluginFile) {
	t.Helper()
	main := filepath.Join(dir, filepath.FromSlash(files[0].name))
	other := filepath.Join(filepath.Dir(main), "mine.js")
	if err := os.MkdirAll(filepath.Dir(main), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, other, "mine")
	if id != "amp" { // Amp has no integration
		must(t)(Install(e, id))
	}
	if s := guardStatus(t, e, id); s.State != GuardMissing || s.Problem != "" {
		t.Fatalf("before %+v", s)
	}
	must(t)(SetGuards(e, testGuard, false))
	if s := guardStatus(t, e, id); s.State != GuardPresent || s.Problem != "" {
		t.Fatalf("after %+v", s)
	}
	got := read(t, main)
	if strings.Contains(got, "QCREW_INTEGRATION_ID") || strings.Contains(got, "@") &&
		(strings.Contains(got, "@AGENT@") || strings.Contains(got, "@TIMEOUT@")) {
		t.Errorf("plugin %s", got)
	}
	if again := must(t)(SetGuards(e, testGuard, false)); len(again) != 0 {
		t.Errorf("a second time changes %v", again)
	}
	if id != "amp" {
		integrationLeaves(t, e, id)
	}
	must(t)(SetGuards(e, testGuard, true))
	wantNoFiles(t, dir, files)
	if read(t, other) != "mine" {
		t.Error("a plugin of someone else changed")
	}
	if id == "hermes" {
		onlyIntegrationStaysOn(t, dir)
	}
}

func wantNoFiles(t *testing.T, dir string, files []pluginFile) {
	t.Helper()
	for _, f := range files {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f.name))); !os.IsNotExist(err) {
			t.Errorf("%s is left", f.name)
		}
	}
}

// onlyIntegrationStaysOn reads which plugins config.yaml of Hermes still switches on.
func onlyIntegrationStaysOn(t *testing.T, dir string) {
	t.Helper()
	config := read(t, filepath.Join(dir, "config.yaml"))
	if strings.Contains(config, sentinelPlugin) || !strings.Contains(config, hermesPlugin) {
		t.Errorf("config %s", config)
	}
}

// integrationLeaves removes the integration and adds it again, which leaves the plugin of Sentinel.
func integrationLeaves(t *testing.T, e Env, id string) {
	t.Helper()
	must(t)(Remove(e, id))
	if s := guardStatus(t, e, id); s.State != GuardPresent {
		t.Errorf("without the integration %+v", s)
	}
	must(t)(Install(e, id))
}

// foreignStays leaves a file of someone else under the name of the plugin alone.
func foreignStays(t *testing.T, e Env, main string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(main), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, main, "theirs")
	if _, err := SetGuards(e, testGuard, false); err == nil {
		t.Error("overwrote")
	}
	must(t)(SetGuards(e, testGuard, true))
	if read(t, main) != "theirs" {
		t.Error("removed")
	}
}

func TestSentinelPluginDoubts(t *testing.T) {
	for _, id := range []string{"opencode", "amp"} {
		e, _ := agentDir(t, "linux", id)
		must(t)(SetGuards(e, testGuard, false))
		if s := guardStatus(t, e, id); !s.Unsure || s.Doubt == "" {
			t.Errorf("%s %+v", id, s)
		}
	}
	e, dir := agentDir(t, "linux", "hermes")
	write(t, filepath.Join(dir, "config.yaml"), "plugins:\n  disabled:\n    - qcrew-sentinel\n")
	must(t)(SetGuards(e, testGuard, false))
	if s := guardStatus(t, e, "hermes"); s.Doubt == "" || s.Unsure {
		t.Errorf("hermes %+v", s)
	}
	e, _ = agentDir(t, "windows", "amp")
	if slices.ContainsFunc(GuardStatuses(e, testGuard), func(s GuardStatus) bool { return s.ID == "amp" }) {
		t.Error("Amp on Windows")
	}
	if done := must(t)(SetGuards(e, testGuard, false)); len(done) != 0 {
		t.Errorf("Amp on Windows: %v", done)
	}
}

// sentinelCall is what a plugin made of one call of a tool.
type sentinelCall struct {
	Refusal string // the reason, "" to let the call run
	Asked   struct {
		Tool  string            `json:"tool_name"`
		Input map[string]string `json:"tool_input"`
		Cwd   string            `json:"cwd"`
		Event string            `json:"hook_event_name"`
	}
	Args string // of qcrew, "" if it did not run
}

// The harnesses load plugin, call it for the tool of the agent and print the
// reason with which the call was refused.
var sentinelHarness = map[string]string{
	"opencode": `
const hooks = await plugin.server({ directory: "/work" });
const run = hooks["tool.execute.before"];
try { await run?.({ tool: TOOL }, { args: INPUT }); console.log(""); } catch (e) { console.log(e.message); }`,
	"opencode2": `
let run;
await plugin.setup({ location: { directory: "/work" }, tool: { hook: async (_, f) => { run = f; } } });
try { await run?.({ tool: TOOL, input: INPUT }); console.log(""); } catch (e) { console.log(e.message); }`,
	"pi": `
let run;
plugin({ on: (_, f) => { run = f; } });
const answer = await run?.({ toolName: TOOL, input: INPUT }, { cwd: "/work" });
console.log(answer?.block ? answer.reason : "");`,
	"amp": `
let run;
plugin({
  on: (_, f) => { run = f; },
  system: { workspaceRoot: "file:///work" },
  helpers: {
    filePathFromURI: (uri) => uri.slice(7),
    shellCommandFromToolCall: (e) => (e.tool === "shell_command" ? { command: e.input.command, dir: "sub" } : null),
  },
});
const answer = await run?.({ tool: TOOL, input: INPUT });
console.log(answer?.action === "reject-and-continue" ? answer.message : "");`,
}

const sentinelHermesHarness = `
import sys, types
def module(name, **parts):
    m = types.ModuleType(name)
    m.__dict__.update(parts)
    sys.modules[name] = m
module("tools")
module("tools.approval", get_current_session_key=lambda default="": "key")
module("tools.terminal_tool", get_session_cwd=lambda key: "/work")
module("tools.file_tools", _resolve_base_dir=lambda task: "/work")
import plugin, json
hooks = {}
class Ctx:
    def register_hook(self, name, run):
        hooks[name] = run
plugin.register(Ctx())
answer = hooks["pre_tool_call"](tool_name=json.loads(sys.argv[1]), args=json.loads(sys.argv[2]))
print(answer["message"] if answer else "")
`

// callPlugin runs the plugin of agent with a qcrew that does what answer says.
func callPlugin(t *testing.T, agent, tool, input, answer string, crew bool) sentinelCall {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script as qcrew")
	}
	id, runner, name, plugin := strings.TrimSuffix(agent, "2"), "node", "main.mjs", "plugin.mjs"
	files := map[string][]pluginFile{
		"opencode": opencodeSentinel, "pi": piSentinel, "hermes": hermesSentinel, "amp": ampSentinel,
	}[id]
	if id == "hermes" {
		runner, name, plugin = "python3", "main.py", "plugin.py"
	}
	program, err := exec.LookPath(runner)
	if err != nil {
		t.Skip("no " + runner)
	}
	// The plugin waits half a second for qcrew here.
	data, err := guardAsset(Guard{Command: testGuard.Command, Timeout: pluginReserve + time.Second/2},
		id, files[0].asset)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write(t, filepath.Join(dir, plugin), string(data))
	quoted, _ := json.Marshal(tool)
	main, args := sentinelHermesHarness, []string{filepath.Join(dir, name), string(quoted), input}
	if id != "hermes" {
		main = `import plugin from "./plugin.mjs";` + strings.NewReplacer("TOOL", string(quoted), "INPUT", input).
			Replace(sentinelHarness[agent])
		args = args[:1]
	}
	write(t, filepath.Join(dir, name), main)
	bin, record := filepath.Join(dir, "qcrew"), filepath.Join(dir, "record")
	if answer != "missing" {
		script := "#!/bin/sh\necho \"$*\" > '" + record + ".args'\ncat > '" + record + "'\n" + answer + "\n"
		if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	pane := map[bool]string{true: "p"}[crew]
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Env = append(os.Environ(), "QCREW_PANE_ID="+pane, "QCREW_SESSION=s", "QCREW_BIN_PATH="+bin,
		"PATH=/usr/bin:/bin", "PYTHONDONTWRITEBYTECODE=1")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%v: %s", err, err.(*exec.ExitError).Stderr)
	}
	call := sentinelCall{Refusal: strings.TrimSpace(string(out))}
	if b, err := os.ReadFile(record); err == nil {
		if err := json.Unmarshal(b, &call.Asked); err != nil {
			t.Fatalf("%v: %s", err, b)
		}
		call.Args = strings.TrimSpace(read(t, record+".args"))
	}
	return call
}

var pluginShells = map[string]struct{ tool, cwd string }{
	"opencode": {"bash", "/work"}, "opencode2": {"shell", "/work"}, "pi": {"bash", "/work"},
	"amp": {"shell_command", "/work/sub"}, "hermes": {"terminal", "/work"},
}

func TestSentinelPluginDecides(t *testing.T) {
	const command = `{"command": "git reset --hard"}`
	deny := `echo '{"hookSpecificOutput":{"permissionDecision":"deny","permissionDecisionReason":"no reset"}}'`
	for agent, shell := range pluginShells {
		t.Run(agent, func(t *testing.T) {
			wantTool, wantEvent, refuse := "Bash", "PreToolUse", deny
			if agent == "hermes" {
				wantTool, wantEvent = "terminal", "pre_tool_call"
				refuse = `echo '{"action":"block","message":"no reset"}'`
			}
			call := callPlugin(t, agent, shell.tool, command, refuse, true)
			if call.Refusal != "no reset" || call.Args != "sentinel-hook "+strings.TrimSuffix(agent, "2") {
				t.Errorf("deny %+v", call)
			}
			if a := call.Asked; a.Tool != wantTool || a.Event != wantEvent || a.Cwd != shell.cwd ||
				a.Input["command"] != "git reset --hard" {
				t.Errorf("asked %+v", a)
			}
			if call := callPlugin(t, agent, shell.tool, command, "", true); call.Refusal != "" || call.Args == "" {
				t.Errorf("allow %+v", call)
			}
			// Tools that run no command are checked too.
			call = callPlugin(t, agent, "read", `{"path": ".env"}`, "", true)
			if call.Asked.Tool != "read" || call.Asked.Input["path"] != ".env" {
				t.Errorf("file tool %+v", call)
			}
			if call := callPlugin(t, agent, shell.tool, command, refuse, false); call.Refusal != "" || call.Args != "" {
				t.Errorf("outside of Crew %+v", call)
			}
			failuresRefuse(t, agent, shell.tool, command)
		})
	}
}

func failuresRefuse(t *testing.T, agent, tool, input string) {
	t.Helper()
	for name, answer := range map[string]string{
		"missing": "missing", "crash": "exit 1", "garbled": "echo what", "other": `echo '{"a":1}'`,
		"slow": "exec sleep 20",
	} {
		call := callPlugin(t, agent, tool, input, answer, true)
		if !strings.Contains(call.Refusal, "Qatlas Crew Sentinel blocked") {
			t.Errorf("%s: %+v", name, call)
		}
	}
}
