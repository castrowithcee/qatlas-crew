package integration

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Agents without hooks in a settings file get a plugin of Sentinel, a file of
// its own beside that of the integration.

// ampCLI has no integration: it only gets the plugin of Sentinel. On Windows
// Amp runs in WSL only.
var ampCLI = target{
	id: "amp", name: "Amp", dir: configDir("", filepath.Join(".config", "amp")), found: program("amp"),
	noWindows: true,
}

// sentinelPlugin is the name under which an agent knows the plugin, where it
// names them.
const sentinelPlugin = guardName

var (
	opencodeSentinel = []pluginFile{{name: "plugins/qcrew-sentinel.js", asset: "sentinel-opencode.js"}}
	piSentinel       = []pluginFile{{name: "extensions/qcrew-sentinel.ts", asset: "sentinel-pi.js"}}
	ampSentinel      = []pluginFile{{name: "plugins/qcrew-sentinel.ts", asset: "sentinel-amp.js"}}
	hermesSentinel   = []pluginFile{
		{name: "plugins/" + sentinelPlugin + "/__init__.py", asset: "sentinel-hermes.py"},
		{name: "plugins/" + sentinelPlugin + "/plugin.yaml", asset: "sentinel-hermes.yaml"},
	}
)

// pluginReserve is what the plugin leaves of the time of a Guard, so that it
// refuses before the agent gives up on it.
const pluginReserve = 5 * time.Second

// guardAsset is a file of the plugin of the agent id.
func guardAsset(g Guard, id, name string) ([]byte, error) {
	data, err := agent(id).pluginAsset(name)
	if err != nil {
		return nil, err
	}
	timeout := strconv.FormatInt((g.Timeout - pluginReserve).Milliseconds(), 10)
	return []byte(strings.NewReplacer("@COMMAND@", g.Command, "@TIMEOUT@", timeout).Replace(string(data))), nil
}

// planPlugin plans the files of the plugin, or their removal. A file of someone
// else stays.
func planPlugin(g Guard, id, dir string, files []pluginFile, remove bool) ([]*edit, error) {
	var out []*edit
	for _, p := range files {
		f, err := readScript(filepath.Join(dir, filepath.FromSlash(p.name)))
		if err != nil {
			return nil, err
		}
		own := marked(f.old, "QCREW_SENTINEL_ID="+id)
		switch {
		case f.exists && !own:
			if !remove {
				return nil, fmt.Errorf("%s: not installed by qcrew, move it away first", f.path)
			}
		case remove:
			f.remove = f.exists
		default:
			if f.data, err = guardAsset(g, id, p.asset); err != nil {
				return nil, err
			}
		}
		out = append(out, f)
	}
	return out, nil
}

// pluginGuard is for an agent that loads every plugin in its folder.
func pluginGuard(id string, files []pluginFile) func(Env, Guard, string, bool) ([]*edit, error) {
	return func(_ Env, g Guard, dir string, remove bool) ([]*edit, error) {
		return planPlugin(g, id, dir, files, remove)
	}
}

// hermesGuard also switches the plugin on in config.yaml. Settings never name a
// file that is not there.
func hermesGuard(_ Env, g Guard, dir string, remove bool) ([]*edit, error) {
	files, err := planPlugin(g, "hermes", dir, hermesSentinel, remove)
	if err != nil {
		return nil, err
	}
	// Someone else's plugin of the same name stays switched on.
	if remove && files[0].exists && !files[0].remove {
		return files, nil
	}
	config, err := planHermes(dir, sentinelPlugin, remove)
	if err != nil {
		return nil, err
	}
	if !remove {
		return append(files, config), nil
	}
	if files[0].remove {
		cache, err := removeCache(files[0])
		if err != nil {
			return nil, err
		}
		folder := filepath.Dir(files[0].path)
		files[len(files)-1].prune = []string{filepath.Join(folder, "__pycache__"), folder}
		files = append(cache, files...)
	}
	return append([]*edit{config}, files...), nil
}

// hermesDoubt reads the list of plugins that are switched off, which wins.
func hermesDoubt(_ Env, _ Guard, dir string) (string, bool, error) {
	f, err := readScript(filepath.Join(dir, "config.yaml"))
	if err != nil {
		return "", false, err
	}
	root, err := readYAML([]byte(strings.TrimPrefix(string(f.old), string(byteOrderMark))))
	if err != nil {
		return "", false, fmt.Errorf("%s: %w", f.path, err)
	}
	_, plugins := lookup(root, "plugins")
	if _, off := lookup(plugins, "disabled"); off != nil {
		for _, item := range off.Content {
			if item.Value == sentinelPlugin {
				return "the plugin is switched off in config.yaml of Hermes Agent", false, nil
			}
		}
	}
	return "", false, nil
}

// opencodeDoubt is unsure: which environment the plugin sees depends on who
// started the background service, and OpenCode was not tried.
func opencodeDoubt(Env, Guard, string) (string, bool, error) {
	return "Crew cannot tell whether the plugin sees the pane: OpenCode 2 runs it in a background service", true, nil
}

func ampDoubt(Env, Guard, string) (string, bool, error) {
	return "Crew cannot tell whether Amp shows its plugins the pane and holds a call when one fails", true, nil
}
