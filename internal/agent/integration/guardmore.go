package integration

import (
	"encoding/json"
	"path/filepath"
	"time"
)

// geminiCLI has no integration: it only gets the hook of Sentinel.
var geminiCLI = target{id: "gemini", name: "Gemini CLI", dir: geminiDir, found: program("gemini")}

// geminiDir follows GEMINI_CLI_HOME, which takes the place of the home folder.
func geminiDir(e Env) (string, error) {
	if home := e.Vars["GEMINI_CLI_HOME"]; home != "" {
		e.Home = home
	}
	return configDir("", ".gemini")(e)
}

// guardName is under which an agent lists the entry, where it names them.
const guardName = "qcrew-sentinel"

// shGuardCommand runs the command with sh, for an agent that hands it to a
// shell that may not read it.
func shGuardCommand(goos, argument, id string) string {
	command := guardCommand(goos, argument, id)
	if goos != "windows" {
		return "/bin/sh -c '" + command + "'"
	}
	return command
}

// copilotGuard uses a file of its own and names the command after the shell
// that runs it.
func copilotGuard(e Env, g Guard, dir string, remove bool) ([]*edit, error) {
	shell := "bash"
	if e.GOOS == "windows" {
		shell = "powershell"
	}
	command := guardCommand(e.GOOS, g.Command, "copilot")
	spec := hookSpec{events: []string{"preToolUse"}, command: command, mine: ownGuard, version: true,
		item: map[string]any{"type": "command", shell: command, "timeoutSec": g.seconds()}}
	return one(planHooks(filepath.Join(dir, "hooks", guardName+".json"), spec, remove))
}

// copilotDoubt is unsure: what the switch does in the settings of the user is
// not documented.
func copilotDoubt(_ Env, _ Guard, dir string) (string, bool, error) {
	reason, _, err := switchedOff(filepath.Join(dir, "settings.json"), "Copilot", "disableAllHooks")
	if reason != "" {
		reason = "Crew cannot tell whether the hook runs: " + reason
	}
	return reason, reason != "", err
}

// cursorGuard does without failClosed: with it, Cursor refuses a call for which
// the hook prints nothing, and an answer that allows might skip its question to
// the person.
func cursorGuard(e Env, g Guard, dir string, remove bool) ([]*edit, error) {
	command := shGuardCommand(e.GOOS, g.Command, "cursor")
	spec := hookSpec{events: []string{"preToolUse"}, command: command, mine: ownGuard, version: true,
		item: map[string]any{"command": command, "timeout": g.seconds()}}
	return one(planHooks(filepath.Join(dir, "hooks.json"), spec, remove))
}

func cursorDoubt(Env, Guard, string) (string, bool, error) {
	return "Crew cannot tell whether cursor-agent runs this hook, some versions were reported to skip " +
		"the hooks of the user", true, nil
}

func grokGuard(e Env, g Guard, dir string, remove bool) ([]*edit, error) {
	command := shGuardCommand(e.GOOS, g.Command, "grok")
	group := hookGroup{Hooks: []hookEntry{{
		Type: "command", Command: command, Timeout: g.seconds(), FailClosed: true,
	}}}
	spec := hookSpec{events: []string{toolEvent}, command: command, mine: ownGuard, item: group, grouped: true}
	return one(planHooks(filepath.Join(dir, "hooks", guardName+".json"), spec, remove))
}

func grokDoubt(e Env, _ Guard, _ string) (string, bool, error) {
	if e.GOOS != "windows" {
		return "", false, nil
	}
	return "Crew cannot tell whether Grok runs hooks on Windows", true, nil
}

// devinGuard has no switch that blocks on failure: Devin has none.
func devinGuard(e Env, g Guard, dir string, remove bool) ([]*edit, error) {
	command := shGuardCommand(e.GOOS, g.Command, "devin")
	group := hookGroup{Hooks: []hookEntry{{Type: "command", Command: command, Timeout: g.seconds()}}}
	spec := hookSpec{events: []string{toolEvent}, command: command, mine: ownGuard, item: group, grouped: true}
	return one(planHooks(filepath.Join(dir, "config.json"), spec, remove))
}

// agyGuard writes a block of its own, beside that of the integration.
func agyGuard(e Env, g Guard, dir string, remove bool) ([]*edit, error) {
	group := hookGroup{Matcher: "*", Hooks: []hookEntry{{
		Type: "command", Command: guardCommand(e.GOOS, g.Command, "agy"), Timeout: g.seconds(),
	}}}
	block := map[string]any{toolEvent: []any{group}}
	return one(planFile(filepath.Join(dir, "hooks.json"), remove,
		func(file []byte) ([]byte, error) { return setBlock(file, guardName, block) },
		func(file []byte) ([]byte, error) { return setBlock(file, guardName, nil) }))
}

// geminiGuard writes the timeout in milliseconds.
func geminiGuard(e Env, g Guard, dir string, remove bool) ([]*edit, error) {
	command := guardCommand(e.GOOS, g.Command, "gemini")
	group := hookGroup{Hooks: []hookEntry{{
		Name: guardName, Type: "command", Command: command, Timeout: int(g.Timeout / time.Millisecond),
	}}}
	spec := hookSpec{events: []string{"BeforeTool"}, command: command, mine: ownGuard, item: group,
		grouped: true, loose: true}
	return one(planHooks(filepath.Join(dir, "settings.json"), spec, remove))
}

// geminiDoubt reads the switch for all hooks and the list of single ones, which
// holds names or commands.
func geminiDoubt(_ Env, _ Guard, dir string) (string, bool, error) {
	path := filepath.Join(dir, "settings.json")
	data, on, err := settingAt(path, "hooksConfig", "enabled")
	if err != nil {
		return "", false, err
	}
	if on != nil && string(data[on.start:on.end]) == "false" {
		return "hooks are switched off in settings.json of Gemini CLI", false, nil
	}
	data, off, err := settingAt(path, "hooksConfig", "disabled")
	if err != nil || off == nil || off.kind != '[' {
		return "", false, err
	}
	for _, item := range off.items {
		var name string
		if json.Unmarshal(data[item.val.start:item.val.end], &name) == nil && (name == guardName || ownGuard(name)) {
			return "the hook is switched off in settings.json of Gemini CLI", false, nil
		}
	}
	return "", false, nil
}
