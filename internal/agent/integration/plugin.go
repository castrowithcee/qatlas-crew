package integration

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ownFile is a file that belongs to qcrew as a whole.
type ownFile struct {
	path  string
	asset func() ([]byte, error)
	prune bool // its folder goes with it once empty
}

// pluginFile is a file the agent loads itself, below its settings folder.
type pluginFile struct {
	name, asset string
	ownFolder   bool // the folder is made for this file only
}

// own are the files of qcrew, the one that tells the version first.
func (t target) own(e Env, dir string) []ownFile {
	if t.plugin == nil {
		return []ownFile{{path: t.script(e, dir), asset: func() ([]byte, error) { return t.asset(e.GOOS) }}}
	}
	files := make([]ownFile, 0, len(t.plugin))
	for _, p := range t.plugin {
		files = append(files, ownFile{filepath.Join(dir, filepath.FromSlash(p.name)),
			func() ([]byte, error) { return t.pluginAsset(p.asset) }, p.ownFolder})
	}
	return files
}

// includeLine is where an asset takes in another one, so that plugins share code.
var includeLine = regexp.MustCompile(`(?m)^// @include (\S+)\n`)

func (t target) pluginAsset(name string) ([]byte, error) {
	data, err := assets.ReadFile("assets/" + name)
	if err != nil {
		return nil, err
	}
	text := includeLine.ReplaceAllStringFunc(string(data), func(line string) string {
		part, readErr := assets.ReadFile("assets/" + includeLine.FindStringSubmatch(line)[1])
		if readErr != nil {
			err = readErr
		}
		return string(part)
	})
	return []byte(strings.ReplaceAll(text, "@AGENT@", t.id)), err
}

// removeCache plans the removal of what Python compiled of a plugin, and of
// the folders of the plugin once they are empty.
func removeCache(main *edit) ([]*edit, error) {
	dir := filepath.Dir(main.path)
	cache := filepath.Join(dir, "__pycache__")
	entries, err := os.ReadDir(cache)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	module := strings.TrimSuffix(filepath.Base(main.path), ".py") + "."
	var out []*edit
	for _, entry := range entries {
		if name := entry.Name(); strings.HasPrefix(name, module) && strings.HasSuffix(name, ".pyc") {
			f, err := readScript(filepath.Join(cache, name))
			if err != nil {
				return nil, err
			}
			f.remove = f.exists
			out = append(out, f)
		}
	}
	return out, nil
}
