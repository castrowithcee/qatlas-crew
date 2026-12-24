package integration

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// pluginHarness loads a plugin into a fake agent. step tells the agent what
// happens and waits until the fake qcrew has the number of reports.
const pluginHarness = `
import fs from "node:fs";
import install from "./plugin.mjs";

const handlers = {};
const events = {};
let loaded = false;
install({
  on: (name, run) => { loaded = true; handlers[name] = run; },
  events: { on: (name, run) => { events[name] = run; } },
});
let idle = true;
const ctx = {
  mode: process.env.MODE ?? "tui",
  hasUI: process.env.MODE !== "rpc",
  isIdle: () => idle,
  sessionManager: { getSessionFile: () => process.env.SESSION_FILE, getSessionId: () => "the-id" },
};
const count = () => {
  try { return fs.readFileSync(process.env.RECORD, "utf8").split("\n").length - 1; } catch { return 0; }
};
async function step(want, name, event = {}, busy) {
  if (busy !== undefined) idle = !busy;
  (handlers[name] ?? events[name])?.(event, ctx);
  const deadline = Date.now() + 20000;
  while (count() < want) {
    if (Date.now() > deadline) throw new Error("no report after " + name);
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}
`

// reporter is a fake qcrew that appends its arguments to the record.
func reporter(t *testing.T, dir, first string) (bin, record string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script as qcrew")
	}
	bin, record = filepath.Join(dir, "qcrew"), filepath.Join(dir, "record")
	script := "#!/bin/sh\n" + first + "\necho \"$*\" >> '" + record + "'\nexit 1\n"
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return bin, record
}

func runPlugin(t *testing.T, agent, steps string, env ...string) (dir string) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node")
	}
	i := slices.IndexFunc(targets, func(x target) bool { return x.id == agent })
	data, err := targets[i].own(Env{}, "")[0].asset()
	if err != nil {
		t.Fatal(err)
	}
	dir = t.TempDir()
	write(t, filepath.Join(dir, "plugin.mjs"), string(data))
	write(t, filepath.Join(dir, "main.mjs"), pluginHarness+steps)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, filepath.Join(dir, "main.mjs"))
	cmd.Env = append(os.Environ(), "QCREW_PANE_ID=p", "QCREW_SESSION=s", "OMPCODE=",
		"QCREW_OMP_IDLE_DEBOUNCE_MS=0", "QCREW_OMP_RETRY_GRACE_MS=200", "SESSION_FILE=/tmp/s.jsonl")
	cmd.Env = append(cmd.Env, env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v: %s", agent, err, out)
	}
	return dir
}

// reports reads the record as one word per report: its state or start reason.
func reports(t *testing.T, agent, record string) []string {
	t.Helper()
	var out []string
	var last string
	for _, line := range strings.Split(strings.TrimSpace(read(t, record)), "\n") {
		prefix := "pane report-agent --source=qcrew:" + agent + " --agent-name=" + agent + " --seq="
		rest, ok := strings.CutPrefix(line, prefix)
		seq, rest, _ := strings.Cut(rest, " ")
		if !ok || len(seq) < len(last) || len(seq) == len(last) && seq <= last {
			t.Errorf("%s: %q after %s", agent, line, last)
		}
		last = seq
		word := "session"
		for _, flag := range strings.Fields(rest) {
			name, value, _ := strings.Cut(flag, "=")
			switch name {
			case "--state", "--start":
				word = value
			case "--session-path", "--session-id":
				if value != "/tmp/s.jsonl" && value != "the-id" {
					t.Errorf("%s: %q", agent, line)
				}
			}
		}
		out = append(out, word)
	}
	return out
}

func TestPiPlugin(t *testing.T) {
	bin, record := reporter(t, t.TempDir(), `case "$*" in *--start=*) sleep 0.2;; esac`)
	runPlugin(t, "pi", `
await step(2, "session_start", { reason: "new" });
await step(4, "agent_start", {}, true);
await step(4, "agent_settled");
await step(5, "herdr:blocked", { active: true });
await step(5, "agent_settled", {}, false);
await step(6, "herdr:blocked", { active: false });
`, "QCREW_BIN_PATH="+bin, "RECORD="+record)
	want := []string{"new", "idle", "session", "working", "blocked", "idle"}
	if got := reports(t, "pi", record); !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

func TestOmpPlugin(t *testing.T) {
	bin, record := reporter(t, t.TempDir(), "")
	runPlugin(t, "omp", `
await step(2, "session_start");
await step(4, "session_switch", { reason: "fork" });
await step(6, "agent_start", {}, true);
await step(7, "tool_approval_requested");
await step(8, "tool_approval_resolved");
await step(9, "tool_execution_start", { toolName: "ask" });
await step(10, "tool_execution_end", { toolName: "ask" });
await step(10, "agent_end", { willContinue: true });
await step(10, "agent_end", { messages: [{ role: "assistant", stopReason: "error", errorMessage: "429" }] });
await step(11, "none");
await step(11, "agent_end", { messages: [] });
await step(13, "agent_start");
await step(14, "agent_end", { messages: [] }, false);
`, "QCREW_BIN_PATH="+bin, "RECORD="+record)
	want := []string{"startup", "idle", "fork", "idle", "startup", "working", "blocked", "working", "blocked", "working",
		"blocked", "startup", "working", "idle"}
	if got := reports(t, "omp", record); !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

func TestPluginsStaySilent(t *testing.T) {
	bin, record := reporter(t, t.TempDir(), "")
	steps := `
await step(0, "session_start");
await step(0, "agent_start");
await new Promise((resolve) => setTimeout(resolve, 100));
`
	for _, tt := range []struct{ agent, env string }{
		{"pi", "QCREW_PANE_ID="}, {"pi", "QCREW_SESSION="}, {"pi", "MODE=rpc"},
		{"omp", "QCREW_PANE_ID="}, {"omp", "OMPCODE=1"}, {"omp", "MODE=rpc"},
	} {
		runPlugin(t, tt.agent, steps, "QCREW_BIN_PATH="+bin, "RECORD="+record, tt.env)
		if _, err := os.Stat(record); !os.IsNotExist(err) {
			t.Errorf("%s %s: reported %s", tt.agent, tt.env, read(t, record))
		}
	}
}

// A missing qcrew fails nothing, and a slow one does not keep the agent from
// ending while its report still arrives.
func TestPluginDoesNotHoldTheAgent(t *testing.T) {
	runPlugin(t, "pi", `await step(0, "session_start");`, "QCREW_BIN_PATH=/nowhere/qcrew")
	dir := t.TempDir()
	gate := filepath.Join(dir, "gate")
	// The report waits until the agent has ended, for ten seconds at most.
	bin, record := reporter(t, dir,
		"i=0; while [ ! -e '"+gate+"' ] && [ $i -lt 200 ]; do sleep 0.05; i=$((i+1)); done")
	runPlugin(t, "pi", `await step(0, "session_start");`, "QCREW_BIN_PATH="+bin, "RECORD="+record)
	if _, err := os.Stat(record); !os.IsNotExist(err) {
		t.Fatal("the agent waited for its report")
	}
	write(t, gate, "")
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if data, _ := os.ReadFile(record); strings.HasSuffix(string(data), "\n") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the report did not arrive")
		}
	}
}

const hermesHarness = `
import importlib.util, os, sys, time

spec = importlib.util.spec_from_file_location("plugin", sys.argv[1])
plugin = importlib.util.module_from_spec(spec)
spec.loader.exec_module(plugin)
hooks = {}

class Context:
    def register_hook(self, name, run):
        hooks[name] = run

plugin.register(Context())

def step(want, name, **kwargs):
    hooks[name](**kwargs)
    deadline = time.time() + 20
    while True:
        try:
            with open(os.environ["RECORD"]) as record:
                count = record.read().count("\n")
        except FileNotFoundError:
            count = 0
        if count >= want:
            return
        assert time.time() < deadline, "no report after " + name
        time.sleep(0.01)

step(1, "on_session_start", session_id="--a", platform="tui")
step(1, "pre_llm_call", session_id="a", platform="tui")
step(1, "pre_llm_call", session_id="child", platform="subagent")
step(1, "on_session_start", session_id="", platform="cli")
step(2, "on_session_reset", session_id="b", platform="acp")
step(3, "pre_llm_call", session_id="c", platform="cli")
`

func TestHermesPlugin(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("no python3")
	}
	dir := t.TempDir()
	bin, record := reporter(t, dir, "")
	i := slices.IndexFunc(targets, func(x target) bool { return x.id == "hermes" })
	data, err := targets[i].own(Env{}, "")[0].asset()
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "plugin.py"), string(data))
	write(t, filepath.Join(dir, "main.py"), hermesHarness)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, "-I", "-B", filepath.Join(dir, "main.py"), filepath.Join(dir, "plugin.py"))
	cmd.Env = append(os.Environ(), "QCREW_PANE_ID=p", "QCREW_SESSION=s", "QCREW_BIN_PATH="+bin, "RECORD="+record)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	lines := strings.Split(strings.TrimSpace(read(t, record)), "\n")
	want := []string{"--session-id=--a --start=startup", "--session-id=b --start=new", "--session-id=c --start=resume"}
	if len(lines) != len(want) {
		t.Fatalf("%q", lines)
	}
	for i, line := range lines {
		if !strings.HasPrefix(line, "pane report-agent --source=qcrew:hermes --agent-name=hermes --seq=") ||
			!strings.HasSuffix(line, want[i]) {
			t.Errorf("%q, want %q", line, want[i])
		}
	}
}
