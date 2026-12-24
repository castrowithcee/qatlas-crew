package integration

import "path/filepath"

// mastracodeEvents are the hooks of MastraCode by the action the script gets.
var mastracodeEvents = []struct {
	action string
	events []string
}{
	{"session", []string{sessionStart}},
	{"working", []string{"UserPromptSubmit", "AgentStart", "PreToolUse", "PermissionResult",
		"SubagentStart", "SubagentEnd"}},
	{"blocked", []string{"PermissionRequest"}},
	{"idle", []string{"Interrupt", "AgentEnd", "Stop"}},
}

type mastracodeHook struct {
	Type        string `json:"type"`
	Command     string `json:"command"`
	Timeout     int    `json:"timeout"` // in milliseconds
	Description string `json:"description"`
}

// mastracodeCommand is what runs the script, still without its action.
func mastracodeCommand(goos, path string) string {
	if goos == "windows" {
		return powershellCall(path)
	}
	return hookCommand(goos, path)
}

// mastracodeSettings has the events at the root of hooks.json. On Windows the
// whole call is encoded, the action included.
func mastracodeSettings(e Env, dir, command string, remove bool) (settingsPlan, error) {
	specs := make([]hookSpec, 0, len(mastracodeEvents))
	for _, a := range mastracodeEvents {
		run := command + " " + a.action
		if e.GOOS == "windows" {
			run = encodePowershell(run)
		}
		specs = append(specs, hookSpec{events: a.events, command: run, flat: true,
			item: mastracodeHook{"command", run, 10_000, "Report MastraCode agent state to qcrew"}})
	}
	each := func(change func([]byte, hookSpec) ([]byte, error)) rewrite {
		return func(file []byte) (out []byte, err error) {
			out = file
			for _, spec := range specs {
				if out, err = change(out, spec); err != nil {
					return nil, err
				}
			}
			return out, nil
		}
	}
	return one(planFile(filepath.Join(dir, "hooks.json"), remove, each(addHook), each(removeHook)))
}
