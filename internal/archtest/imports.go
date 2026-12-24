// Package archtest checks the dependency rules and size limits of the module.
// It has no runtime use: its tests walk the source tree.
package archtest

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const libghostty = "go.mitchellh.com/libghostty"

// skipDir reports directories the walks ignore.
func skipDir(name string) bool {
	return name == "testdata" || name == "build" || name == "vendor" || strings.HasPrefix(name, ".")
}

// readImports maps each package directory (slash-separated, relative to root)
// to the import paths of all its files, tests included.
func readImports(root string) (map[string][]string, error) {
	out := map[string][]string{}
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && skipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") {
			return nil
		}
		f, err := parser.ParseFile(fset, p, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, filepath.Dir(p))
		dir := filepath.ToSlash(rel)
		for _, im := range f.Imports {
			ip, _ := strconv.Unquote(im.Path.Value)
			out[dir] = append(out[dir], ip)
		}
		return nil
	})
	return out, err
}

// within reports whether dir is pkg or lies below it.
func within(dir, pkg string) bool { return dir == pkg || strings.HasPrefix(dir, pkg+"/") }

// checkImports returns one message per violated dependency rule.
func checkImports(module string, imports map[string][]string) []string {
	var bad []string
	dirs := make([]string, 0, len(imports))
	for d := range imports {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	for _, dir := range dirs {
		for _, ip := range imports[dir] {
			if msg := violation(module, dir, ip); msg != "" {
				bad = append(bad, msg)
			}
		}
	}
	return bad
}

// apart lists pairs of which the first never imports the second. Client and
// server both use session, which would otherwise connect them. The
// process that holds the programs must survive a fault in the emulator.
var apart = [][2]string{
	{"internal/client", "internal/server"},
	{"internal/server", "internal/client"},
	{"internal/session", "internal/server"},
	{"internal/session", "internal/client"},
	// The user interface asks the server for files, also for those of another machine.
	{"internal/ui", "internal/server"},
	{"internal/ui", "internal/files"},
	// The client of the machine installs updates, the user interface only asks for them.
	{"internal/ui", "internal/release"},
	{"internal/ui", "internal/remote/setup"},
	{"internal/pty", "internal/vt"},
}

func violation(module, dir, ip string) string {
	inModule := ip == module || strings.HasPrefix(ip, module+"/")
	target := strings.TrimPrefix(strings.TrimPrefix(ip, module), "/")
	if (ip == libghostty || strings.HasPrefix(ip, libghostty+"/")) && !within(dir, "internal/vt") {
		return dir + " imports libghostty, only internal/vt may"
	}
	if !inModule {
		return ""
	}
	for _, leaf := range []string{"internal/state", "internal/proto"} {
		if within(dir, leaf) && !within(target, leaf) {
			return dir + " imports " + target + ", state and proto depend on no other package"
		}
	}
	for _, pair := range apart {
		if within(dir, pair[0]) && within(target, pair[1]) {
			return dir + " imports " + target + ", they have to stay apart"
		}
	}
	return ""
}
