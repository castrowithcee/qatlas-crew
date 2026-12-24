package integration

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

const (
	// tuiPlugin is the TUI plugin of OpenCode, which it loads only if its
	// settings name it. OpenCode 2 takes a folder with a tui.js.
	tuiPlugin = "qcrew-tui-session.js"
	tuiFolder = "qcrew-opencode"
)

// xdgDir is the folder name in the base that variable names, else in fallback.
func xdgDir(e Env, variable, fallback, name string) (string, error) {
	base := e.Vars[variable]
	if base == "" {
		return configDir("", filepath.Join(fallback, name))(e)
	}
	// Made absolute before the join, which would hide an empty part.
	dir, err := configDir("base", "")(Env{Home: e.Home, Vars: map[string]string{"base": base}})
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name), nil
}

func opencodeDir(e Env) (string, error) {
	if e.Vars["OPENCODE_CONFIG_DIR"] != "" {
		return configDir("OPENCODE_CONFIG_DIR", "")(e)
	}
	return xdgDir(e, "XDG_CONFIG_HOME", ".config", "opencode")
}

func kiloDir(e Env) (string, error) { return xdgDir(e, "XDG_CONFIG_HOME", ".config", "kilo") }

func kilo(e Env, _ string) bool { return onPath(e, "kilo") || onPath(e, "kilo-code") }

// pluginList is a list of plugins in a settings file of OpenCode.
type pluginList struct {
	file, key, spec string
	plugin          string // the file the entry names
}

var (
	tuiLists = []pluginList{
		{"tui.jsonc", "plugin", "./" + tuiPlugin, tuiPlugin},
		{"tui.json", "plugin", "./" + tuiPlugin, tuiPlugin},
	}
	cliList = pluginList{"cli.json", "plugins", "./" + tuiFolder, tuiFolder + "/tui.js"}
)

// listed is a settings file as read, with its list.
type listed struct {
	pluginList
	f      *edit
	data   []byte // without the byte order mark
	marked bool
	root   *jsonNode
	list   *jsonNode // nil without one
	at     []int     // of the entries of qcrew
}

func readList(dir string, p pluginList) (*listed, error) {
	f, err := readConfig(filepath.Join(dir, p.file))
	if err != nil {
		return nil, err
	}
	l := &listed{pluginList: p, f: f}
	if !f.exists {
		return l, nil
	}
	l.data, l.marked = bytes.CutPrefix(f.old, byteOrderMark)
	if err := l.parse(); err != nil {
		return nil, fmt.Errorf("%s: %w", f.path, err)
	}
	return l, nil
}

func (l *listed) parse() (err error) {
	if l.root, err = parseJSONC(l.data); err != nil {
		return err
	}
	if l.root.kind != '{' {
		return errors.New("the file does not hold a JSON object")
	}
	l.list, l.at = l.root.get(l.key), nil
	if l.list == nil {
		return nil
	}
	if l.list.kind != '[' {
		return fmt.Errorf("%q is not a list", l.key)
	}
	for i, item := range l.list.items {
		if names(l.data[item.val.start:item.val.end], l.spec) {
			l.at = append(l.at, i)
		}
	}
	return nil
}

// names reports whether an entry of a plugin list stands for spec: the spec
// itself, with options after it, or as the package of an object.
func names(entry []byte, spec string) bool {
	root, err := parseJSONC(entry)
	if err != nil {
		return false
	}
	switch n := root; {
	case n.kind == '[' && len(n.items) > 0:
		n = n.items[0].val
		return sameText(entry[n.start:n.end], spec)
	case n.kind == '{':
		n = n.get("package")
		return n != nil && sameText(entry[n.start:n.end], spec)
	}
	return sameText(entry, spec)
}

func sameText(value []byte, want string) bool {
	var s string
	return json.Unmarshal(bytes.TrimSpace(value), &s) == nil && s == want
}

// fresh is a settings file that only names the plugin. No insertion into a
// file of the user looks like it, so removing may delete it.
func (p pluginList) fresh() []byte {
	return []byte("{\n  \"" + p.key + "\": [\n    \"" + p.spec + "\"\n  ]\n}\n")
}

// add plans the entry of qcrew.
func (l *listed) add() error {
	if !l.f.exists {
		l.f.data = l.fresh()
		return nil
	}
	data := bytes.Clone(l.data)
	if l.list != nil {
		data = insertItem(data, l.list, `"`+l.spec+`"`)
	} else {
		data = insertItem(data, l.root, `"`+l.key+`": ["`+l.spec+`"]`)
	}
	return l.set(data)
}

func (l *listed) set(data []byte) error {
	if _, err := parseJSONC(data); err != nil {
		return fmt.Errorf("%s: cannot be changed: %w", l.f.path, err)
	}
	l.f.data = withMark(data, l.marked)
	return nil
}

// drop plans the removal of every entry of qcrew, and of a list that is empty
// then. A file that only held the entry goes.
func (l *listed) drop() error {
	if len(l.at) == 0 {
		return nil
	}
	if bytes.Equal(l.f.old, l.fresh()) {
		l.f.remove = true
		return nil
	}
	l.data = bytes.Clone(l.data)
	for len(l.at) > 0 {
		l.data = cutItem(l.data, l.list, l.at[len(l.at)-1])
		if err := l.parse(); err != nil {
			return fmt.Errorf("%s: cannot be changed: %w", l.f.path, err)
		}
	}
	list := l.list
	if len(list.items) == 0 && len(bytes.Trim(l.data[list.start+1:list.end-1], jsonSpace)) == 0 {
		i := slices.IndexFunc(l.root.items, func(item jsonItem) bool { return item.key == l.key })
		l.data = cutItem(l.data, l.root, i)
	}
	return l.set(l.data)
}

// migrates reports whether OpenCode 2 still has settings of OpenCode 1 to take
// over, which it only does while there is no cli.json.
func migrates(e Env, dir string) bool {
	state, err := xdgDir(e, "XDG_STATE_HOME", filepath.Join(".local", "state"), "opencode")
	paths := []string{filepath.Join(dir, "tui.json")}
	if err == nil {
		paths = append(paths, filepath.Join(state, "kv.json"))
	}
	return slices.ContainsFunc(paths, func(path string) bool {
		info, err := os.Stat(path)
		return err == nil && info.Mode().IsRegular()
	})
}

func opencodeSettings(e Env, dir, _ string, remove bool) (settingsPlan, error) {
	var all []*listed
	for _, p := range append(slices.Clone(tuiLists), cliList) {
		l, err := readList(dir, p)
		if err != nil {
			return nil, err
		}
		all = append(all, l)
	}
	var err error
	if remove {
		err = dropEntries(dir, all)
	} else {
		err = addEntries(e, dir, all[0], all[1], all[2])
	}
	if err != nil {
		return nil, err
	}
	var out settingsPlan
	for _, l := range all {
		out = append(out, l.f)
	}
	return out, nil
}

func addEntries(e Env, dir string, jsonc, plain, cli *listed) error {
	// A tui.json stays absent on a new installation, so that OpenCode can
	// still take over its older settings.
	if len(jsonc.at) == 0 && len(plain.at) == 0 {
		if err := jsonc.add(); err != nil {
			return err
		}
	}
	if len(cli.at) > 0 || !cli.f.exists && migrates(e, dir) {
		return nil
	}
	return cli.add()
}

// dropEntries keeps an entry that names a file of someone else.
func dropEntries(dir string, all []*listed) error {
	for _, l := range all {
		plugin, err := readScript(filepath.Join(dir, filepath.FromSlash(l.plugin)))
		if err != nil {
			return err
		}
		if plugin.exists && !ownScript(plugin.old, "opencode") {
			continue
		}
		if err := l.drop(); err != nil {
			return err
		}
	}
	return nil
}
