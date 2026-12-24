package integration

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
)

// Claude's documented start reasons. Other programs that read these settings
// use further ones; this keeps their hook process from starting.
const claudeMatcher = "^(startup|resume|clear|compact|fork)$"

type settingsPlan = []*edit

func one(f *edit, err error) (settingsPlan, error) {
	if err != nil {
		return nil, err
	}
	return settingsPlan{f}, nil
}

func claudeSettings(_ Env, dir, command string, remove bool) (settingsPlan, error) {
	spec := grouped(command, claudeMatcher, 10, sessionStart)
	return one(planHooks(filepath.Join(dir, "settings.json"), spec, remove))
}

// codexSettings leaves the feature switch on when removing: other hooks may
// need it.
func codexSettings(_ Env, dir, command string, remove bool) (settingsPlan, error) {
	hooks, err := planHooks(filepath.Join(dir, "hooks.json"), grouped(command, "", 10, sessionStart), remove)
	if err != nil || remove {
		return one(hooks, err)
	}
	config, err := readConfig(filepath.Join(dir, "config.toml"))
	if err != nil {
		return nil, err
	}
	if config.data, err = enableCodexHooks(config.old); err != nil {
		return nil, fmt.Errorf("%s: %w", config.path, err)
	}
	return settingsPlan{hooks, config}, nil
}

// copilotSettings names the command after the shell that runs it.
func copilotSettings(e Env, dir, command string, remove bool) (settingsPlan, error) {
	shell := "bash"
	if e.GOOS == "windows" {
		shell = "powershell"
	}
	spec := hookSpec{events: []string{sessionStart}, command: command,
		item: map[string]any{"type": "command", shell: command, "timeoutSec": 10}}
	return one(planHooks(filepath.Join(dir, "settings.json"), spec, remove))
}

// devinSettings hooks more than the start: a resumed session may show its id
// only later.
func devinSettings(_ Env, dir, command string, remove bool) (settingsPlan, error) {
	spec := grouped(command, "", 10,
		sessionStart, "UserPromptSubmit", "PreToolUse", "PostToolUse", "PermissionRequest", "Stop")
	return one(planHooks(filepath.Join(dir, "config.json"), spec, remove))
}

func droidSettings(_ Env, dir, command string, remove bool) (settingsPlan, error) {
	spec := grouped(command, "", 10, sessionStart)
	return one(planHooks(filepath.Join(dir, "settings.json"), spec, remove))
}

func qoderSettings(_ Env, dir, command string, remove bool) (settingsPlan, error) {
	spec := grouped(command, "*", 10, sessionStart)
	return one(planHooks(filepath.Join(dir, "settings.json"), spec, remove))
}

// Qwen and Letta count the timeout in milliseconds.
func qwenSettings(_ Env, dir, command string, remove bool) (settingsPlan, error) {
	spec := grouped(command, "*", 10_000, sessionStart)
	return one(planHooks(filepath.Join(dir, "settings.json"), spec, remove))
}

// lettaSettings keeps Letta from showing the hook.
func lettaSettings(_ Env, dir, command string, remove bool) (settingsPlan, error) {
	group := hookGroup{Hooks: []hookEntry{{Type: "command", Command: command, Timeout: 10_000, Quiet: true}}}
	spec := hookSpec{events: []string{sessionStart}, command: command, item: group, grouped: true}
	return one(planHooks(filepath.Join(dir, "settings.json"), spec, remove))
}

func cursorSettings(_ Env, dir, command string, remove bool) (settingsPlan, error) {
	spec := hookSpec{events: []string{"sessionStart"}, command: command,
		item: map[string]any{"command": command}, version: true}
	return one(planHooks(filepath.Join(dir, "hooks.json"), spec, remove))
}

// grokSettings uses a file of its own: Grok reads every JSON file of the
// folder.
func grokSettings(_ Env, dir, command string, remove bool) (settingsPlan, error) {
	spec := grouped(command, "", 10, sessionStart)
	return one(planHooks(filepath.Join(dir, "hooks", "qcrew.json"), spec, remove))
}

// agyBlock is the name of the hooks of qcrew: Antigravity keys hooks.json by
// name, and the whole block is ours.
const agyBlock = "qcrew"

func agySettings(_ Env, dir, command string, remove bool) (settingsPlan, error) {
	block := map[string]any{"PreInvocation": []any{
		map[string]any{"type": "command", "command": command, "timeout": 10},
	}}
	return one(planFile(filepath.Join(dir, "hooks.json"), remove,
		func(file []byte) ([]byte, error) { return setBlock(file, agyBlock, block) },
		func(file []byte) ([]byte, error) { return setBlock(file, agyBlock, nil) }))
}

// setBlock returns the file with value under name, or without name for a nil
// value. All other bytes stay.
func setBlock(file []byte, name string, value map[string]any) ([]byte, error) {
	if file == nil {
		file = []byte("{\n}\n")
	}
	data, marked := bytes.CutPrefix(file, byteOrderMark)
	root, err := parseJSON(data)
	if err != nil {
		return nil, err
	}
	if root.kind != '{' {
		return nil, errors.New("the file does not hold a JSON object")
	}
	at := -1
	for i, item := range root.items {
		if item.key == name {
			at = i
		}
	}
	switch {
	case at < 0 && value == nil:
		return file, nil
	case at < 0:
		data, err = appendItem(data, root, name, value)
	case value == nil:
		data = removeItem(data, root, at)
	default:
		data, err = replaceValue(data, root.items[at].val, value)
	}
	if err != nil {
		return nil, err
	}
	return withMark(data, marked), nil
}

// replaceValue puts value where n is, unless it says the same.
func replaceValue(data []byte, n *jsonNode, value any) ([]byte, error) {
	want, err := json.Marshal(value)
	if err != nil || sameJSON(data[n.start:n.end], want) {
		return data, err
	}
	line := data[bytes.LastIndexByte(data[:n.start], '\n')+1 : n.start]
	indent := line[:len(line)-len(bytes.TrimLeft(line, " \t"))]
	text, err := json.MarshalIndent(value, string(indent), indentUnit(data))
	if err != nil {
		return nil, err
	}
	return append(append(bytes.Clone(data[:n.start]), text...), data[n.end:]...), nil
}

func sameJSON(a, b []byte) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}
