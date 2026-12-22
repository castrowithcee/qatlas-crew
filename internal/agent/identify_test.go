package agent

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/pty"
)

// Most cases are adapted from herdr (src/detect/mod.rs, Apache-2.0, see
// THIRD_PARTY_NOTICES.md). All of them hold on every system: the paths of the
// other systems must not confuse the detection.

func bundled(t testing.TB) *Catalog {
	t.Helper()
	c, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// proc makes a process as package pty reports it: the name is the one of the
// program file.
func proc(args ...string) pty.Process {
	name := args[0]
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	return pty.Process{Name: strings.TrimSuffix(strings.TrimPrefix(name, "-"), ".exe"), Args: args}
}

func TestIdentifyNames(t *testing.T) {
	c := bundled(t)
	for name, want := range map[string]string{
		"pi": "pi", "claude": "claude", "claude-code": "claude", "codex": "codex", "gemini": "gemini",
		"cursor": "cursor", "cursor-agent": "cursor", "devin": "devin", "devin-cli": "devin",
		"agy": "agy", "antigravity-cli": "agy", "cline": "cline", "omp": "omp",
		"mastracode": "mastracode", "mastra-code": "mastracode", "opencode": "opencode", "opencode.exe": "opencode",
		"opencode2": "opencode", "opencode2.exe": "opencode", "kimi": "kimi", "Kimi Code": "kimi", "kiro": "kiro",
		"kiro-cli": "kiro", "copilot": "copilot", "ghcs": "copilot", "grok": "grok", "grok-build": "grok",
		"hermes": "hermes", "hermes-agent": "hermes", "kilo": "kilo", "kilo-code": "kilo", "qwen": "qwen",
		"Qwen Code": "qwen", "letta": "letta", "Letta Code": "letta", "maki": "maki", "muse": "muse",
		"muse-code": "muse", "muse-cli": "muse", "muse-bin-0.1.0-R708.1": "muse", "muse-bin-1.2.3": "muse",
		"/home/user/.local/bin/muse-bin-0.2.1-R1215.1": "muse", `C:\Users\user\muse-bin-0.2.1-R1215.1.exe`: "muse",
		"Pi": "pi", "CLAUDE": "claude", "Codex": "codex", "Devin": "devin",

		"bash": "", "zsh": "", "vim": "", "node": "", "museum": "", "muse-helper": "", "muser": "", "musescore": "",
		"muse-bin": "", "muse-bin-": "", "muse-binary": "", "MainThread": "", "": "",
	} {
		if got := c.byName(name); got != want {
			t.Errorf("byName(%q) = %q, want %q", name, got, want)
		}
	}
}

const (
	npm    = `C:\Users\user\AppData\Roaming\npm\`
	cursor = `C:\Users\user\AppData\Local\cursor-agent\versions\2026.08.11-e8db854\`
	piPkg  = `node_modules\@earendil-works\pi-coding-agent\`
)

var identifyCases = []struct {
	want string
	args []string
}{
	// Programs of their own.
	{"claude", []string{"claude", "--resume"}},
	{"cline", []string{"/home/user/.npm/lib/node_modules/cline/bin/.cline", "--tui"}},
	{"cline", []string{npm + `node_modules\@cline\cli-windows-x64\bin\cline.exe`, "--tui"}},
	{"codex", []string{"/etc/profiles/per-user/user/bin/codex", "--model", "gpt-5"}},
	{"claude", []string{"/nix/store/example/bin/claude-code"}},
	{"opencode", []string{"/home/user/.local/share/pnpm/global/node_modules/opencode-ai/bin/opencode.exe"}},
	{"", []string{"/path/to/.cline-helper"}},
	{"", []string{"/tmp/my-codex-helper"}},
	{"", []string{"/path/to/other", "/path/to/cline"}},
	{"", []string{"vim", "claude"}},

	// node and bun.
	{"codex", []string{"node", "/path/to/bin/codex"}},
	{"codex", []string{"node", "--import", "/path/to/hook.js", "/path/to/bin/codex"}},
	{"codex", []string{"node", "--", "/path/to/bin/codex"}},
	{"qwen", []string{"node", "/home/user/.fnm/bin/qwen"}},
	{"qwen", []string{"node.exe", npm + `node_modules\@qwen-code\qwen-code\dist\index.js`}},
	{"cline", []string{`C:\Program Files\nodejs\node.exe`, npm + `node_modules\cline\bin\cline`}},
	{"claude", []string{"node", "/usr/lib/node_modules/@anthropic-ai/claude-code/cli.js"}},
	{"gemini", []string{"node", "--no-warnings", "/usr/lib/node_modules/@google/gemini-cli/dist/index.js"}},
	{"cursor", []string{cursor + "node.exe", cursor + "index.js"}},
	{"omp", []string{"bun", "/home/user/.bun/bin/omp"}},
	{"omp", []string{"bun.exe", npm + `node_modules\@oh-my-pi\pi-coding-agent\dist\cli.js`}},
	{"pi", []string{"node.exe", npm + piPkg + `dist\cli.js`}},
	{"pi", []string{"node.exe", `C:\pi-node\current/node_modules/@earendil-works/pi-coding-agent/dist/bundle/cli.js`}},
	{"mastracode", []string{"node.exe", npm + `node_modules\mastracode\dist\cli.js`}},
	{"kimi", []string{"node.exe", `C:\prefix\node_modules\@moonshot-ai\kimi-code\dist\main.mjs`}},
	{"", []string{"node"}},
	{"", []string{"node", "/path/to/other.js", "cline"}},
	{"", []string{"node", "/path/to/cline-helper"}},
	{"", []string{"node", "-e", "cline"}},
	{"", []string{"node", "--eval=1", "/tmp/codex"}},
	{"", []string{"node", "-e", "setTimeout(() => {}, 60000)", "/tmp/codex"}},
	{"", []string{"node.exe", cursor + `scripts\postinstall.js`}},
	{"", []string{"node.exe", cursor + `index.exe`}},
	{"", []string{"bun.exe", npm + `node_modules\@oh-my-pi\pi-coding-agent\dist\setup.js`}},
	{"", []string{"node.exe", npm + piPkg + `scripts\build.js`}},
	{"", []string{"node.exe", npm + piPkg + `dist\bundle\update.js`}},
	{"", []string{"node.exe", npm + piPkg + `dist\cli.exe`}},
	{"", []string{"node.exe", npm + piPkg + `dist\cli.js\other.js`}},
	{"", []string{"node.exe", `C:\workspace\dist\bundle\cli.js`}},
	{"", []string{"node.exe", `C:\workspace\node_modules\other-package\dist\bundle\cli.js`}},

	// python and shells.
	{"hermes", []string{"/nix/store/example/bin/python3.12", "/nix/store/example/bin/hermes", "--resume", "id"}},
	{"codex", []string{"python3", "/tmp/codex", "--model", "gpt-5"}},
	{"codex", []string{"python.exe", "-X", "utf8", `C:\tools\codex`}},
	{"", []string{"python3", "-c", "import time; time.sleep(60)", "/tmp/codex"}},
	{"", []string{"python3", "-m", "codex"}},
	{"pi", []string{"/bin/sh", "/tmp/test-bin/pi"}},
	{"", []string{"bash", "-c", "sleep 60", "/tmp/codex"}},
	{"", []string{"bash", "-lc"}},
	{"", []string{"-bash"}},

	// cmd and PowerShell.
	{"codex", []string{"cmd.exe", "/D", "/S", "/C", npm + `codex.cmd --model gpt-5`}},
	{"codex", []string{"cmd.exe", "/d", "/c", `"C:\Program Files\tools\codex.cmd" --model gpt-5`}},
	{"claude", []string{"cmd.exe", "/k", "call claude"}},
	{"", []string{"cmd.exe"}},
	{"", []string{"cmd.exe", "/c", "echo claude"}},
	{"claude", []string{"powershell.exe", "-NoProfile", "-File", `C:\Users\user\Scripts\claude.ps1`}},
	{"claude", []string{"pwsh.exe", "-ExecutionPolicy", "Bypass", `C:\Users\user\Scripts\claude.ps1`}},
	{"claude", []string{"pwsh", "-NoProfile", "-Command", `& 'C:\Program Files\tools\claude.ps1' --resume`}},
	{"", []string{"powershell.exe", "-NoExit", "-Command", "function prompt { 'claude' }"}},
	{"", []string{"powershell.exe", "-EncodedCommand", "claude"}},
	{"", []string{"powershell.exe"}},
}

func TestIdentify(t *testing.T) {
	c := bundled(t)
	for _, tt := range identifyCases {
		if got := c.Identify(proc(tt.args...)); got != tt.want {
			t.Errorf("Identify(%q) = %q, want %q", tt.args, got, tt.want)
		}
	}
}

func TestIdentifyJob(t *testing.T) {
	c := bundled(t)
	mcp := proc("node", "/tmp/mcp/bin/codex")
	if got := c.Identify(proc("claude"), mcp); got != "claude" {
		t.Errorf("the leader is an agent: %q", got)
	}
	if got := c.Identify(proc("npx", "example"), proc("sh", "-c", "example"), mcp); got != "codex" {
		t.Errorf("the leader started an agent: %q", got)
	}
	if got := c.Identify(); got != "" {
		t.Errorf("no job: %q", got)
	}
}

func TestIdentifyFollowsLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need a privilege")
	}
	dir := t.TempDir()
	target, link := filepath.Join(dir, "cursor-agent"), filepath.Join(dir, "agent")
	if err := os.WriteFile(target, nil, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if got := bundled(t).Identify(proc(link, "--use-system-ca")); got != "cursor" {
		t.Errorf("got %q", got)
	}
}

func TestLook(t *testing.T) {
	c := bundled(t)
	own := func(args ...string) pty.Process { p := proc(args...); p.Own = true; return p }
	for _, tt := range []struct {
		job  []pty.Process
		want Front
	}{
		{nil, Front{}},
		{[]pty.Process{own("-zsh")}, Front{Own: true, Prompt: true}},
		{[]pty.Process{own("bash", "--login")}, Front{Own: true, Prompt: true}},
		{[]pty.Process{own("cmd.exe")}, Front{Own: true, Prompt: true}},
		{[]pty.Process{own("pwsh", "-NoLogo")}, Front{Own: true, Prompt: true}},
		{[]pty.Process{own("nu")}, Front{Own: true, Prompt: true}},
		{[]pty.Process{own("bash", "build.sh")}, Front{Own: true}},
		{[]pty.Process{own("bash", "-c", "make")}, Front{Own: true}},
		{[]pty.Process{own("cmd.exe", "/c", "build.bat")}, Front{Own: true}},
		{[]pty.Process{own("bash"), proc("make")}, Front{Own: true}},
		{[]pty.Process{own("claude")}, Front{Agent: "claude", Own: true}},
		{[]pty.Process{proc("vim")}, Front{Other: true}},
		{[]pty.Process{proc("bash")}, Front{Other: true}},
		{[]pty.Process{proc("codex")}, Front{Agent: "codex", Other: true}},
	} {
		if got := c.Look(tt.job...); got != tt.want {
			t.Errorf("Look(%+v) = %+v, want %+v", tt.job, got, tt.want)
		}
	}
}
