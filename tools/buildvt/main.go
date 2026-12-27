// Command buildvt builds libghostty-vt from third_party with Zig into
// build/libghostty-vt, the prefix the cgo bindings link against. It runs in the
// root of the repository. With -target it builds for another system, into the
// prefix given by -prefix.
package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

const version = "1.1.0"

// The folders of the source and of the packages it needs, see third_party/README.md.
var (
	srcDir  = filepath.Join("third_party", "libghostty-vt")
	depsDir = filepath.Join("third_party", "libghostty-vt-deps")
)

// This file sets the options of the build, so a change of it needs a new build too.
//
//go:embed main.go
var self []byte

func main() {
	target := flag.String("target", "", "build for this GOOS/GOARCH, not for this machine")
	prefix := flag.String("prefix", filepath.Join("build", "libghostty-vt"), "output directory, replaced as a whole")
	flag.Parse()
	if err := run(*prefix, *target); err != nil {
		fmt.Fprintln(os.Stderr, "buildvt:", err)
		os.Exit(1)
	}
}

// zigTargets are the Zig targets that qcrew is released for. The glibc version is the oldest that runs qcrew.
// The justfile links with the same targets.
var zigTargets = map[string]string{
	"linux/amd64":   "x86_64-linux-gnu.2.28",
	"linux/arm64":   "aarch64-linux-gnu.2.28",
	"darwin/amd64":  "x86_64-macos.13.0",
	"darwin/arm64":  "aarch64-macos.13.0",
	"windows/amd64": "x86_64-windows-gnu",
	"windows/arm64": "aarch64-windows-gnu",
}

func run(prefix, target string) error {
	zigTarget, err := zigTargetFor(target)
	if err != nil {
		return err
	}
	if prefix, err = resolvePrefix(prefix); err != nil {
		return err
	}
	name, err := stampName(srcDir, depsDir)
	if err != nil {
		return err
	}
	stamp := filepath.Join(prefix, name)
	if _, err := os.Stat(stamp); err == nil {
		return nil
	}
	// A fresh prefix drops the stamp of an older build.
	work := prefix + "-work"
	for _, dir := range []string{prefix, work} {
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
	}
	src, err := resolve(srcDir)
	if err != nil {
		return err
	}
	deps, err := resolve(depsDir)
	if err != nil {
		return err
	}
	cmd := zigBuild(src, deps, prefix, work, zigTarget)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("zig build: %w", err)
	}
	// Never stamp a prefix the cgo bindings cannot use.
	if _, err := os.Stat(filepath.Join(prefix, "lib", "pkgconfig", "libghostty-vt-static.pc")); err != nil {
		return fmt.Errorf("zig build produced no pkg-config file: %w", err)
	}
	if err := os.WriteFile(stamp, nil, 0o644); err != nil {
		return err
	}
	return os.RemoveAll(work)
}

// stampName returns the name of the file that marks a finished build. It changes with every file in dirs.
func stampName(dirs ...string) (string, error) {
	h := sha256.New()
	h.Write(self)
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			defer f.Close()
			sum := sha256.New()
			if _, err := io.Copy(sum, f); err != nil {
				return err
			}
			fmt.Fprintf(h, "%q %x\n", filepath.ToSlash(path), sum.Sum(nil))
			return nil
		})
		if err != nil {
			return "", err
		}
	}
	return ".built-" + version + "-" + hex.EncodeToString(h.Sum(nil))[:16], nil
}

// zigBuild returns the command that builds src with the packages in deps into prefix. Everything else it writes
// goes to work.
func zigBuild(src, deps, prefix, work, zigTarget string) *exec.Cmd {
	args := []string{"build", "--prefix", prefix, "--system", deps,
		"--cache-dir", filepath.Join(work, "zig-local-cache"),
		"-Doptimize=ReleaseFast", "-Dcpu=baseline"}
	if zigTarget != "" {
		args = append(args, "-Dtarget="+zigTarget)
	}
	// The build reads the tags of the current commit and fails on a tag of qcrew, so Git must not find its repository.
	ceiling := filepath.Dir(src)
	if old := os.Getenv("GIT_CEILING_DIRECTORIES"); old != "" {
		ceiling += string(os.PathListSeparator) + old
	}
	cmd := exec.Command("zig", args...)
	cmd.Dir = src
	cmd.Env = append(os.Environ(), "GIT_CEILING_DIRECTORIES="+ceiling,
		// An empty Zig cache is required, otherwise --system can crash.
		"ZIG_GLOBAL_CACHE_DIR="+filepath.Join(work, "zig-cache"))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd
}

// resolve returns the folder dir as an absolute path without links.
func resolve(dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(dir)
}

// resolvePrefix returns prefix as an absolute path without links in its parent folders. Zig breaks on a build
// folder below a link, such as the temporary folder of macOS.
func resolvePrefix(prefix string) (string, error) {
	prefix, err := filepath.Abs(prefix)
	if err != nil {
		return "", err
	}
	parent := filepath.Dir(prefix)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", err
	}
	if parent, err = filepath.EvalSymlinks(parent); err != nil {
		return "", err
	}
	return filepath.Join(parent, filepath.Base(prefix)), nil
}

// zigTargetFor returns the Zig target for target, or for this machine if target is empty. Zig then builds
// natively, except on Windows: natively it would build for msvc, but cgo links with zig cc, which uses the
// GNU ABI, so the library must match.
func zigTargetFor(target string) (string, error) {
	if target == "" {
		if runtime.GOOS != "windows" {
			return "", nil
		}
		target = runtime.GOOS + "/" + runtime.GOARCH
	}
	t, ok := zigTargets[target]
	if !ok {
		return "", errors.New("unknown target " + target)
	}
	return t, nil
}
