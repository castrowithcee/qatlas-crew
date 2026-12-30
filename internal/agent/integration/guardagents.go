package integration

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
)

const (
	toolEvent = "PreToolUse"
	// skillEvent is that of Claude Code for a shell command it runs itself while
	// a skill loads. An older version warns of the unknown name at every start.
	skillEvent   = "PreSkillShellCommand"
	skillVersion = "2.1.332"
)

// guardTarget is how one agent gets the entry of a Guard.
type guardTarget struct {
	id string
	// note is what the user has to know about the agent.
	note string
	// lacks is the note that depends on what is installed, in place of note.
	lacks func(e Env, g Guard, dir string) string
	// plan plans the entry in the settings folder dir, or its removal.
	plan func(e Env, g Guard, dir string, remove bool) ([]*edit, error)
	// doubt says why the agent may not run an installed entry.
	doubt func(e Env, g Guard, dir string) (reason string, unsure bool, err error)
	// shared names the settings file for an agent whose folder others make too.
	shared string
}

// guarded are the agents that can have the entry.
var guarded = []guardTarget{
	{id: "claude", plan: claudeGuard, lacks: claudeLacks},
	{
		id: "codex", plan: codexGuard, doubt: codexDoubt,
		note: "Codex runs a new or changed hook only after you trust it: open /hooks in Codex.",
	},
	{id: "qwen", plan: qwenGuard, doubt: qwenDoubt},
	{
		id: "droid", plan: droidGuard, doubt: droidDoubt,
		note: "Droid runs no hooks in a folder until you trust that folder.",
	},
	{
		id: "kimi", plan: kimiGuard,
		note: "Kimi Code runs the call anyway if the hook crashes or times out, and has no switch against that.",
	},
	{
		id: "copilot", plan: copilotGuard, doubt: copilotDoubt,
		note: "GitHub Copilot CLI runs the call anyway if the hook times out, and has no switch against that.",
	},
	{
		id: "cursor", plan: cursorGuard, doubt: cursorDoubt,
		note: "Cursor Agent runs the call anyway if the hook crashes or times out.",
	},
	{id: "grok", plan: grokGuard, doubt: grokDoubt},
	{
		id: "devin", plan: devinGuard,
		note: "Devin CLI runs the call anyway if the hook crashes or times out, and has no switch against that.",
	},
	{
		id: "agy", plan: agyGuard,
		note: "Antigravity CLI runs the call anyway if the hook crashes or times out, and has no switch against that.",
	},
	{
		id: "gemini", plan: geminiGuard, doubt: geminiDoubt, shared: "settings.json",
		note: "Gemini CLI runs the call anyway if the hook times out or ends with another exit code than 0 or 2, " +
			"and has no switch against that.",
	},
	{
		id: "opencode", plan: pluginGuard("opencode", opencodeSentinel), doubt: opencodeDoubt,
		note: "OpenCode 2 runs plugins in one background service for all terminals, with the environment of the " +
			"terminal that started it. Started outside of Crew, it does not check the calls in Crew; run " +
			"'opencode service set disabled true' or 'opencode --standalone'.",
	},
	{id: "pi", plan: pluginGuard("pi", piSentinel)},
	{id: "hermes", plan: hermesGuard, doubt: hermesDoubt},
	{id: "amp", plan: pluginGuard("amp", ampSentinel), doubt: ampDoubt},
}

// guardSpec is the entry in the shape of Claude Code. It has no matcher: the
// check looks at paths of file tools too, not only at commands.
func guardSpec(command string, timeout int) hookSpec {
	group := hookGroup{Hooks: []hookEntry{{
		Type: "command", Command: command, Timeout: timeout, OnFailure: "block",
	}}}
	return hookSpec{events: []string{toolEvent}, command: command, mine: ownGuard, item: group, grouped: true}
}

func (g Guard) seconds() int { return int(g.Timeout / time.Second) }

func claudeSpec(e Env, g Guard) hookSpec {
	return guardSpec(guardCommand(e.GOOS, g.Command, "claude"), g.seconds())
}

// claudeGuard has the entry for skills only if Claude Code knows that event.
// Without its version, and to remove the entry, what is there counts.
func claudeGuard(e Env, g Guard, dir string, remove bool) ([]*edit, error) {
	spec, path := claudeSpec(e, g), filepath.Join(dir, "settings.json")
	var version []int
	if !remove {
		version = foundVersion(e, "claude")
	}
	if version == nil && hasOwn(path, spec, skillEvent) || version != nil && knowsSkills(version) {
		spec.events = append(spec.events, skillEvent)
	}
	return one(planHooks(path, spec, remove))
}

func knowsSkills(claude []int) bool { return slices.Compare(claude, versionTriple(skillVersion)) >= 0 }

func claudeLacks(e Env, g Guard, dir string) string {
	const lack = "Shell commands that Claude Code runs itself when it loads a skill are not checked: "
	version := foundVersion(e, "claude")
	switch {
	case version == nil && !hasOwn(filepath.Join(dir, "settings.json"), claudeSpec(e, g), skillEvent):
		return lack + "that needs version " + skillVersion + " or newer, and Crew cannot tell which one this is."
	case version != nil && !knowsSkills(version):
		return lack + "that needs version " + skillVersion + " or newer, this is " + dotted(version) + "."
	}
	return ""
}

// hasOwn reports whether the file has an entry of spec for event.
func hasOwn(path string, spec hookSpec, event string) bool {
	f, err := readScript(path)
	if err != nil {
		return false
	}
	d, err := readHooks([]byte(strings.TrimPrefix(string(f.old), string(byteOrderMark))), spec)
	return err == nil && slices.ContainsFunc(d.own(spec), func(at ownHook) bool {
		return d.hooks.items[at.event].key == event
	})
}

// codexSpec runs the script with sh: Codex hands it to the shell of the user,
// which may not read it.
func codexSpec(e Env, g Guard) hookSpec {
	return guardSpec(shGuardCommand(e.GOOS, g.Command, "codex"), g.seconds())
}

func codexGuard(e Env, g Guard, dir string, remove bool) ([]*edit, error) {
	return one(planHooks(filepath.Join(dir, "hooks.json"), codexSpec(e, g), remove))
}

// codexDoubt reads what Codex notes in config.toml about hooks. That it trusts
// an entry is noted as a hash of its own making, so only the lack of one says
// something for certain.
func codexDoubt(e Env, g Guard, dir string) (string, bool, error) {
	var config struct {
		Features struct {
			Hooks *bool `toml:"hooks"`
		} `toml:"features"`
		Hooks struct {
			State map[string]struct {
				Enabled *bool  `toml:"enabled"`
				Hash    string `toml:"trusted_hash"`
			} `toml:"state"`
		} `toml:"hooks"`
	}
	path := filepath.Join(dir, "config.toml")
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return "", false, err
	default:
		if err := toml.Unmarshal([]byte(strings.TrimPrefix(string(data), string(byteOrderMark))), &config); err != nil {
			return "", false, fmt.Errorf("%s: not valid TOML", path)
		}
	}
	if on := config.Features.Hooks; on != nil && !*on {
		return "hooks are switched off in config.toml of Codex", false, nil
	}
	keys, err := codexKeys(e, g, dir)
	if err != nil {
		return "", false, err
	}
	for _, key := range keys {
		state, ok := config.Hooks.State[key]
		switch {
		case !ok:
		case state.Enabled != nil && !*state.Enabled:
			return "the hook is switched off in /hooks of Codex", false, nil
		case state.Hash != "":
			return "Crew cannot tell whether Codex trusts the current hook, check /hooks in Codex", true, nil
		}
	}
	return "Codex does not trust the hook yet, open /hooks in Codex", false, nil
}

// codexKeys are the names under which Codex notes the state of the entry: the
// file, which it may know by its resolved path, the event and the position.
func codexKeys(e Env, g Guard, dir string) ([]string, error) {
	path := filepath.Join(dir, "hooks.json")
	f, err := readScript(path)
	if err != nil {
		return nil, err
	}
	spec := codexSpec(e, g)
	d, err := readHooks([]byte(strings.TrimPrefix(string(f.old), string(byteOrderMark))), spec)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	paths := []string{path}
	if resolved, err := filepath.EvalSymlinks(dir); err == nil && resolved != dir {
		paths = append(paths, filepath.Join(resolved, "hooks.json"))
	}
	var keys []string
	for _, at := range d.own(spec) {
		for _, p := range paths {
			keys = append(keys, fmt.Sprintf("%s:pre_tool_use:%d:%d", p, at.item, at.entry))
		}
	}
	return keys, nil
}

// qwenGuard writes the timeout in milliseconds: newer versions read a value of
// this size as such, older ones know nothing else.
func qwenGuard(e Env, g Guard, dir string, remove bool) ([]*edit, error) {
	spec := guardSpec(guardCommand(e.GOOS, g.Command, "qwen"), int(g.Timeout/time.Millisecond))
	return one(planHooks(filepath.Join(dir, "settings.json"), spec, remove))
}

func qwenDoubt(_ Env, _ Guard, dir string) (string, bool, error) {
	return switchedOff(filepath.Join(dir, "settings.json"), "Qwen Code", "disableAllHooks")
}

// droidFiles are the files Droid takes hooks from. hooks.json, or the former
// hooks/hooks.json without it, holds the events at its root.
func droidFiles(dir string) (own, former, settings string) {
	return filepath.Join(dir, "hooks.json"), filepath.Join(dir, "hooks", "hooks.json"),
		filepath.Join(dir, "settings.json")
}

// droidTarget is the file the entry has to go into. An event in hooks.json
// replaces the same one of settings.json, so the entry goes where the event of
// the user is, and else into settings.json.
func droidTarget(dir string) (string, error) {
	own, former, settings := droidFiles(dir)
	for _, path := range []string{own, former} {
		f, err := readScript(path)
		if err != nil {
			return "", err
		}
		if !f.exists {
			continue
		}
		root, err := parseJSON([]byte(strings.TrimPrefix(string(f.old), string(byteOrderMark))))
		if err != nil {
			return "", fmt.Errorf("%s: %w", path, err)
		}
		if root.kind == '{' && root.get(toolEvent) != nil {
			return path, nil
		}
		break
	}
	return settings, nil
}

// droidGuard also takes the entry out of the files it does not belong in.
func droidGuard(e Env, g Guard, dir string, remove bool) ([]*edit, error) {
	target, err := droidTarget(dir)
	if err != nil {
		return nil, err
	}
	own, former, settings := droidFiles(dir)
	var out []*edit
	for _, path := range []string{own, former, settings} {
		spec := guardSpec(guardCommand(e.GOOS, g.Command, "droid"), g.seconds())
		spec.flat, spec.loose = path != settings, true
		f, err := planHooks(path, spec, remove || path != target)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

func droidDoubt(_ Env, _ Guard, dir string) (string, bool, error) {
	own, _, settings := droidFiles(dir)
	for _, at := range [][]string{{own, "hooksDisabled"}, {settings, "hooks", "hooksDisabled"}} {
		if reason, _, err := switchedOff(at[0], "Droid", at[1:]...); reason != "" || err != nil {
			return reason, false, err
		}
	}
	return "", false, nil
}

// switchedOff reports whether the settings file says true under keys.
func switchedOff(path, name string, keys ...string) (string, bool, error) {
	data, n, err := settingAt(path, keys...)
	if err != nil || n == nil || string(data[n.start:n.end]) != "true" {
		return "", false, err
	}
	return "hooks are switched off in " + filepath.Base(path) + " of " + name, false, nil
}

// settingAt returns the value under keys in the settings file, nil without one.
func settingAt(path string, keys ...string) ([]byte, *jsonNode, error) {
	f, err := readScript(path)
	if err != nil || !f.exists {
		return nil, nil, err
	}
	data := []byte(strings.TrimPrefix(string(f.old), string(byteOrderMark)))
	n, err := parseJSON(data)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	for _, key := range keys {
		if n == nil || n.kind != '{' {
			return nil, nil, nil
		}
		n = n.get(key)
	}
	return data, n, nil
}

var kimiSentinel = kimiMarks{
	begin: "# >>> qcrew kimi sentinel",
	end:   "# <<< qcrew kimi sentinel",
	mine:  ownGuard,
}

// kimiGuard has no switch that blocks on failure: Kimi Code has none, and it
// refuses a hook with a field it does not know.
func kimiGuard(e Env, g Guard, dir string, remove bool) ([]*edit, error) {
	block := fmt.Sprintf("%s\n[[hooks]]\nevent = %s\ncommand = %s\ntimeout = %d\n\n%s\n", kimiSentinel.begin,
		tomlQuote(toolEvent), tomlQuote(guardCommand(e.GOOS, g.Command, "kimi")), g.seconds(), kimiSentinel.end)
	return one(planKimi(dir, block, kimiSentinel, remove))
}
