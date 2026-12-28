// Command checkthirdparty compares the source in third_party with the originals named in
// third_party/origins.json. It runs in the root of the repository and needs git and the network.
//
// Exit codes: 0 equal, 1 differences, 2 an original could not be loaded, 3 a checksum or tree of an original
// is not the recorded one, 4 any other failure.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

const originsFile = "origins.json"

// embedFile is the Go file of this project in third_party: go:embed reaches no folder above itself.
const embedFile = "cc_safety_net.go"

var (
	errLoad     = errors.New("could not load an original, nothing is known about differences")
	errChecksum = errors.New("an original does not have the recorded checksum")
)

type origins struct {
	Libghostty struct {
		Version  string    `json:"version"`
		Archives []archive `json:"archives"`
	} `json:"libghostty-vt"`
	SafetyNet safetyNet `json:"cc-safety-net"`
}

// archive is a tar.gz file with one top folder.
type archive struct {
	Folder  string `json:"folder"`
	URL     string `json:"url"`
	SHA256  string `json:"sha256"`
	Patches string `json:"patches"`
}

type safetyNet struct {
	Version    string   `json:"version"`
	Folder     string   `json:"folder"`
	Repository string   `json:"repository"`
	Commit     string   `json:"commit"`
	Tree       string   `json:"tree"`
	Package    archive  `json:"package"`
	Exclude    []string `json:"exclude"`
}

func main() {
	diffs, err := run("third_party")
	for _, d := range diffs {
		fmt.Println(d)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "checkthirdparty:", err)
	} else if len(diffs) > 0 {
		fmt.Fprintf(os.Stderr, "checkthirdparty: %d differences from the originals\n", len(diffs))
	} else {
		fmt.Println("third_party matches the originals")
	}
	os.Exit(exitCode(diffs, err))
}

func exitCode(diffs []string, err error) int {
	switch {
	case errors.Is(err, errLoad):
		return 2
	case errors.Is(err, errChecksum):
		return 3
	case err != nil:
		return 4
	case len(diffs) > 0:
		return 1
	}
	return 0
}

// run returns one line for every difference between the folder dir and the originals.
func run(dir string) ([]string, error) {
	o, err := readOrigins(filepath.Join(dir, originsFile))
	if err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp("", "checkthirdparty-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	// git must not be confused by a link in the path of the temporary folder.
	if tmp, err = filepath.EvalSymlinks(tmp); err != nil {
		return nil, err
	}
	diffs, err := unknown(dir, o)
	if err != nil {
		return nil, err
	}
	for i, a := range o.Libghostty.Archives {
		d, err := checkArchive(dir, filepath.Join(tmp, fmt.Sprint(i)), a)
		diffs = append(diffs, d...)
		if err != nil {
			return diffs, err
		}
	}
	d, err := checkSafetyNet(dir, tmp, o.SafetyNet)
	return append(diffs, d...), err
}

func readOrigins(file string) (origins, error) {
	var o origins
	b, err := os.ReadFile(file)
	if err != nil {
		return o, err
	}
	if err := json.Unmarshal(b, &o); err != nil {
		return o, fmt.Errorf("%s: %w", file, err)
	}
	if len(o.Libghostty.Archives) == 0 || o.SafetyNet.Folder == "" {
		return o, fmt.Errorf("%s: an original is missing", file)
	}
	return o, nil
}

// unknown reports what lies in dir without belonging to an original.
func unknown(dir string, o origins) ([]string, error) {
	known := []string{"README.md", originsFile, embedFile, o.SafetyNet.Folder}
	for _, a := range o.Libghostty.Archives {
		known = append(known, a.Folder)
		if a.Patches != "" {
			known = append(known, a.Patches)
		}
	}
	var out []string
	var walk func(sub string) error
	walk = func(sub string) error {
		entries, err := os.ReadDir(filepath.Join(dir, filepath.FromSlash(sub)))
		for _, e := range entries {
			name := path.Join(sub, e.Name())
			switch {
			case slices.Contains(known, name):
			case e.IsDir() && slices.ContainsFunc(known, func(k string) bool { return strings.HasPrefix(k, name+"/") }):
				if err := walk(name); err != nil {
					return err
				}
			default:
				out = append(out, "extra: "+path.Join("third_party", name))
			}
		}
		return err
	}
	return out, walk("")
}

// checkArchive compares a folder of dir with its archive, after applying the patches.
func checkArchive(dir, tmp string, a archive) ([]string, error) {
	if err := fetchArchive(a, tmp); err != nil {
		return nil, err
	}
	if a.Patches != "" {
		patches, err := filepath.Glob(filepath.Join(dir, filepath.FromSlash(a.Patches), "*.patch"))
		if err != nil {
			return nil, err
		}
		for _, p := range patches {
			if err := applyPatch(tmp, p); err != nil {
				name := path.Join("third_party", a.Patches, filepath.Base(p))
				return []string{fmt.Sprintf("patch does not apply to the original: %s: %v", name, err)}, nil
			}
		}
	}
	want, err := readTree(tmp)
	if err != nil {
		return nil, err
	}
	got, err := readTree(filepath.Join(dir, a.Folder))
	if err != nil {
		return nil, err
	}
	return compare(path.Join("third_party", a.Folder), want, got), nil
}

// checkSafetyNet compares the folder with the tree of the commit, and dist/ with the published package.
func checkSafetyNet(dir, tmp string, s safetyNet) ([]string, error) {
	want, err := gitTree(filepath.Join(tmp, "git"), s)
	if err != nil {
		return nil, err
	}
	got, err := readTree(filepath.Join(dir, s.Folder))
	if err != nil {
		return nil, err
	}
	for _, name := range s.Exclude {
		delete(want, name)
		delete(got, name)
	}
	prefix := path.Join("third_party", s.Folder)
	diffs := compare(prefix, want, got)

	pkg := filepath.Join(tmp, "package")
	if err := fetchArchive(s.Package, pkg); err != nil {
		return diffs, err
	}
	published, err := readTree(filepath.Join(pkg, "dist"))
	if err != nil {
		return diffs, err
	}
	dist, err := readTree(filepath.Join(dir, s.Folder, "dist"))
	if err != nil {
		return diffs, err
	}
	for _, name := range s.Exclude {
		if rel, ok := strings.CutPrefix(name, "dist/"); ok {
			delete(published, rel)
			delete(dist, rel)
		}
	}
	// The package does not keep the permissions of the repository, which the tree above checks.
	for _, t := range []tree{published, dist} {
		t.dropExec()
	}
	for _, d := range compare(prefix+"/dist", published, dist) {
		diffs = append(diffs, d+" (npm package)")
	}
	return diffs, nil
}
