package integration

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

//go:embed assets
var assets embed.FS

// target is one agent with an integration.
type target struct {
	// id is the name under which qcrew finds the agent in a pane.
	id, name string
	version  int // of the hook script
	// noWindows keeps the integration off the list on Windows.
	noWindows bool
	// actions means each hook entry tells the script what happened.
	actions bool
	// createsDir installs for an agent that has not made its folder yet.
	createsDir bool
	// minVersion of the agent, "" for any.
	minVersion string
	// replies means the agent reads a JSON object from the output of a hook.
	replies func(goos string) bool
	// dir is the settings folder of the agent.
	dir func(Env) (string, error)
	// found reports whether the agent is on the machine.
	found func(e Env, dir string) bool
	// script is where the hook script goes.
	script func(e Env, dir string) string
	// command is what the settings run, nil for hookCommand.
	command func(goos, path string) string
	// settings plans the entries that make the agent run command.
	settings func(e Env, dir, command string, remove bool) ([]*edit, error)
	// plugin are the files of an integration the agent loads itself, in place
	// of script and command; settings may be nil then.
	plugin []pluginFile
	// apart refuses a settings folder in which an installation would do harm.
	apart func(e Env, dir string) error
}

func (t target) supported(goos string) bool { return !t.noWindows || goos != "windows" }

var targets = []target{
	{
		id: "claude", name: "Claude Code", version: 1,
		dir: configDir("CLAUDE_CONFIG_DIR", ".claude"), found: program("claude"),
		script: inHooks, settings: claudeSettings,
	},
	{
		id: "codex", name: "Codex", version: 1,
		dir:    configDir("CODEX_HOME", ".codex"),
		found:  func(e Env, dir string) bool { return onPath(e, "codex") || standaloneCodex(e, dir) },
		script: inRoot, settings: codexSettings,
	},
	{
		id: "copilot", name: "GitHub Copilot CLI", version: 1,
		dir: configDir("COPILOT_HOME", ".copilot"), found: program("copilot"),
		script: inHooks, settings: copilotSettings,
	},
	{
		id: "devin", name: "Devin CLI", version: 1,
		dir: devinDir, found: program("devin"),
		script: inRoot, settings: devinSettings,
	},
	{
		id: "droid", name: "Droid", version: 1,
		dir: configDir("", ".factory"), found: program("droid"),
		script: inHooks, settings: droidSettings,
	},
	{
		id: "qodercli", name: "Qoder CLI", version: 1,
		dir: configDir("QODER_CONFIG_DIR", ".qoder"), found: qoder,
		script: inHooks, settings: qoderSettings,
	},
	{
		id: "qwen", name: "Qwen Code", version: 1,
		dir: configDir("QWEN_HOME", ".qwen"), found: program("qwen"),
		script: inHooks, settings: qwenSettings,
	},
	{
		id: "cursor", name: "Cursor Agent", version: 1,
		replies: func(goos string) bool { return goos == "windows" },
		dir:     configDir("CURSOR_CONFIG_DIR", ".cursor"), found: program("cursor-agent"),
		script: inRoot, settings: cursorSettings,
	},
	{
		id: "agy", name: "Antigravity CLI", version: 1,
		replies: func(string) bool { return true },
		// Antigravity reads global hooks from here, not from its data folder.
		dir:   configDir("ANTIGRAVITY_CLI_CONFIG_DIR", filepath.Join(".gemini", "config")),
		found: program("agy"), script: inHooks, command: encodedCommand, settings: agySettings,
	},
	{
		id: "grok", name: "Grok CLI", version: 1,
		dir: configDir("GROK_HOME", ".grok"), found: program("grok"),
		script: inHooks, command: grokCommand, settings: grokSettings,
	},
	{
		id: "kimi", name: "Kimi Code", version: 1, actions: true, minVersion: "0.14.0",
		dir: configDir("KIMI_CODE_HOME", ".kimi-code"), found: program("kimi"),
		script: inHooks, settings: kimiSettings,
	},
	{
		id: "mastracode", name: "MastraCode", version: 1, actions: true, createsDir: true,
		dir: configDir("", ".mastracode"), found: program("mastracode"),
		script: inHooks, command: mastracodeCommand, settings: mastracodeSettings,
	},
	{
		id: "pi", name: "Pi", version: 1,
		dir: piDir, found: program("pi"),
		plugin: []pluginFile{{name: "extensions/qcrew-agent-state.ts", asset: "pi.ts"}},
	},
	{
		id: "omp", name: "OMP", version: 1,
		dir: ompDir, found: program("omp"), apart: ompApart,
		// A name of its own, so that neither takes the file of the other for its own.
		plugin: []pluginFile{{name: "extensions/qcrew-omp-agent-state.ts", asset: "omp.ts"}},
	},
	{
		id: "hermes", name: "Hermes Agent", version: 1,
		dir: hermesDir, found: hermes, settings: hermesSettings,
		plugin: []pluginFile{
			{name: "plugins/" + hermesPlugin + "/__init__.py", asset: "hermes.py"},
			{name: "plugins/" + hermesPlugin + "/plugin.yaml", asset: "hermes.yaml"},
		},
	},
	{
		id: "opencode", name: "OpenCode", version: 1,
		dir: opencodeDir, found: program("opencode"), settings: opencodeSettings,
		plugin: []pluginFile{
			{name: "plugins/qcrew-agent-state.js", asset: "opencode.js"},
			{name: tuiPlugin, asset: "opencode-tui.js"},
			{name: tuiFolder + "/tui.js", asset: "opencode-tui-v2.js", ownFolder: true},
		},
	},
	{
		id: "kilo", name: "Kilo Code", version: 1,
		dir: kiloDir, found: kilo,
		plugin: []pluginFile{{name: "plugin/qcrew-agent-state.js", asset: "kilo.js"}},
	},
	{
		id: "letta", name: "Letta Code", version: 1, noWindows: true,
		dir: configDir("", ".letta"), found: program("letta"),
		script: inHooks, settings: lettaSettings,
	},
}

func program(name string) func(Env, string) bool {
	return func(e Env, _ string) bool { return onPath(e, name) }
}

func qoder(e Env, _ string) bool {
	if e.GOOS != "windows" {
		return onPath(e, "qodercli")
	}
	return slices.ContainsFunc([]string{"qodercli", "qoder", "qoderclicn", "qodercn"},
		func(name string) bool { return onPath(e, name) })
}

func inRoot(e Env, dir string) string { return filepath.Join(dir, scriptName(e.GOOS)) }

func inHooks(e Env, dir string) string { return filepath.Join(dir, "hooks", scriptName(e.GOOS)) }

func devinDir(e Env) (string, error) {
	base := e.Vars["XDG_CONFIG_HOME"]
	if base == "" && e.GOOS == "windows" {
		base = e.Vars["APPDATA"]
	}
	if base == "" {
		return configDir("", filepath.Join(".config", "devin"))(e)
	}
	// Made absolute before the join, which would hide an empty part.
	dir, err := configDir("base", "")(Env{Home: e.Home, Vars: map[string]string{"base": base}})
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "devin"), nil
}

func configDir(variable, name string) func(Env) (string, error) {
	return func(e Env) (string, error) {
		dir := e.Vars[variable]
		switch {
		case dir == "":
			if e.Home == "" {
				return "", errors.New("the home folder is not set")
			}
			dir = filepath.Join(e.Home, name)
		case dir == "~" || strings.HasPrefix(dir, "~/") || strings.HasPrefix(dir, `~\`):
			if e.Home == "" {
				return "", errors.New("the home folder is not set")
			}
			dir = filepath.Join(e.Home, dir[1:])
		}
		if !filepath.IsAbs(dir) {
			return "", fmt.Errorf("the settings folder %q is not an absolute path", dir)
		}
		return dir, nil
	}
}

func scriptName(goos string) string {
	if goos == "windows" {
		return "qcrew-agent-state.ps1"
	}
	return "qcrew-agent-state.sh"
}

// asset is the hook script of the integration.
func (t target) asset(goos string) ([]byte, error) {
	data, err := assets.ReadFile("assets/hook" + filepath.Ext(scriptName(goos)))
	if err != nil {
		return nil, err
	}
	text := string(data)
	if t.actions {
		argument := `"$1"`
		if goos == "windows" {
			argument = `$($args[0])`
		}
		text = strings.ReplaceAll(text, "--hook @AGENT@", "--hook @AGENT@ "+argument)
	}
	text = strings.ReplaceAll(text, "@AGENT@", t.id)
	if t.replies != nil && t.replies(goos) {
		// Every way out of the script answers.
		reply := "echo '{}'; exit 0"
		if goos == "windows" {
			reply = "'{}'; exit 0"
		}
		text = strings.ReplaceAll(text, "exit 0", reply)
	}
	return []byte(text), nil
}

func ownScript(data []byte, id string) bool { return marked(data, "QCREW_INTEGRATION_ID="+id) }

// marked reports whether a comment line of data is mark.
func marked(data []byte, mark string) bool {
	for _, comment := range []string{"# ", "// "} {
		line := comment + mark
		if bytes.Contains(data, []byte(line+"\n")) || bytes.Contains(data, []byte(line+"\r\n")) {
			return true
		}
	}
	return false
}

// FindProgram returns the program name on the search path of e, "" for none.
func FindProgram(e Env, name string) string { return findOnPath(e, name) }

func onPath(e Env, name string) bool { return findOnPath(e, name) != "" }

// findOnPath returns the program name on the search path of e, "" for none.
func findOnPath(e Env, name string) string {
	names := []string{name}
	if e.GOOS == "windows" {
		names = []string{name, name + ".exe", name + ".cmd", name + ".bat", name + ".ps1"}
	}
	for _, dir := range filepath.SplitList(e.Vars["PATH"]) {
		if !filepath.IsAbs(dir) {
			continue
		}
		for _, n := range names {
			if path := filepath.Join(dir, n); executable(e.GOOS, path) {
				return path
			}
		}
	}
	return ""
}

func executable(goos, path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && (goos == "windows" || info.Mode().Perm()&0o111 != 0)
}

// standaloneCodex finds a Codex that is not on the search path.
func standaloneCodex(e Env, dir string) bool {
	releases := filepath.Join(dir, "packages", "standalone", "releases")
	entries, err := os.ReadDir(releases)
	if err != nil {
		return false
	}
	name := "codex"
	if e.GOOS == "windows" {
		name = "codex.exe"
	}
	for _, entry := range entries {
		if executable(e.GOOS, filepath.Join(releases, entry.Name(), "bin", name)) {
			return true
		}
	}
	return false
}
